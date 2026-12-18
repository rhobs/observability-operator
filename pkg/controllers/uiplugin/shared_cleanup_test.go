package uiplugin

import (
	"context"
	"errors"
	"testing"

	osv1 "github.com/openshift/api/console/v1"
	operatorv1 "github.com/openshift/api/operator/v1"
	"gotest.tools/v3/assert"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func TestSharedCleanupRetriesAfterFailure(t *testing.T) {
	for _, failAt := range []string{"publication", "deletion", "foreign owner", "foreign registration"} {
		t.Run(failAt, func(t *testing.T) {
			plugin := release16Plugin(t, uiv1alpha1.DistributedTracingPluginName, uiv1alpha1.TypeDistributedTracing)
			rm := sharedReconcileTestManager(t, plugin)
			fixtures := seedRelease16(t, rm, []*uiv1alpha1.UIPlugin{plugin})
			collision := fixtures[plugin].frontend[0]
			if failAt == "foreign registration" {
				collision = &osv1.ConsolePlugin{}
				assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: release16ConsoleNames[plugin.Spec.Type]}, collision))
			}
			foreign := failAt == "foreign owner" || failAt == "foreign registration"
			_, err := reconcileTestPlan(t, rm)
			assert.NilError(t, err)
			markSharedAvailable(t, rm)
			failure := errors.New("cutover denied")
			original := rm.k8sClient
			rm.k8sClient = interceptor.NewClient(original.(client.WithWatch), interceptor.Funcs{
				Create: func(ctx context.Context, c client.WithWatch, object client.Object, opts ...client.CreateOption) error {
					if _, ok := object.(*osv1.ConsolePlugin); ok && failAt == "publication" {
						return failure
					}
					return c.Create(ctx, object, opts...)
				},
				Delete: func(ctx context.Context, c client.WithWatch, object client.Object, opts ...client.DeleteOption) error {
					if _, ok := object.(*corev1.Service); ok && object.GetName() == plugin.Name && failAt == "deletion" {
						assert.DeepEqual(t, consolePlugins(t, rm), []string{"monitoring-console-plugin"})
						return failure
					}
					return c.Delete(ctx, object, opts...)
				},
			})
			if foreign {
				collision.SetOwnerReferences(nil)
				assert.NilError(t, original.Update(t.Context(), collision))
			}
			ready, err := reconcileTestPlan(t, rm)
			assert.Assert(t, !ready)
			if foreign {
				assert.ErrorContains(t, err, "ownership conflict")
				if failAt == "foreign registration" {
					assert.DeepEqual(t, consolePlugins(t, rm), []string{release16ConsoleNames[plugin.Spec.Type], "monitoring-console-plugin"})
				}
			} else {
				assert.Assert(t, errors.Is(err, failure))
			}
			service := &corev1.Service{}
			assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Namespace: "operator", Name: plugin.Name}, service))
			current := &uiv1alpha1.UIPlugin{}
			assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(plugin), current))
			assert.Assert(t, meta.IsStatusConditionTrue(current.Status.Conditions, string(uiv1alpha1.DegradedCondition)))
			if foreign {
				assert.NilError(t, controllerutil.SetControllerReference(plugin, collision, rm.scheme))
				assert.NilError(t, original.Update(t.Context(), collision))
			}
			rm.k8sClient = original
			ready, err = reconcileTestPlan(t, rm)
			assert.NilError(t, err)
			assert.Assert(t, ready)
		})
	}
}

func cleanupTestSignalPlugin(name string, pluginType uiv1alpha1.UIPluginType) *uiv1alpha1.UIPlugin {
	plugin := placementPlugin(name, nil)
	plugin.UID = types.UID(name + "-uid")
	plugin.Spec.Type = pluginType
	switch pluginType {
	case uiv1alpha1.TypeDistributedTracing:
		plugin.Spec.DistributedTracing = &uiv1alpha1.DistributedTracingConfig{Timeout: "60s"}
	case uiv1alpha1.TypeTroubleshootingPanel:
		plugin.Spec.TroubleshootingPanel = &uiv1alpha1.TroubleshootingPanelConfig{Timeout: "45s"}
	}
	return plugin
}

func consolePlugins(t *testing.T, rm resourceManager) []string {
	t.Helper()
	console := &operatorv1.Console{}
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: "cluster"}, console))
	return console.Spec.Plugins
}
