package uiplugin

import (
	"fmt"
	"slices"
	"testing"

	osv1 "github.com/openshift/api/console/v1"
	operatorv1 "github.com/openshift/api/operator/v1"
	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

// release16Objects is what COO 1.6 reconciles for one UIPlugin CR, transcribed
// from upstream/release-1.6 (157fd241): pluginComponentReconcilers and the
// per-type create*PluginInfo builders. The objects are written out, not rendered
// by the current code, so the cutover is tested against what the previous
// release leaves behind. Health analyzer and Perses backends are omitted: the
// cutover does not touch them.
type release16Objects struct {
	// frontend is the per-CR plugin workload and its registration.
	frontend []client.Object
	// rbac is contributor RBAC bound to the per-CR service account.
	rbac []client.Object
	// backend is Korrel8r (TroubleshootingPanel) and the Logging tenant roles.
	backend []client.Object
}

var release16ConsoleNames = map[uiv1alpha1.UIPluginType]string{
	uiv1alpha1.TypeMonitoring:           "monitoring-console-plugin",
	uiv1alpha1.TypeLogging:              "logging-view-plugin",
	uiv1alpha1.TypeDistributedTracing:   "distributed-tracing-console-plugin",
	uiv1alpha1.TypeTroubleshootingPanel: "troubleshooting-panel-console-plugin",
}

func release16Fixture(plugin *uiv1alpha1.UIPlugin) release16Objects {
	const namespace = "operator"
	name := plugin.Name
	serviceAccount := name + "-sa"
	meta := func(name, namespace string) metav1.ObjectMeta {
		return metav1.ObjectMeta{Name: name, Namespace: namespace}
	}
	// Deployment selectors are immutable, so adoption depends on the 1.6 labels.
	deployment := func(name string) *appsv1.Deployment {
		labels := map[string]string{
			"app.kubernetes.io/instance":   name,
			"app.kubernetes.io/part-of":    "UIPlugin",
			"app.kubernetes.io/managed-by": "observability-operator",
		}
		objectMeta := meta(name, namespace)
		objectMeta.Labels = labels
		return &appsv1.Deployment{ObjectMeta: objectMeta, Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{MatchLabels: labels},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec:       corev1.PodSpec{ServiceAccountName: serviceAccount},
			},
		}}
	}
	subjects := []rbacv1.Subject{{Kind: "ServiceAccount", Name: serviceAccount, Namespace: namespace}}
	binding := func(name, role string) *rbacv1.ClusterRoleBinding {
		return &rbacv1.ClusterRoleBinding{ObjectMeta: meta(name, ""), Subjects: subjects,
			RoleRef: rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: role}}
	}

	objects := release16Objects{frontend: []client.Object{
		deployment(name),
		&corev1.Service{ObjectMeta: meta(name, namespace)},
		&corev1.ServiceAccount{ObjectMeta: meta(serviceAccount, namespace)},
		&networkingv1.NetworkPolicy{ObjectMeta: meta(name+"-network-policy", namespace)},
		&osv1.ConsolePlugin{ObjectMeta: meta(release16ConsoleNames[plugin.Spec.Type], "")},
	}}
	// 1.6 Monitoring carries no plugin ConfigMap.
	if plugin.Spec.Type != uiv1alpha1.TypeMonitoring {
		objects.frontend = append(objects.frontend, &corev1.ConfigMap{ObjectMeta: meta(name, namespace)})
	}
	switch plugin.Spec.Type {
	case uiv1alpha1.TypeLogging:
		for _, tenant := range []string{"application", "infrastructure", "audit"} {
			objects.backend = append(objects.backend, &rbacv1.ClusterRole{ObjectMeta: meta(fmt.Sprintf("cluster-logging-%s-view", tenant), "")})
		}
	case uiv1alpha1.TypeDistributedTracing:
		objects.rbac = []client.Object{
			&rbacv1.ClusterRole{ObjectMeta: meta(name+"-cr", "")},
			binding(name+"-crb", name+"-cr"),
		}
	case uiv1alpha1.TypeTroubleshootingPanel:
		objects.rbac = []client.Object{
			&rbacv1.RoleBinding{ObjectMeta: meta("monitoring-alertmanager-view-rolebinding", "openshift-monitoring"), Subjects: subjects,
				RoleRef: rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: "monitoring-alertmanager-view"}},
			&rbacv1.ClusterRole{ObjectMeta: meta("korrel8r-view", "")},
			binding(name+"-cluster-monitoring-view", "cluster-monitoring-view"),
			binding(name+"-korrel8r", "korrel8r-view"),
		}
		objects.backend = []client.Object{
			deployment("korrel8r"),
			&corev1.Service{ObjectMeta: meta("korrel8r", namespace)},
			&corev1.ConfigMap{ObjectMeta: meta("korrel8r", namespace)},
			&networkingv1.NetworkPolicy{ObjectMeta: meta("korrel8r-network-policy", namespace)},
		}
	}
	return objects
}

func (o release16Objects) all() []client.Object {
	return slices.Concat(o.frontend, o.rbac, o.backend)
}

// release17SharedFrontend reports whether a 1.6 frontend object has the identity of
// a shared frontend object, which the cutover adopts instead of deleting.
func release17SharedFrontend(object client.Object) bool {
	switch object.(type) {
	case *appsv1.Deployment, *corev1.Service:
		return object.GetName() == "monitoring"
	case *corev1.ServiceAccount:
		return object.GetName() == "monitoring-sa"
	case *networkingv1.NetworkPolicy:
		return object.GetName() == "monitoring-network-policy"
	case *osv1.ConsolePlugin:
		return object.GetName() == "monitoring-console-plugin"
	}
	return false
}

// seedRelease16 creates the 1.6 objects controlled by their CR, with Available
// workloads and every per-type plugin registered, as a running 1.6 install has.
func seedRelease16(t *testing.T, rm resourceManager, plugins []*uiv1alpha1.UIPlugin) map[*uiv1alpha1.UIPlugin]release16Objects {
	t.Helper()
	fixtures := map[*uiv1alpha1.UIPlugin]release16Objects{}
	var registered []string
	for _, plugin := range plugins {
		fixture := release16Fixture(plugin)
		for _, object := range fixture.all() {
			assert.NilError(t, controllerutil.SetControllerReference(plugin, object, rm.scheme))
			assert.NilError(t, rm.k8sClient.Create(t.Context(), object))
			if deployment, ok := object.(*appsv1.Deployment); ok {
				deployment.Status = appsv1.DeploymentStatus{ObservedGeneration: deployment.Generation, Replicas: 1, ReadyReplicas: 1, UpdatedReplicas: 1, AvailableReplicas: 1,
					Conditions: []appsv1.DeploymentCondition{{Type: appsv1.DeploymentAvailable, Status: corev1.ConditionTrue}}}
				assert.NilError(t, rm.k8sClient.Status().Update(t.Context(), deployment))
			}
		}
		fixtures[plugin] = fixture
		registered = append(registered, release16ConsoleNames[plugin.Spec.Type])
	}
	console := &operatorv1.Console{}
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: "cluster"}, console))
	console.Spec.Plugins = registered
	assert.NilError(t, rm.k8sClient.Update(t.Context(), console))
	return fixtures
}

func release16Plugin(t *testing.T, name string, pluginType uiv1alpha1.UIPluginType) *uiv1alpha1.UIPlugin {
	t.Helper()
	switch pluginType {
	case uiv1alpha1.TypeMonitoring:
		return reconcileTestMonitoring(name)
	case uiv1alpha1.TypeLogging:
		return reconcileTestLogging(t, name)
	}
	return cleanupTestSignalPlugin(name, pluginType)
}

// An upgrade from COO 1.6 meets every signal's per-CR frontend. The legacy
// frontends keep serving until the shared Deployment is available, then each is
// deleted or adopted; RBAC is rebound to the shared service account, Korrel8r
// moves to it under the TroubleshootingPanel alone, and the Logging tenant roles
// stay controlled by their CR.
func TestRelease16UpgradeCutover(t *testing.T) {
	type crSpec struct {
		name       string
		pluginType uiv1alpha1.UIPluginType
	}
	monitoring := crSpec{uiv1alpha1.MonitoringPluginName, uiv1alpha1.TypeMonitoring}
	logging := crSpec{uiv1alpha1.LoggingPluginName, uiv1alpha1.TypeLogging}
	tracing := crSpec{uiv1alpha1.DistributedTracingPluginName, uiv1alpha1.TypeDistributedTracing}
	troubleshooting := crSpec{uiv1alpha1.TroubleshootingPanelPluginName, uiv1alpha1.TypeTroubleshootingPanel}
	for _, tc := range []struct {
		name string
		crs  []crSpec
	}{
		{"monitoring", []crSpec{monitoring}},
		{"logging", []crSpec{logging}},
		{"distributed tracing", []crSpec{tracing}},
		{"troubleshooting panel", []crSpec{troubleshooting}},
		{"all signals", []crSpec{monitoring, logging, tracing, troubleshooting}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plugins := make([]*uiv1alpha1.UIPlugin, 0, len(tc.crs))
			for _, cr := range tc.crs {
				plugins = append(plugins, release16Plugin(t, cr.name, cr.pluginType))
			}
			rm := sharedReconcileTestManager(t, plugins...)
			fixtures := seedRelease16(t, rm, plugins)
			uids := map[client.Object]types.UID{}
			for _, fixture := range fixtures {
				for _, object := range fixture.all() {
					uids[object] = object.GetUID()
				}
			}
			registered := consolePlugins(t, rm)

			_, err := liveReconcile(t, rm, plugins[0].Name)
			assert.NilError(t, err)
			// The legacy frontends keep serving until the shared rollout is available,
			// even where the shared Deployment adopted an Available 1.6 workload.
			for object, uid := range uids {
				live := object.DeepCopyObject().(client.Object)
				assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), live), "%T %s", object, object.GetName())
				assert.Equal(t, live.GetUID(), uid, "%T %s was recreated", object, object.GetName())
			}
			assert.DeepEqual(t, consolePlugins(t, rm), registered)

			markSharedAvailable(t, rm)
			_, err = liveReconcile(t, rm, plugins[0].Name)
			assert.NilError(t, err)
			assert.DeepEqual(t, consolePlugins(t, rm), []string{"monitoring-console-plugin"})
			console := &osv1.ConsolePlugin{}
			assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: "monitoring-console-plugin"}, console))
			assert.Equal(t, console.Spec.Backend.Service.Name, "monitoring")

			contributors := make([]types.UID, 0, len(plugins))
			for _, plugin := range plugins {
				contributors = append(contributors, plugin.UID)
			}
			for plugin, fixture := range fixtures {
				for _, object := range fixture.frontend {
					if release17SharedFrontend(object) {
						assertRelease16Adopted(t, rm, object, uids[object], contributors)
						continue
					}
					err := rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), object.DeepCopyObject().(client.Object))
					assert.Assert(t, apierrors.IsNotFound(err), "%T %s was left behind: %v", object, object.GetName(), err)
				}
				// Rebound RBAC is part of the shared frontend, owned by every contributor.
				for _, object := range fixture.rbac {
					live := assertRelease16Adopted(t, rm, object, uids[object], contributors)
					if subjects, _ := rbacSubjects(live); subjects != nil {
						assert.DeepEqual(t, subjects, []rbacv1.Subject{{Kind: "ServiceAccount", Name: "monitoring-sa", Namespace: "operator"}})
					}
				}
				for _, object := range fixture.backend {
					if plugin.Spec.Type == uiv1alpha1.TypeLogging {
						assertRelease16Controlled(t, rm, object, uids[object], plugin.UID)
						continue
					}
					live := assertRelease16Adopted(t, rm, object, uids[object], []types.UID{plugin.UID})
					if deployment, ok := live.(*appsv1.Deployment); ok {
						assert.Equal(t, deployment.Spec.Template.Spec.ServiceAccountName, "monitoring-sa")
					}
				}
			}
		})
	}
}

func TestRelease16WithdrawalDuringRollout(t *testing.T) {
	for _, mode := range []string{"deleting", "absent", "already collected", "foreign owner", "stale UID"} {
		t.Run(mode, func(t *testing.T) {
			monitoring := reconcileTestMonitoring(sharedPluginName)
			logging := reconcileTestLogging(t, uiv1alpha1.LoggingPluginName)
			tracing := release16Plugin(t, uiv1alpha1.DistributedTracingPluginName, uiv1alpha1.TypeDistributedTracing)
			rm := sharedReconcileTestManager(t, monitoring, logging, tracing)
			seedRelease16(t, rm, []*uiv1alpha1.UIPlugin{monitoring, logging, tracing})
			before := consolePlugins(t, rm)
			result, err := liveReconcile(t, rm, monitoring.Name)
			assert.NilError(t, err)
			assert.Assert(t, result.RequeueAfter > 0)
			assert.DeepEqual(t, consolePlugins(t, rm), before)

			assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(logging), logging))
			if mode == "deleting" || mode == "stale UID" {
				logging.Finalizers = []string{finalizerName}
				assert.NilError(t, rm.k8sClient.Update(t.Context(), logging))
			}
			assert.NilError(t, rm.k8sClient.Delete(t.Context(), logging))
			consoleName := release16ConsoleNames[uiv1alpha1.TypeLogging]
			legacy := &osv1.ConsolePlugin{}
			assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKey{Name: consoleName}, legacy))
			switch mode {
			case "already collected":
				assert.NilError(t, rm.k8sClient.Delete(t.Context(), legacy))
			case "foreign owner":
				legacy.OwnerReferences = nil
				assert.NilError(t, rm.k8sClient.Update(t.Context(), legacy))
			case "stale UID":
				legacy.OwnerReferences[0].UID = "previous-incarnation"
				assert.NilError(t, rm.k8sClient.Update(t.Context(), legacy))
			}

			result, err = liveReconcile(t, rm, logging.Name)
			assert.NilError(t, err)
			assert.Assert(t, result.RequeueAfter > 0)
			if mode != "foreign owner" && mode != "stale UID" {
				before = slices.DeleteFunc(before, func(name string) bool { return name == consoleName })
			}
			assert.DeepEqual(t, consolePlugins(t, rm), before)
			assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(logging), logging)))
		})
	}
}

// assertRelease16Adopted checks that the 1.6 object was kept in place and is now
// owned by exactly the given CRs as shared, non-controller owners.
func assertRelease16Adopted(t *testing.T, rm resourceManager, object client.Object, uid types.UID, owners []types.UID) client.Object {
	t.Helper()
	live := object.DeepCopyObject().(client.Object)
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), live), "%T %s", object, object.GetName())
	assert.Equal(t, live.GetUID(), uid, "%T %s was recreated instead of adopted", object, object.GetName())
	var got []types.UID
	for _, owner := range live.GetOwnerReferences() {
		assert.Assert(t, owner.Controller == nil || !*owner.Controller, "%T %s keeps controller owner %s", object, object.GetName(), owner.Name)
		got = append(got, owner.UID)
	}
	slices.Sort(got)
	owners = slices.Sorted(slices.Values(owners))
	assert.Assert(t, slices.Equal(got, owners), "%T %s: owners %v, want %v", object, object.GetName(), got, owners)
	return live
}

func assertRelease16Controlled(t *testing.T, rm resourceManager, object client.Object, uid types.UID, owner types.UID) {
	t.Helper()
	live := object.DeepCopyObject().(client.Object)
	assert.NilError(t, rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(object), live), "%T %s", object, object.GetName())
	assert.Equal(t, live.GetUID(), uid, "%T %s was recreated", object, object.GetName())
	controller := metav1.GetControllerOf(live)
	assert.Assert(t, controller != nil && controller.UID == owner, "%T %s: controller %v", object, object.GetName(), controller)
}
