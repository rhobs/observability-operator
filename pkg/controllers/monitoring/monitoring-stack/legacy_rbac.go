package monitoringstack

import (
	"context"
	"fmt"

	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	stack "github.com/rhobs/observability-operator/pkg/apis/monitoring/v1alpha1"
)

// legacyClusterRBACCleanup deletes pre-COO-2520 ClusterRoles/ClusterRoleBindings
// named "{stack}-prometheus" / "{stack}-alertmanager" only when no other
// MonitoringStack with the same metadata.name still depends on them.
type legacyClusterRBACCleanup struct {
	ms *stack.MonitoringStack
}

func newLegacyClusterRBACCleanup(ms *stack.MonitoringStack) legacyClusterRBACCleanup {
	return legacyClusterRBACCleanup{ms: ms}
}

func (r legacyClusterRBACCleanup) Reconcile(ctx context.Context, c client.Client, _ *runtime.Scheme) error {
	safe, err := r.safeToDeleteLegacyRBAC(ctx, c)
	if err != nil {
		return err
	}
	if !safe {
		return nil
	}

	legacyPrometheus := legacyClusterScopedRBACName(r.ms.Name, prometheusComponent)
	legacyAlertmanager := legacyClusterScopedRBACName(r.ms.Name, alertmanagerComponent)
	for _, obj := range []client.Object{
		newPrometheusClusterRole(legacyPrometheus, rbacVerbs),
		newClusterRoleBinding(r.ms, legacyPrometheus, legacyPrometheus),
		newAlertManagerClusterRole(legacyAlertmanager, rbacVerbs),
		newClusterRoleBinding(r.ms, legacyAlertmanager, legacyAlertmanager),
	} {
		if err := c.Delete(ctx, obj); client.IgnoreNotFound(err) != nil {
			return fmt.Errorf("%s (%s): failed to delete legacy cluster RBAC: %w",
				obj.GetName(), obj.GetObjectKind().GroupVersionKind().String(), err)
		}
	}
	return nil
}

func (r legacyClusterRBACCleanup) safeToDeleteLegacyRBAC(ctx context.Context, c client.Client) (bool, error) {
	var list stack.MonitoringStackList
	if err := c.List(ctx, &list); err != nil {
		return false, fmt.Errorf("failed to list MonitoringStacks for legacy RBAC cleanup: %w", err)
	}

	for i := range list.Items {
		other := &list.Items[i]
		if other.Name != r.ms.Name {
			continue
		}
		if other.Namespace == r.ms.Namespace {
			continue
		}
		if !other.DeletionTimestamp.IsZero() {
			continue
		}
		// Another live stack with the same name exists. Keep legacy RBAC until
		// that stack has been migrated to its unique ClusterRole.
		migrated, err := hasUniqueClusterRole(ctx, c, other)
		if err != nil {
			return false, err
		}
		if !migrated {
			return false, nil
		}
	}
	return true, nil
}

func hasUniqueClusterRole(ctx context.Context, c client.Client, ms *stack.MonitoringStack) (bool, error) {
	name := ClusterScopedRBACName(ms.Namespace, ms.Name, prometheusComponent)
	var cr rbacv1.ClusterRole
	err := c.Get(ctx, client.ObjectKey{Name: name}, &cr)
	if errors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to get ClusterRole %s: %w", name, err)
	}
	return true, nil
}
