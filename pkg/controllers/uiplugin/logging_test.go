package uiplugin

import (
	"context"
	"testing"

	"github.com/go-logr/logr"
	"gopkg.in/yaml.v3"
	"gotest.tools/v3/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	clientfake "sigs.k8s.io/controller-runtime/pkg/client/fake"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func TestLoggingPluginFeatures(t *testing.T) {
	compatibility, err := lookupImageAndFeatures(uiv1alpha1.TypeLogging, "4.22.0")
	assert.NilError(t, err)

	plugin := &uiv1alpha1.UIPlugin{
		ObjectMeta: metav1.ObjectMeta{Name: "logging"},
		Spec:       uiv1alpha1.UIPluginSpec{Type: uiv1alpha1.TypeLogging},
	}
	dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		lokiStackResource:           "LokiStackList",
		clusterLogForwarderResource: "ClusterLogForwarderList",
	})
	info, err := PluginInfoBuilder(context.Background(), nil, dynamicClient, plugin, UIPluginsConfiguration{
		Images: map[string]string{"ui-logging": "logging-image"},
	}, compatibility, logr.Discard())
	assert.NilError(t, err)
	assert.DeepEqual(t, info.ExtraArgs, []string{
		"-plugin-config-path=/etc/plugin/config/config.yaml",
	})
}

func TestResolveLoggingSchema(t *testing.T) {
	tests := []struct {
		name         string
		explicit     string
		outputs      []interface{}
		wantSchema   string
		wantConflict bool
	}{
		{name: "explicit viaq overrides otel", explicit: "viaq", wantSchema: "viaq"},
		{name: "explicit otel overrides viaq", explicit: "otel", wantSchema: "otel"},
		{name: "explicit select", explicit: "select", wantSchema: "select"},
		{name: "viaq data model", outputs: []interface{}{clusterLogOutput("logging-loki", "openshift-logging", "Viaq")}, wantSchema: "viaq"},
		{name: "otel data model", outputs: []interface{}{clusterLogOutput("logging-loki", "openshift-logging", "Otel")}, wantSchema: "otel"},
		{name: "no matching output", outputs: []interface{}{clusterLogOutput("another-loki", "openshift-logging", "Otel")}, wantSchema: "viaq"},
		{name: "matching output target another lokistack", outputs: []interface{}{clusterLogOutput("another-loki", "openshift-logging", "Otel")}, wantSchema: "viaq"},
		{name: "no explicit data model", outputs: []interface{}{clusterLogOutput("logging-loki", "openshift-logging", "")}, wantSchema: "viaq"},
		{name: "multiple same model", outputs: []interface{}{clusterLogOutput("logging-loki", "openshift-logging", "Otel"), clusterLogOutput("logging-loki", "openshift-logging", "Otel")}, wantSchema: "otel"},
		{name: "conflicting models", outputs: []interface{}{clusterLogOutput("logging-loki", "openshift-logging", "Viaq"), clusterLogOutput("logging-loki", "openshift-logging", "Otel")}, wantSchema: "viaq", wantConflict: true},
		{name: "unsupported model", outputs: []interface{}{clusterLogOutput("logging-loki", "openshift-logging", "Future")}, wantSchema: "viaq"},
		{name: "matching target another namespace", outputs: []interface{}{clusterLogOutput("logging-loki", "other-namespace", "Otel")}, wantSchema: "viaq"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clf := &unstructured.Unstructured{Object: map[string]interface{}{
				"apiVersion": "observability.openshift.io/v1",
				"kind":       "ClusterLogForwarder",
				"metadata": map[string]interface{}{
					"name":      "collector",
					"namespace": "openshift-logging",
				},
				"spec": map[string]interface{}{"outputs": tt.outputs},
			}}
			dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
				clusterLogForwarderResource: "ClusterLogForwarderList",
			}, clf)

			got, warning, err := resolveLoggingSchema(context.Background(), dynamicClient, &types.NamespacedName{Name: "logging-loki", Namespace: "openshift-logging"}, tt.explicit, logr.Discard())
			assert.NilError(t, err)
			assert.Equal(t, got, tt.wantSchema)
			if tt.wantConflict {
				assert.Assert(t, warning != "")
			}
		})
	}
}

func TestLoggingPluginGeneratedConfigUsesResolvedSchema(t *testing.T) {
	lokiStack := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "loki.grafana.com/v1",
		"kind":       "LokiStack",
		"metadata": map[string]interface{}{
			"name":      "logging-loki",
			"namespace": "openshift-logging",
		},
	}}
	clf := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "observability.openshift.io/v1",
		"kind":       "ClusterLogForwarder",
		"metadata": map[string]interface{}{
			"name":      "collector",
			"namespace": "openshift-logging",
		},
		"spec": map[string]interface{}{
			"outputs": []interface{}{clusterLogOutput("logging-loki", "openshift-logging", "Otel")},
		},
	}}
	dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		lokiStackResource:           "LokiStackList",
		clusterLogForwarderResource: "ClusterLogForwarderList",
	}, lokiStack, clf)

	plugin := &uiv1alpha1.UIPlugin{
		ObjectMeta: metav1.ObjectMeta{Name: "logging", Namespace: "openshift-cluster-observability-operator"},
		Spec: uiv1alpha1.UIPluginSpec{
			Type: uiv1alpha1.TypeLogging,
			Logging: &uiv1alpha1.LoggingConfig{
				LokiStack: &uiv1alpha1.LokiStackReference{Name: "logging-loki", Namespace: "openshift-logging"},
			},
		},
	}
	info, err := createLoggingPluginInfo(plugin, "openshift-cluster-observability-operator", "logging", "logging-image", nil, context.Background(), dynamicClient, logr.Discard(), "")
	assert.NilError(t, err)

	var generated loggingConfig
	assert.NilError(t, yaml.Unmarshal([]byte(info.ConfigMap.Data["config.yaml"]), &generated))
	assert.Equal(t, generated.Schema, "otel")
	assert.Equal(t, plugin.Spec.Logging.Schema, "")
}

func clusterLogOutput(name, namespace, dataModel string) interface{} {
	lokiStack := map[string]interface{}{
		"target": map[string]interface{}{
			"name":      name,
			"namespace": namespace,
		},
	}
	if dataModel != "" {
		lokiStack["dataModel"] = dataModel
	}
	return map[string]interface{}{
		"name":      "loki-output",
		"type":      "lokiStack",
		"lokiStack": lokiStack,
	}
}

func TestMapClusterLogForwarderToUIPlugins(t *testing.T) {
	scheme := runtime.NewScheme()
	assert.NilError(t, uiv1alpha1.AddToScheme(scheme))

	omitted := &uiv1alpha1.UIPlugin{
		ObjectMeta: metav1.ObjectMeta{Name: "omitted", Namespace: "openshift-cluster-observability-operator"},
		Spec: uiv1alpha1.UIPluginSpec{
			Type: uiv1alpha1.TypeLogging,
			Logging: &uiv1alpha1.LoggingConfig{
				LokiStack: &uiv1alpha1.LokiStackReference{Name: "logging-loki", Namespace: "openshift-logging"},
			},
		},
	}
	explicit := &uiv1alpha1.UIPlugin{
		ObjectMeta: metav1.ObjectMeta{Name: "explicit", Namespace: "openshift-cluster-observability-operator"},
		Spec: uiv1alpha1.UIPluginSpec{
			Type: uiv1alpha1.TypeLogging,
			Logging: &uiv1alpha1.LoggingConfig{
				LokiStack: &uiv1alpha1.LokiStackReference{Name: "logging-loki", Namespace: "openshift-logging"},
				Schema:    "otel",
			},
		},
	}
	k8sClient := clientfake.NewClientBuilder().WithScheme(scheme).WithObjects(omitted, explicit).Build()
	rm := resourceManager{k8sClient: k8sClient, logger: logr.Discard()}

	clf := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "observability.openshift.io/v1",
		"kind":       "ClusterLogForwarder",
		"metadata": map[string]interface{}{
			"name":      "collector",
			"namespace": "openshift-logging",
		},
		"spec": map[string]interface{}{
			"outputs": []interface{}{clusterLogOutput("logging-loki", "openshift-logging", "Otel")},
		},
	}}

	requests := rm.mapClusterLogForwarderToUIPlugins(context.Background(), clf)
	assert.Equal(t, len(requests), 1)
	assert.Equal(t, requests[0].Name, "omitted")
}
