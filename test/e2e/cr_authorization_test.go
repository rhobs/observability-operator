package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	monv1 "github.com/rhobs/obo-prometheus-operator/pkg/apis/monitoring/v1"
	"gotest.tools/v3/assert"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/version"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/rest"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	stack "github.com/rhobs/observability-operator/pkg/apis/monitoring/v1alpha1"
)

const (
	authorizationGroup   = "authorization.observability.openshift.io"
	authorizationName    = "authorize-cr-writes.observability.openshift.io"
	authorizationService = "observability-operator-authorization"
)

// Both backends produce the same denials. Check that the installed bundle
// uses the intended one and has no leftover fail-closed webhook on upgrades.
func TestCRAdmissionBackend(t *testing.T) {
	ctx := t.Context()
	d, err := discovery.NewDiscoveryClientForConfig(f.Config)
	assert.NilError(t, err)
	info, err := d.ServerVersionWithContext(ctx)
	assert.NilError(t, err)
	v, err := version.ParseMajorMinor(info.GitVersion)
	assert.NilError(t, err)

	key := client.ObjectKey{Name: authorizationName}
	svcKey := client.ObjectKey{Namespace: f.OperatorNamespace, Name: authorizationService}
	hook := &admissionv1.ValidatingWebhookConfiguration{}
	svc := &corev1.Service{}
	if v.AtLeast(version.MajorMinor(1, 30)) {
		assert.NilError(t, f.K8sClient.Get(ctx, key, &admissionv1.ValidatingAdmissionPolicy{}))
		assert.NilError(t, f.K8sClient.Get(ctx, key, &admissionv1.ValidatingAdmissionPolicyBinding{}))
		assert.Assert(t, apierrors.IsNotFound(f.K8sClient.Get(ctx, key, hook)))
		assert.Assert(t, apierrors.IsNotFound(f.K8sClient.Get(ctx, svcKey, svc)))
		return
	}

	assert.Assert(t, f.IsOpenshiftCluster)
	assert.NilError(t, f.K8sClient.Get(ctx, svcKey, svc))
	assert.Equal(t, svc.Annotations["service.beta.openshift.io/serving-cert-secret-name"], authorizationService+"-tls")
	assert.NilError(t, f.K8sClient.Get(ctx, key, hook))
	assert.Equal(t, hook.Annotations["service.beta.openshift.io/inject-cabundle"], "true")
	assert.Equal(t, len(hook.Webhooks), 1)
	assert.Assert(t, len(hook.Webhooks[0].ClientConfig.CABundle) > 0)
}

func TestCRWriteAuthorization(t *testing.T) {
	// Keep the expected APIs independent of the operator's admission rules.
	// PersesDashboard's v1alpha1 spec is nested under config in v1alpha2.
	const dashboard = `{"duration":"1h","layouts":[],"panels":{}}`
	const datasource = `{"config":{"default":false,"plugin":{"kind":"PrometheusDatasource","spec":{}}}}`
	bundledEditors := map[string]string{
		"MonitoringStack":        "coo-monitoringstack-editor",
		"ServiceMonitor":         "coo-servicemonitor-editor",
		"ObservabilityInstaller": "coo-observabilityinstaller-editor",
		"PersesDashboard":        "persesdashboard-editor-role",
		"PersesDatasource":       "persesdatasource-editor-role",
	}
	for _, tc := range []struct {
		apiVersion, kind, resource, spec string
	}{
		{"monitoring.rhobs/v1alpha1", "MonitoringStack", "monitoringstacks",
			`{"createClusterRoleBindings":"NoClusterRoleBindings","prometheusConfig":{"replicas":0},"alertmanagerConfig":{"disabled":true}}`},
		{"monitoring.rhobs/v1", "ServiceMonitor", "servicemonitors",
			`{"selector":{"matchLabels":{"app":"coo-admission-test"}},"endpoints":[{"port":"metrics"}]}`},
		{"monitoring.rhobs/v1", "Prometheus", "prometheuses", `{"paused":true}`},
		{"monitoring.rhobs/v1alpha1", "PrometheusAgent", "prometheusagents", `{"paused":true}`},
		{"monitoring.rhobs/v1", "Alertmanager", "alertmanagers", `{"paused":true}`},
		{"monitoring.rhobs/v1", "ThanosRuler", "thanosrulers", `{"paused":true}`},
		{"observability.openshift.io/v1alpha1", "ObservabilityInstaller", "observabilityinstallers", `{}`},
		{"perses.dev/v1alpha1", "Perses", "perses", `{"replicas":0}`},
		{"perses.dev/v1alpha2", "Perses", "perses", `{"replicas":0}`},
		{"perses.dev/v1alpha1", "PersesDatasource", "persesdatasources", datasource},
		{"perses.dev/v1alpha2", "PersesDatasource", "persesdatasources", datasource},
		{"perses.dev/v1alpha1", "PersesDashboard", "persesdashboards", dashboard},
		{"perses.dev/v1alpha2", "PersesDashboard", "persesdashboards", `{"config":` + dashboard + `}`},
	} {
		t.Run(tc.kind+"/"+tc.apiVersion, func(t *testing.T) {
			obj := &unstructured.Unstructured{}
			assert.NilError(t, json.Unmarshal([]byte(`{"spec":`+tc.spec+`}`), &obj.Object))
			obj.SetAPIVersion(tc.apiVersion)
			obj.SetKind(tc.kind)
			obj.SetNamespace(e2eTestNamespace)
			gvk := obj.GroupVersionKind()
			obj.SetName("authz-" + tc.resource + "-" + gvk.Version)
			assertCRDExists(t, tc.resource+"."+gvk.Group)
			writer, role := newCRWriter(t, obj.GetNamespace(), obj.GetName(), gvk.Group, tc.resource)
			create := func(ctx context.Context) error {
				return writer.Create(ctx, obj.DeepCopy(), client.DryRunAll)
			}
			checkCRAdmission(t, create, crDenial("create", tc.resource))
			grantCRWrite(t, role, tc.resource, "create")
			checkCRAdmission(t, create, "")

			// Internal APIs use the administrator-managed Role above.
			var editor client.Client
			if name, ok := bundledEditors[tc.kind]; ok {
				editor = bindCOORole(t, name)
				checkCRAdmission(t, func(ctx context.Context) error {
					return editor.Create(ctx, obj.DeepCopy(), client.DryRunAll)
				}, "")
			}

			// On OpenShift, even a disabled installer reconciles shared tracing
			// components. Test PATCH and DELETE on the tracing suite's real installer.
			if tc.kind == "ObservabilityInstaller" && f.IsOpenshiftCluster {
				return
			}
			assert.NilError(t, writer.Create(t.Context(), obj))
			f.CleanUp(t, func() { f.K8sClient.Delete(context.Background(), obj) })
			checkCRPatchAndDelete(t, writer, role, tc.resource, obj)
			switch tc.kind {
			case "ServiceMonitor":
				checkServiceMonitorFiles(t, editor, obj)
			case "PersesDashboard", "PersesDatasource":
				// Existing dashboard and datasource bindings also retain edit and delete access.
				patch := client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"labels":{"edited":"true"}}}`))
				assert.NilError(t, editor.Patch(t.Context(), obj.DeepCopy(), patch, client.DryRunAll))
				assert.NilError(t, editor.Delete(t.Context(), obj.DeepCopy(), client.DryRunAll))
			}
		})
	}
}

func checkServiceMonitorFiles(t *testing.T, editor client.Client, obj *unstructured.Unstructured) {
	t.Helper()
	const fileScope = "servicemonitors/bearertokenfile"
	// An administrator grants file access separately in the monitor's namespace.
	fileRole := &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{GenerateName: "monitor-files-", Namespace: obj.GetNamespace()},
		Rules: []rbacv1.PolicyRule{{
			APIGroups: []string{authorizationGroup},
			Resources: []string{fileScope},
			Verbs:     []string{"create", "update"},
		}},
	}
	assert.NilError(t, f.K8sClient.Create(t.Context(), fileRole))
	f.CleanUp(t, func() { f.K8sClient.Delete(context.Background(), fileRole) })
	fileRef := rbacv1.RoleRef{Kind: "Role", Name: fileRole.Name}

	monitor := &unstructured.Unstructured{}
	assert.NilError(t, json.Unmarshal([]byte(`{"spec":{"selector":{},"endpoints":[{"port":"metrics","bearerTokenFile":"/file"}]}}`), &monitor.Object))
	monitor.SetGroupVersionKind(obj.GroupVersionKind())
	monitor.SetNamespace(obj.GetNamespace())
	monitor.SetName(obj.GetName() + "-file")
	create := func(writer client.Client, denial string) {
		t.Helper()
		checkCRAdmission(t, func(ctx context.Context) error {
			return writer.Create(ctx, monitor.DeepCopy(), client.DryRunAll)
		}, denial)
	}
	fileOnly := bindCRRoles(t, fileRole.Namespace, fileRef)
	assert.Assert(t, apierrors.IsForbidden(fileOnly.Create(t.Context(), monitor.DeepCopy(), client.DryRunAll)))
	trusted := bindCOORole(t, "coo-servicemonitor-editor", fileRef)
	create(editor, crDenial("create", fileScope))
	create(trusted, "")

	monitor.SetName(obj.GetName())
	data, err := json.Marshal(monitor)
	assert.NilError(t, err)
	patch := func(writer client.Client, denial string) {
		t.Helper()
		checkCRAdmission(t, func(ctx context.Context) error {
			return writer.Patch(ctx, obj.DeepCopy(), client.RawPatch(types.MergePatchType, data), client.DryRunAll)
		}, denial)
		checkCRAdmission(t, func(ctx context.Context) error {
			return writer.Patch(ctx, obj.DeepCopy(), client.RawPatch(types.ApplyPatchType, data),
				client.FieldOwner("monitor-editor"), client.ForceOwnership, client.DryRunAll)
		}, denial)
	}
	patch(editor, crDenial("update", fileScope))
	patch(trusted, "")

	// Selecting a different namespace and using a file are independent grants.
	monitor.SetName(obj.GetName() + "-cross")
	assert.NilError(t, unstructured.SetNestedStringSlice(monitor.Object, []string{"other"}, "spec", "namespaceSelector", "matchNames"))
	create(trusted, crDenial("create", "servicemonitors/crossnamespace"))
	create(bindCOORole(t, "coo-servicemonitor-cross-namespace-editor"), crDenial("create", fileScope))
	create(bindCOORole(t, "coo-servicemonitor-cross-namespace-editor", fileRef), "")
}

// Exercise the shipped roles rather than granting the virtual subresources
// directly. The same requests must work with the policy and fallback webhook.
func TestDelegatedStackScopes(t *testing.T) {
	local := bindCOORole(t, "coo-monitoringstack-editor")
	cross := bindCOORole(t, "coo-monitoringstack-cross-namespace-editor")
	global := bindCOORole(t, "coo-monitoringstack-clusterwide-editor")
	ms := newMonitoringStack(t, "delegated-stack")
	ms.Spec.PrometheusConfig = &stack.PrometheusConfig{Replicas: ptr.To[int32](0)}
	ms.Spec.AlertmanagerConfig.Disabled = true
	create := func(writer client.Client, denial string) {
		t.Helper()
		checkCRAdmission(t, func(ctx context.Context) error {
			return writer.Create(ctx, ms.DeepCopy(), client.DryRunAll)
		}, denial)
	}
	create(local, "")
	ms.Spec.NamespaceSelector = &metav1.LabelSelector{}
	ms.Spec.CreateClusterRoleBindings = stack.NoClusterRoleBindings
	create(local, crDenial("create", "monitoringstacks/crossnamespace"))
	create(cross, "")
	// An omitted binding policy defaults to CreateClusterRoleBindings.
	ms.Spec.CreateClusterRoleBindings = ""
	create(cross, crDenial("create", "monitoringstacks/clusterrolebindings"))
	create(global, "")

	// Persist only the selected-namespace fixture. Removing the selector
	// still requires permission to edit the old, cross-namespace stack.
	ms.Spec.CreateClusterRoleBindings = stack.NoClusterRoleBindings
	ms.Spec.NamespaceSelector.MatchLabels = map[string]string{"coo-test": ms.Name}
	assert.NilError(t, cross.Create(t.Context(), ms))
	assert.Assert(t, apierrors.IsForbidden(global.Delete(t.Context(), ms.DeepCopy(), client.DryRunAll)))
	patch := func(writer client.Client, data, denial string) {
		t.Helper()
		checkCRAdmission(t, func(ctx context.Context) error {
			return writer.Patch(ctx, ms.DeepCopy(), client.RawPatch(types.MergePatchType, []byte(data)), client.DryRunAll)
		}, denial)
	}
	patch(local, `{"spec":{"namespaceSelector":null}}`, crDenial("update", "monitoringstacks/crossnamespace"))
	patch(cross, `{"spec":{"namespaceSelector":null}}`, "")
	const promote = `{"spec":{"createClusterRoleBindings":"CreateClusterRoleBindings"}}`
	patch(cross, promote, crDenial("update", "monitoringstacks/clusterrolebindings"))
	patch(global, promote, "")
}

func TestDelegatedRoleBinding(t *testing.T) {
	// Model a project admin who has inherited every verb on the real CR,
	// but has no explicit COO grant. They may delegate reads, not writes.
	role := &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{Name: "project-admin", Namespace: e2eTestNamespace},
		Rules: []rbacv1.PolicyRule{
			{APIGroups: []string{"monitoring.rhobs"}, Resources: []string{"monitoringstacks"}, Verbs: []string{"*"}},
			{APIGroups: []string{rbacv1.GroupName}, Resources: []string{"rolebindings"}, Verbs: []string{"create"}},
		},
	}
	assert.NilError(t, f.K8sClient.Create(t.Context(), role))
	f.CleanUp(t, func() { f.K8sClient.Delete(context.Background(), role) })
	admin := bindCRRoles(t, role.Namespace, rbacv1.RoleRef{Kind: "Role", Name: role.Name})
	binding := &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: "delegate-stack", Namespace: role.Namespace},
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "coo-monitoringstack-viewer"},
		Subjects:   []rbacv1.Subject{{Kind: "User", APIGroup: rbacv1.GroupName, Name: "test-teammate"}},
	}
	checkCRAdmission(t, func(ctx context.Context) error {
		return admin.Create(ctx, binding.DeepCopy(), client.DryRunAll)
	}, "")
	binding.RoleRef.Name = "coo-monitoringstack-editor"
	err := admin.Create(t.Context(), binding, client.DryRunAll)
	assert.Assert(t, apierrors.IsForbidden(err))
	assert.ErrorContains(t, err, authorizationGroup)
}

func TestDelegatedStackCustomization(t *testing.T) {
	// The stack editor cannot write Prometheus CRs. COO must still be able
	// to create and finalize children inheriting the stack's namespace scope.
	stackEditor := bindCOORole(t, "coo-monitoringstack-cross-namespace-editor")
	ms := newMonitoringStack(t, "delegated-customization", msNamespaceSelector(map[string]string{"coo-test": "customize"}))
	ms.Spec.CreateClusterRoleBindings = stack.NoClusterRoleBindings
	ms.Spec.PrometheusConfig = &stack.PrometheusConfig{Replicas: ptr.To[int32](0)}
	ms.Spec.AlertmanagerConfig.Replicas = ptr.To[int32](0)
	checkCRAdmission(t, func(ctx context.Context) error {
		return stackEditor.Create(ctx, ms.DeepCopy(), client.DryRunAll)
	}, "")
	assert.NilError(t, stackEditor.Create(t.Context(), ms))
	prom := &monv1.Prometheus{}
	f.AssertResourceEventuallyExists(ms.Name, ms.Namespace, prom)(t)
	f.AssertResourceEventuallyExists(ms.Name, ms.Namespace, &monv1.Alertmanager{})(t)
	assert.Assert(t, prom.Spec.ServiceMonitorNamespaceSelector != nil)

	role := &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{Name: "customize-prometheus", Namespace: ms.Namespace},
		Rules: []rbacv1.PolicyRule{{
			APIGroups: []string{"monitoring.rhobs"}, Resources: []string{"prometheuses"},
			ResourceNames: []string{ms.Name}, Verbs: []string{"get", "patch"},
		}},
	}
	assert.NilError(t, f.K8sClient.Create(t.Context(), role))
	f.CleanUp(t, func() { f.K8sClient.Delete(context.Background(), role) })
	writer := bindCRRoles(t, role.Namespace, rbacv1.RoleRef{Kind: "Role", Name: role.Name})
	customize := func(ctx context.Context) error {
		data := fmt.Sprintf(`{"apiVersion":"monitoring.rhobs/v1","kind":"Prometheus","metadata":{"name":%q,"namespace":%q},"spec":{"enforcedSampleLimit":1000}}`, ms.Name, ms.Namespace)
		return writer.Patch(ctx, prom.DeepCopy(), client.RawPatch(types.ApplyPatchType, []byte(data)), client.FieldOwner("customize-prometheus"), client.DryRunAll)
	}
	grantCRWrite(t, role, "prometheuses", "update", ms.Name)
	checkCRAdmission(t, customize, crDenial("update", "prometheuses/crossnamespace"))
	grantCRWrite(t, role, "prometheuses/crossnamespace", "update", ms.Name)
	checkCRAdmission(t, customize, "")

	// COO deletes the selected-namespace Alertmanager directly when disabled.
	disable := client.RawPatch(types.MergePatchType, []byte(`{"spec":{"alertmanagerConfig":{"disabled":true}}}`))
	assert.NilError(t, stackEditor.Patch(t.Context(), ms.DeepCopy(), disable))
	assertResourceGone(t, ms.Name, ms.Namespace, &monv1.Alertmanager{}, time.Minute)

	// Deletion requires the old stack's scope. Its finalizer and garbage
	// collection of the remaining child run under separate identities.
	deleter, cleanup := newCRWriter(t, ms.Namespace, "cleanup-stack", "monitoring.rhobs", "monitoringstacks")
	remove := func(ctx context.Context) error {
		return deleter.Delete(ctx, ms.DeepCopy(), client.DryRunAll)
	}
	grantCRWrite(t, cleanup, "monitoringstacks", "delete", ms.Name)
	checkCRAdmission(t, remove, crDenial("delete", "monitoringstacks/crossnamespace"))
	grantCRWrite(t, cleanup, "monitoringstacks/crossnamespace", "delete", ms.Name)
	checkCRAdmission(t, remove, "")
	assert.NilError(t, deleter.Delete(t.Context(), ms))
	assertResourceGone(t, ms.Name, ms.Namespace, &stack.MonitoringStack{}, time.Minute)
	assertResourceGone(t, ms.Name, ms.Namespace, &monv1.Prometheus{}, time.Minute)
}

func TestDelegatedOperandScopes(t *testing.T) {
	for _, tc := range []struct {
		kind, version, resource, spec string
	}{
		{"Prometheus", "v1", "prometheuses", `{"ruleNamespaceSelector":{}}`},
		{"PrometheusAgent", "v1alpha1", "prometheusagents", `{"podMonitorNamespaceSelector":{}}`},
		{"Alertmanager", "v1", "alertmanagers", `{"alertmanagerConfigNamespaceSelector":{}}`},
		{"ThanosRuler", "v1", "thanosrulers", `{"ruleNamespaceSelector":{}}`},
		{"ServiceMonitor", "v1", "servicemonitors", `{"selector":{},"endpoints":[{"port":"metrics"}],"namespaceSelector":{"any":true}}`},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			obj := &unstructured.Unstructured{}
			assert.NilError(t, json.Unmarshal([]byte(`{"spec":`+tc.spec+`}`), &obj.Object))
			obj.SetAPIVersion("monitoring.rhobs/" + tc.version)
			obj.SetKind(tc.kind)
			obj.SetNamespace(e2eTestNamespace)
			obj.SetName("delegated-" + tc.resource)
			create := func(writer client.Client, denial string) {
				t.Helper()
				checkCRAdmission(t, func(ctx context.Context) error {
					return writer.Create(ctx, obj.DeepCopy(), client.DryRunAll)
				}, denial)
			}
			scope := tc.resource + "/crossnamespace"
			if tc.kind == "ServiceMonitor" {
				create(bindCOORole(t, "coo-servicemonitor-editor"), crDenial("create", scope))
				create(bindCOORole(t, "coo-servicemonitor-cross-namespace-editor"), "")
				return
			}
			writer, role := newCRWriter(t, obj.GetNamespace(), obj.GetName(), "monitoring.rhobs", tc.resource)
			grantCRWrite(t, role, tc.resource, "create")
			create(writer, crDenial("create", scope))
			grantCRWrite(t, role, scope, "create")
			create(writer, "")
		})
	}
}

func TestDelegatedThanosMonitor(t *testing.T) {
	ctx := t.Context()
	tq := newThanosQuerier(t, "delegated", map[string]string{"stack": "delegated"})
	assert.NilError(t, f.K8sClient.Create(ctx, tq))
	monitor := &monv1.ServiceMonitor{}
	f.AssertResourceEventuallyExists("thanos-querier-"+tq.Name, tq.Namespace, monitor)(t)

	// Change a COO-managed field and a user-owned selector together. On
	// reconcile COO must restore the port without dropping the selector.
	patch := client.RawPatch(types.MergePatchType, []byte(`{"spec":{"namespaceSelector":{"matchNames":["default"]},"endpoints":[{"port":"custom"}]}}`))
	local := bindCOORole(t, "coo-servicemonitor-editor")
	cross := bindCOORole(t, "coo-servicemonitor-cross-namespace-editor")
	checkCRAdmission(t, func(ctx context.Context) error {
		return local.Patch(ctx, monitor.DeepCopy(), patch, client.DryRunAll)
	}, crDenial("update", "servicemonitors/crossnamespace"))
	checkCRAdmission(t, func(ctx context.Context) error {
		return cross.Patch(ctx, monitor.DeepCopy(), patch)
	}, "")
	assert.NilError(t, f.K8sClient.Patch(ctx, tq, client.RawPatch(types.MergePatchType, []byte(`{"spec":{"replicaLabels":["replica"]}}`))))

	current := &monv1.ServiceMonitor{}
	var lastErr error
	err := wait.PollUntilContextTimeout(ctx, time.Second, time.Minute, true, func(ctx context.Context) (bool, error) {
		lastErr = f.K8sClient.Get(ctx, client.ObjectKeyFromObject(monitor), current)
		return lastErr == nil && len(current.Spec.Endpoints) == 1 && current.Spec.Endpoints[0].Port == "http", nil
	})
	assert.NilError(t, err, "waiting for COO to restore the monitor port; last error: %v", lastErr)
	assert.Equal(t, current.UID, monitor.UID)
	assert.DeepEqual(t, current.Spec.NamespaceSelector.MatchNames, []string{"default"})
}

func TestDelegatedStandalonePrometheus(t *testing.T) {
	promWriter, role := newCRWriter(t, e2eTestNamespace, "direct-prometheus", "monitoring.rhobs", "prometheuses")
	grantCRWrite(t, role, "prometheuses", "create")
	stackWriter := bindCOORole(t, "coo-monitoringstack-editor")
	prom := newPrometheus(ownedResourceLabels)
	prom.Name = "delegated-prometheus"
	prom.Spec.Replicas = ptr.To[int32](0)
	prom.Spec.ServiceMonitorSelector = &metav1.LabelSelector{}
	ms := &stack.MonitoringStack{ObjectMeta: metav1.ObjectMeta{Namespace: e2eTestNamespace, Name: prom.Name}}
	checkCRAdmission(t, func(ctx context.Context) error {
		return promWriter.Create(ctx, prom.DeepCopy(), client.DryRunAll)
	}, "")
	checkCRAdmission(t, func(ctx context.Context) error {
		return stackWriter.Create(ctx, ms.DeepCopy(), client.DryRunAll)
	}, "")
	denied := func(writer client.Client, obj client.Object) {
		t.Helper()
		err := writer.Create(t.Context(), obj, client.DryRunAll)
		assert.Assert(t, apierrors.IsForbidden(err), "expected forbidden for %T, got %v", obj, err)
		assert.Assert(t, !strings.Contains(err.Error(), authorizationGroup), "expected denial before admission: %v", err)
	}
	denied(stackWriter, prom.DeepCopy())
	denied(promWriter, ms)
	denied(promWriter, &monv1.Alertmanager{ObjectMeta: ms.ObjectMeta})
	other := prom.DeepCopy()
	other.Namespace = "default"
	denied(promWriter, other)
	assert.NilError(t, promWriter.Create(t.Context(), prom))
	f.CleanUp(t, func() { f.K8sClient.Delete(context.Background(), prom) })
	f.AssertResourceEventuallyExists("prometheus-"+prom.Name, e2eTestNamespace, &appsv1.StatefulSet{})(t)
}

func newCRWriter(t *testing.T, namespace, name, group, resource string) (client.Client, *rbacv1.Role) {
	t.Helper()
	// Simulate the effective CR permissions without depending on cluster-wide
	// OLM aggregation being enabled on the test cluster.
	role := &rbacv1.Role{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Rules: []rbacv1.PolicyRule{{
			APIGroups: []string{group},
			Resources: []string{resource},
			Verbs:     []string{"create", "patch", "delete"},
		}},
	}
	assert.NilError(t, f.K8sClient.Create(t.Context(), role))
	f.CleanUp(t, func() { f.K8sClient.Delete(context.Background(), role) })
	return bindCRRoles(t, namespace, rbacv1.RoleRef{Kind: "Role", Name: name}), role
}

func bindCOORole(t *testing.T, name string, extra ...rbacv1.RoleRef) client.Client {
	t.Helper()
	refs := append([]rbacv1.RoleRef{{Kind: "ClusterRole", Name: name}}, extra...)
	return bindCRRoles(t, e2eTestNamespace, refs...)
}

func bindCRRoles(t *testing.T, namespace string, refs ...rbacv1.RoleRef) client.Client {
	t.Helper()
	var names []string
	for _, ref := range refs {
		names = append(names, ref.Name)
	}
	cfg := rest.CopyConfig(f.Config)
	cfg.Impersonate = rest.ImpersonationConfig{UserName: "coo-test-" + strings.Join(names, "+"), Groups: []string{"system:authenticated"}}
	writer, err := client.New(cfg, client.Options{Scheme: f.K8sClient.Scheme(), Mapper: f.K8sClient.RESTMapper()})
	assert.NilError(t, err)
	for _, ref := range refs {
		ref.APIGroup = rbacv1.GroupName
		binding := &rbacv1.RoleBinding{
			ObjectMeta: metav1.ObjectMeta{GenerateName: "coo-test-", Namespace: namespace},
			RoleRef:    ref,
			Subjects:   []rbacv1.Subject{{Kind: "User", APIGroup: rbacv1.GroupName, Name: cfg.Impersonate.UserName}},
		}
		assert.NilError(t, f.K8sClient.Create(t.Context(), binding))
		f.CleanUp(t, func() { f.K8sClient.Delete(context.Background(), binding) })
	}
	return writer
}

func grantCRWrite(t *testing.T, role *rbacv1.Role, resource, verb string, names ...string) {
	t.Helper()
	role.Rules = append(role.Rules, rbacv1.PolicyRule{
		APIGroups:     []string{authorizationGroup},
		Resources:     []string{resource},
		ResourceNames: names,
		Verbs:         []string{verb},
	})
	assert.NilError(t, f.K8sClient.Update(t.Context(), role))
}

func checkCRPatchAndDelete(t *testing.T, writer client.Client, role *rbacv1.Role, resource string, obj client.Object) {
	t.Helper()
	patch := func(ctx context.Context) error {
		p := client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"labels":{"updated":"true"}}}`))
		return writer.Patch(ctx, obj.DeepCopyObject().(client.Object), p, client.DryRunAll)
	}
	checkCRAdmission(t, patch, crDenial("update", resource))
	grantCRWrite(t, role, resource, "update", obj.GetName())
	checkCRAdmission(t, patch, "")

	remove := func(ctx context.Context) error {
		return writer.Delete(ctx, obj.DeepCopyObject().(client.Object), client.DryRunAll)
	}
	checkCRAdmission(t, remove, crDenial("delete", resource))
	grantCRWrite(t, role, resource, "delete", obj.GetName())
	checkCRAdmission(t, remove, "")
}

func crDenial(verb, resource string) string {
	return fmt.Sprintf("COO requires %s permission on %s.%s", verb, resource, authorizationGroup)
}

// Wait for RBAC propagation. An ordinary RBAC rejection or another policy's
// denial must never count as evidence that COO enforced admission.
func checkCRAdmission(t *testing.T, write func(context.Context) error, denial string) {
	t.Helper()
	var lastErr error
	err := wait.PollUntilContextTimeout(t.Context(), 500*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		lastErr = write(ctx)
		if apierrors.IsForbidden(lastErr) {
			return denial != "" && strings.Contains(lastErr.Error(), denial), nil
		}
		if lastErr == nil && denial != "" {
			return false, fmt.Errorf("write succeeded; expected denial: %s", denial)
		}
		return lastErr == nil, lastErr
	})
	assert.NilError(t, err, "expected denial %q (empty means allowed), last response: %v", denial, lastErr)
}
