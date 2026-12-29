package monitoringstack

import (
	"context"
	"testing"

	"gotest.tools/v3/assert"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	stack "github.com/rhobs/observability-operator/pkg/apis/monitoring/v1alpha1"
)

func TestLegacyClusterRBACCleanupDeletesWhenUnique(t *testing.T) {
	scheme := runtime.NewScheme()
	assert.NilError(t, stack.AddToScheme(scheme))
	assert.NilError(t, rbacv1.AddToScheme(scheme))

	ms := &stack.MonitoringStack{
		ObjectMeta: metav1.ObjectMeta{Name: "duplicate-stack", Namespace: "ns-a"},
	}
	legacyProm := legacyClusterScopedRBACName(ms.Name, prometheusComponent)
	legacyAM := legacyClusterScopedRBACName(ms.Name, alertmanagerComponent)

	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		ms,
		newPrometheusClusterRole(legacyProm, rbacVerbs),
		newClusterRoleBinding(ms, legacyProm, legacyProm),
		newAlertManagerClusterRole(legacyAM, rbacVerbs),
		newClusterRoleBinding(ms, legacyAM, legacyAM),
		newPrometheusClusterRole(ClusterScopedRBACName(ms.Namespace, ms.Name, prometheusComponent), rbacVerbs),
	).Build()

	err := newLegacyClusterRBACCleanup(ms).Reconcile(context.Background(), c, scheme)
	assert.NilError(t, err)

	assert.Assert(t, errorsIsNotFound(c, legacyProm, &rbacv1.ClusterRole{}))
	assert.Assert(t, errorsIsNotFound(c, legacyProm, &rbacv1.ClusterRoleBinding{}))
	assert.Assert(t, errorsIsNotFound(c, legacyAM, &rbacv1.ClusterRole{}))
	assert.Assert(t, errorsIsNotFound(c, legacyAM, &rbacv1.ClusterRoleBinding{}))
}

func TestLegacyClusterRBACCleanupKeepsSharedWhenUnmigratedPeerExists(t *testing.T) {
	scheme := runtime.NewScheme()
	assert.NilError(t, stack.AddToScheme(scheme))
	assert.NilError(t, rbacv1.AddToScheme(scheme))

	msA := &stack.MonitoringStack{
		ObjectMeta: metav1.ObjectMeta{Name: "duplicate-stack", Namespace: "ns-a"},
	}
	msB := &stack.MonitoringStack{
		ObjectMeta: metav1.ObjectMeta{Name: "duplicate-stack", Namespace: "ns-b"},
	}
	legacyProm := legacyClusterScopedRBACName(msA.Name, prometheusComponent)

	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		msA,
		msB,
		newPrometheusClusterRole(legacyProm, rbacVerbs),
		newClusterRoleBinding(msA, legacyProm, legacyProm),
		// Only ns-a has migrated; ns-b still depends on the shared name.
		newPrometheusClusterRole(ClusterScopedRBACName(msA.Namespace, msA.Name, prometheusComponent), rbacVerbs),
	).Build()

	err := newLegacyClusterRBACCleanup(msA).Reconcile(context.Background(), c, scheme)
	assert.NilError(t, err)

	var cr rbacv1.ClusterRole
	assert.NilError(t, c.Get(context.Background(), client.ObjectKey{Name: legacyProm}, &cr))
}

func TestLegacyClusterRBACCleanupDeletesWhenPeerMigrated(t *testing.T) {
	scheme := runtime.NewScheme()
	assert.NilError(t, stack.AddToScheme(scheme))
	assert.NilError(t, rbacv1.AddToScheme(scheme))

	msA := &stack.MonitoringStack{
		ObjectMeta: metav1.ObjectMeta{Name: "duplicate-stack", Namespace: "ns-a"},
	}
	msB := &stack.MonitoringStack{
		ObjectMeta: metav1.ObjectMeta{Name: "duplicate-stack", Namespace: "ns-b"},
	}
	legacyProm := legacyClusterScopedRBACName(msA.Name, prometheusComponent)

	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		msA,
		msB,
		newPrometheusClusterRole(legacyProm, rbacVerbs),
		newPrometheusClusterRole(ClusterScopedRBACName(msA.Namespace, msA.Name, prometheusComponent), rbacVerbs),
		newPrometheusClusterRole(ClusterScopedRBACName(msB.Namespace, msB.Name, prometheusComponent), rbacVerbs),
	).Build()

	err := newLegacyClusterRBACCleanup(msA).Reconcile(context.Background(), c, scheme)
	assert.NilError(t, err)
	assert.Assert(t, errorsIsNotFound(c, legacyProm, &rbacv1.ClusterRole{}))
}

func errorsIsNotFound(c client.Client, name string, obj client.Object) bool {
	err := c.Get(context.Background(), client.ObjectKey{Name: name}, obj)
	return client.IgnoreNotFound(err) == nil && err != nil
}
