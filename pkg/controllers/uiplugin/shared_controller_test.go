package uiplugin

import (
	"context"
	"errors"
	"slices"
	"testing"

	osv1 "github.com/openshift/api/console/v1"
	persesv1alpha2 "github.com/rhobs/perses-operator/api/v1alpha2"
	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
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

func TestLiveSharedErrorsDoNotStarveLegacy(t *testing.T) {
	disableSharedSignalForTest(t, uiv1alpha1.TypeDistributedTracing)
	for _, stage := range []string{"render", "list", "metadata", "runtime", "status"} {
		t.Run(stage, func(t *testing.T) {
			monitoring := reconcileTestMonitoring(sharedPluginName)
			tracing := sharedTestSignals(t)[2].Plugin
			tracing.UID = "tracing-uid"
			tracing.Spec.DistributedTracing = &uiv1alpha1.DistributedTracingConfig{Timeout: "60s"}
			tracing.Annotations = map[string]string{"observability.openshift.io/api-support": string(GeneralAvailability)}
			rm := sharedReconcileTestManager(t, monitoring, tracing)
			rm.pluginConf.Images["ui-distributed-tracing"] = "tracing-image"
			failure := errors.New("shared denied")
			if stage == "render" {
				// A missing image makes the shared contribution unresolvable.
				delete(rm.pluginConf.Images, "ui-monitoring")
			}
			rm.k8sClient = sharedControllerFailureClient(rm.k8sClient.(client.WithWatch), monitoring, stage, failure)
			if stage == "list" {
				rm.apiReader = rm.k8sClient
			}
			_, err := liveReconcile(t, rm, tracing.Name)
			assert.Assert(t, err != nil)
			if stage != "render" {
				assert.Assert(t, errors.Is(err, failure))
			}
			deployment := &appsv1.Deployment{}
			assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Namespace: "operator", Name: tracing.Name}, deployment))
			assert.Equal(t, deployment.Spec.Template.Spec.Containers[0].Image, "tracing-image")
			assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(tracing), tracing))
			assert.Assert(t, meta.IsStatusConditionTrue(tracing.Status.Conditions, string(uiv1alpha1.AvailableCondition)))
		})
	}
}

func sharedControllerFailureClient(c client.WithWatch, plugin *uiv1alpha1.UIPlugin, stage string, failure error) client.Client {
	return interceptor.NewClient(c, interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if _, ok := list.(*uiv1alpha1.UIPluginList); ok && stage == "list" {
				return failure
			}
			return c.List(ctx, list, opts...)
		},
		Patch: func(ctx context.Context, c client.WithWatch, object client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if object.GetName() == plugin.Name && stage == "metadata" {
				return failure
			}
			return c.Patch(ctx, object, patch, opts...)
		},
		Apply: func(ctx context.Context, c client.WithWatch, config runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
			object, err := recordedObject(config)
			if err != nil {
				return err
			}
			if object.GetKind() == "Deployment" && object.GetName() == sharedPluginName && stage == "runtime" {
				return failure
			}
			return c.Apply(ctx, config, opts...)
		},
		SubResourceUpdate: func(ctx context.Context, c client.Client, name string, object client.Object, opts ...client.SubResourceUpdateOption) error {
			if object.GetName() == plugin.Name && stage == "status" {
				return failure
			}
			return c.SubResource(name).Update(ctx, object, opts...)
		},
	})
}

func TestLiveLegacyErrorDoesNotStarveShared(t *testing.T) {
	disableSharedSignalForTest(t, uiv1alpha1.TypeDistributedTracing)
	monitoring := reconcileTestMonitoring(sharedPluginName)
	legacy := sharedTestSignals(t)[2].Plugin
	legacy.UID = "tracing-uid"
	legacy.Spec.DistributedTracing = &uiv1alpha1.DistributedTracingConfig{Timeout: "60s"}
	legacy.Annotations = map[string]string{"observability.openshift.io/api-support": string(GeneralAvailability)}
	rm := sharedReconcileTestManager(t, monitoring, legacy)
	delete(rm.pluginConf.Images, "ui-distributed-tracing")
	_, err := liveReconcile(t, rm, legacy.Name)
	assert.ErrorContains(t, err, "no image provided")
	deployment, err := rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	assert.Assert(t, deployment != nil)
	markSharedAvailable(t, rm)
	_, err = liveReconcile(t, rm, legacy.Name)
	assert.ErrorContains(t, err, "no image provided")
	assertSharedRegistration(t, rm, true)
}

func TestLivePlacementConflictRetainsDeployment(t *testing.T) {
	monitoring := reconcileTestMonitoring(sharedPluginName)
	monitoring.Spec.Deployment = &uiv1alpha1.DeploymentConfig{NodeSelector: map[string]string{"node": "first"}}
	rm := sharedReconcileTestManager(t, monitoring)
	rm.pluginConf.Images["ui-distributed-tracing"] = "tracing-image"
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

func TestLiveMonitoringUsesMatrixRouting(t *testing.T) {
	disableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring)
	plugin := reconcileTestMonitoring(sharedPluginName)
	plugin.Annotations = map[string]string{"observability.openshift.io/api-support": string(GeneralAvailability)}
	rm := sharedReconcileTestManager(t, plugin)
	_, err := liveReconcile(t, rm, plugin.Name)
	assert.NilError(t, err)
	deployment := &appsv1.Deployment{}
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Namespace: "operator", Name: plugin.Name}, deployment))
	assert.Equal(t, metav1.GetControllerOf(deployment).UID, plugin.UID)
}

func TestSharedRoutingOffPreservesConsoleRegistration(t *testing.T) {
	for _, mode := range []string{"all signals off", "no match for cluster version"} {
		t.Run(mode, func(t *testing.T) {
			original := compatibilityMatrix
			compatibilityMatrix = slices.Clone(original)
			t.Cleanup(func() { compatibilityMatrix = original })
			for i := range compatibilityMatrix {
				if mode == "all signals off" {
					compatibilityMatrix[i].SharedDeployment = false
				} else {
					compatibilityMatrix[i].MinClusterVersion = "v4.24"
				}
			}
			rm := sharedReconcileTestManager(t)
			assert.NilError(t, rm.registerPluginWithConsole(t.Context(), getBasePluginInfo("operator", sharedPluginName, "")))
			_, err := liveReconcile(t, rm, "missing")
			assert.NilError(t, err)
			assertSharedRegistration(t, rm, true)
		})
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
