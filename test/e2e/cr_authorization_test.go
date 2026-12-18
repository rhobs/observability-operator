package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"gotest.tools/v3/assert"
	admissionv1 "k8s.io/api/admissionregistration/v1"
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
	"sigs.k8s.io/controller-runtime/pkg/client"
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

			// On OpenShift, even a disabled installer reconciles shared tracing
			// components. Test PATCH and DELETE on the tracing suite's real installer.
			if tc.kind == "ObservabilityInstaller" && f.IsOpenshiftCluster {
				return
			}
			assert.NilError(t, writer.Create(t.Context(), obj))
			f.CleanUp(t, func() { f.K8sClient.Delete(context.Background(), obj) })
			checkCRPatchAndDelete(t, writer, role, tc.resource, obj)
		})
	}
}

func newCRWriter(t *testing.T, namespace, name, group, resource string) (client.Client, *rbacv1.Role) {
	t.Helper()
	ctx := t.Context()
	cfg := rest.CopyConfig(f.Config)
	cfg.Impersonate = rest.ImpersonationConfig{UserName: "coo-test-" + name, Groups: []string{"system:authenticated"}}
	writer, err := client.New(cfg, client.Options{Scheme: f.K8sClient.Scheme(), Mapper: f.K8sClient.RESTMapper()})
	assert.NilError(t, err)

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
	binding := &rbacv1.RoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: name},
		Subjects:   []rbacv1.Subject{{Kind: "User", APIGroup: rbacv1.GroupName, Name: cfg.Impersonate.UserName}},
	}
	for _, obj := range []client.Object{role, binding} {
		assert.NilError(t, f.K8sClient.Create(ctx, obj))
		f.CleanUp(t, func() { f.K8sClient.Delete(context.Background(), obj) })
	}

	return writer, role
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
		return writer.Delete(ctx, obj, client.DryRunAll)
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
