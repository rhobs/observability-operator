package uiplugin

import (
	"context"
	"testing"

	"gotest.tools/v3/assert"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func sharedRBACTestManager(t *testing.T) (resourceManager, *uiv1alpha1.UIPlugin, []client.Object) {
	t.Helper()
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	tracing := sharedTestSignals(t)[2].Plugin
	tracing.UID = "tracing-uid"
	rm := sharedReconcileTestManager(t, reconcileTestMonitoring(sharedPluginName), tracing)
	rm.pluginConf.Images["ui-distributed-tracing"] = "tracing-image"
	finishSharedTestRollout(t, rm, tracing.Name)
	plan, err := rm.planSharedReconciliation(t.Context())
	assert.NilError(t, err)
	assert.Assert(t, len(plan.State.RBAC) > 0)
	return rm, tracing, plan.State.RBAC
}

func finishSharedTestRollout(t *testing.T, rm resourceManager, name string) {
	t.Helper()
	_, err := liveReconcile(t, rm, name)
	assert.NilError(t, err)
	markSharedAvailable(t, rm)
	_, err = liveReconcile(t, rm, name)
	assert.NilError(t, err)
}

func seedRetiredSharedRole(t *testing.T, rm resourceManager) *rbacv1.Role {
	t.Helper()
	plugin := &uiv1alpha1.UIPlugin{}
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: sharedPluginName}, plugin))
	role := &rbacv1.Role{ObjectMeta: metav1.ObjectMeta{Name: "retired-role", Namespace: "openshift-monitoring",
		Labels:          map[string]string{sharedFrontendRBACLabel: "operator"},
		OwnerReferences: []metav1.OwnerReference{{APIVersion: uiv1alpha1.GroupVersion.String(), Kind: "UIPlugin", Name: plugin.Name, UID: plugin.UID}},
	}}
	assert.NilError(t, rm.k8sClient.Create(t.Context(), role))
	return role
}

func TestSharedRBACSurvivesMetadataChangeAfterPlanning(t *testing.T) {
	rm, tracing, _ := sharedRBACTestManager(t)
	role := seedRetiredSharedRole(t, rm)
	changed := false
	rm.apiReader = interceptor.NewClient(rm.k8sClient.(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, object client.Object, opts ...client.GetOption) error {
			if _, ok := object.(*rbacv1.Role); ok && key == client.ObjectKeyFromObject(role) && !changed {
				assert.NilError(t, c.Get(ctx, key, role))
				delete(role.Labels, sharedFrontendRBACLabel)
				assert.NilError(t, c.Update(ctx, role))
				changed = true
			}
			return c.Get(ctx, key, object, opts...)
		},
	})
	_, err := liveReconcile(t, rm, tracing.Name)
	assert.ErrorContains(t, err, "changed since deletion planning")
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(role), role))
}

func TestSharedRBACRejectsChangedContributorSnapshot(t *testing.T) {
	rm, tracing, _ := sharedRBACTestManager(t)
	role := seedRetiredSharedRole(t, rm)
	changed := false
	rm.apiReader = interceptor.NewClient(rm.k8sClient.(client.WithWatch), interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, objects client.ObjectList, opts ...client.ListOption) error {
			if err := c.List(ctx, objects, opts...); err != nil {
				return err
			}
			// Edit after the planner has taken its snapshot, before retirement.
			if _, ok := objects.(*uiv1alpha1.UIPluginList); ok && !changed {
				plugin := &uiv1alpha1.UIPlugin{}
				assert.NilError(t, c.Get(ctx, client.ObjectKey{Name: sharedPluginName}, plugin))
				plugin.Annotations["concurrent-edit"] = "changed"
				assert.NilError(t, c.Update(ctx, plugin))
				changed = true
			}
			return nil
		},
	})
	_, err := liveReconcile(t, rm, tracing.Name)
	assert.ErrorContains(t, err, "current contributor snapshot")
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(role), role))
	rm.apiReader = rm.k8sClient
	_, err = liveReconcile(t, rm, tracing.Name)
	assert.NilError(t, err)
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(role), role)))
}

func TestSharedRBACEmptyPreflightPrecedesDeregistration(t *testing.T) {
	rm, tracing, _ := sharedRBACTestManager(t)
	role := seedRetiredSharedRole(t, rm)
	foreign := &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: "foreign", Labels: role.Labels}}
	assert.NilError(t, rm.k8sClient.Create(t.Context(), foreign))
	monitoring := &uiv1alpha1.UIPlugin{}
	assert.NilError(t, rm.k8sClient.Get(t.Context(), client.ObjectKey{Name: sharedPluginName}, monitoring))
	assert.NilError(t, rm.k8sClient.Delete(t.Context(), monitoring))
	assert.NilError(t, rm.k8sClient.Delete(t.Context(), tracing))
	_, err := liveReconcile(t, rm, tracing.Name)
	assert.ErrorContains(t, err, "ownership conflict")
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(role), role))
	assertSharedRegistration(t, rm, true)
}

func TestSharedRBACDesiredAndUnmarkedResourcesSurvive(t *testing.T) {
	rm, tracing, desired := sharedRBACTestManager(t)
	role := seedRetiredSharedRole(t, rm)
	role.Labels = nil
	role.OwnerReferences[0].Controller = ptr.To(true)
	assert.NilError(t, rm.k8sClient.Update(t.Context(), role))
	_, err := liveReconcile(t, rm, tracing.Name)
	assert.NilError(t, err)
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(role), role))
	for _, object := range desired {
		assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), object))
		assert.Equal(t, object.GetLabels()[sharedFrontendRBACLabel], "operator")
	}
}

func TestSharedRBACEmptyPlanRemovesAllKinds(t *testing.T) {
	rm, tracing, objects := sharedRBACTestManager(t)
	role := seedRetiredSharedRole(t, rm)
	binding := &rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Name: "retired-binding", Namespace: role.Namespace, Labels: role.Labels, OwnerReferences: role.OwnerReferences}}
	assert.NilError(t, rm.k8sClient.Create(t.Context(), binding))
	objects = append(objects, role, binding)
	monitoring := &uiv1alpha1.UIPlugin{}
	assert.NilError(t, rm.k8sClient.Get(t.Context(), client.ObjectKey{Name: sharedPluginName}, monitoring))
	assert.NilError(t, rm.k8sClient.Delete(t.Context(), monitoring))
	assert.NilError(t, rm.k8sClient.Delete(t.Context(), tracing))
	_, err := liveReconcile(t, rm, tracing.Name)
	assert.NilError(t, err)
	for _, object := range objects {
		assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), object)))
	}
	assertSharedRegistration(t, rm, false)
}

func mutateSharedRBACCandidate(t *testing.T, rm resourceManager, role *rbacv1.Role, mode string) {
	t.Helper()
	switch mode {
	case "unowned":
		role.OwnerReferences = nil
	case "controller":
		role.OwnerReferences[0].Controller = ptr.To(true)
	case "block deletion":
		role.OwnerReferences[0].BlockOwnerDeletion = ptr.To(true)
	case "foreign kind":
		role.OwnerReferences[0].Kind = "Other"
	case "foreign group":
		role.OwnerReferences[0].APIVersion = "foreign.io/v1"
	case "legacy owner":
		disableSharedSignalForTest(t, uiv1alpha1.TypeLogging)
		legacy := &uiv1alpha1.UIPlugin{ObjectMeta: metav1.ObjectMeta{Name: "logging", UID: "logging-uid"}, Spec: uiv1alpha1.UIPluginSpec{Type: uiv1alpha1.TypeLogging}}
		assert.NilError(t, rm.k8sClient.Create(t.Context(), legacy))
		role.OwnerReferences[0].Name, role.OwnerReferences[0].UID = legacy.Name, legacy.UID
	case "foreign UID":
		role.OwnerReferences[0].UID = "another-uid"
	case "duplicate":
		role.OwnerReferences = append(role.OwnerReferences, role.OwnerReferences[0])
	case "other operator":
		role.Labels[sharedFrontendRBACLabel] = "another-operator"
	}
}

func TestSharedRBACRejectsSpoofedCandidates(t *testing.T) {
	for _, mode := range []string{"unowned", "controller", "block deletion", "foreign kind", "foreign group", "legacy owner", "foreign UID", "duplicate", "other operator"} {
		t.Run(mode, func(t *testing.T) {
			rm, tracing, _ := sharedRBACTestManager(t)
			role := seedRetiredSharedRole(t, rm)
			mutateSharedRBACCandidate(t, rm, role, mode)
			assert.NilError(t, rm.k8sClient.Update(t.Context(), role))
			_, err := liveReconcile(t, rm, tracing.Name)
			// A replaced UID is already garbage-collectable; an absent shared
			// owner must not be mistaken for permission from a live foreign CR.
			if mode == "other operator" || mode == "foreign UID" {
				assert.NilError(t, err)
			} else {
				assert.Assert(t, err != nil)
			}
			if mode == "foreign UID" {
				assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(role), role)))
			} else {
				assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(role), role))
			}
		})
	}
}

func TestSharedRBACRetiresAfterSignalRollout(t *testing.T) {
	rm, tracing, objects := sharedRBACTestManager(t)
	assert.NilError(t, rm.k8sClient.Delete(t.Context(), tracing))
	result, err := liveReconcile(t, rm, tracing.Name)
	assert.NilError(t, err)
	assert.Assert(t, result.RequeueAfter > 0)
	for _, object := range objects {
		assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), object))
	}
	markSharedAvailable(t, rm)
	deployment, err := rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	deployment.Status.Replicas, deployment.Status.ReadyReplicas, deployment.Status.AvailableReplicas = 2, 2, 2
	assert.NilError(t, rm.k8sClient.Status().Update(t.Context(), deployment))
	result, err = liveReconcile(t, rm, tracing.Name)
	assert.NilError(t, err)
	assert.Assert(t, result.RequeueAfter > 0)
	for _, object := range objects {
		assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), object))
	}
	markSharedAvailable(t, rm)
	_, err = liveReconcile(t, rm, tracing.Name)
	assert.NilError(t, err)
	for _, object := range objects {
		assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), object)), "%T %s", object, object.GetName())
	}
}
