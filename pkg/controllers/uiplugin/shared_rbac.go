package uiplugin

import (
	"context"
	"fmt"
	"maps"

	appsv1 "k8s.io/api/apps/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rhobs/observability-operator/pkg/reconciler"
)

const sharedFrontendRBACLabel = "observability.openshift.io/shared-frontend-rbac"

func sharedFrontendRBACObject(object client.Object, namespace string) client.Object {
	desired := object.DeepCopyObject().(client.Object)
	labels := desired.GetLabels()
	if labels == nil {
		labels = map[string]string{}
	}
	labels[sharedFrontendRBACLabel] = namespace
	desired.SetLabels(labels)
	return desired
}

func (rm resourceManager) retireSharedRBAC(ctx context.Context, plan *sharedPlan) (bool, error) {
	fresh, err := rm.planSharedReconciliation(ctx)
	if err != nil {
		return false, err
	}
	if fresh.State == nil || len(fresh.Errors) != 0 || !maps.Equal(sharedPlanVersions(plan), sharedPlanVersions(fresh)) {
		return false, fmt.Errorf("shared RBAC retirement requires the current contributor snapshot")
	}
	components, err := rm.sharedRBACDeleters(ctx, fresh)
	if err != nil {
		return false, err
	}
	if len(components) == 0 {
		return true, nil
	}
	deployment, err := rm.getSharedDeployment(ctx)
	if err != nil {
		return false, err
	}
	// Available can still describe old ReplicaSet pods during a rolling update.
	// Keep their permissions until the old pods have actually left the rollout.
	if !sharedDeploymentRolledOut(deployment) {
		return false, nil
	}
	return true, rm.applyComponents(ctx, components)
}

func sharedPlanVersions(plan *sharedPlan) map[types.UID]string {
	versions := map[types.UID]string{}
	for _, signal := range plan.Signals {
		versions[signal.Plugin.UID] = signal.Plugin.ResourceVersion
	}
	return versions
}

func sharedDeploymentRolledOut(deployment *appsv1.Deployment) bool {
	if !sharedDeploymentAvailable(deployment) || deployment.Spec.Replicas == nil {
		return false
	}
	desired := *deployment.Spec.Replicas
	return deployment.Status.UpdatedReplicas == desired && deployment.Status.Replicas == desired && deployment.Status.ReadyReplicas == desired
}

func (rm resourceManager) sharedRBACDeleters(ctx context.Context, plan *sharedPlan) ([]reconciler.Reconciler, error) {
	inventory, err := rm.sharedRBACInventory(ctx)
	if err != nil {
		return nil, err
	}
	desired := identitySet{}
	if plan.State != nil {
		desired.add(plan.State.RBAC...)
	}
	var components []reconciler.Reconciler
	for _, object := range desired.exclude(inventory) {
		owners, err := rm.retiredSharedRBACOwners(ctx, object, plan)
		if err != nil {
			return nil, err
		}
		components = append(components, reconciler.NewSharedDeleter(object, owners, rm.apiReader))
	}
	return components, nil
}

func (rm resourceManager) sharedRBACInventory(ctx context.Context) ([]client.Object, error) {
	var objects []client.Object
	for _, list := range []client.ObjectList{&rbacv1.RoleList{}, &rbacv1.RoleBindingList{}, &rbacv1.ClusterRoleList{}, &rbacv1.ClusterRoleBindingList{}} {
		if err := rm.apiReader.List(ctx, list, client.MatchingLabels{sharedFrontendRBACLabel: rm.pluginConf.ResourcesNamespace}); err != nil {
			return nil, err
		}
		items, err := meta.ExtractList(list)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			objects = append(objects, item.(client.Object))
		}
	}
	return objects, nil
}

func (rm resourceManager) retiredSharedRBACOwners(ctx context.Context, object client.Object, plan *sharedPlan) ([]metav1.OwnerReference, error) {
	// The marker only selects candidates. A backend controller, foreign owner,
	// or absence of an authorized shared/withdrawn identity still blocks deletion.
	for _, owner := range object.GetOwnerReferences() {
		if (owner.Controller != nil && *owner.Controller) || (owner.BlockOwnerDeletion != nil && *owner.BlockOwnerDeletion) {
			return nil, fmt.Errorf("shared RBAC %s: ownership conflict: controlling owner", client.ObjectKeyFromObject(object))
		}
	}
	if plan.State != nil {
		owners, err := sharedOwners(plan.Signals)
		if err != nil {
			return nil, err
		}
		if reconciler.CheckSharedOwners(ctx, object, owners, nil) == nil {
			return object.GetOwnerReferences(), nil
		}
	}
	return rm.sharedTeardownOwners(ctx, object, plan)
}
