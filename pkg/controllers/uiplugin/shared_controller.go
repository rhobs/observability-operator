package uiplugin

import (
	"context"
	"time"

	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func (rm resourceManager) reconcileSharedUIPlugins(ctx context.Context) (ctrl.Result, error) {
	plan, err := rm.planSharedReconciliation(ctx)
	if err != nil {
		return ctrl.Result{}, err
	}
	if err := rm.prepareSharedMetadata(ctx, plan); err != nil {
		return ctrl.Result{}, err
	}
	ready, err := rm.reconcileSharedPlan(ctx, plan)
	if err == nil && plan.State != nil && !ready {
		return ctrl.Result{RequeueAfter: 2 * time.Second}, nil
	}
	return ctrl.Result{}, err
}

func (rm resourceManager) prepareSharedMetadata(ctx context.Context, plan *sharedPlan) error {
	for _, signal := range plan.Signals {
		if err := rm.removeLegacyFinalizer(ctx, signal.Plugin); err != nil {
			return err
		}
		// Without a support level there is nothing to annotate; the failed
		// lookup is already a plan error that degrades this CR's status.
		if signal.Support == "" {
			continue
		}
		if _, err := rm.updateSupportAnnotation(ctx, signal.Plugin, signal.Support); err != nil {
			return err
		}
	}
	return nil
}

func (rm resourceManager) updateSupportAnnotation(ctx context.Context, plugin *uiv1alpha1.UIPlugin, level SupportLevel) (bool, error) {
	const key = "observability.openshift.io/api-support"
	if plugin.Annotations[key] == string(level) {
		return false, nil
	}
	patch := client.MergeFromWithOptions(plugin.DeepCopy(), client.MergeFromWithOptimisticLock{})
	if plugin.Annotations == nil {
		plugin.Annotations = map[string]string{}
	}
	plugin.Annotations[key] = string(level)
	return true, rm.k8sClient.Patch(ctx, plugin, patch)
}
