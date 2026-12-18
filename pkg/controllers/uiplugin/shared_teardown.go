package uiplugin

import (
	"context"
	"errors"
	"fmt"
	"maps"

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
	if err := rm.checkTeardownSnapshot(ctx, plan); err != nil {
		return err
	}
	if err := client.IgnoreNotFound(rm.deregisterPluginFromConsole(ctx, ConsoleNameForType(uiv1alpha1.TypeMonitoring))); err != nil {
		return err
	}
	if len(components) != 0 {
		if err := rm.checkTeardownSnapshot(ctx, plan); err != nil {
			return err
		}
		if err := rm.applyComponents(ctx, components); err != nil {
			return err
		}
	}
	// CR edits cannot be made atomic with dependent deletes. Invalidate a
	// raced teardown and retry publication instead of cleaning up backends.
	return rm.checkTeardownSnapshot(ctx, plan)
}

func (rm resourceManager) checkTeardownSnapshot(ctx context.Context, plan *sharedPlan) error {
	fresh, err := rm.liveSharedTeardownPlan(ctx)
	if err != nil {
		return err
	}
	if fresh == nil || !maps.Equal(sharedPlanVersions(plan), sharedPlanVersions(fresh)) {
		return errors.New("shared teardown blocked by a changed contributor snapshot")
	}
	return nil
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
	for _, object := range frontendObjectKeys(rm.pluginConf.ResourcesNamespace, sharedPluginName, sharedConfigMapName, ConsoleNameForType(uiv1alpha1.TypeMonitoring)) {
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
