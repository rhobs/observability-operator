package uiplugin

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/go-logr/logr"
	"gotest.tools/v3/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func planTestMonitoring(name string) *uiv1alpha1.UIPlugin {
	plugin := pluginConfigPerses.DeepCopy()
	plugin.Name, plugin.UID = name, types.UID(name+"-uid")
	plugin.Spec.Type = uiv1alpha1.TypeMonitoring
	return plugin
}

func planTestManager(t *testing.T, objects ...client.Object) resourceManager {
	t.Helper()
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	scheme := runtime.NewScheme()
	assert.NilError(t, uiv1alpha1.AddToScheme(scheme))
	c := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&uiv1alpha1.UIPlugin{}).WithObjects(objects...).Build()
	return resourceManager{
		k8sClient: c, apiReader: c, scheme: scheme, clusterVersion: "4.22.0", logger: logr.Discard(),
		pluginConf: UIPluginsConfiguration{ResourcesNamespace: "operator", Images: map[string]string{"ui-monitoring": "image", "perses": "perses", "health-analyzer": "health"}},
	}
}

func TestPlanSharedReconciliation(t *testing.T) {
	for _, name := range []string{"enabled", "disabled", "absent", "missing image", "unsupported version", "deleting", "duplicate", "empty"} {
		t.Run(name, func(t *testing.T) {
			plugin := planTestMonitoring("monitoring")
			switch name {
			case "disabled":
				plugin.Spec.Monitoring = &uiv1alpha1.MonitoringConfig{}
			case "absent":
				plugin.Spec.Monitoring = nil
			case "deleting":
				now := metav1.Now()
				plugin.DeletionTimestamp, plugin.Finalizers = &now, []string{finalizerName}
			}
			objects := []client.Object{plugin}
			if name == "empty" {
				objects = nil
			}
			if name == "duplicate" {
				objects = append(objects, planTestMonitoring("another"))
			}
			rm := planTestManager(t, objects...)
			if name == "missing image" {
				delete(rm.pluginConf.Images, "ui-monitoring")
			}
			if name == "unsupported version" {
				rm.clusterVersion = "4.21.0"
			}
			plan, err := rm.planSharedReconciliation(t.Context())
			assert.NilError(t, err)
			assert.Equal(t, plan.State != nil, name == "enabled")
			wantErrors := name == "missing image" || name == "unsupported version" || name == "duplicate"
			assert.Equal(t, len(plan.Errors) > 0, wantErrors)
			if name == "disabled" || name == "absent" {
				assert.Equal(t, len(plan.Signals), 1)
				assert.Assert(t, plan.Signals[0].Info.AreMonitoringFeatsDisabled)
			}
			if name == "deleting" || name == "empty" {
				assert.Equal(t, len(plan.Signals), 0)
			}
		})
	}
}

func TestSharedPlanLeavesLegacyIndependent(t *testing.T) {
	monitoring := planTestMonitoring("custom-monitoring")
	monitoring.Spec.Monitoring = nil
	objects := []client.Object{monitoring}
	for _, pluginType := range []uiv1alpha1.UIPluginType{"Unknown"} {
		objects = append(objects, &uiv1alpha1.UIPlugin{ObjectMeta: metav1.ObjectMeta{Name: string(pluginType)}, Spec: uiv1alpha1.UIPluginSpec{Type: pluginType}})
	}
	rm := planTestManager(t, objects...)
	// Legacy info must not be resolved by the shared planner: the legacy
	// configs/images/discovery clients above are deliberately absent.
	// An absent monitoring section is an expected withdrawal, so it does not add
	// an error even before the legacy path renders the plugin.
	plan, err := rm.planSharedReconciliation(t.Context())
	assert.NilError(t, err)
	assert.Equal(t, len(plan.Legacy), 1)
	assert.Equal(t, len(plan.Signals), 1)
	assert.Equal(t, len(plan.Errors), 0)
	assert.Assert(t, plan.State == nil)
	assert.Assert(t, plan.Signals[0].Info.AreMonitoringFeatsDisabled)
}

func TestSharedPlanRecomputesAfterDeletion(t *testing.T) {
	plugin := planTestMonitoring("custom")
	rm := planTestManager(t, plugin)
	plan, err := rm.planSharedReconciliation(t.Context())
	assert.NilError(t, err)
	assert.Assert(t, plan.State != nil)
	assert.NilError(t, rm.k8sClient.Delete(t.Context(), plugin))
	plan, err = rm.planSharedReconciliation(t.Context())
	assert.NilError(t, err)
	assert.Assert(t, plan.State == nil)
	assert.Equal(t, len(plan.Signals), 0)
	assert.Equal(t, len(plan.Errors), 0)
}

func TestSharedPlanListError(t *testing.T) {
	rm := planTestManager(t)
	failure := errors.New("list denied")
	rm.apiReader = interceptor.NewClient(rm.k8sClient.(client.WithWatch), interceptor.Funcs{
		List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error { return failure },
	})
	plan, err := rm.planSharedReconciliation(t.Context())
	assert.Assert(t, errors.Is(err, failure))
	assert.Assert(t, plan == nil)
}

func TestSharedPlanScopesPlacementErrors(t *testing.T) {
	conflict := placementConflict{Key: "zone", Contributors: []placementContributor{{Name: "a", Value: "east"}, {Name: "b", Value: "west"}}}
	plan := sharedPlan{Errors: []error{fmt.Errorf("placement: %w", conflict)}}
	assert.ErrorContains(t, plan.errorFor("a"), "zone")
	assert.ErrorContains(t, plan.errorFor("b"), "zone")
	assert.NilError(t, plan.errorFor("unrelated"))
	plan.Errors = append(plan.Errors, errors.New("broken configuration"))
	assert.ErrorContains(t, plan.errorFor("unrelated"), "broken configuration")
}
