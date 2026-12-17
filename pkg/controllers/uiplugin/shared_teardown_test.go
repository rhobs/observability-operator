package uiplugin

import (
	"context"
	"errors"
	"testing"

	osv1 "github.com/openshift/api/console/v1"
	operatorv1 "github.com/openshift/api/operator/v1"
	"gotest.tools/v3/assert"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func installSharedFrontend(t *testing.T, rm resourceManager) *sharedPlan {
	t.Helper()
	_, err := reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	markSharedAvailable(t, rm)
	ready, err := reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	assert.Assert(t, ready)
	plan, err := rm.planSharedReconciliation(t.Context())
	assert.NilError(t, err)
	return plan
}

func assertSharedRegistration(t *testing.T, rm resourceManager, registered bool) {
	t.Helper()
	console := &operatorv1.Console{}
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: "cluster"}, console))
	expected := []string{"logging-view-plugin"}
	if registered {
		expected = append(expected, ConsoleNameForType(uiv1alpha1.TypeMonitoring))
	}
	assert.DeepEqual(t, console.Spec.Plugins, expected)
}

func withdrawMonitoring(t *testing.T, rm resourceManager, mode string) {
	t.Helper()
	plugin := &uiv1alpha1.UIPlugin{}
	assert.NilError(t, rm.k8sClient.Get(t.Context(), client.ObjectKey{Name: "custom"}, plugin))
	switch mode {
	case "disabled":
		plugin.Spec.Monitoring = &uiv1alpha1.MonitoringConfig{}
		assert.NilError(t, rm.k8sClient.Update(t.Context(), plugin))
	case "deleting":
		plugin.Finalizers = []string{"test/pending"}
		assert.NilError(t, rm.k8sClient.Update(t.Context(), plugin))
		assert.NilError(t, rm.k8sClient.Delete(t.Context(), plugin))
	case "absent":
		assert.NilError(t, rm.k8sClient.Delete(t.Context(), plugin))
	}
}

func TestSharedMonitoringTeardown(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	for _, mode := range []string{"disabled", "deleting", "absent"} {
		t.Run(mode, func(t *testing.T) {
			rm := sharedReconcileTestManager(t, reconcileTestMonitoring("custom"))
			installed := installSharedFrontend(t, rm)
			withdrawMonitoring(t, rm, mode)
			ready, err := reconcileTestPlan(t, rm)
			assert.NilError(t, err)
			assert.Assert(t, !ready)
			for _, object := range sharedFrontendObjects(*installed.State) {
				assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), object)), "%T %s", object, object.GetName())
			}
			assertSharedRegistration(t, rm, false)
			_, err = reconcileTestPlan(t, rm)
			assert.NilError(t, err)
			if mode == "disabled" {
				plugin := &uiv1alpha1.UIPlugin{}
				assert.NilError(t, rm.k8sClient.Get(t.Context(), client.ObjectKey{Name: "custom"}, plugin))
				assert.Assert(t, meta.IsStatusConditionFalse(plugin.Status.Conditions, string(uiv1alpha1.AvailableCondition)))
				assert.Assert(t, meta.IsStatusConditionTrue(plugin.Status.Conditions, string(uiv1alpha1.ReconciledCondition)))
			}
		})
	}
}

func TestDisabledLegacyFrontendTeardown(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	plugin := reconcileTestMonitoring("custom")
	rm := sharedReconcileTestManager(t, plugin)
	plan, err := rm.planSharedReconciliation(t.Context())
	assert.NilError(t, err)
	legacy := frontendCandidates(plan.Signals[0])
	for _, object := range legacy {
		assert.NilError(t, controllerutil.SetControllerReference(plugin, object, rm.scheme))
		assert.NilError(t, rm.k8sClient.Create(t.Context(), object))
	}
	withdrawMonitoring(t, rm, "disabled")
	_, err = reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	for _, object := range legacy {
		assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), object)))
	}
}

func TestSharedTeardownRejectsStaleEmptyPlan(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	rm := sharedReconcileTestManager(t, reconcileTestMonitoring("custom"))
	installSharedFrontend(t, rm)
	withdrawMonitoring(t, rm, "disabled")
	stale, err := rm.planSharedReconciliation(t.Context())
	assert.NilError(t, err)
	plugin := reconcileTestMonitoring("custom")
	current := &uiv1alpha1.UIPlugin{}
	assert.NilError(t, rm.k8sClient.Get(t.Context(), client.ObjectKey{Name: "custom"}, current))
	current.Spec = plugin.Spec
	assert.NilError(t, rm.k8sClient.Update(t.Context(), current))
	_, err = rm.reconcileSharedPlan(t.Context(), stale)
	assert.ErrorContains(t, err, "valid empty live plan")
	assertSharedRegistration(t, rm, true)
	deployment, err := rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	assert.Assert(t, deployment != nil)
}

func TestSharedTeardownPreflightsAllOwners(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	for _, mode := range []string{"unowned", "foreign", "legacy", "co-owner"} {
		t.Run(mode, func(t *testing.T) {
			rm := sharedReconcileTestManager(t, reconcileTestMonitoring("custom"))
			installSharedFrontend(t, rm)
			withdrawMonitoring(t, rm, "disabled")
			console := &osv1.ConsolePlugin{}
			assert.NilError(t, rm.k8sClient.Get(t.Context(), client.ObjectKey{Name: ConsoleNameForType(uiv1alpha1.TypeMonitoring)}, console))
			switch mode {
			case "unowned":
				console.OwnerReferences = nil
			case "foreign":
				console.OwnerReferences[0].Kind = "Other"
			case "legacy", "co-owner":
				legacy := &uiv1alpha1.UIPlugin{ObjectMeta: metav1.ObjectMeta{Name: "unknown", UID: "unknown-uid"}, Spec: uiv1alpha1.UIPluginSpec{Type: "Unknown"}}
				assert.NilError(t, rm.k8sClient.Create(t.Context(), legacy))
				owner := metav1.OwnerReference{APIVersion: uiv1alpha1.GroupVersion.String(), Kind: "UIPlugin", Name: legacy.Name, UID: legacy.UID}
				if mode == "legacy" {
					console.OwnerReferences = nil
				}
				console.OwnerReferences = append(console.OwnerReferences, owner)
			}
			assert.NilError(t, rm.k8sClient.Update(t.Context(), console))
			_, err := reconcileTestPlan(t, rm)
			assert.Assert(t, err != nil)
			assertSharedRegistration(t, rm, true)
			deployment, err := rm.getSharedDeployment(t.Context())
			assert.NilError(t, err)
			assert.Assert(t, deployment != nil)
			plugin := &uiv1alpha1.UIPlugin{}
			assert.NilError(t, rm.k8sClient.Get(t.Context(), client.ObjectKey{Name: "custom"}, plugin))
			assert.Assert(t, meta.IsStatusConditionTrue(plugin.Status.Conditions, string(uiv1alpha1.DegradedCondition)))
		})
	}
}

func TestSharedTeardownRetriesConsoleAndDeleteFailures(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	for _, mode := range []string{"console", "delete"} {
		t.Run(mode, func(t *testing.T) {
			rm := sharedReconcileTestManager(t, reconcileTestMonitoring("custom"))
			installSharedFrontend(t, rm)
			withdrawMonitoring(t, rm, "disabled")
			original := rm.k8sClient
			failure := errors.New("teardown denied")
			rm.k8sClient = interceptor.NewClient(original.(client.WithWatch), interceptor.Funcs{
				Patch: func(ctx context.Context, c client.WithWatch, object client.Object, patch client.Patch, opts ...client.PatchOption) error {
					if _, ok := object.(*operatorv1.Console); ok && mode == "console" {
						return failure
					}
					return c.Patch(ctx, object, patch, opts...)
				},
				Delete: func(ctx context.Context, c client.WithWatch, object client.Object, opts ...client.DeleteOption) error {
					if _, ok := object.(*corev1.Service); ok && mode == "delete" {
						return failure
					}
					return c.Delete(ctx, object, opts...)
				},
			})
			_, err := reconcileTestPlan(t, rm)
			assert.Assert(t, errors.Is(err, failure))
			assertSharedRegistration(t, rm, mode == "console")
			rm.k8sClient = original
			_, err = reconcileTestPlan(t, rm)
			assert.NilError(t, err)
			assertSharedRegistration(t, rm, false)
		})
	}
}

func TestSharedTeardownReadFailuresPreserveFrontend(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	for _, stage := range []string{"list", "owner"} {
		t.Run(stage, func(t *testing.T) {
			rm := sharedReconcileTestManager(t, reconcileTestMonitoring("custom"))
			installSharedFrontend(t, rm)
			withdrawMonitoring(t, rm, "disabled")
			plan, err := rm.planSharedReconciliation(t.Context())
			assert.NilError(t, err)
			failure := errors.New("read denied")
			rm.apiReader = interceptor.NewClient(rm.k8sClient.(client.WithWatch), interceptor.Funcs{
				List: func(ctx context.Context, c client.WithWatch, objects client.ObjectList, opts ...client.ListOption) error {
					if stage == "list" {
						return failure
					}
					return c.List(ctx, objects, opts...)
				},
				Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, object client.Object, opts ...client.GetOption) error {
					if _, ok := object.(*uiv1alpha1.UIPlugin); ok && stage == "owner" {
						return failure
					}
					return c.Get(ctx, key, object, opts...)
				},
			})
			_, err = rm.reconcileSharedPlan(t.Context(), plan)
			assert.Assert(t, errors.Is(err, failure))
			assertSharedRegistration(t, rm, true)
			deployment, err := rm.getSharedDeployment(t.Context())
			assert.NilError(t, err)
			assert.Assert(t, deployment != nil)
		})
	}
}

func TestSharedTeardownConsoleConflictPreservesConcurrentRegistration(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	rm := sharedReconcileTestManager(t, reconcileTestMonitoring("custom"))
	installSharedFrontend(t, rm)
	withdrawMonitoring(t, rm, "disabled")
	original := rm.k8sClient
	rm.k8sClient = interceptor.NewClient(original.(client.WithWatch), interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, object client.Object, patch client.Patch, opts ...client.PatchOption) error {
			console := &operatorv1.Console{}
			assert.NilError(t, c.Get(ctx, client.ObjectKey{Name: "cluster"}, console))
			console.Spec.Plugins = append(console.Spec.Plugins, "concurrent-plugin")
			assert.NilError(t, c.Update(ctx, console))
			return c.Patch(ctx, object, patch, opts...)
		},
	})
	_, err := reconcileTestPlan(t, rm)
	assert.Assert(t, apierrors.IsConflict(err))
	deployment, err := rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	assert.Assert(t, deployment != nil)
	rm.k8sClient = original
	_, err = reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	console := &operatorv1.Console{}
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: "cluster"}, console))
	assert.DeepEqual(t, console.Spec.Plugins, []string{"logging-view-plugin", "concurrent-plugin"})
}

func TestSharedTeardownPreservesBackendIdentities(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	plugin := reconcileTestMonitoring("custom")
	rm := sharedReconcileTestManager(t, plugin)
	plan := installSharedFrontend(t, rm)
	objects := backendFrontendDependencies(plan.Signals[0])
	for _, object := range objects {
		assert.NilError(t, controllerutil.SetControllerReference(plugin, object, rm.scheme))
		assert.NilError(t, rm.k8sClient.Create(t.Context(), object))
	}
	withdrawMonitoring(t, rm, "absent")
	_, err := reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	for _, object := range objects {
		assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), object))
	}
}

func TestSharedTeardownGarbageCollectableCoOwners(t *testing.T) {
	rm := sharedReconcileTestManager(t)
	owners := []metav1.OwnerReference{
		{APIVersion: uiv1alpha1.GroupVersion.String(), Kind: "UIPlugin", Name: "gone", UID: "gone", Controller: ptr.To(true)},
		{APIVersion: uiv1alpha1.GroupVersion.String(), Kind: "UIPlugin", Name: "also-gone", UID: "also-gone"},
	}
	object := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: "operator", Name: sharedServiceAccountName, OwnerReferences: owners}}
	assert.NilError(t, rm.k8sClient.Create(t.Context(), object))
	_, err := reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), object)))
}

func TestSharedFrontendOwnershipAcrossSignals(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	monitoring := reconcileTestMonitoring("monitoring")
	tracing := cleanupTestSignalPlugin("custom-tracing", uiv1alpha1.TypeDistributedTracing)
	rm := sharedReconcileTestManager(t, monitoring, tracing)
	rm.pluginConf.Images["ui-distributed-tracing"] = "tracing-image"
	installed := installSharedFrontend(t, rm)

	deployment, err := rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	assert.Equal(t, len(deployment.OwnerReferences), 2)
	assert.DeepEqual(t, consolePlugins(t, rm), []string{"logging-view-plugin", "monitoring-console-plugin"})

	// One contributor leaving keeps the shared frontend serving the others.
	assert.NilError(t, rm.k8sClient.Delete(t.Context(), tracing))
	ready, err := reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	// Dropping its feature flags changes the Deployment, so publication waits.
	assert.Assert(t, !ready)
	markSharedAvailable(t, rm)
	ready, err = reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	assert.Assert(t, ready)
	deployment, err = rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	assert.Equal(t, len(deployment.OwnerReferences), 1)
	assert.Equal(t, deployment.OwnerReferences[0].UID, monitoring.UID)
	assert.DeepEqual(t, consolePlugins(t, rm), []string{"logging-view-plugin", "monitoring-console-plugin"})

	// The last contributor leaving withdraws the frontend and its registration.
	assert.NilError(t, rm.k8sClient.Delete(t.Context(), monitoring))
	_, err = reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	for _, object := range sharedFrontendObjects(*installed.State) {
		assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), object)), "%T %s", object, object.GetName())
	}
	assert.DeepEqual(t, consolePlugins(t, rm), []string{"logging-view-plugin"})
}
