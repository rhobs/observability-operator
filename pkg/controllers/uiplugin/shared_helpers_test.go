package uiplugin

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	osv1 "github.com/openshift/api/console/v1"
	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
	"github.com/rhobs/observability-operator/pkg/reconciler"
)

func enableSharedSignalForTest(t *testing.T, pluginTypes ...uiv1alpha1.UIPluginType) {
	t.Helper()
	setSharedSignalsForTest(t, true, pluginTypes)
}

func disableSharedSignalForTest(t *testing.T, pluginTypes ...uiv1alpha1.UIPluginType) {
	t.Helper()
	setSharedSignalsForTest(t, false, pluginTypes)
}

// setSharedSignalsForTest overrides SharedDeployment for the given types on a copy
// of the compatibility matrix, restored when the test ends.
func setSharedSignalsForTest(t *testing.T, shared bool, pluginTypes []uiv1alpha1.UIPluginType) {
	t.Helper()
	original := compatibilityMatrix
	compatibilityMatrix = slices.Clone(original)
	t.Cleanup(func() { compatibilityMatrix = original })
	for i := range compatibilityMatrix {
		if slices.Contains(pluginTypes, compatibilityMatrix[i].PluginType) {
			compatibilityMatrix[i].SharedDeployment = shared
		}
	}
}

type componentRecordingClient struct {
	client.Client
	applied []*unstructured.Unstructured
	deleted []*unstructured.Unstructured
	scheme  *runtime.Scheme
}

func newComponentRecordingClient(t *testing.T) *componentRecordingClient {
	t.Helper()
	scheme := networkPolicyTestScheme(t)
	assert.NilError(t, corev1.AddToScheme(scheme))
	assert.NilError(t, appsv1.AddToScheme(scheme))
	assert.NilError(t, rbacv1.AddToScheme(scheme))
	assert.NilError(t, osv1.AddToScheme(scheme))
	return &componentRecordingClient{Client: fake.NewClientBuilder().WithScheme(scheme).Build(), scheme: scheme}
}

func (c *componentRecordingClient) Apply(_ context.Context, config runtime.ApplyConfiguration, _ ...client.ApplyOption) error {
	object, err := recordedObject(config)
	if err == nil {
		c.applied = append(c.applied, object)
	}
	return err
}

func (c *componentRecordingClient) Delete(_ context.Context, object client.Object, _ ...client.DeleteOption) error {
	recorded, err := recordedObject(object)
	if err == nil {
		c.deleted = append(c.deleted, recorded)
	}
	return err
}

func recordedObject(value any) (*unstructured.Unstructured, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	object := &unstructured.Unstructured{}
	return object, json.Unmarshal(data, object)
}

func componentKey(object *unstructured.Unstructured) string {
	return object.GetKind() + "/" + object.GetNamespace() + "/" + object.GetName()
}

func (c *componentRecordingClient) appliedKeys() []string {
	keys := make([]string, 0, len(c.applied))
	for _, object := range c.applied {
		keys = append(keys, componentKey(object))
	}
	slices.Sort(keys)
	return keys
}

func reconcileComponents(t *testing.T, c *componentRecordingClient, components []reconciler.Reconciler) {
	t.Helper()
	for _, component := range components {
		assert.NilError(t, component.Reconcile(context.Background(), c, c.scheme))
	}
}

// liveReconcile drives the shared reconciliation the controller runs for every
// UIPlugin event; the requested CR does not change the shared outcome.
func liveReconcile(t *testing.T, rm resourceManager, _ string) (ctrl.Result, error) {
	t.Helper()
	return rm.reconcileSharedUIPlugins(t.Context())
}
