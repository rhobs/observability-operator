package uiplugin

import (
	"testing"

	osv1 "github.com/openshift/api/console/v1"
	persesv1alpha2 "github.com/rhobs/perses-operator/api/v1alpha2"
	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func liveReconcile(t *testing.T, rm resourceManager, name string) (ctrl.Result, error) {
	t.Helper()
	return rm.Reconcile(t.Context(), ctrl.Request{NamespacedName: client.ObjectKey{Name: name}})
}

func TestLiveDisabledPersesDeletesGlobalDatasource(t *testing.T) {
	rm := sharedReconcileTestManager(t, reconcileTestMonitoring(sharedPluginName))
	global := &persesv1alpha2.PersesGlobalDatasource{ObjectMeta: metav1.ObjectMeta{Name: "global-thanos-querier-datasource"}}
	namespaced := &persesv1alpha2.PersesDatasource{ObjectMeta: metav1.ObjectMeta{Name: global.Name, Namespace: "operator"}}
	assert.NilError(t, rm.k8sClient.Create(t.Context(), global))
	assert.NilError(t, rm.k8sClient.Create(t.Context(), namespaced))
	_, err := liveReconcile(t, rm, sharedPluginName)
	assert.NilError(t, err)
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(global), global)))
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(namespaced), namespaced))
}

func TestLiveSharedMonitoringRouting(t *testing.T) {
	plugin := reconcileTestMonitoring(sharedPluginName)
	plugin.Finalizers = []string{finalizerName}
	plugin.Annotations = map[string]string{"user": "preserved"}
	rm := sharedReconcileTestManager(t, plugin)
	result, err := liveReconcile(t, rm, "missing-request")
	assert.NilError(t, err)
	assert.Assert(t, result.RequeueAfter > 0)
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: plugin.Name}, plugin))
	assert.Equal(t, plugin.Annotations["observability.openshift.io/api-support"], string(GeneralAvailability))
	assert.Equal(t, plugin.Annotations["user"], "preserved")
	assert.Assert(t, !controllerutil.ContainsFinalizer(plugin, finalizerName))
	assert.Assert(t, meta.IsStatusConditionFalse(plugin.Status.Conditions, string(uiv1alpha1.AvailableCondition)))
	assertSharedRegistration(t, rm, false)
	markSharedAvailable(t, rm)
	result, err = liveReconcile(t, rm, plugin.Name)
	assert.NilError(t, err)
	assert.Equal(t, result, ctrl.Result{})
	assertSharedRegistration(t, rm, true)
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: plugin.Name}, plugin))
	assert.Assert(t, meta.IsStatusConditionTrue(plugin.Status.Conditions, string(uiv1alpha1.AvailableCondition)))
	result, err = liveReconcile(t, rm, plugin.Name)
	assert.NilError(t, err)
	assert.Equal(t, result, ctrl.Result{})
}

func TestAllSignalsUseOneFrontend(t *testing.T) {
	plugins := []*uiv1alpha1.UIPlugin{
		reconcileTestMonitoring(uiv1alpha1.MonitoringPluginName),
		reconcileTestLogging(t, uiv1alpha1.LoggingPluginName),
		cleanupTestSignalPlugin(uiv1alpha1.DistributedTracingPluginName, uiv1alpha1.TypeDistributedTracing),
		cleanupTestSignalPlugin(uiv1alpha1.TroubleshootingPanelPluginName, uiv1alpha1.TypeTroubleshootingPanel),
	}
	rm := sharedReconcileTestManager(t, plugins...)
	for _, plugin := range plugins {
		_, err := liveReconcile(t, rm, plugin.Name)
		assert.NilError(t, err, "reconcile %s without a standalone image", plugin.Name)
	}
	// Verify before cutover, which would remove any mistakenly created standalone frontend.
	assertSharedRegistration(t, rm, false)
	for _, plugin := range plugins[1:] {
		err := rm.apiReader.Get(t.Context(), client.ObjectKey{Namespace: "operator", Name: plugin.Name}, &appsv1.Deployment{})
		assert.Assert(t, apierrors.IsNotFound(err), "unexpected standalone Deployment for %s: %v", plugin.Name, err)
	}
	markSharedAvailable(t, rm)
	_, err := liveReconcile(t, rm, plugins[0].Name)
	assert.NilError(t, err, "publish shared frontend")
	frontends := &osv1.ConsolePluginList{}
	assert.NilError(t, rm.apiReader.List(t.Context(), frontends), "list published frontends")
	assert.Equal(t, len(frontends.Items), 1, "all four signals must share one ConsolePlugin")
	frontend := frontends.Items[0]
	assert.DeepEqual(t, consolePlugins(t, rm), []string{ConsoleNameForType(uiv1alpha1.TypeMonitoring)})
	assert.Equal(t, frontend.Spec.Backend.Service.Name, sharedPluginName, "shared Service")
	assert.Equal(t, len(frontend.OwnerReferences), len(plugins), "every signal owns the shared frontend")
}

func TestLiveSharedWithdrawalEvents(t *testing.T) {
	for _, mode := range []string{"disabled", "deleting", "absent"} {
		t.Run(mode, func(t *testing.T) {
			plugin := reconcileTestMonitoring(sharedPluginName)
			rm := sharedReconcileTestManager(t, plugin)
			installed := installSharedFrontend(t, rm)
			withdrawMonitoring(t, rm, mode)
			for range 2 {
				result, err := liveReconcile(t, rm, plugin.Name)
				assert.NilError(t, err)
				assert.Equal(t, result, ctrl.Result{})
				assertSharedRegistration(t, rm, false)
			}
			for _, object := range sharedFrontendObjects(*installed.State) {
				assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), object)), "%T %s", object, object.GetName())
			}
			err := rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(plugin), plugin)
			if mode == "disabled" {
				assert.NilError(t, err)
				assert.Assert(t, meta.IsStatusConditionFalse(plugin.Status.Conditions, string(uiv1alpha1.AvailableCondition)))
				assert.Assert(t, meta.IsStatusConditionTrue(plugin.Status.Conditions, string(uiv1alpha1.ReconciledCondition)))
			} else {
				assert.Assert(t, apierrors.IsNotFound(err))
			}
		})
	}
}

func TestLivePlacementConflictRetainsDeployment(t *testing.T) {
	monitoring := reconcileTestMonitoring(sharedPluginName)
	monitoring.Spec.Deployment = &uiv1alpha1.DeploymentConfig{NodeSelector: map[string]string{"node": "first"}}
	rm := sharedReconcileTestManager(t, monitoring)
	_, err := liveReconcile(t, rm, monitoring.Name)
	assert.NilError(t, err)
	markSharedAvailable(t, rm)
	_, err = liveReconcile(t, rm, monitoring.Name)
	assert.NilError(t, err)
	before, err := rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	tracing := sharedTestSignals(t)[2].Plugin
	tracing.UID = "tracing-uid"
	tracing.Spec.Deployment = &uiv1alpha1.DeploymentConfig{NodeSelector: map[string]string{"node": "second"}}
	assert.NilError(t, rm.k8sClient.Create(t.Context(), tracing))
	_, err = liveReconcile(t, rm, tracing.Name)
	assert.ErrorContains(t, err, "node")
	after, err := rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	assert.DeepEqual(t, after.Spec, before.Spec)
	assert.Equal(t, after.UID, before.UID)
	assert.DeepEqual(t, after.OwnerReferences, []metav1.OwnerReference{
		{APIVersion: uiv1alpha1.GroupVersion.String(), Kind: "UIPlugin", Name: tracing.Name, UID: tracing.UID},
		{APIVersion: uiv1alpha1.GroupVersion.String(), Kind: "UIPlugin", Name: monitoring.Name, UID: monitoring.UID},
	})
	wantAvailable := map[string]bool{monitoring.Name: true, tracing.Name: false}
	for _, plugin := range []*uiv1alpha1.UIPlugin{monitoring, tracing} {
		assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(plugin), plugin))
		assert.Assert(t, meta.IsStatusConditionTrue(plugin.Status.Conditions, string(uiv1alpha1.DegradedCondition)))
		assert.Equal(t, meta.IsStatusConditionTrue(plugin.Status.Conditions, string(uiv1alpha1.AvailableCondition)), wantAvailable[plugin.Name])
	}
}

func TestSharedRoutingOffPreservesConsoleRegistration(t *testing.T) {
	plugin := reconcileTestMonitoring(sharedPluginName)
	rm := sharedReconcileTestManager(t, plugin)
	installSharedFrontend(t, rm)
	rm.clusterVersion = "4.21.0"
	for _, name := range []string{"missing", plugin.Name} {
		_, err := liveReconcile(t, rm, name)
		if name == plugin.Name {
			assert.ErrorContains(t, err, "not supported", "reject an incompatible plugin")
			assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(plugin), plugin), "read unsupported plugin status")
			available := meta.FindStatusCondition(plugin.Status.Conditions, string(uiv1alpha1.AvailableCondition))
			assert.Assert(t, available != nil, "unsupported plugin must have an Available condition")
			assert.Equal(t, available.Reason, FailedToReconcileReason, "an unsupported plugin is not waiting on rollout")
		} else {
			assert.NilError(t, err, "ignore missing plugin on unsupported cluster")
		}
		assertSharedRegistration(t, rm, true)
		deployment := &appsv1.Deployment{}
		assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Namespace: "operator", Name: sharedPluginName}, deployment), "do not tear down an unsupported cluster's frontend")
	}
}

func TestLiveSharedDeletionKeepsRemainingOwnerRegistered(t *testing.T) {
	remaining := reconcileTestMonitoring(sharedPluginName)
	rm := sharedReconcileTestManager(t, remaining)
	_, err := liveReconcile(t, rm, remaining.Name)
	assert.NilError(t, err)
	markSharedAvailable(t, rm)
	_, err = liveReconcile(t, rm, remaining.Name)
	assert.NilError(t, err)
	deleting := cleanupTestSignalPlugin(uiv1alpha1.DistributedTracingPluginName, uiv1alpha1.TypeDistributedTracing)
	deleting.Finalizers = []string{finalizerName}
	assert.NilError(t, rm.k8sClient.Create(t.Context(), deleting))
	assert.NilError(t, rm.k8sClient.Delete(t.Context(), deleting))
	deployment, err := rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	deployment.OwnerReferences = append(deployment.OwnerReferences, metav1.OwnerReference{APIVersion: uiv1alpha1.GroupVersion.String(), Kind: "UIPlugin", Name: deleting.Name, UID: deleting.UID})
	assert.NilError(t, rm.k8sClient.Update(t.Context(), deployment))
	_, err = liveReconcile(t, rm, deleting.Name)
	assert.NilError(t, err)
	assertSharedRegistration(t, rm, true)
	deployment, err = rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	assert.Equal(t, len(deployment.OwnerReferences), 1)
	assert.Equal(t, deployment.OwnerReferences[0].UID, remaining.UID)
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(deleting), deleting)))
}

func TestLiveSharedDeletionReleasesLegacyFinalizerOnFailure(t *testing.T) {
	plugin := reconcileTestMonitoring(sharedPluginName)
	plugin.Finalizers = []string{finalizerName}
	now := metav1.Now()
	plugin.DeletionTimestamp = &now
	rm := sharedReconcileTestManager(t, plugin)
	foreign := &osv1.ConsolePlugin{ObjectMeta: metav1.ObjectMeta{Name: ConsoleNameForType(uiv1alpha1.TypeMonitoring)}}
	assert.NilError(t, rm.k8sClient.Create(t.Context(), foreign))
	_, err := liveReconcile(t, rm, plugin.Name)
	assert.ErrorContains(t, err, "ownership conflict")
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(plugin), plugin)))
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(foreign), foreign))
}
