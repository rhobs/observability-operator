package operator

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	configv1 "github.com/openshift/api/config/v1"
	"gotest.tools/v3/assert"
	admissionv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/version"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	stack "github.com/rhobs/observability-operator/pkg/apis/monitoring/v1alpha1"
)

type testServerVersion struct {
	gitVersion string
	err        error
}

func (v testServerVersion) ServerVersionWithContext(context.Context) (*version.Info, error) {
	return &version.Info{GitVersion: v.gitVersion}, v.err
}

type policyClient struct {
	client.Client
	probes            int
	applyErr          error
	probeErr          error
	mixedEnforcement  bool
	approvedNamespace string
}

func (c *policyClient) Apply(ctx context.Context, obj runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
	if c.applyErr != nil {
		u, err := applyConfigurationToUnstructured(obj)
		if err != nil {
			return err
		}
		if u.GetKind() == "ValidatingAdmissionPolicy" {
			return c.applyErr
		}
	}
	return c.Client.Apply(ctx, obj, opts...)
}

func (c *policyClient) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	if _, probe := obj.(*stack.MonitoringStack); !probe {
		return c.Client.Create(ctx, obj, opts...)
	}
	o := (&client.CreateOptions{}).ApplyOptions(opts)
	if len(o.DryRun) != 1 || o.DryRun[0] != metav1.DryRunAll {
		panic("admission probe must never persist a MonitoringStack")
	}
	c.probes++
	if c.probeErr != nil {
		return c.probeErr
	}
	if c.approvedNamespace != "" && obj.GetNamespace() != c.approvedNamespace {
		return apierrors.NewForbidden(schema.GroupResource{Group: "monitoring.rhobs", Resource: "monitoringstacks"}, obj.GetName(),
			errors.New("ValidatingAdmissionPolicy 'restrict-coo-workloads-access' denied request: unapproved namespace"))
	}
	const denial = "COO requires create permission on monitoringstacks.authorization.observability.openshift.io"
	message := "ValidatingAdmissionPolicy '" + authorizationName + "' with binding '" + authorizationName + "' denied request: " + denial
	if c.mixedEnforcement && c.probes%2 == 0 {
		message = "admission webhook \"" + authorizationName + "\" denied the request: " + denial
	}
	return apierrors.NewForbidden(schema.GroupResource{Group: "monitoring.rhobs", Resource: "monitoringstacks"}, obj.GetName(), errors.New(message))
}

func assertWebhookGone(t *testing.T, r *crAdmission) {
	t.Helper()
	ctx := t.Context()
	assert.Assert(t, apierrors.IsNotFound(r.client.Get(ctx, client.ObjectKey{Name: authorizationName}, &admissionv1.ValidatingWebhookConfiguration{})))
	assert.Assert(t, apierrors.IsNotFound(r.client.Get(ctx, client.ObjectKey{Name: webhookServiceName, Namespace: r.namespace}, &corev1.Service{})))
}

func TestAdmissionBackend(t *testing.T) {
	for _, tc := range []struct {
		name      string
		server    testServerVersion
		openShift bool
		wantErr   string
	}{
		{"Kubernetes at cutoff", testServerVersion{gitVersion: "v1.30.0"}, false, ""},
		{"OpenShift at cutoff", testServerVersion{gitVersion: "v1.30.0+abc123"}, true, ""},
		{"newer Kubernetes", testServerVersion{gitVersion: "v1.33.1"}, false, ""},
		{"older Kubernetes", testServerVersion{gitVersion: "v1.29.14"}, false, "requires Kubernetes 1.30"},
		{"unknown version", testServerVersion{gitVersion: "invalid"}, true, "parse Kubernetes server version"},
		{"version unavailable", testServerVersion{err: errors.New("unavailable")}, true, "get Kubernetes server version"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestRegistration(tc.openShift)
			r.discovery = tc.server
			c := &policyClient{Client: r.client}
			r.client = c
			_, err := r.reconcile(t.Context(), true)
			if tc.wantErr != "" {
				assert.ErrorContains(t, err, tc.wantErr)
				assert.Equal(t, c.probes, 0)
			} else {
				assert.NilError(t, err)
				assert.Assert(t, r.policy)
				assert.Equal(t, c.probes, 1)
			}
			assertWebhookGone(t, r)
		})
	}
}

func TestAdmissionPolicyFailureDoesNotInstallWebhook(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newTestRegistration(true)
		r.discovery = testServerVersion{gitVersion: "v1.31.4"}
		c := &policyClient{Client: r.client, applyErr: apierrors.NewServiceUnavailable("temporarily unavailable")}
		r.client = c
		_, err := r.reconcile(t.Context(), true)
		assert.Assert(t, apierrors.IsServiceUnavailable(err))
		assertWebhookGone(t, r)

		c.applyErr = nil
		c.probeErr = apierrors.NewServiceUnavailable("probe unavailable")
		_, err = r.reconcile(t.Context(), true)
		assert.ErrorContains(t, err, "waiting for COO policy denial")
		assert.ErrorIs(t, err, c.probeErr)
		assertWebhookGone(t, r)
	})
}

func TestAdmissionPolicyProbeNamespace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newTestRegistration(true)
		r.discovery = testServerVersion{gitVersion: "v1.30.0"}
		r.client = &policyClient{Client: r.client, approvedNamespace: "observability"}
		_, err := r.reconcile(t.Context(), true)
		assert.ErrorContains(t, err, "restrict-coo-workloads-access")
		assert.ErrorContains(t, err, r.namespace)
		assertWebhookGone(t, r)

		r.probeNamespace = "observability"
		_, err = r.reconcile(t.Context(), true)
		assert.NilError(t, err)
		assert.Assert(t, r.policy)
	})
}

func TestAdmissionPolicyMigration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		r := newTestRegistration(true)
		c := &policyClient{Client: r.client, mixedEnforcement: true}
		r.client = c
		restart := false
		r.cancel = func() {
			assertWebhookGone(t, r)
			restart = true
		}
		startTestWebhook(t, r)
		key := client.ObjectKey{Name: authorizationName}
		hook := &admissionv1.ValidatingWebhookConfiguration{}
		policy := &admissionv1.ValidatingAdmissionPolicy{}
		binding := &admissionv1.ValidatingAdmissionPolicyBinding{}
		assert.Assert(t, apierrors.IsNotFound(c.Get(ctx, key, policy)))
		assert.Equal(t, c.probes, 0)

		r.discovery = testServerVersion{err: apierrors.NewServiceUnavailable("version unavailable")}
		_, err := r.Reconcile(ctx, ctrl.Request{})
		assert.Assert(t, apierrors.IsServiceUnavailable(err))
		assert.Assert(t, !restart)
		assert.NilError(t, c.Get(ctx, key, hook))

		// /version already reaches a new API server. Other replicas still
		// need the webhook, including if COO restarts during the rollout.
		r.discovery = testServerVersion{gitVersion: "v1.30.0+abc123"}
		cv := &configv1.ClusterVersion{}
		assert.NilError(t, c.Get(ctx, client.ObjectKey{Name: "version"}, cv))
		cv.Status.Desired.Version = "4.17.1"
		cv.Status.History = []configv1.UpdateHistory{
			{State: configv1.PartialUpdate, Version: "4.17.1"},
			{State: configv1.CompletedUpdate, Version: "4.16.12"},
		}
		assert.NilError(t, c.Status().Update(ctx, cv))
		result, err := r.Reconcile(ctx, ctrl.Request{})
		assert.NilError(t, err)
		assert.Assert(t, result.RequeueAfter > 0 && !restart)
		duringUpgrade := &crAdmission{namespace: r.namespace, client: c, discovery: r.discovery, openShift: true}
		_, err = duringUpgrade.reconcile(ctx, true)
		assert.NilError(t, err)
		assert.Assert(t, !duringUpgrade.policy && duringUpgrade.cert.Load() != nil)
		assert.Equal(t, c.probes, 0)
		assert.NilError(t, c.Get(ctx, key, hook))

		// The next update can already be in progress once 4.17 completed.
		// A single policy denial followed by a webhook denial is not enough.
		cv.Status.Desired.Version = "4.18.0"
		cv.Status.History = []configv1.UpdateHistory{
			{State: configv1.PartialUpdate, Version: "4.18.0"},
			{State: configv1.CompletedUpdate, Version: "4.17.1"},
		}
		assert.NilError(t, c.Status().Update(ctx, cv))
		_, err = r.Reconcile(ctx, ctrl.Request{})
		assert.ErrorContains(t, err, "waiting for COO policy denial")
		assert.ErrorContains(t, err, "admission webhook")
		assert.Assert(t, !restart)
		assert.NilError(t, c.Get(ctx, key, hook))

		c.mixedEnforcement = false
		// A successful DELETE can leave the webhook registered. In that
		// case the service and its listener must stay up until finalization.
		hook.Finalizers = []string{"example.org/wait"}
		assert.NilError(t, c.Update(ctx, hook))
		_, err = r.Reconcile(ctx, ctrl.Request{})
		assert.ErrorContains(t, err, "waiting for webhook configuration")
		assert.Assert(t, !restart)
		assert.NilError(t, c.Get(ctx, client.ObjectKey{Namespace: r.namespace, Name: webhookServiceName}, &corev1.Service{}))
		assert.NilError(t, c.Get(ctx, key, hook))
		assert.Assert(t, !hook.DeletionTimestamp.IsZero())
		hook.Finalizers = nil
		assert.NilError(t, c.Update(ctx, hook))

		_, err = r.Reconcile(ctx, ctrl.Request{})
		assert.NilError(t, err)
		assert.Assert(t, restart && r.migrating.Load())
		assert.NilError(t, c.Get(ctx, key, policy))
		assert.Equal(t, policy.Labels["app.kubernetes.io/part-of"], "observability-operator")
		assert.Equal(t, string(policy.OwnerReferences[0].UID), "binding")
		assert.Equal(t, *policy.Spec.FailurePolicy, admissionv1.Fail)
		assert.NilError(t, c.Get(ctx, key, binding))
		assert.DeepEqual(t, binding.Spec.ValidationActions, []admissionv1.ValidationAction{admissionv1.Deny})
		assert.Equal(t, binding.Spec.PolicyName, policy.Name)

		next := &crAdmission{namespace: r.namespace, client: c, discovery: r.discovery, openShift: true}
		// A queued deletion event hitting an older API server during an
		// upgrade must not recreate the webhook during shutdown.
		r.discovery = testServerVersion{gitVersion: "v1.29.12+abc123"}
		_, err = r.Reconcile(ctx, ctrl.Request{})
		assert.NilError(t, err)
		assertWebhookGone(t, r)

		probes := c.probes
		_, err = next.reconcile(ctx, true)
		assert.NilError(t, err)
		assert.Assert(t, next.policy)
		assert.Equal(t, c.probes, probes+1)
		next.discovery = testServerVersion{err: errors.New("unavailable")}
		assert.NilError(t, c.Delete(ctx, binding))
		_, err = next.Reconcile(ctx, ctrl.Request{})
		assert.NilError(t, err)
		assert.NilError(t, c.Get(ctx, key, binding))
		assertWebhookGone(t, next)
	})
}
