package operator

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	configv1 "github.com/openshift/api/config/v1"
	"gotest.tools/v3/assert"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/util/cert"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
)

// applyClient makes the fake client usable with the apply configuration that
// reconciler.Updater wraps around a client.Object. The fake client zeroes the
// apply configuration before unmarshalling the result into it, which clears
// the wrapped object and fails with "json: Unmarshal(nil)". Route applies
// through an unstructured apply configuration, which the fake client
// special-cases, then write the result back as the real client does.
type applyClient struct {
	client.Client
}

func (c applyClient) Apply(ctx context.Context, obj runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
	u, err := applyConfigurationToUnstructured(obj)
	if err != nil {
		return err
	}
	if err := c.Client.Apply(ctx, client.ApplyConfigurationFromUnstructured(u), opts...); err != nil {
		return err
	}
	applied, err := json.Marshal(u)
	if err != nil {
		return err
	}
	return json.Unmarshal(applied, obj)
}

func applyConfigurationToUnstructured(obj runtime.ApplyConfiguration) (*unstructured.Unstructured, error) {
	data, err := json.Marshal(obj)
	if err != nil {
		return nil, err
	}
	u := &unstructured.Unstructured{}
	if err := json.Unmarshal(data, u); err != nil {
		return nil, err
	}
	return u, nil
}

func newTestRegistration(openShift bool) *crAdmission {
	const ns = "coo-test"
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name: "observability-operator", Namespace: ns, UID: "deployment",
			Labels: map[string]string{"olm.owner": "coo.v1"},
		},
		Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "operator"}},
			Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{ServiceAccountName: "coo"}},
		},
	}
	binding := &rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{
			Name: "coo-rbac", UID: "binding", Labels: map[string]string{
				"olm.owner": "coo.v1", "olm.owner.namespace": ns, "olm.owner.kind": "ClusterServiceVersion",
			},
		},
		Subjects: []rbacv1.Subject{{Kind: "ServiceAccount", Namespace: ns, Name: "coo"}},
	}
	builder := fake.NewClientBuilder().WithScheme(NewOpenShiftScheme()).WithObjects(deployment, binding)
	if openShift {
		builder.WithStatusSubresource(&configv1.ClusterVersion{}).WithObjects(&configv1.ClusterVersion{
			ObjectMeta: metav1.ObjectMeta{Name: "version"},
			Status: configv1.ClusterVersionStatus{
				History: []configv1.UpdateHistory{{State: configv1.CompletedUpdate, Version: "4.17.0"}},
			},
		})
	}
	return &crAdmission{
		client:    applyClient{builder.Build()},
		discovery: testServerVersion{gitVersion: "v1.29.12+abc123"},
		namespace: ns, openShift: openShift,
	}
}

func TestWebhookTLSWithoutMetricsClientCertificate(t *testing.T) {
	metricsTLS := &tls.Config{ClientCAs: x509.NewCertPool()}
	var opts webhook.Options
	unsupported, err := configureOpenShiftTLS(configv1.TLSProfileSpec{
		MinTLSVersion: configv1.VersionTLS12,
		Ciphers:       []string{"TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256"},
	}, metricsTLS, &opts)
	assert.NilError(t, err)
	assert.Equal(t, len(unsupported), 0)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	server.TLS = &tls.Config{}
	for _, apply := range opts.TLSOpts {
		apply(server.TLS)
	}
	server.StartTLS()
	defer server.Close()

	// The client trusts the server certificate but has no certificate of its own.
	resp, err := server.Client().Get(server.URL)
	assert.NilError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, resp.StatusCode, http.StatusNoContent)
	assert.Equal(t, metricsTLS.MinVersion, uint16(tls.VersionTLS12))
	assert.DeepEqual(t, metricsTLS.CipherSuites, []uint16{tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256})
	assert.Equal(t, server.TLS.MinVersion, metricsTLS.MinVersion)
	assert.DeepEqual(t, server.TLS.CipherSuites, metricsTLS.CipherSuites)
	assert.Equal(t, server.TLS.ClientAuth, tls.NoClientCert)
	assert.Assert(t, server.TLS.ClientCAs == nil)
	assert.Equal(t, metricsTLS.ClientAuth, tls.RequireAndVerifyClientCert)
}

// Simulate service-ca issuing a keypair, then independently injecting the CA.
// The operator must not finish bootstrap before both events have occurred.
func startTestWebhook(t *testing.T, r *crAdmission) {
	t.Helper()
	ctx := t.Context()
	started := make(chan error, 1)
	go func() {
		_, err := r.reconcile(ctx, true)
		started <- err
	}()
	synctest.Wait()

	assert.Equal(t, len(started), 0)
	svc := &corev1.Service{}
	assert.NilError(t, r.client.Get(ctx, client.ObjectKey{Namespace: r.namespace, Name: webhookServiceName}, svc))
	assert.Equal(t, svc.Annotations[servingCertAnnotation], serviceCASecretName)
	assert.Equal(t, string(metav1.GetControllerOf(svc).UID), "deployment")
	hook := &admissionv1.ValidatingWebhookConfiguration{}
	key := client.ObjectKey{Name: authorizationName}
	assert.Assert(t, apierrors.IsNotFound(r.client.Get(ctx, key, hook)))

	secret, ca := testServingSecret(t, r)
	assert.NilError(t, r.client.Create(ctx, secret))
	time.Sleep(time.Second) // Advance the virtual clock to the next poll.
	synctest.Wait()
	assert.Equal(t, len(started), 0)
	assert.NilError(t, r.client.Get(ctx, key, hook))
	assert.Equal(t, hook.Annotations[injectCAAnnotation], "true")
	assert.Equal(t, string(hook.OwnerReferences[0].UID), "binding")
	assert.Equal(t, hook.Webhooks[0].ClientConfig.Service.Namespace, r.namespace)
	assert.Equal(t, *hook.Webhooks[0].FailurePolicy, admissionv1.Fail)
	assert.Equal(t, len(hook.Webhooks[0].ClientConfig.CABundle), 0)
	hook.Webhooks[0].ClientConfig.CABundle = ca
	assert.NilError(t, r.client.Update(ctx, hook, client.FieldOwner("service-ca")))
	assert.NilError(t, <-started)
	assert.Assert(t, !r.policy)
	assert.Assert(t, r.cert.Load() != nil)
}

func testServingSecret(t *testing.T, r *crAdmission) (*corev1.Secret, []byte) {
	t.Helper()
	chain, key, err := cert.GenerateSelfSignedCertKey(r.serviceDNSName(), nil, nil)
	assert.NilError(t, err)
	leaf, ca := pem.Decode(chain)
	assert.Assert(t, leaf != nil && len(ca) > 0)
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: serviceCASecretName, Namespace: r.namespace},
		Type:       corev1.SecretTypeTLS,
		Data:       map[string][]byte{corev1.TLSCertKey: pem.EncodeToMemory(leaf), corev1.TLSPrivateKeyKey: key},
	}, ca
}

func TestWebhookServiceCA(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		r := newTestRegistration(true)
		config := &tls.Config{MinVersion: tls.VersionTLS13}
		r.configureTLS(config)
		_, err := config.GetCertificate(nil)
		assert.ErrorContains(t, err, "not ready")
		startTestWebhook(t, r)
		previous, err := config.GetCertificate(nil)
		assert.NilError(t, err)

		// Keep serving the previous certificate until the API server trusts
		// the new one, even if the new Secret arrives first.
		secret, ca := testServingSecret(t, r)
		assert.NilError(t, r.client.Update(ctx, secret))
		_, err = r.Reconcile(ctx, ctrl.Request{})
		assert.ErrorContains(t, err, "unknown authority")
		current, err := config.GetCertificate(nil)
		assert.NilError(t, err)
		assert.Assert(t, previous == current)

		hook := &admissionv1.ValidatingWebhookConfiguration{}
		assert.NilError(t, r.client.Get(ctx, client.ObjectKey{Name: authorizationName}, hook))
		hook.Webhooks[0].ClientConfig.CABundle = ca
		assert.NilError(t, r.client.Update(ctx, hook, client.FieldOwner("service-ca")))
		result, err := r.Reconcile(ctx, ctrl.Request{})
		assert.NilError(t, err)
		assert.Assert(t, result.RequeueAfter > 0, "recheck for cluster upgrades")
		current, err = config.GetCertificate(nil)
		assert.NilError(t, err)
		expected, err := tls.X509KeyPair(secret.Data[corev1.TLSCertKey], secret.Data[corev1.TLSPrivateKeyKey])
		assert.NilError(t, err)
		assert.DeepEqual(t, current.Certificate, expected.Certificate)
		assert.Equal(t, config.MinVersion, uint16(tls.VersionTLS13))

		next := &crAdmission{namespace: r.namespace, client: r.client, discovery: r.discovery, openShift: true}
		_, err = next.reconcile(ctx, true)
		assert.NilError(t, err)
		assert.DeepEqual(t, next.cert.Load().Certificate, current.Certificate)
	})
}
