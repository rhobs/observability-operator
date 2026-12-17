package uiplugin

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

type sharedObservation struct {
	Deployment *appsv1.Deployment
	Disabled   bool
	Error      error
}

func sharedConditions(generation int64, observation sharedObservation) []metav1.Condition {
	reconciled := metav1.Condition{Type: string(uiv1alpha1.ReconciledCondition), Status: metav1.ConditionTrue, Reason: ReconciledReason, Message: ReconciledMessage}
	degraded := metav1.Condition{Type: string(uiv1alpha1.DegradedCondition), Status: metav1.ConditionFalse, Reason: ReconciledReason}
	available := metav1.Condition{Type: string(uiv1alpha1.AvailableCondition), Status: metav1.ConditionFalse, Reason: "SharedDeploymentProgressing", Message: "Waiting for the shared Deployment to become Available"}
	if observation.Disabled {
		reconciled.Message = "No shared frontend features enabled"
		available.Reason = "UIPluginDisabled"
		available.Message = "No shared frontend features enabled"
	} else if sharedDeploymentAvailable(observation.Deployment) {
		available.Status = metav1.ConditionTrue
		available.Reason = AvailableReason
		available.Message = "Shared Deployment is Available"
	}
	// Availability describes the serving Deployment, independently of whether
	// a new desired configuration (for example, placement) could be applied.
	if observation.Error != nil {
		reconciled.Status, degraded.Status = metav1.ConditionFalse, metav1.ConditionTrue
		reconciled.Reason, degraded.Reason = FailedToReconcileReason, FailedToReconcileReason
		reconciled.Message, degraded.Message = observation.Error.Error(), observation.Error.Error()
	}
	conditions := []metav1.Condition{reconciled, degraded, available}
	for i := range conditions {
		conditions[i].ObservedGeneration = generation
	}
	return conditions
}

func sharedDeploymentAvailable(deployment *appsv1.Deployment) bool {
	if deployment == nil || !deployment.DeletionTimestamp.IsZero() || deployment.Status.ObservedGeneration < deployment.Generation || deployment.Status.AvailableReplicas < 1 {
		return false
	}
	for _, condition := range deployment.Status.Conditions {
		if condition.Type == appsv1.DeploymentAvailable && condition.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

func (rm resourceManager) updateSharedStatus(ctx context.Context, plugin *uiv1alpha1.UIPlugin, observation sharedObservation) error {
	desired := plugin.DeepCopy()
	changed := false
	for _, condition := range sharedConditions(plugin.Generation, observation) {
		changed = meta.SetStatusCondition(&desired.Status.Conditions, condition) || changed
	}
	if !changed {
		return nil
	}
	if err := rm.k8sClient.Status().Update(ctx, desired); err != nil {
		return fmt.Errorf("update shared UIPlugin %s status: %w", plugin.Name, err)
	}
	return nil
}
