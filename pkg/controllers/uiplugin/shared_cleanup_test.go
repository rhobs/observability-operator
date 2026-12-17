package uiplugin

import (
	"context"
	"errors"
	"fmt"
	"testing"

	osv1 "github.com/openshift/api/console/v1"
	operatorv1 "github.com/openshift/api/operator/v1"
	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func seedObsoleteSignalFrontend(t *testing.T, rm resourceManager, signal sharedSignal, state sharedState) []client.Object {
	t.Helper()
	objects := obsoleteFrontendObjects(signal, state)
	for _, object := range objects {
		assert.NilError(t, controllerutil.SetControllerReference(signal.Plugin, object, rm.scheme))
		assert.NilError(t, rm.k8sClient.Create(t.Context(), object))
	}
	return objects
}

func TestSharedCleanupWaitsForPublicationAndPreservesBackends(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	for _, health := range []bool{false, true} {
		t.Run(fmt.Sprint(health), func(t *testing.T) {
			plugin := reconcileTestMonitoring("renamed")
			if health {
				plugin.Spec.Monitoring.ClusterHealthAnalyzer = &uiv1alpha1.ClusterHealthAnalyzerReference{Enabled: true}
			}
			rm := sharedReconcileTestManager(t, plugin)
			plan, err := rm.planSharedReconciliation(t.Context())
			assert.NilError(t, err)
			obsolete := seedObsoleteSignalFrontend(t, rm, plan.Signals[0], *plan.State)
			backend := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "backend-only", Namespace: "operator"}}
			assert.NilError(t, controllerutil.SetControllerReference(plugin, backend, rm.scheme))
			assert.NilError(t, rm.k8sClient.Create(t.Context(), backend))
			ready, err := reconcileTestPlan(t, rm)
			assert.NilError(t, err)
			assert.Assert(t, !ready)
			for _, object := range obsolete {
				assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), object))
			}
			markSharedAvailable(t, rm)
			ready, err = reconcileTestPlan(t, rm)
			assert.NilError(t, err)
			assert.Assert(t, ready)
			for _, object := range obsolete {
				assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), object)), "%T %s", object, object.GetName())
			}
			for _, desired := range sharedFrontendObjects(*plan.State) {
				assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(desired), desired))
			}
			assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(backend), backend))
			account := &corev1.ServiceAccount{}
			err = rm.apiReader.Get(t.Context(), client.ObjectKey{Namespace: "operator", Name: "renamed-sa"}, account)
			assert.Equal(t, err == nil, health)
			ready, err = reconcileTestPlan(t, rm)
			assert.NilError(t, err)
			assert.Assert(t, ready)
		})
	}
}

func TestSharedCleanupRetriesAfterFailure(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	for _, failAt := range []string{"publication", "deletion", "foreign owner"} {
		t.Run(failAt, func(t *testing.T) {
			rm := sharedReconcileTestManager(t, reconcileTestMonitoring("renamed"))
			plan, err := rm.planSharedReconciliation(t.Context())
			assert.NilError(t, err)
			obsolete := seedObsoleteSignalFrontend(t, rm, plan.Signals[0], *plan.State)
			_, err = reconcileTestPlan(t, rm)
			assert.NilError(t, err)
			markSharedAvailable(t, rm)
			failure := errors.New("cutover denied")
			original := rm.k8sClient
			rm.k8sClient = interceptor.NewClient(original.(client.WithWatch), interceptor.Funcs{
				Create: func(ctx context.Context, c client.WithWatch, object client.Object, opts ...client.CreateOption) error {
					if _, ok := object.(*osv1.ConsolePlugin); ok && failAt == "publication" {
						return failure
					}
					return c.Create(ctx, object, opts...)
				},
				Delete: func(ctx context.Context, c client.WithWatch, object client.Object, opts ...client.DeleteOption) error {
					if _, ok := object.(*corev1.Service); ok && object.GetName() == "renamed" && failAt == "deletion" {
						return failure
					}
					return c.Delete(ctx, object, opts...)
				},
			})
			if failAt == "foreign owner" {
				obsolete[0].SetOwnerReferences(nil)
				assert.NilError(t, original.Update(t.Context(), obsolete[0]))
			}
			ready, err := reconcileTestPlan(t, rm)
			assert.Assert(t, !ready)
			if failAt == "foreign owner" {
				assert.ErrorContains(t, err, "ownership conflict")
			} else {
				assert.Assert(t, errors.Is(err, failure))
			}
			service := &corev1.Service{}
			assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Namespace: "operator", Name: "renamed"}, service))
			current := &uiv1alpha1.UIPlugin{}
			assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: "renamed"}, current))
			assert.Assert(t, meta.IsStatusConditionTrue(current.Status.Conditions, string(uiv1alpha1.DegradedCondition)))
			if failAt == "foreign owner" {
				assert.NilError(t, controllerutil.SetControllerReference(plan.Signals[0].Plugin, obsolete[0], rm.scheme))
				assert.NilError(t, original.Update(t.Context(), obsolete[0]))
			}
			rm.k8sClient = original
			ready, err = reconcileTestPlan(t, rm)
			assert.NilError(t, err)
			assert.Assert(t, ready)
		})
	}
}

func TestSharedCleanupPreservesOverlappingBackendWorkload(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	plugin := reconcileTestMonitoring(healthAnalyzerWorkloadName)
	plugin.Spec.Monitoring.ClusterHealthAnalyzer = &uiv1alpha1.ClusterHealthAnalyzerReference{Enabled: true}
	rm := sharedReconcileTestManager(t, plugin)
	_, err := reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	markSharedAvailable(t, rm)
	ready, err := reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	assert.Assert(t, ready)
	deployment := &appsv1.Deployment{}
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Namespace: "operator", Name: healthAnalyzerWorkloadName}, deployment))
	assert.Equal(t, deployment.Spec.Template.Spec.Containers[0].Image, "health")
	assert.Equal(t, metav1.GetControllerOf(deployment).UID, plugin.UID)
	service := &corev1.Service{}
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Namespace: "operator", Name: healthAnalyzerWorkloadName}, service))
}

func TestObsoleteFrontendObjectsProtectSharedIdentities(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	plugin := reconcileTestMonitoring(sharedPluginName)
	rm := sharedReconcileTestManager(t, plugin)
	plan, err := rm.planSharedReconciliation(t.Context())
	assert.NilError(t, err)
	plan.State.Placement = nil
	assert.Equal(t, len(obsoleteFrontendObjects(plan.Signals[0], *plan.State)), 0)
	// A legacy-looking RBAC name remains desired after rebinding its subjects.
	plugin.Name = "renamed"
	info := getBasePluginInfo("operator", "renamed", "image")
	info.RoleBinding = &rbacv1.RoleBinding{ObjectMeta: metav1.ObjectMeta{Name: "renamed-binding", Namespace: "operator"}}
	signal := sharedSignal{Plugin: plugin, Info: info}
	plan.State.RBAC = []client.Object{info.RoleBinding.DeepCopy()}
	objects := obsoleteFrontendObjects(signal, *plan.State)
	for _, object := range objects {
		_, isBinding := object.(*rbacv1.RoleBinding)
		assert.Assert(t, !isBinding)
		if deployment, ok := object.(*appsv1.Deployment); ok {
			assert.Equal(t, deployment.Name, "renamed")
		}
	}
}

func cleanupTestSignalPlugin(name string, pluginType uiv1alpha1.UIPluginType) *uiv1alpha1.UIPlugin {
	plugin := placementPlugin(name, nil)
	plugin.UID = types.UID(name + "-uid")
	plugin.Spec.Type = pluginType
	switch pluginType {
	case uiv1alpha1.TypeDistributedTracing:
		plugin.Spec.DistributedTracing = &uiv1alpha1.DistributedTracingConfig{Timeout: "60s"}
	case uiv1alpha1.TypeTroubleshootingPanel:
		plugin.Spec.TroubleshootingPanel = &uiv1alpha1.TroubleshootingPanelConfig{Timeout: "45s"}
	}
	return plugin
}

func consolePlugins(t *testing.T, rm resourceManager) []string {
	t.Helper()
	console := &operatorv1.Console{}
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: "cluster"}, console))
	return console.Spec.Plugins
}

func TestSharedTeardownConsoleNamesCoverContributorRegistrations(t *testing.T) {
	plan := &sharedPlan{Signals: []sharedSignal{
		{Plugin: cleanupTestSignalPlugin("monitoring", uiv1alpha1.TypeMonitoring), Info: getBasePluginInfo("operator", "monitoring", "image")},
		{Plugin: cleanupTestSignalPlugin("logging", uiv1alpha1.TypeLogging), Info: &UIPluginInfo{ConsoleName: ConsoleNameForType(uiv1alpha1.TypeLogging)}},
	}}
	assert.DeepEqual(t, sharedTeardownConsoleNames(plan, "operator"), []string{"logging-view-plugin", "monitoring-console-plugin"})
}

func TestObsoleteFrontendObjectsTreatClusterRBACAsClusterScoped(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	rm := sharedReconcileTestManager(t, cleanupTestSignalPlugin("custom-tracing", uiv1alpha1.TypeDistributedTracing))
	rm.pluginConf.Images["ui-distributed-tracing"] = "tracing-image"
	plan, err := rm.planSharedReconciliation(t.Context())
	assert.NilError(t, err)
	// Contributors build cluster-scoped RBAC from templates that carry a namespace.
	assert.Assert(t, len(plan.State.RBAC) > 0)
	for _, object := range obsoleteFrontendObjects(plan.Signals[0], *plan.State) {
		switch object.(type) {
		case *rbacv1.ClusterRole, *rbacv1.ClusterRoleBinding:
			t.Errorf("%T %s is desired shared RBAC", object, object.GetName())
		}
	}
}
