package uiplugin

import (
	"fmt"
	"slices"
	"testing"

	"github.com/go-logr/logr"
	"gotest.tools/v3/assert"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func TestSharedFrontendReconcilers(t *testing.T) {
	signals := sharedTestSignals(t)
	for i, signal := range signals {
		signal.Plugin.UID = types.UID(fmt.Sprintf("uid-%d", i))
	}
	state, errs := renderSharedState(signals, "operator", "shared-image")
	assertNoErrors(t, errs)
	originalConfig := state.Info.ConfigMap.DeepCopy()
	c := newComponentRecordingClient(t)
	components, err := sharedReconcilers(sharedFrontendObjects(*state), signals, sharedPluginName, c, nil)
	assert.NilError(t, err)
	reconcileComponents(t, c, components)

	assert.DeepEqual(t, c.appliedKeys(), []string{
		"ClusterRole//distributed-tracing-cr", "ClusterRole//korrel8r-view",
		"ClusterRoleBinding//distributed-tracing-crb",
		"ClusterRoleBinding//troubleshooting-panel-cluster-monitoring-view",
		"ClusterRoleBinding//troubleshooting-panel-korrel8r",
		"ConfigMap/operator/monitoring-config", "ConsolePlugin//monitoring-console-plugin",
		"Deployment/operator/monitoring", "NetworkPolicy/operator/monitoring-network-policy",
		"RoleBinding/openshift-monitoring/monitoring-alertmanager-view-rolebinding",
		"Service/operator/monitoring",
		"ServiceAccount/operator/monitoring-sa",
	})
	assert.Equal(t, c.applied[0].GetKind(), "NetworkPolicy")
	policy := &networkingv1.NetworkPolicy{}
	assert.NilError(t, runtime.DefaultUnstructuredConverter.FromUnstructured(c.applied[0].Object, policy))
	assert.Equal(t, len(policy.Spec.Ingress[0].Ports), 3)
	for i, port := range []int32{9443, 9444, 9445} {
		assert.Equal(t, policy.Spec.Ingress[0].Ports[i].Port.IntVal, port)
	}
	for _, object := range c.applied {
		assert.Equal(t, len(object.GetOwnerReferences()), len(signals))
		for _, owner := range object.GetOwnerReferences() {
			assert.Assert(t, owner.Controller == nil)
			assert.Assert(t, owner.BlockOwnerDeletion == nil)
		}
		assert.Equal(t, object.GetLabels()["app.kubernetes.io/managed-by"], "observability-operator")
	}
	assert.Equal(t, len(c.deleted), 0)
	assert.DeepEqual(t, state.Info.ConfigMap, originalConfig)
	for _, object := range state.RBAC {
		assert.Equal(t, object.GetLabels()[sharedFrontendRBACLabel], "")
	}
}

func TestSharedFrontendPolicyCollisionBlocksWorkloads(t *testing.T) {
	signals := sharedTestSignals(t)[:1]
	signals[0].Plugin.UID = "uid"
	state, errs := renderSharedState(signals, "operator", "image")
	assertNoErrors(t, errs)
	c := newComponentRecordingClient(t)
	policy := newPluginBackendNetworkPolicy(sharedPluginName, uiv1alpha1.TypeMonitoring, "operator")
	assert.NilError(t, c.Client.Create(t.Context(), policy))
	components, err := sharedReconcilers(sharedFrontendObjects(*state), signals, sharedPluginName, c, nil)
	assert.NilError(t, err)
	for _, component := range components {
		err = component.Reconcile(t.Context(), c, c.scheme)
		if err != nil {
			break
		}
	}
	assert.ErrorContains(t, err, "ownership conflict")
	assert.Equal(t, len(c.applied), 0)
}

func TestSharedFrontendPreservesDeploymentOnConflict(t *testing.T) {
	signals := sharedTestSignals(t)[:1]
	signals[0].Plugin.UID = "monitoring-uid"
	state, errs := renderSharedState(signals, "operator", "image")
	assertNoErrors(t, errs)
	state.Placement = nil
	// Each new plan is stateless, as after an operator restart. Neither may
	// apply a default Deployment over a previously working placement.
	for range 2 {
		c := newComponentRecordingClient(t)
		components, err := sharedReconcilers(sharedFrontendObjects(*state), signals, sharedPluginName, c, nil)
		assert.NilError(t, err)
		reconcileComponents(t, c, components)
		assert.Equal(t, len(c.applied), 5)
		for _, object := range c.applied {
			assert.Assert(t, object.GetKind() != "Deployment")
		}
		assert.Equal(t, len(c.deleted), 0)
	}
}

func TestSharedFrontendRecomputesOwners(t *testing.T) {
	signals := sharedTestSignals(t)
	for i, signal := range signals {
		signal.Plugin.UID = types.UID(fmt.Sprintf("uid-%d", i))
	}
	for _, retained := range [][]sharedSignal{signals, signals[1:], {signals[1]}} {
		retained[0].Plugin.UID = "recreated"
		state, errs := renderSharedState(retained, "operator", "image")
		assertNoErrors(t, errs)
		c := newComponentRecordingClient(t)
		components, err := sharedReconcilers(sharedFrontendObjects(*state), retained, sharedPluginName, c, nil)
		assert.NilError(t, err)
		reconcileComponents(t, c, components)
		for _, object := range c.applied {
			assert.Equal(t, len(object.GetOwnerReferences()), len(retained))
			for _, owner := range object.GetOwnerReferences() {
				assert.Assert(t, slices.ContainsFunc(retained, func(signal sharedSignal) bool {
					return signal.Plugin.UID == owner.UID && signal.Plugin.Name == owner.Name
				}))
			}
		}
	}
}

func TestSharedFrontendRejectsInvalidOwners(t *testing.T) {
	for _, name := range []string{"missing UID", "deleting", "disabled", "empty"} {
		t.Run(name, func(t *testing.T) {
			signals := sharedTestSignals(t)[:1]
			signals[0].Plugin.UID = "uid"
			state, errs := renderSharedState(signals, "operator", "image")
			assertNoErrors(t, errs)
			switch name {
			case "missing UID":
				signals[0].Plugin.UID = ""
			case "deleting":
				now := metav1.Now()
				signals[0].Plugin.DeletionTimestamp = &now
			case "disabled":
				signals[0].Info.AreMonitoringFeatsDisabled = true
			case "empty":
				signals = nil
			}
			components, err := sharedReconcilers(sharedFrontendObjects(*state), signals, sharedPluginName, newComponentRecordingClient(t), nil)
			assert.Assert(t, err != nil)
			assert.Equal(t, len(components), 0)
		})
	}
}

func TestFrontendBackendResourceBoundary(t *testing.T) {
	for _, pluginType := range []uiv1alpha1.UIPluginType{uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel} {
		t.Run(string(pluginType), func(t *testing.T) {
			plugin := pluginConfigAll.DeepCopy()
			plugin.Name, plugin.UID, plugin.Spec.Type = "custom", "uid", pluginType
			info := UIPluginInfo{
				Name: plugin.Name, ResourceNamespace: "operator", Image: "frontend",
				HealthAnalyzerImage: "health", PersesImage: "perses", Korrel8rImage: "korrel8r",
				ClusterRoles: []*rbacv1.ClusterRole{loggingClusterRole("application")},
			}
			front := newComponentRecordingClient(t)
			reconcileComponents(t, front, pluginFrontendReconcilers(plugin, info, front))
			back := newComponentRecordingClient(t)
			reconcileComponents(t, back, pluginBackendReconcilers(plugin, info, logr.Discard(), back))
			for _, object := range append(back.applied, back.deleted...) {
				assert.Assert(t, !slices.Contains(front.appliedKeys(), componentKey(object)), "backend touched frontend resource %s", componentKey(object))
			}
			assert.Assert(t, slices.Contains(front.appliedKeys(), "Deployment/operator/custom"))
			assert.Assert(t, slices.Contains(front.appliedKeys(), "NetworkPolicy/operator/custom-network-policy"))
			tenantRole := "ClusterRole//cluster-logging-application-view"
			assert.Equal(t, slices.Contains(back.appliedKeys(), tenantRole), pluginType == uiv1alpha1.TypeLogging)
			if pluginType == uiv1alpha1.TypeMonitoring {
				assert.Assert(t, slices.Contains(back.appliedKeys(), "Deployment/operator/health-analyzer"))
				assert.Assert(t, slices.Contains(back.appliedKeys(), "Perses/operator/perses"))
			}
		})
	}
}

func TestDisabledMonitoringBackendsOnlyDeleteBackendResources(t *testing.T) {
	plugin := pluginConfigAll.DeepCopy()
	plugin.Name, plugin.UID, plugin.Spec.Type = "custom", "uid", uiv1alpha1.TypeMonitoring
	plugin.Spec.Monitoring = &uiv1alpha1.MonitoringConfig{}
	info := UIPluginInfo{Name: plugin.Name, ResourceNamespace: "operator", AreMonitoringFeatsDisabled: true}
	c := newComponentRecordingClient(t)
	reconcileComponents(t, c, pluginBackendReconcilers(plugin, info, logr.Discard(), c))
	assert.Equal(t, len(c.applied), 0)
	assert.Assert(t, len(c.deleted) > 0)
	for _, object := range c.deleted {
		assert.Assert(t, object.GetName() != plugin.Name)
		assert.Assert(t, object.GetName() != plugin.Name+serviceAccountSuffix)
		assert.Assert(t, object.GetKind() != "ConsolePlugin")
	}
}
