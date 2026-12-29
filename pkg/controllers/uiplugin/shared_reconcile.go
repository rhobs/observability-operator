package uiplugin

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	osv1 "github.com/openshift/api/console/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"sigs.k8s.io/controller-runtime/pkg/client"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
	"github.com/rhobs/observability-operator/pkg/reconciler"
)

type sharedExecution struct {
	Deployment    *appsv1.Deployment
	RuntimeError  error
	BackendErrors map[string]error
}

func (rm resourceManager) reconcileSharedPlan(ctx context.Context, plan *sharedPlan) (bool, error) {
	if plan.State == nil && len(plan.Errors) == 0 {
		return false, rm.reconcileEmptySharedPlan(ctx, plan)
	}
	execution := sharedExecution{BackendErrors: rm.reconcileSharedBackends(ctx, plan)}
	execution.RuntimeError = rm.applySharedRuntime(ctx, plan)
	// Pre-apply/cached generation and conditions cannot authorize publication.
	deployment, readErr := rm.getSharedDeployment(ctx)
	execution.Deployment = deployment
	execution.RuntimeError = errors.Join(execution.RuntimeError, readErr)
	ready := plan.State != nil && len(plan.Errors) == 0 && len(execution.BackendErrors) == 0 &&
		execution.RuntimeError == nil && sharedDeploymentAvailable(deployment)
	if ready {
		ready, execution.RuntimeError = rm.completeSharedCutover(ctx, plan)
	}
	err := errors.Join(errors.Join(plan.Errors...), execution.RuntimeError, rm.updateSharedPlanStatuses(ctx, plan, execution))
	return ready && err == nil, err
}

func (rm resourceManager) completeSharedCutover(ctx context.Context, plan *sharedPlan) (bool, error) {
	if err := rm.publishSharedFrontend(ctx, plan); err != nil {
		return false, err
	}
	retired, err := rm.retireSharedRBAC(ctx, plan)
	if err != nil || !retired {
		return false, err
	}
	return true, rm.cleanupObsoleteFrontends(ctx, plan)
}

func (rm resourceManager) reconcileSharedBackends(ctx context.Context, plan *sharedPlan) map[string]error {
	backendErrors := map[string]error{}
	if plan.State == nil && len(plan.Errors) != 0 {
		return backendErrors
	}
	for _, signal := range plan.Signals {
		if signal.Info == nil {
			continue
		}
		components := sharedBackendReconcilers(signal.Plugin, *signal.Info, rm.logger, rm.apiReader)
		if err := rm.applyComponents(ctx, components); err != nil {
			backendErrors[signal.Plugin.Name] = fmt.Errorf("UIPlugin %s backend: %w", signal.Plugin.Name, err)
		}
	}
	if err := rm.applySharedKorrel8r(ctx, plan); err != nil {
		recordKorrel8rError(backendErrors, plan.Signals, err)
	}
	return backendErrors
}

// recordKorrel8rError reports a shared workload failure on its user, or on every
// contributor when a removal without a user failed.
func recordKorrel8rError(backendErrors map[string]error, signals []sharedSignal, err error) {
	if user, ok := sharedKorrel8rUser(signals); ok {
		signals = []sharedSignal{user}
	}
	for _, signal := range signals {
		backendErrors[signal.Plugin.Name] = errors.Join(backendErrors[signal.Plugin.Name], fmt.Errorf("UIPlugin %s Korrel8r backend: %w", signal.Plugin.Name, err))
	}
}

func (rm resourceManager) applySharedRuntime(ctx context.Context, plan *sharedPlan) error {
	if plan.State == nil {
		return nil
	}
	live, err := rm.getSharedDeployment(ctx)
	if err != nil {
		return err
	}
	check := rm.provenWithdrawnSharedOwner(plan)
	if live != nil {
		owners, err := sharedOwners(plan.Signals)
		if err != nil {
			return err
		}
		if plan.State.Placement == nil {
			err = reconciler.RefreshSharedOwners(ctx, rm.k8sClient, live, owners, check)
		} else {
			err = reconciler.CheckSharedOwners(ctx, live, owners, check)
		}
		if err != nil {
			return err
		}
	}
	objects, err := sharedRuntimeObjects(*plan.State, live)
	if err != nil {
		return err
	}
	components, err := sharedReconcilers(objects, plan.Signals, sharedPluginName, rm.apiReader, check)
	if err != nil {
		return err
	}
	return rm.applyComponents(ctx, components)
}

func (rm resourceManager) publishSharedFrontend(ctx context.Context, plan *sharedPlan) error {
	owners, err := sharedOwners(plan.Signals)
	if err != nil {
		return err
	}
	console := newConsolePlugin(plan.State.Info, rm.pluginConf.ResourcesNamespace)
	console.SetOwnerReferences(owners)
	if err := reconciler.NewSharedOwnedUpdater(console, sharedPluginName, rm.apiReader, rm.provenWithdrawnSharedOwner(plan)).Reconcile(ctx, rm.k8sClient, rm.scheme); err != nil {
		return err
	}
	return rm.registerPluginWithConsole(ctx, &plan.State.Info)
}

func (rm resourceManager) updateSharedPlanStatuses(ctx context.Context, plan *sharedPlan, execution sharedExecution) error {
	var errs []error
	served, readErr := rm.servedFeatures(ctx, execution.Deployment, plan.State)
	for _, signal := range plan.Signals {
		observation := sharedObservation{Disabled: signal.Info != nil && signal.Info.AreMonitoringFeatsDisabled}
		if served[sharedServingFlag(signal.Plugin.Spec.Type)] {
			observation.Serving = slices.ContainsFunc(execution.Deployment.OwnerReferences, func(owner metav1.OwnerReference) bool {
				return owner.APIVersion == uiv1alpha1.GroupVersion.String() && owner.Kind == "UIPlugin" &&
					owner.Name == signal.Plugin.Name && owner.UID == signal.Plugin.UID
			})
		}
		if !observation.Disabled || (plan.State == nil && len(plan.Errors) == 0) {
			observation.Error = errors.Join(plan.errorFor(signal.Plugin.Name), execution.RuntimeError, readErr)
		}
		backendErr := execution.BackendErrors[signal.Plugin.Name]
		observation.Error = errors.Join(observation.Error, backendErr)
		errs = append(errs, backendErr, rm.updateSharedStatus(ctx, signal.Plugin, observation))
	}
	return errors.Join(readErr, errors.Join(errs...))
}

func (rm resourceManager) applyComponents(ctx context.Context, components []reconciler.Reconciler) error {
	for _, component := range components {
		if err := component.Reconcile(ctx, rm.k8sClient, rm.scheme); err != nil {
			return err
		}
	}
	return nil
}

func (rm resourceManager) getSharedDeployment(ctx context.Context) (*appsv1.Deployment, error) {
	deployment := &appsv1.Deployment{}
	if err := rm.apiReader.Get(ctx, client.ObjectKey{Namespace: rm.pluginConf.ResourcesNamespace, Name: sharedPluginName}, deployment); err != nil {
		return nil, client.IgnoreNotFound(err)
	}
	return deployment, nil
}

func sharedRuntimeObjects(state sharedState, live *appsv1.Deployment) ([]client.Object, error) {
	if live != nil {
		selector, err := metav1.LabelSelectorAsSelector(live.Spec.Selector)
		if err != nil || live.Spec.Selector == nil || len(live.Spec.Template.Labels) == 0 || !selector.Matches(labels.Set(live.Spec.Template.Labels)) {
			return nil, fmt.Errorf("cannot preserve invalid shared Deployment selector")
		}
	}
	var objects []client.Object
	for _, object := range sharedFrontendObjects(state) {
		if _, publication := object.(*osv1.ConsolePlugin); publication {
			continue
		}
		if live != nil {
			switch desired := object.(type) {
			case *appsv1.Deployment:
				// New labels would make a later Service reconciliation stop
				// selecting old ReplicaSet pods before rollout completes.
				desired.Spec.Selector = live.Spec.Selector.DeepCopy()
				desired.Spec.Template.Labels = maps.Clone(live.Spec.Template.Labels)
			case *corev1.Service:
				desired.Spec.Selector = maps.Clone(live.Spec.Template.Labels)
			case *networkingv1.NetworkPolicy:
				desired.Spec.PodSelector = *live.Spec.Selector.DeepCopy()
			}
		}
		objects = append(objects, object)
	}
	return objects, nil
}
