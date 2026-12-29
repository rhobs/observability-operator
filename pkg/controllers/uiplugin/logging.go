package uiplugin

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-logr/logr"
	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

type loggingConfig struct {
	LogsLimit            int32         `yaml:"logsLimit,omitempty"`
	Timeout              time.Duration `yaml:"timeout,omitempty"`
	Schema               string        `yaml:"schema,omitempty"`
	ShowTimezoneSelector bool          `yaml:"showTimezoneSelector,omitempty"`
}

func createLoggingPluginInfo(plugin *uiv1alpha1.UIPlugin, namespace, name, image string, features []string, ctx context.Context, dk dynamic.Interface, logger logr.Logger, korrel8rImage string) (*UIPluginInfo, error) {
	lokiStack, err := getLokiStack(plugin, ctx, dk, logger)
	if err != nil {
		return nil, err
	}

	lokiStackName := lokiStack.Name
	lokiStackNamespace := lokiStack.Namespace

	config := plugin.Spec.Logging
	if config == nil {
		config = &uiv1alpha1.LoggingConfig{}
	}
	resolvedSchema, warning, resolutionErr := resolveLoggingSchema(ctx, dk, lokiStack, config.Schema, logger)
	if resolutionErr != nil {
		return nil, resolutionErr
	}
	if warning != "" {
		logger.Info(warning, "uiplugin", types.NamespacedName{Name: plugin.Name, Namespace: plugin.Namespace}.String())
	}

	configCopy := *config
	configCopy.Schema = resolvedSchema
	config = &configCopy

	configYaml, err := marshalLoggingPluginConfig(config)
	if err != nil {
		return nil, fmt.Errorf("error creating plugin configuration file: %w", err)
	}

	extraArgs := []string{
		"-plugin-config-path=/etc/plugin/config/config.yaml",
	}

	if len(features) > 0 {
		extraArgs = append(extraArgs, fmt.Sprintf("-features=%s", strings.Join(features, ",")))
	}

	proxies := []PluginProxy{
		{
			Alias:            "backend",
			ServiceName:      fmt.Sprintf("%s-gateway-http", lokiStackName),
			ServiceNamespace: lokiStackNamespace,
			ServicePort:      8080,
			Authorize:        true,
		},
	}

	if korrel8rImage != "" {
		proxies = append(proxies, PluginProxy{
			Alias:            "korrel8r",
			ServiceName:      korrel8rName,
			ServiceNamespace: namespace,
			ServicePort:      port,
			Authorize:        true,
		})
	}

	pluginInfo := &UIPluginInfo{
		Image:             image,
		Name:              name,
		ConsoleName:       pluginTypeToConsoleName[plugin.Spec.Type],
		DisplayName:       "Logging View",
		ExtraArgs:         extraArgs,
		ResourceNamespace: namespace,
		Proxies:           proxies,
		Korrel8rImage:     korrel8rImage,
		ConfigMap: &corev1.ConfigMap{
			TypeMeta: metav1.TypeMeta{
				APIVersion: corev1.SchemeGroupVersion.String(),
				Kind:       "ConfigMap",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: namespace,
			},
			Data: map[string]string{
				"config.yaml": configYaml,
			},
		},
		ClusterRoles: []*rbacv1.ClusterRole{
			loggingClusterRole("application"),
			loggingClusterRole("infrastructure"),
			loggingClusterRole("audit"),
		},
	}

	return pluginInfo, nil
}

func marshalLoggingPluginConfig(cfg *uiv1alpha1.LoggingConfig) (string, error) {
	if cfg == nil {
		return "", nil
	}

	if cfg.LogsLimit == 0 && cfg.Timeout == "" && cfg.Schema == "" && !cfg.ShowTimezoneSelector {
		return "", nil
	}

	timeout := time.Duration(0)
	if cfg.Timeout != "" {
		var err error
		timeout, err = parseTimeoutValue(cfg.Timeout)
		if err != nil {
			return "", fmt.Errorf("can not parse timeout: %w", err)
		}
	}

	pluginCfg := loggingConfig{
		LogsLimit:            cfg.LogsLimit,
		Timeout:              timeout,
		Schema:               cfg.Schema,
		ShowTimezoneSelector: cfg.ShowTimezoneSelector,
	}

	buf := &bytes.Buffer{}
	if err := yaml.NewEncoder(buf).Encode(pluginCfg); err != nil {
		return "", err
	}

	return buf.String(), nil
}

func parseTimeoutValue(timeout string) (time.Duration, error) {
	duration, err := time.ParseDuration(timeout)
	if err == nil {
		return duration, nil
	}

	seconds, err := strconv.ParseUint(timeout, 10, 64)
	if err != nil {
		return 0, err
	}

	return time.Duration(seconds) * time.Second, nil
}

func loggingClusterRole(tenant string) *rbacv1.ClusterRole {
	return &rbacv1.ClusterRole{
		TypeMeta: metav1.TypeMeta{
			APIVersion: rbacv1.SchemeGroupVersion.String(),
			Kind:       "ClusterRole",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name: fmt.Sprintf("cluster-logging-%s-view", tenant),
		},
		Rules: []rbacv1.PolicyRule{
			{
				APIGroups: []string{
					"loki.grafana.com",
				},
				Resources: []string{
					tenant,
				},
				ResourceNames: []string{
					"logs",
				},
				Verbs: []string{
					"get",
				},
			},
		},
	}
}

var lokiStackResource = schema.GroupVersionResource{
	Group: "loki.grafana.com", Version: "v1", Resource: "lokistacks",
}

var clusterLogForwarderResource = schema.GroupVersionResource{
	Group: "observability.openshift.io", Version: "v1", Resource: "clusterlogforwarders",
}

// resolveLoggingSchema applies an explicit UIPlugin schema unchanged. Otherwise,
// it derives a schema from LokiStack outputs in ClusterLogForwarder resources.
// ViaQ is the deterministic backward-compatible fallback for missing or ambiguous
// data-model information.
func resolveLoggingSchema(ctx context.Context, dk dynamic.Interface, lokiStack *types.NamespacedName, explicitSchema string, logger logr.Logger) (string, string, error) {
	if explicitSchema != "" {
		return explicitSchema, "", nil
	}

	clfs, err := dk.Resource(clusterLogForwarderResource).List(ctx, metav1.ListOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) || strings.Contains(strings.ToLower(err.Error()), "the server could not find the requested resource") {
			logger.Info("ClusterLogForwarder API is unavailable; using the ViaQ logging schema fallback")
			return "viaq", "ClusterLogForwarder API is unavailable; using the ViaQ logging schema fallback", nil
		}
		return "", "", fmt.Errorf("failed to list ClusterLogForwarders for LokiStack %s/%s: %w", lokiStack.Namespace, lokiStack.Name, err)
	}

	resolvedModels := map[string]struct{}{}
	matchingOutputs := 0
	for _, clf := range clfs.Items {
		outputs, found, err := unstructured.NestedSlice(clf.Object, "spec", "outputs")
		if err != nil {
			return "", "", fmt.Errorf("failed reading outputs from ClusterLogForwarder %s/%s: %w", clf.GetNamespace(), clf.GetName(), err)
		}
		if !found {
			continue
		}

		for _, rawOutput := range outputs {
			output, ok := rawOutput.(map[string]interface{})
			if !ok {
				continue
			}
			outputType, _, _ := unstructured.NestedString(output, "type")
			if outputType != "lokiStack" {
				continue
			}

			targetName, _, _ := unstructured.NestedString(output, "lokiStack", "target", "name")
			targetNamespace, _, _ := unstructured.NestedString(output, "lokiStack", "target", "namespace")
			if targetNamespace == "" {
				targetNamespace = clf.GetNamespace()
			}
			if targetName != lokiStack.Name || targetNamespace != lokiStack.Namespace {
				continue
			}

			matchingOutputs++
			dataModel, found, _ := unstructured.NestedString(output, "lokiStack", "dataModel")
			if !found || dataModel == "" {
				// ViaQ is the current OpenShift Logging default when dataModel is omitted.
				resolvedModels["viaq"] = struct{}{}
				continue
			}

			switch strings.ToLower(dataModel) {
			case "viaq":
				resolvedModels["viaq"] = struct{}{}
			case "otel":
				resolvedModels["otel"] = struct{}{}
			default:
				resolvedModels["unsupported:"+dataModel] = struct{}{}
			}
		}
	}

	if matchingOutputs == 0 {
		return "viaq", "No LokiStack output in a ClusterLogForwarder targets " + lokiStack.Namespace + "/" + lokiStack.Name + "; using the ViaQ logging schema fallback", nil
	}
	if len(resolvedModels) == 1 {
		for model := range resolvedModels {
			if model == "viaq" || model == "otel" {
				return model, "", nil
			}
		}
	}
	if len(resolvedModels) == 1 {
		for model := range resolvedModels {
			return "viaq", "ClusterLogForwarder uses unsupported data model " + strings.TrimPrefix(model, "unsupported:") + " for " + lokiStack.Namespace + "/" + lokiStack.Name + "; using the ViaQ logging schema fallback", nil
		}
	}
	return "viaq", "Multiple ClusterLogForwarder outputs target " + lokiStack.Namespace + "/" + lokiStack.Name + " with conflicting data models; using the ViaQ logging schema fallback", nil
}

// getLokiStack returns the LokiStack resource to use for the logging plugin.
// It either uses the explicitly configured LokiStack or discovers one from the cluster.
func getLokiStack(plugin *uiv1alpha1.UIPlugin, ctx context.Context, client dynamic.Interface, logger logr.Logger) (*types.NamespacedName, error) {
	config := plugin.Spec.Logging

	searchNamespace := OpenshiftLoggingNs
	if config != nil && config.LokiStack != nil && config.LokiStack.Namespace != "" {
		searchNamespace = config.LokiStack.Namespace
	}

	if config != nil && config.LokiStack != nil && config.LokiStack.Name != "" {
		lokiStack, err := client.Resource(lokiStackResource).Namespace(searchNamespace).Get(ctx, config.LokiStack.Name, metav1.GetOptions{})
		if err != nil {
			return nil, fmt.Errorf("failed to get LokiStack %s in namespace %s: %w", config.LokiStack.Name, searchNamespace, err)
		}

		return &types.NamespacedName{
			Name:      lokiStack.GetName(),
			Namespace: searchNamespace,
		}, nil
	}

	lokiStacks, err := client.Resource(lokiStackResource).Namespace(searchNamespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		logger.Info("Failed to list LokiStacks in namespace, will use default", "namespace", searchNamespace, "error", err.Error())
	}

	if lokiStacks != nil && len(lokiStacks.Items) > 0 {
		return &types.NamespacedName{
			Name:      lokiStacks.Items[0].GetName(),
			Namespace: searchNamespace,
		}, nil
	}

	return &types.NamespacedName{
		Name:      "loki-stack",
		Namespace: searchNamespace,
	}, nil
}
