package uiplugin

import (
	"os"
	"testing"

	"github.com/go-logr/logr"
	operatorv1 "github.com/openshift/api/operator/v1"
	persesv1alpha2 "github.com/rhobs/perses-operator/api/v1alpha2"
	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	extensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func sharedEnvtestManager(t *testing.T) resourceManager {
	t.Helper()
	if os.Getenv("COO_ENVTEST") != "1" {
		t.Skip("set COO_ENVTEST=1 to run the isolated API-server tests")
	}
	environment := sharedEnvtestEnvironment(t)
	config, err := environment.Start()
	t.Cleanup(func() { assert.NilError(t, environment.Stop()) })
	assert.NilError(t, err)
	scheme := sharedReconcileTestScheme(t)
	c, err := client.New(config, client.Options{Scheme: scheme})
	assert.NilError(t, err)
	assert.NilError(t, c.Create(t.Context(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "operator"}}))
	assert.NilError(t, c.Create(t.Context(), &operatorv1.Console{ObjectMeta: metav1.ObjectMeta{Name: "cluster"}, Spec: operatorv1.ConsoleSpec{Plugins: []string{"logging-view-plugin"}}}))
	return resourceManager{k8sClient: c, apiReader: c, scheme: scheme, logger: logr.Discard(), clusterVersion: "4.22.0",
		pluginConf: UIPluginsConfiguration{ResourcesNamespace: "operator", Images: map[string]string{"ui-monitoring": "image", "perses": "perses", "health-analyzer": "health"}}}
}

func sharedEnvtestEnvironment(t *testing.T) *envtest.Environment {
	t.Helper()
	assets := os.Getenv("KUBEBUILDER_ASSETS")
	version := os.Getenv("ENVTEST_K8S_VERSION")
	if version == "" {
		version = "1.37.0"
	}
	if assets == "" {
		var err error
		assets, err = envtest.SetupEnvtestDefaultBinaryAssetsDirectory()
		assert.NilError(t, err)
	}
	return &envtest.Environment{
		UseExistingCluster: ptr.To(false), BinaryAssetsDirectory: assets,
		DownloadBinaryAssets: os.Getenv("KUBEBUILDER_ASSETS") == "", DownloadBinaryAssetsVersion: version,
		CRDDirectoryPaths:     []string{"../../../deploy/crds/common/observability.openshift.io_uiplugins.yaml"},
		ErrorIfCRDPathMissing: true, CRDs: sharedEnvtestExternalCRDs(),
	}
}

// These fixtures permit native-resource lifecycle tests without OpenShift or
// backend operators. They deliberately do not emulate those APIs' admission.
func sharedEnvtestExternalCRDs() []*extensionsv1.CustomResourceDefinition {
	var definitions []*extensionsv1.CustomResourceDefinition
	for _, tt := range []struct {
		group, version, kind, plural string
		scope                        extensionsv1.ResourceScope
	}{
		{"console.openshift.io", "v1", "ConsolePlugin", "consoleplugins", extensionsv1.ClusterScoped},
		{"operator.openshift.io", "v1", "Console", "consoles", extensionsv1.ClusterScoped},
		{"monitoring.coreos.com", "v1", "ServiceMonitor", "servicemonitors", extensionsv1.NamespaceScoped},
		{"perses.dev", "v1alpha2", "Perses", "perses", extensionsv1.NamespaceScoped},
		{"perses.dev", "v1alpha2", "PersesDashboard", "persesdashboards", extensionsv1.NamespaceScoped},
		{"perses.dev", "v1alpha2", "PersesDatasource", "persesdatasources", extensionsv1.NamespaceScoped},
		{"perses.dev", "v1alpha2", "PersesGlobalDatasource", "persesglobaldatasources", extensionsv1.ClusterScoped},
	} {
		definitions = append(definitions, &extensionsv1.CustomResourceDefinition{
			ObjectMeta: metav1.ObjectMeta{Name: tt.plural + "." + tt.group},
			Spec: extensionsv1.CustomResourceDefinitionSpec{
				Group: tt.group, Scope: tt.scope, Names: extensionsv1.CustomResourceDefinitionNames{Kind: tt.kind, Plural: tt.plural},
				Versions: []extensionsv1.CustomResourceDefinitionVersion{{Name: tt.version, Served: true, Storage: true,
					Schema:       &extensionsv1.CustomResourceValidation{OpenAPIV3Schema: &extensionsv1.JSONSchemaProps{Type: "object", XPreserveUnknownFields: ptr.To(true)}},
					Subresources: &extensionsv1.CustomResourceSubresources{Status: &extensionsv1.CustomResourceSubresourceStatus{}},
				}},
			},
		})
	}
	return definitions
}

func seedSharedEnvtestLegacy(t *testing.T, rm resourceManager, plugin *uiv1alpha1.UIPlugin) (*appsv1.Deployment, *corev1.Service, *corev1.ConfigMap) {
	t.Helper()
	legacy := newDeployment(*getBasePluginInfo("operator", sharedPluginName, "legacy-image"), "operator", nil)
	legacy.Spec.Selector = &metav1.LabelSelector{MatchLabels: map[string]string{"legacy": "stable"}}
	legacy.Spec.Template.Labels = map[string]string{"legacy": "stable"}
	assert.NilError(t, controllerutil.SetControllerReference(plugin, legacy, rm.scheme))
	assert.NilError(t, rm.k8sClient.Create(t.Context(), legacy))
	service := newService(*getBasePluginInfo("operator", sharedPluginName, "legacy-image"), "operator")
	assert.NilError(t, controllerutil.SetControllerReference(plugin, service, rm.scheme))
	assert.NilError(t, rm.k8sClient.Create(t.Context(), service))
	config := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: sharedConfigMapName, Namespace: "operator"}}
	assert.NilError(t, controllerutil.SetControllerReference(plugin, config, rm.scheme))
	config.OwnerReferences = append(config.OwnerReferences, metav1.OwnerReference{APIVersion: uiv1alpha1.GroupVersion.String(), Kind: "UIPlugin", Name: "retired", UID: "retired"})
	assert.NilError(t, rm.k8sClient.Create(t.Context(), config))
	return legacy, service, config
}

func TestSharedControllerAPIServerTakeover(t *testing.T) {
	rm := sharedEnvtestManager(t)
	enableSharedSignalForTest(t, sharedSignalTypes...)
	plugin := reconcileTestMonitoring(sharedPluginName)
	plugin.UID = ""
	assert.NilError(t, rm.k8sClient.Create(t.Context(), plugin))
	legacy, service, config := seedSharedEnvtestLegacy(t, rm, plugin)
	clusterIP := service.Spec.ClusterIP
	assert.Assert(t, clusterIP != "")
	result, err := liveReconcile(t, rm, plugin.Name)
	assert.NilError(t, err)
	assert.Assert(t, result.RequeueAfter > 0)
	deployment, err := rm.getSharedDeployment(t.Context())
	assert.NilError(t, err)
	assert.Equal(t, deployment.UID, legacy.UID)
	assert.DeepEqual(t, deployment.Spec.Selector, legacy.Spec.Selector)
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(service), service))
	assert.Equal(t, service.Spec.ClusterIP, clusterIP)
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(config), config))
	assert.Equal(t, len(config.OwnerReferences), 1)
	assert.Equal(t, config.OwnerReferences[0].UID, plugin.UID)
	assert.Assert(t, metav1.GetControllerOf(config) == nil)
	assertSharedRegistration(t, rm, false)
	markSharedAvailable(t, rm)
	_, err = liveReconcile(t, rm, plugin.Name)
	assert.NilError(t, err)
	assertSharedRegistration(t, rm, true)
	assert.NilError(t, rm.k8sClient.Get(t.Context(), client.ObjectKeyFromObject(plugin), plugin))
	plugin.Spec.Monitoring = &uiv1alpha1.MonitoringConfig{}
	assert.NilError(t, rm.k8sClient.Update(t.Context(), plugin))
	_, err = liveReconcile(t, rm, plugin.Name)
	assert.NilError(t, err)
	assertSharedRegistration(t, rm, false)
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(legacy), &appsv1.Deployment{})))
}

func TestSharedControllerAPIServerRBAC(t *testing.T) {
	rm := sharedEnvtestManager(t)
	enableSharedSignalForTest(t, uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging, uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel)
	rm.pluginConf.Images["ui-distributed-tracing"] = "tracing-image"
	monitoring := reconcileTestMonitoring(sharedPluginName)
	tracing := sharedTestSignals(t)[2].Plugin
	for _, plugin := range []*uiv1alpha1.UIPlugin{monitoring, tracing} {
		plugin.UID = ""
		assert.NilError(t, rm.k8sClient.Create(t.Context(), plugin))
	}
	finishSharedTestRollout(t, rm, tracing.Name)
	role := &rbacv1.ClusterRole{}
	key := client.ObjectKey{Name: "distributed-tracing-cr"}
	assert.NilError(t, rm.apiReader.Get(t.Context(), key, role))
	assert.Equal(t, role.Labels[sharedFrontendRBACLabel], "operator")
	oldUID := role.UID
	assert.NilError(t, rm.k8sClient.Delete(t.Context(), tracing))
	_, err := liveReconcile(t, rm, tracing.Name)
	assert.NilError(t, err)
	assert.NilError(t, rm.apiReader.Get(t.Context(), key, role))
	markSharedAvailable(t, rm)
	_, err = liveReconcile(t, rm, tracing.Name)
	assert.NilError(t, err)
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), key, role)))
	tracing = sharedTestSignals(t)[2].Plugin
	assert.NilError(t, rm.k8sClient.Create(t.Context(), tracing))
	finishSharedTestRollout(t, rm, tracing.Name)
	assert.NilError(t, rm.apiReader.Get(t.Context(), key, role))
	assert.Assert(t, role.UID != oldUID)
	assert.NilError(t, rm.k8sClient.Delete(t.Context(), monitoring))
	assert.NilError(t, rm.k8sClient.Delete(t.Context(), tracing))
	_, err = liveReconcile(t, rm, tracing.Name)
	assert.NilError(t, err)
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), key, role)))
	binding := &rbacv1.ClusterRoleBinding{}
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKey{Name: "distributed-tracing-crb"}, binding)))
}

func TestSharedControllerAPIServerPerses(t *testing.T) {
	rm := sharedEnvtestManager(t)
	enableSharedSignalForTest(t, sharedSignalTypes...)
	plugin := reconcileTestMonitoring(sharedPluginName)
	plugin.UID = ""
	plugin.Spec.Monitoring.Perses = &uiv1alpha1.PersesReference{Enabled: true}
	assert.NilError(t, rm.k8sClient.Create(t.Context(), plugin))
	_, err := liveReconcile(t, rm, plugin.Name)
	assert.NilError(t, err)
	global := &persesv1alpha2.PersesGlobalDatasource{}
	globalKey := client.ObjectKey{Name: "global-thanos-querier-datasource"}
	assert.NilError(t, rm.apiReader.Get(t.Context(), globalKey, global))
	dashboards := &persesv1alpha2.PersesDashboardList{}
	assert.NilError(t, rm.apiReader.List(t.Context(), dashboards, client.InNamespace("operator")))
	assert.Assert(t, len(dashboards.Items) > 0)
	sentinel := &persesv1alpha2.PersesDatasource{ObjectMeta: metav1.ObjectMeta{Name: globalKey.Name, Namespace: "operator"}}
	assert.NilError(t, rm.k8sClient.Create(t.Context(), sentinel))
	assert.NilError(t, rm.k8sClient.Get(t.Context(), client.ObjectKeyFromObject(plugin), plugin))
	plugin.Spec.Monitoring.Perses.Enabled = false
	assert.NilError(t, rm.k8sClient.Update(t.Context(), plugin))
	_, err = liveReconcile(t, rm, plugin.Name)
	assert.NilError(t, err)
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), globalKey, global)))
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(sentinel), sentinel))
}
