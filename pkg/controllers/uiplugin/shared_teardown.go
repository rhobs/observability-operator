package uiplugin

import (
	"context"
	"errors"
	"fmt"
	"slices"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
	"github.com/rhobs/observability-operator/pkg/reconciler"
)

func (rm resourceManager) reconcileEmptySharedPlan(ctx context.Context, plan *sharedPlan) error {
	execution := sharedExecution{RuntimeError: rm.teardownSharedFrontend(ctx)}
	if execution.RuntimeError == nil {
		execution.BackendErrors = rm.reconcileSharedBackends(ctx, plan)
	}
	return errors.Join(execution.RuntimeError, rm.updateSharedPlanStatuses(ctx, plan, execution))
}

func (rm resourceManager) teardownSharedFrontend(ctx context.Context) error {
	plan, err := rm.liveSharedTeardownPlan(ctx)
	if err != nil || plan == nil {
		return err
	}
	components, err := rm.sharedFrontendDeleters(ctx, plan)
	if err != nil {
		return err
	}
	rbac, err := rm.sharedRBACDeleters(ctx, plan)
	if err != nil {
		return err
	}
	components = append(components, rbac...)
	// Preflight all ownership before deregistration; remove traffic before
	// deleting runtime resources. Conflicting console edits must be retried.
	for _, name := range sharedTeardownConsoleNames(plan, rm.pluginConf.ResourcesNamespace) {
		if err := client.IgnoreNotFound(rm.deregisterPluginFromConsole(ctx, name)); err != nil {
			return err
		}
	}
	return rm.applyComponents(ctx, components)
}

// sharedTeardownConsoleNames reports the registrations that only exist because a
// shared contributor did. Legacy-routed plugins keep their own registration until
// their legacy reconciliation removes it.
func sharedTeardownConsoleNames(plan *sharedPlan, namespace string) []string {
	names := []string{getBasePluginInfo(namespace, sharedPluginName, "").ConsoleName}
	for _, signal := range plan.Signals {
		if signal.Info != nil {
			names = append(names, signal.Info.ConsoleName)
		}
	}
	return slices.Compact(slices.Sorted(slices.Values(names)))
}

func (rm resourceManager) liveSharedTeardownPlan(ctx context.Context) (*sharedPlan, error) {
	// A contributor may have returned since the initial plan.
	plan, err := rm.planSharedReconciliation(ctx)
	if err != nil {
		return nil, err
	}
	if plan.State != nil || len(plan.Errors) != 0 {
		return nil, errors.Join(errors.New("shared teardown requires a valid empty live plan; replan shared contributors"), errors.Join(plan.Errors...))
	}
	// A legacy Monitoring CR registers the shared console name and may own the
	// shared workload names, so its frontend lifecycle stays with that path.
	for _, plugin := range plan.Legacy {
		if plugin.Spec.Type == uiv1alpha1.TypeMonitoring {
			return nil, nil
		}
	}
	return plan, nil
}

func (rm resourceManager) sharedFrontendDeleters(ctx context.Context, plan *sharedPlan) ([]reconciler.Reconciler, error) {
	var components []reconciler.Reconciler
	for _, object := range sharedFrontendTeardownObjects(plan, rm.pluginConf.ResourcesNamespace) {
		err := rm.apiReader.Get(ctx, client.ObjectKeyFromObject(object), object)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		owners, err := rm.sharedTeardownOwners(ctx, object, plan)
		if err != nil {
			return nil, err
		}
		components = append(components, reconciler.NewSharedDeleter(object, owners, rm.apiReader))
	}
	return components, nil
}

func (rm resourceManager) sharedTeardownOwners(ctx context.Context, object client.Object, plan *sharedPlan) ([]metav1.OwnerReference, error) {
	owners := object.GetOwnerReferences()
	if len(owners) == 0 {
		return nil, fmt.Errorf("resource %s: ownership conflict: no UIPlugin owners", client.ObjectKeyFromObject(object))
	}
	result := make([]metav1.OwnerReference, 0, len(owners))
	seen := map[types.UID]bool{}
	for _, owner := range owners {
		if owner.Kind != "UIPlugin" || owner.APIVersion != uiv1alpha1.GroupVersion.String() || owner.Name == "" || owner.UID == "" || seen[owner.UID] {
			return nil, fmt.Errorf("resource %s: ownership conflict: foreign owner %v", client.ObjectKeyFromObject(object), owner)
		}
		if err := rm.checkWithdrawnSharedOwner(ctx, owner, plan); err != nil {
			return nil, err
		}
		owner.Controller, owner.BlockOwnerDeletion = nil, nil
		result = append(result, owner)
		seen[owner.UID] = true
	}
	return result, nil
}

func (rm resourceManager) checkWithdrawnSharedOwner(ctx context.Context, owner metav1.OwnerReference, plan *sharedPlan) error {
	plugin := &uiv1alpha1.UIPlugin{}
	if err := rm.apiReader.Get(ctx, client.ObjectKey{Name: owner.Name}, plugin); err != nil {
		return client.IgnoreNotFound(err)
	}
	// Missing/replaced/deleting owners are already eligible for GC. A live
	// owner must still match the disabled snapshot, including resource version.
	if plugin.UID != owner.UID || !plugin.DeletionTimestamp.IsZero() {
		return nil
	}
	for _, signal := range plan.Signals {
		if signal.Plugin.UID == plugin.UID && signal.Plugin.ResourceVersion == plugin.ResourceVersion && signal.Info != nil && signal.Info.AreMonitoringFeatsDisabled {
			return nil
		}
	}
	return fmt.Errorf("shared teardown blocked by live UIPlugin %s (UID %s)", plugin.Name, plugin.UID)
}

// sharedFrontendTeardownObjects inventories the shared names plus every contributor's
// legacy frontend candidates. Backend identities are excluded per contributor, so a
// CR named after a backend workload never makes that workload deletable.
func sharedFrontendTeardownObjects(plan *sharedPlan, namespace string) []client.Object {
	info := getBasePluginInfo(namespace, sharedPluginName, "")
	info.ConfigMap = &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: sharedConfigMapName, Namespace: namespace}}
	candidates := frontendCandidates(sharedSignal{Plugin: &uiv1alpha1.UIPlugin{Spec: uiv1alpha1.UIPluginSpec{Type: uiv1alpha1.TypeMonitoring}}, Info: info})
	keep := identitySet{}
	keep.add(fixedBackendObjects(namespace)...)
	for _, signal := range plan.Signals {
		if signal.Info == nil {
			continue
		}
		candidates = append(candidates, frontendCandidates(signal)...)
		keep.add(backendFrontendDependencies(signal)...)
	}
	return keep.exclude(candidates)
}
