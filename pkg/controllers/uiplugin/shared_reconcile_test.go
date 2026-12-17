package uiplugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/go-logr/logr"
	osv1 "github.com/openshift/api/console/v1"
	operatorv1 "github.com/openshift/api/operator/v1"
	monv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	persesv1alpha2 "github.com/rhobs/perses-operator/api/v1alpha2"
	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubescheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func reconcileTestMonitoring(name string) *uiv1alpha1.UIPlugin {
	plugin := planTestMonitoring(name)
	plugin.Spec.Monitoring = pluginConfigACM.Spec.Monitoring.DeepCopy()
	return plugin
}

func reconcileTestLogging(t *testing.T, name string) *uiv1alpha1.UIPlugin {
	t.Helper()
	plugin := placementPlugin(name, nil)
	plugin.UID = types.UID(name + "-uid")
	plugin.Spec.Type = uiv1alpha1.TypeLogging
	plugin.Spec.Logging = &uiv1alpha1.LoggingConfig{LogsLimit: 25, Timeout: "30", Schema: "select"}
	return plugin
}

func sharedLoggingTestDynamicClient() dynamic.Interface {
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		lokiStackResource: "LokiStackList",
	})
}

func sharedReconcileTestScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{kubescheme.AddToScheme, uiv1alpha1.AddToScheme, osv1.AddToScheme, operatorv1.AddToScheme, monv1.AddToScheme, persesv1alpha2.AddToScheme} {
		assert.NilError(t, add(scheme))
	}
	return scheme
}

func sharedReconcileTestManager(t *testing.T, plugins ...*uiv1alpha1.UIPlugin) resourceManager {
	t.Helper()
	scheme := sharedReconcileTestScheme(t)
	objects := []client.Object{&operatorv1.Console{ObjectMeta: metav1.ObjectMeta{Name: "cluster"}, Spec: operatorv1.ConsoleSpec{Plugins: []string{"logging-view-plugin"}}}}
	for _, plugin := range plugins {
		objects = append(objects, plugin)
	}
	creates := 0
	c := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).WithGlobalResourceVersionCounter().
		WithStatusSubresource(&uiv1alpha1.UIPlugin{}, &appsv1.Deployment{}).WithInterceptorFuncs(interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if obj.GetUID() == "" {
				creates++
				obj.SetUID(types.UID(fmt.Sprintf("created-%d", creates)))
			}
			return c.Create(ctx, obj, opts...)
		},
		Apply: func(ctx context.Context, c client.WithWatch, config runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
			return applyWithDeploymentGeneration(ctx, c, config, opts...)
		},
	}).Build()
	return resourceManager{k8sClient: c, k8sDynamicClient: sharedLoggingTestDynamicClient(), apiReader: c, scheme: scheme, logger: logr.Discard(), clusterVersion: "4.22.0",
		pluginConf: UIPluginsConfiguration{ResourcesNamespace: "operator", Images: map[string]string{"ui-monitoring": "image", "ui-distributed-tracing": "tracing-image", "ui-troubleshooting-panel": "troubleshooting-image", "ui-logging": "logging-image", "korrel8r": "korrel8r-image", "perses": "perses", "health-analyzer": "health"}}}
}

// The fake API does not advance Deployment generation on spec changes. Retain
// real SSA behavior, but simulate that metadata so stale availability is tested.
func applyWithDeploymentGeneration(ctx context.Context, c client.WithWatch, config runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
	raw, err := json.Marshal(config)
	if err != nil {
		return err
	}
	object := &unstructured.Unstructured{}
	if err := json.Unmarshal(raw, object); err != nil {
		return err
	}
	before := &appsv1.Deployment{}
	if object.GetKind() == "Deployment" {
		if err := c.Get(ctx, client.ObjectKeyFromObject(object), before); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	// The fake zeroes custom wrappers; its built-in unstructured wrapper is safe.
	if err := c.Apply(ctx, client.ApplyConfigurationFromUnstructured(object), opts...); err != nil {
		return err
	}
	if object.GetKind() != "Deployment" {
		return nil
	}
	after := &appsv1.Deployment{}
	if err := c.Get(ctx, client.ObjectKeyFromObject(object), after); err != nil {
		return err
	}
	if !equality.Semantic.DeepEqual(before.Spec, after.Spec) {
		after.Generation = before.Generation + 1
		return c.Update(ctx, after)
	}
	return nil
}

func reconcileTestPlan(t *testing.T, rm resourceManager) (bool, error) {
	t.Helper()
	plan, err := rm.planSharedReconciliation(t.Context())
	assert.NilError(t, err)
	return rm.reconcileSharedPlan(t.Context(), plan)
}

func markSharedAvailable(t *testing.T, rm resourceManager) {
	t.Helper()
	deployment, err := rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	assert.Assert(t, deployment != nil)
	deployment.Status = appsv1.DeploymentStatus{ObservedGeneration: deployment.Generation, Replicas: 1, ReadyReplicas: 1, UpdatedReplicas: 1, AvailableReplicas: 1,
		Conditions: []appsv1.DeploymentCondition{{Type: appsv1.DeploymentAvailable, Status: corev1.ConditionTrue}}}
	assert.NilError(t, rm.k8sClient.Status().Update(t.Context(), deployment))
}

func TestSharedPublicationWaitsForDeployment(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	rm := sharedReconcileTestManager(t, reconcileTestMonitoring("custom-monitoring"))
	ready, err := reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	assert.Assert(t, !ready)
	consolePlugin := &osv1.ConsolePlugin{}
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKey{Name: "monitoring-console-plugin"}, consolePlugin)))
	console := &operatorv1.Console{}
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: "cluster"}, console))
	assert.DeepEqual(t, console.Spec.Plugins, []string{"logging-view-plugin"})
	markSharedAvailable(t, rm)
	ready, err = reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	assert.Assert(t, ready)
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: "monitoring-console-plugin"}, consolePlugin))
	assert.Equal(t, consolePlugin.Spec.Backend.Service.Name, sharedPluginName)
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: "cluster"}, console))
	assert.DeepEqual(t, console.Spec.Plugins, []string{"logging-view-plugin", "monitoring-console-plugin"})
	ready, err = reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	assert.Assert(t, ready)
}

func TestRenamedMonitoringKeepsLegacyPublicationDuringRollout(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	plugin := reconcileTestMonitoring("custom-monitoring")
	rm := sharedReconcileTestManager(t, plugin)
	info := getBasePluginInfo("operator", plugin.Name, "legacy-image")
	legacy := newConsolePlugin(*info, "operator")
	assert.NilError(t, controllerutil.SetControllerReference(plugin, legacy, rm.scheme))
	assert.NilError(t, rm.k8sClient.Create(t.Context(), legacy))
	uid := legacy.UID
	ready, err := reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	assert.Assert(t, !ready)
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(legacy), legacy))
	assert.Equal(t, legacy.Spec.Backend.Service.Name, plugin.Name)
	markSharedAvailable(t, rm)
	ready, err = reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	assert.Assert(t, ready)
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(legacy), legacy))
	assert.Equal(t, legacy.UID, uid)
	assert.Equal(t, legacy.Spec.Backend.Service.Name, sharedPluginName)
	assert.Assert(t, metav1.GetControllerOf(legacy) == nil)
}

func TestSharedTakeoverPreservesSelectorsAndRejectsStaleAvailability(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	plugin := reconcileTestMonitoring(sharedPluginName)
	rm := sharedReconcileTestManager(t, plugin)
	live := newDeployment(*getBasePluginInfo("operator", sharedPluginName, "old-image"), "operator", nil)
	live.Spec.Selector = &metav1.LabelSelector{MatchLabels: map[string]string{"legacy": "stable"}}
	live.Spec.Template.Labels = map[string]string{"legacy": "stable", "app.kubernetes.io/part-of": "old-value"}
	live.Generation = 5
	live.Status = appsv1.DeploymentStatus{ObservedGeneration: 5, AvailableReplicas: 1, Conditions: []appsv1.DeploymentCondition{{Type: appsv1.DeploymentAvailable, Status: corev1.ConditionTrue}}}
	assert.NilError(t, controllerutil.SetControllerReference(plugin, live, rm.scheme))
	assert.NilError(t, rm.k8sClient.Create(t.Context(), live))
	original := live.DeepCopy()
	ready, err := reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	assert.Assert(t, !ready)
	deployment, err := rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	assert.DeepEqual(t, deployment.Spec.Selector, original.Spec.Selector)
	assert.Equal(t, deployment.Spec.Template.Labels["app.kubernetes.io/part-of"], "old-value")
	assert.Assert(t, deployment.Generation > deployment.Status.ObservedGeneration)
	service := &corev1.Service{}
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: sharedPluginName, Namespace: "operator"}, service))
	assert.DeepEqual(t, service.Spec.Selector, original.Spec.Template.Labels)
	policy := &networkingv1.NetworkPolicy{}
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: sharedPluginName + networkPolicyNameSuffix, Namespace: "operator"}, policy))
	assert.DeepEqual(t, policy.Spec.PodSelector, *original.Spec.Selector)
	ready, err = reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	assert.Assert(t, !ready)
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: sharedPluginName, Namespace: "operator"}, service))
	assert.DeepEqual(t, service.Spec.Selector, original.Spec.Template.Labels)
	markSharedAvailable(t, rm)
	ready, err = reconcileTestPlan(t, rm)
	assert.NilError(t, err)
	assert.Assert(t, ready)
}

func TestForeignSharedDeploymentBlocksFrontendWrites(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	plugin := reconcileTestMonitoring(sharedPluginName)
	rm := sharedReconcileTestManager(t, plugin)
	deployment := newDeployment(*getBasePluginInfo("operator", sharedPluginName, "foreign-image"), "operator", nil)
	assert.NilError(t, rm.k8sClient.Create(t.Context(), deployment))
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(deployment), deployment))
	ready, err := reconcileTestPlan(t, rm)
	assert.ErrorContains(t, err, "ownership conflict")
	assert.Assert(t, !ready)
	service := &corev1.Service{}
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKey{Name: sharedPluginName, Namespace: "operator"}, service)))
	current, err := rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	assert.DeepEqual(t, current.Spec, deployment.Spec)
}

func TestSharedBackendsKeepOwnAccountAndErrors(t *testing.T) {
	for _, failBackend := range []bool{false, true} {
		t.Run(fmt.Sprint(failBackend), func(t *testing.T) {
			plugin := reconcileTestMonitoring("custom-monitoring")
			plugin.Spec.Monitoring.ClusterHealthAnalyzer = &uiv1alpha1.ClusterHealthAnalyzerReference{Enabled: true}
			tracing := sharedTestSignals(t)[2]
			tracing.Plugin.UID = "tracing-uid"
			rm := sharedReconcileTestManager(t, plugin, tracing.Plugin)
			entry, err := lookupImageAndFeatures(plugin.Spec.Type, rm.clusterVersion)
			assert.NilError(t, err)
			info, err := rm.sharedPluginInfo(t.Context(), plugin, entry)
			assert.NilError(t, err)
			signals := []sharedSignal{{Plugin: plugin, Info: info}, tracing}
			state, errs := renderSharedState(signals, "operator", "image")
			assertNoErrors(t, errs)
			failure := errors.New("backend denied")
			if failBackend {
				rm.k8sClient = interceptor.NewClient(rm.k8sClient.(client.WithWatch), interceptor.Funcs{
					Apply: func(ctx context.Context, c client.WithWatch, config runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
						raw, err := json.Marshal(config)
						assert.NilError(t, err)
						object := &unstructured.Unstructured{}
						assert.NilError(t, json.Unmarshal(raw, object))
						if object.GetKind() == "Deployment" && object.GetName() == healthAnalyzerWorkloadName {
							return failure
						}
						return c.Apply(ctx, config, opts...)
					},
				})
			}
			ready, err := rm.reconcileSharedPlan(t.Context(), &sharedPlan{Signals: signals, State: state})
			assert.Assert(t, !ready)
			assert.Equal(t, errors.Is(err, failure), failBackend)
			account := &corev1.ServiceAccount{}
			assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: plugin.Name + serviceAccountSuffix, Namespace: "operator"}, account))
			assert.Equal(t, metav1.GetControllerOf(account).UID, plugin.UID)
			assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: sharedServiceAccountName, Namespace: "operator"}, account))
			assert.Assert(t, metav1.GetControllerOf(account) == nil)
			for _, name := range []string{plugin.Name, tracing.Plugin.Name} {
				current := &uiv1alpha1.UIPlugin{}
				assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: name}, current))
				degraded := meta.FindStatusCondition(current.Status.Conditions, string(uiv1alpha1.DegradedCondition))
				assert.Equal(t, degraded.Status == metav1.ConditionTrue, failBackend && name == plugin.Name)
			}
		})
	}
}

func TestSharedExecutionPreservesFrontendOnInvalidState(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	plugin := reconcileTestMonitoring("custom")
	rm := sharedReconcileTestManager(t, plugin)
	installSharedFrontend(t, rm)
	before, err := rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	assert.NilError(t, rm.k8sClient.Get(t.Context(), client.ObjectKeyFromObject(plugin), plugin))
	// A missing image makes the shared contribution unresolvable.
	delete(rm.pluginConf.Images, "ui-monitoring")
	ready, err := reconcileTestPlan(t, rm)
	assert.Assert(t, err != nil)
	assert.Assert(t, !ready)
	current, err := rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	assert.DeepEqual(t, current.Spec, before.Spec)
	assertSharedRegistration(t, rm, true)
}

func TestSharedStatusFailureDoesNotStarveOtherContributors(t *testing.T) {
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	a, b := reconcileTestMonitoring("a"), reconcileTestMonitoring("b")
	rm := sharedReconcileTestManager(t, a, b)
	failure := errors.New("status denied")
	var updated []string
	rm.k8sClient = interceptor.NewClient(rm.k8sClient.(client.WithWatch), interceptor.Funcs{
		SubResourceUpdate: func(ctx context.Context, c client.Client, name string, obj client.Object, opts ...client.SubResourceUpdateOption) error {
			updated = append(updated, obj.GetName())
			if obj.GetName() == "a" {
				return failure
			}
			return c.SubResource(name).Update(ctx, obj, opts...)
		},
	})
	ready, err := reconcileTestPlan(t, rm)
	assert.Assert(t, errors.Is(err, failure))
	assert.Assert(t, !ready)
	assert.DeepEqual(t, updated, []string{"a", "b"})
	current := &uiv1alpha1.UIPlugin{}
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: "b"}, current))
	assert.Equal(t, meta.FindStatusCondition(current.Status.Conditions, string(uiv1alpha1.DegradedCondition)).Status, metav1.ConditionTrue)
}
