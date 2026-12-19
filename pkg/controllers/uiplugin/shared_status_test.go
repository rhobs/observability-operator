package uiplugin

import (
	"context"
	"errors"
	"testing"

	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func availableSharedTestDeployment() *appsv1.Deployment {
	return &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: sharedPluginName, Generation: 3}, Status: appsv1.DeploymentStatus{
		ObservedGeneration: 3, AvailableReplicas: 1,
		Conditions: []appsv1.DeploymentCondition{{Type: appsv1.DeploymentAvailable, Status: corev1.ConditionTrue}},
	}}
}

func TestSharedConditions(t *testing.T) {
	tt := []struct {
		name        string
		observation sharedObservation
		reconciled  metav1.ConditionStatus
		degraded    metav1.ConditionStatus
		available   metav1.ConditionStatus
		reason      string
	}{
		{"waiting", sharedObservation{}, metav1.ConditionTrue, metav1.ConditionFalse, metav1.ConditionFalse, "SharedDeploymentProgressing"},
		{"available", sharedObservation{Serving: true}, metav1.ConditionTrue, metav1.ConditionFalse, metav1.ConditionTrue, AvailableReason},
		{"disabled", sharedObservation{Disabled: true}, metav1.ConditionTrue, metav1.ConditionFalse, metav1.ConditionFalse, "UIPluginDisabled"},
		{"disabled serving evidence is ignored", sharedObservation{Disabled: true, Serving: true}, metav1.ConditionTrue, metav1.ConditionFalse, metav1.ConditionFalse, "UIPluginDisabled"},
		{"error with retained deployment", sharedObservation{Serving: true, Error: errors.New("placement conflict")}, metav1.ConditionFalse, metav1.ConditionTrue, metav1.ConditionTrue, AvailableReason},
		{"error without deployment", sharedObservation{Error: errors.New("render failed")}, metav1.ConditionFalse, metav1.ConditionTrue, metav1.ConditionFalse, "SharedDeploymentProgressing"},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			conditions := sharedConditions(7, tc.observation)
			assert.Equal(t, meta.FindStatusCondition(conditions, string(uiv1alpha1.ReconciledCondition)).Status, tc.reconciled)
			assert.Equal(t, meta.FindStatusCondition(conditions, string(uiv1alpha1.DegradedCondition)).Status, tc.degraded)
			available := meta.FindStatusCondition(conditions, string(uiv1alpha1.AvailableCondition))
			assert.Equal(t, available.Status, tc.available)
			assert.Equal(t, available.Reason, tc.reason)
			for _, condition := range conditions {
				assert.Equal(t, condition.ObservedGeneration, int64(7))
			}
			if tc.observation.Error != nil {
				assert.Equal(t, meta.FindStatusCondition(conditions, string(uiv1alpha1.DegradedCondition)).Message, tc.observation.Error.Error())
			}
		})
	}
}

func TestSharedDeploymentAvailability(t *testing.T) {
	for _, name := range []string{"available", "stale observed generation", "no replicas", "unavailable condition", "missing condition", "deleting"} {
		t.Run(name, func(t *testing.T) {
			deployment := availableSharedTestDeployment()
			switch name {
			case "stale observed generation":
				deployment.Status.ObservedGeneration--
			case "no replicas":
				deployment.Status.AvailableReplicas = 0
			case "unavailable condition":
				deployment.Status.Conditions[0].Status = corev1.ConditionFalse
			case "missing condition":
				deployment.Status.Conditions = nil
			case "deleting":
				now := metav1.Now()
				deployment.DeletionTimestamp = &now
			}
			assert.Equal(t, sharedDeploymentAvailable(deployment), name == "available")
		})
	}
	assert.Assert(t, !sharedDeploymentAvailable(nil))
}

func TestSharedServingConfig(t *testing.T) {
	desired := &sharedState{Info: UIPluginInfo{ConfigMap: &corev1.ConfigMap{Data: map[string]string{"config.yaml": "distributedTracing:\n  timeout: 60s\n"}}}}
	deployment := availableSharedTestDeployment()
	deployment.Spec.Replicas = ptr.To(int32(1))
	deployment.Status.Replicas, deployment.Status.ReadyReplicas, deployment.Status.UpdatedReplicas = 1, 1, 1
	deployment.Spec.Template.Spec.Containers = []corev1.Container{
		{Name: sharedPluginName, Args: []string{"-features=overview,tracing"}},
		{Name: "sidecar", Args: []string{"-features=logging"}},
	}
	deployment.Spec.Template.Annotations = map[string]string{annotationPrefix + "config-hash": "old"}
	rm := sharedReconcileTestManager(t)
	deployment.Namespace, deployment.UID = "operator", "shared-uid"
	deployment.Spec.Selector = &metav1.LabelSelector{MatchLabels: map[string]string{"app": sharedPluginName}}
	served, err := rm.servedFeatures(t.Context(), deployment, desired)
	assert.NilError(t, err)
	assert.Assert(t, served["overview"])
	assert.Assert(t, !served["tracing"])
	deployment.Spec.Template.Annotations[annotationPrefix+"config-hash"] = computeConfigMapHash(desired.Info.ConfigMap)
	deployment.Status.UpdatedReplicas = 0
	old := &appsv1.ReplicaSet{
		ObjectMeta: metav1.ObjectMeta{Name: "old", Namespace: deployment.Namespace, Labels: deployment.Spec.Selector.MatchLabels,
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(deployment, appsv1.SchemeGroupVersion.WithKind("Deployment"))}},
		Spec:   appsv1.ReplicaSetSpec{Template: *deployment.Spec.Template.DeepCopy()},
		Status: appsv1.ReplicaSetStatus{AvailableReplicas: 1},
	}
	old.Spec.Template.Annotations = nil
	assert.NilError(t, rm.k8sClient.Create(t.Context(), old))
	served, err = rm.servedFeatures(t.Context(), deployment, desired)
	assert.NilError(t, err)
	assert.Assert(t, served["overview"])
	assert.Assert(t, !served["tracing"])
	deployment.Status.UpdatedReplicas = 1
	served, err = rm.servedFeatures(t.Context(), deployment, desired)
	assert.NilError(t, err)
	assert.Assert(t, served["tracing"])
	assert.Assert(t, !served["logging"])
}

func TestUpdateSharedStatusIsIdempotent(t *testing.T) {
	plugin := planTestMonitoring("monitoring")
	plugin.Generation = 4
	plugin.Status.Conditions = []metav1.Condition{{Type: string(uiv1alpha1.ResourceDiscoveryCondition), Status: metav1.ConditionTrue, Reason: "Discovered", LastTransitionTime: metav1.Now()}}
	rm := planTestManager(t, plugin)
	assert.NilError(t, rm.k8sClient.Get(t.Context(), client.ObjectKeyFromObject(plugin), plugin))
	original := plugin.DeepCopy()
	updates := 0
	rm.k8sClient = interceptor.NewClient(rm.k8sClient.(client.WithWatch), interceptor.Funcs{
		SubResourceUpdate: func(ctx context.Context, c client.Client, name string, obj client.Object, opts ...client.SubResourceUpdateOption) error {
			updates++
			return c.SubResource(name).Update(ctx, obj, opts...)
		},
	})
	observation := sharedObservation{Serving: true}
	assert.NilError(t, rm.updateSharedStatus(t.Context(), plugin, observation))
	assert.DeepEqual(t, plugin, original)
	current := &uiv1alpha1.UIPlugin{}
	assert.NilError(t, rm.k8sClient.Get(t.Context(), client.ObjectKeyFromObject(plugin), current))
	first := current.DeepCopy()
	assert.NilError(t, rm.updateSharedStatus(t.Context(), current, observation))
	assert.Equal(t, updates, 1)
	assert.NilError(t, rm.k8sClient.Get(t.Context(), client.ObjectKeyFromObject(plugin), current))
	assert.DeepEqual(t, current.Status, first.Status)
	assert.Equal(t, len(current.Status.Conditions), 4)
}

func TestUpdateSharedStatusReturnsConflicts(t *testing.T) {
	plugin := planTestMonitoring("monitoring")
	rm := planTestManager(t, plugin)
	assert.NilError(t, rm.k8sClient.Get(t.Context(), client.ObjectKeyFromObject(plugin), plugin))
	stale := plugin.DeepCopy()
	plugin.Annotations = map[string]string{"concurrent": "update"}
	assert.NilError(t, rm.k8sClient.Update(t.Context(), plugin))
	err := rm.updateSharedStatus(t.Context(), stale, sharedObservation{})
	assert.Assert(t, apierrors.IsConflict(err), "expected retryable conflict, got %v", err)
}
