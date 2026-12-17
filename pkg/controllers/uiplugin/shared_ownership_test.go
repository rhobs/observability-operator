package uiplugin

import (
	"testing"

	"gotest.tools/v3/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

func TestSharedOwnerRecomputation(t *testing.T) {
	signals := sharedTestSignals(t)
	for _, signal := range signals {
		signal.Plugin.UID = types.UID(signal.Plugin.Name + "-uid")
	}
	refs, err := sharedOwners(signals)
	assert.NilError(t, err)
	assert.Equal(t, len(refs), 4)
	for i, name := range []string{"custom-monitoring", "distributed-tracing", "logging", "troubleshooting-panel"} {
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
	assert.Equal(t, updated[0].UID, types.UID("recreated-monitoring-uid"))

	reversed, err := sharedOwners([]sharedSignal{signals[1], signals[0]})
	assert.NilError(t, err)
	assert.DeepEqual(t, reversed, updated)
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
