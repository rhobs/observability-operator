package uiplugin

import (
	"context"
	"fmt"
	"maps"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

// sharedServingFlag returns the base feature flag the shared frontend serves for
// a signal. Monitoring uses dynamic flags and always enables "overview"; the
// other signals contribute one fixed flag each. Empty means unsupported.
func sharedServingFlag(pluginType uiv1alpha1.UIPluginType) string {
	if pluginType == uiv1alpha1.TypeMonitoring {
		return "overview"
	}
	return sharedSignals[pluginType].feature
}

type sharedObservation struct {
	Disabled bool
	Serving  bool
	Error    error
}

func sharedConditions(generation int64, observation sharedObservation) []metav1.Condition {
	reconciled := metav1.Condition{Type: string(uiv1alpha1.ReconciledCondition), Status: metav1.ConditionTrue, Reason: ReconciledReason, Message: ReconciledMessage}
	degraded := metav1.Condition{Type: string(uiv1alpha1.DegradedCondition), Status: metav1.ConditionFalse, Reason: ReconciledReason}
	available := metav1.Condition{Type: string(uiv1alpha1.AvailableCondition), Status: metav1.ConditionFalse, Reason: "SharedDeploymentProgressing", Message: "Waiting for the shared frontend to serve this signal"}
	if observation.Disabled {
		reconciled.Message = "No shared frontend features enabled"
		available.Reason = "UIPluginDisabled"
		available.Message = "No shared frontend features enabled"
	} else if observation.Serving {
		available.Status = metav1.ConditionTrue
		available.Reason = AvailableReason
		available.Message = "Shared Deployment is Available"
	}
	// Failure to apply new settings does not take a working signal offline.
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

func (rm resourceManager) servedFeatures(ctx context.Context, deployment *appsv1.Deployment, state *sharedState) (map[string]bool, error) {
	if deployment == nil || !deployment.DeletionTimestamp.IsZero() || deployment.Status.AvailableReplicas == 0 {
		return nil, nil
	}
	hash := ""
	if state != nil && state.Info.ConfigMap != nil {
		hash = computeConfigMapHash(state.Info.ConfigMap)
	}
	if sharedDeploymentRolledOut(deployment) {
		return templateFeatures(&deployment.Spec.Template, hash), nil
	}
	// During a rollout the Deployment template may describe no serving pods.
	// Report only signals supported by every ReplicaSet that is serving traffic.
	selector, err := metav1.LabelSelectorAsSelector(deployment.Spec.Selector)
	if err != nil {
		return nil, err
	}
	sets := &appsv1.ReplicaSetList{}
	if err := rm.apiReader.List(ctx, sets, client.InNamespace(deployment.Namespace), client.MatchingLabelsSelector{Selector: selector}); err != nil {
		return nil, fmt.Errorf("list serving shared ReplicaSets: %w", err)
	}
	var common map[string]bool
	for i := range sets.Items {
		rs := &sets.Items[i]
		if rs.Status.AvailableReplicas == 0 || !metav1.IsControlledBy(rs, deployment) {
			continue
		}
		features := templateFeatures(&rs.Spec.Template, hash)
		if common == nil {
			common = features
		} else {
			maps.DeleteFunc(common, func(flag string, _ bool) bool { return !features[flag] })
		}
		if len(common) == 0 {
			break
		}
	}
	return common, nil
}

// Monitoring is flag-only. For other signals, a flag without the desired
// config hash cannot establish that the requested settings reached the pods.
func templateFeatures(template *corev1.PodTemplateSpec, desiredHash string) map[string]bool {
	configCurrent := desiredHash != "" && template.Annotations[annotationPrefix+"config-hash"] == desiredHash
	for _, container := range template.Spec.Containers {
		if container.Name != sharedPluginName {
			continue
		}
		for _, arg := range container.Args {
			if flags, ok := strings.CutPrefix(arg, "-features="); ok {
				served := map[string]bool{}
				for flag := range strings.SplitSeq(flags, ",") {
					if flag == "overview" || configCurrent {
						served[flag] = true
					}
				}
				return served
			}
		}
	}
	return nil
}

func (rm resourceManager) updateSharedStatus(ctx context.Context, plugin *uiv1alpha1.UIPlugin, observation sharedObservation) error {
	return rm.updateConditions(ctx, plugin, sharedConditions(plugin.Generation, observation))
}

func (rm resourceManager) reportUnsupportedPlugin(ctx context.Context, plugin *uiv1alpha1.UIPlugin, cause error) error {
	conditions := sharedConditions(plugin.Generation, sharedObservation{Error: cause})
	// There is no pending rollout that could make an unsupported plugin available.
	for i := range conditions {
		if conditions[i].Type == string(uiv1alpha1.AvailableCondition) {
			conditions[i].Reason = FailedToReconcileReason
			conditions[i].Message = cause.Error()
		}
	}
	return rm.updateConditions(ctx, plugin, conditions)
}

func (rm resourceManager) updateConditions(ctx context.Context, plugin *uiv1alpha1.UIPlugin, conditions []metav1.Condition) error {
	desired := plugin.DeepCopy()
	changed := false
	for _, condition := range conditions {
		changed = meta.SetStatusCondition(&desired.Status.Conditions, condition) || changed
	}
	if !changed {
		return nil
	}
	if err := rm.k8sClient.Status().Update(ctx, desired); err != nil {
		return fmt.Errorf("update UIPlugin %s status: %w", plugin.Name, err)
	}
	return nil
}
