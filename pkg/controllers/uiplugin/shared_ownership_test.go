package uiplugin

import (
	"testing"

	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func TestSharedOwnerRecomputation(t *testing.T) {
	signals := sharedTestSignals(t)
	for _, signal := range signals {
		signal.Plugin.UID = types.UID(signal.Plugin.Name + "-uid")
	}
	refs, err := sharedOwners(signals)
	assert.NilError(t, err)
	assert.Equal(t, len(refs), 4)
	for i, name := range []string{"distributed-tracing", "logging", sharedPluginName, "troubleshooting-panel"} {
		assert.Equal(t, refs[i].Name, name)
		assert.Equal(t, refs[i].UID, types.UID(name+"-uid"))
		assert.Equal(t, refs[i].APIVersion, "observability.openshift.io/v1alpha1")
		assert.Equal(t, refs[i].Kind, "UIPlugin")
		assert.Assert(t, refs[i].Controller == nil)
		assert.Assert(t, refs[i].BlockOwnerDeletion == nil)
	}

	// Recreating one contributor and deleting two changes the expected GC owners.
	signals[0].Plugin.UID = "recreated-monitoring-uid"
	updated, err := sharedOwners(signals[:2])
	assert.NilError(t, err)
	assert.Equal(t, len(updated), 2)
	assert.Equal(t, updated[1].UID, types.UID("recreated-monitoring-uid"))

	reversed, err := sharedOwners([]sharedSignal{signals[1], signals[0]})
	assert.NilError(t, err)
	assert.DeepEqual(t, reversed, updated)
}

func TestSharedHandoffFromWithdrawnMonitoring(t *testing.T) {
	for _, mode := range []string{"disabled", "deleting", "missing", "stale UID", "mixed foreign owner", "unproven co-owner"} {
		t.Run(mode, func(t *testing.T) {
			monitoring := reconcileTestMonitoring(sharedPluginName)
			rm := sharedReconcileTestManager(t, monitoring)
			installSharedFrontend(t, rm)
			before, err := rm.getSharedDeployment(t.Context())
			assert.NilError(t, err)
			switch mode {
			case "deleting":
				withdrawMonitoring(t, rm, "deleting")
			case "missing":
				withdrawMonitoring(t, rm, "absent")
			default:
				withdrawMonitoring(t, rm, "disabled")
			}
			if mode == "stale UID" || mode == "mixed foreign owner" || mode == "unproven co-owner" {
				switch mode {
				case "stale UID":
					before.OwnerReferences[0].UID = "old-monitoring-uid"
				case "mixed foreign owner":
					before.OwnerReferences = append(before.OwnerReferences, metav1.OwnerReference{APIVersion: "v1", Kind: "Namespace", Name: "other", UID: "foreign"})
				case "unproven co-owner":
					before.OwnerReferences = append(before.OwnerReferences, metav1.OwnerReference{APIVersion: uiv1alpha1.GroupVersion.String(), Kind: "UIPlugin", Name: uiv1alpha1.LoggingPluginName, UID: "unknown"})
				}
				assert.NilError(t, rm.k8sClient.Update(t.Context(), before))
			}
			tracing := cleanupTestSignalPlugin(uiv1alpha1.DistributedTracingPluginName, uiv1alpha1.TypeDistributedTracing)
			assert.NilError(t, rm.k8sClient.Create(t.Context(), tracing))
			_, err = reconcileTestPlan(t, rm)
			if mode != "disabled" && mode != "deleting" {
				assert.ErrorContains(t, err, "ownership conflict")
				after := &appsv1.Deployment{}
				assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(before), after))
				assert.DeepEqual(t, after.Spec, before.Spec)
				assert.DeepEqual(t, after.OwnerReferences, before.OwnerReferences)
				return
			}
			assert.NilError(t, err)
			markSharedAvailable(t, rm)
			ready, err := reconcileTestPlan(t, rm)
			assert.NilError(t, err)
			assert.Assert(t, ready)
			after, err := rm.getSharedDeployment(t.Context())
			assert.NilError(t, err)
			assert.Equal(t, after.UID, before.UID)
			assert.DeepEqual(t, after.OwnerReferences, []metav1.OwnerReference{
				{Kind: "UIPlugin", APIVersion: uiv1alpha1.GroupVersion.String(), Name: tracing.Name, UID: tracing.UID},
			})
			assertSharedRegistration(t, rm, true)
		})
	}
}

func TestSharedOwnersRejectUnsafeInput(t *testing.T) {
	for _, name := range []string{"no owners", "missing UID", "duplicate UID", "deleting owner", "invalid signal", "disabled only"} {
		t.Run(name, func(t *testing.T) {
			signals := sharedTestSignals(t)
			for _, signal := range signals {
				signal.Plugin.UID = types.UID(signal.Plugin.Name)
			}
			switch name {
			case "no owners":
				signals = nil
			case "missing UID":
				signals[0].Plugin.UID = ""
			case "duplicate UID":
				signals[1].Plugin.UID = signals[0].Plugin.UID
			case "deleting owner":
				now := metav1.Now()
				signals[0].Plugin.DeletionTimestamp = &now
			case "invalid signal":
				signals[0].Info = nil
			case "disabled only":
				signals = signals[:1]
				signals[0].Info.AreMonitoringFeatsDisabled = true
			}
			result, err := sharedOwners(signals)
			assert.Assert(t, err != nil)
			assert.Assert(t, result == nil)
		})
	}
}
