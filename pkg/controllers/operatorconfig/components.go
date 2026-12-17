package operatorconfig

import (
	"errors"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
)

const (
	// name is the name of the controller.
	name = "operator-config"

	// AdminConfigMapName is the name of the ConfigMap that cluster admins
	// create to configure the operator and the components it deploys. It
	// lives in the operator's namespace and is optional.
	AdminConfigMapName = "cluster-observability-operator"

	// EnvVarsConfigMapName is the name of the ConfigMap maintained by the
	// operator and consumed by the prometheus-operator deployment through
	// envFrom. Every supported key is always present, so that the
	// $(VAR) references in the deployment arguments always resolve.
	EnvVarsConfigMapName = "prometheus-operator-envvars"

	// ResourceNamespacesKey scopes the namespaces in which
	// prometheus-operator watches resources at large (--namespaces).
	ResourceNamespacesKey = "RESOURCE_NAMESPACES"

	// WorkloadResourceNamespacesKey scopes the namespaces in which
	// prometheus-operator watches Prometheus, Alertmanager and ThanosRuler
	// resources (--{prometheus,alertmanager,thanos-ruler}-instance-namespaces).
	WorkloadResourceNamespacesKey = "WORKLOAD_RESOURCE_NAMESPACES"
)

// envVarKeys lists every key of the generated ConfigMap, in the order in which
// they are read from the admin ConfigMap.
var envVarKeys = []string{ResourceNamespacesKey, WorkloadResourceNamespacesKey}

// normalizeNamespaceList validates a comma-separated list of namespace names
// and returns it with the whitespace surrounding the list and each of its
// items removed. An empty list is valid and means "all namespaces".
//
// prometheus-operator splits the value on commas without any further
// processing, so an item which isn't a valid namespace name silently makes it
// watch a namespace that can't exist. Worse, an empty item is the
// corev1.NamespaceAll value, which widens the scope to every namespace
// instead of narrowing it.
func normalizeNamespaceList(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}

	items := strings.Split(value, ",")
	namespaces := make([]string, 0, len(items))
	for _, item := range items {
		namespace := strings.TrimSpace(item)
		if namespace == "" {
			return "", fmt.Errorf("%q isn't a comma-separated list of namespaces: it has an empty item", value)
		}
		// Namespace names are DNS labels.
		if errs := validation.IsDNS1123Label(namespace); len(errs) > 0 {
			return "", fmt.Errorf("%q isn't a valid namespace name: %s", namespace, strings.Join(errs, ", "))
		}
		namespaces = append(namespaces, namespace)
	}

	return strings.Join(namespaces, ","), nil
}

// newEnvVarsConfigMap renders the ConfigMap consumed by the
// prometheus-operator deployment from the admin-provided data. admin may be
// nil when the admin ConfigMap doesn't exist. Keys missing from admin are
// rendered with an empty value, which prometheus-operator interprets as "all
// namespaces", matching the behaviour of an unset flag.
//
// It returns an error when any value fails validation. A single invalid value
// rejects the whole admin ConfigMap, so the returned ConfigMap then holds
// empty values for every key rather than a half-applied configuration.
func newEnvVarsConfigMap(namespace string, admin map[string]string) (*corev1.ConfigMap, error) {
	data := make(map[string]string, len(envVarKeys))
	var errs []error
	for _, key := range envVarKeys {
		namespaces, err := normalizeNamespaceList(admin[key])
		if err != nil {
			errs = append(errs, fmt.Errorf("invalid %s value: %w", key, err))
			continue
		}
		data[key] = namespaces
	}

	if len(errs) > 0 {
		for _, key := range envVarKeys {
			data[key] = ""
		}
		return newConfigMap(namespace, data), errors.Join(errs...)
	}

	return newConfigMap(namespace, data), nil
}

func newConfigMap(namespace string, data map[string]string) *corev1.ConfigMap {
	return &corev1.ConfigMap{
		TypeMeta: metav1.TypeMeta{
			APIVersion: corev1.SchemeGroupVersion.String(),
			Kind:       "ConfigMap",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      EnvVarsConfigMapName,
			Namespace: namespace,
		},
		Data: data,
	}
}
