package operator

import (
	"context"
	"crypto/tls"
	"fmt"
	"sync/atomic"
	"time"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/discovery"
	"k8s.io/utils/ptr"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"github.com/rhobs/observability-operator/pkg/controllers/util"
	"github.com/rhobs/observability-operator/pkg/reconciler"
)

const (
	authorizationName        = "authorize-cr-writes.observability.openshift.io"
	authorizationWebhookPath = "/authorize-cr-writes"
	webhookServiceName       = "observability-operator-authorization"
	serviceCASecretName      = webhookServiceName + "-tls"
	servingCertAnnotation    = "service.beta.openshift.io/serving-cert-secret-name"
	injectCAAnnotation       = "service.beta.openshift.io/inject-cabundle"
)

type crAdmission struct {
	client         client.Client
	discovery      discovery.ServerVersionInterfaceWithContext
	namespace      string
	probeNamespace string
	openShift      bool
	policy         bool // Set at bootstrap when the manager will watch the policy and binding.
	cancel         context.CancelFunc
	migrating      atomic.Bool
	cert           atomic.Pointer[tls.Certificate]
}

func (r *crAdmission) configureTLS(cfg *tls.Config) {
	cfg.GetCertificate = func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		cert := r.cert.Load()
		if cert == nil {
			return nil, fmt.Errorf("authorization webhook certificate is not ready")
		}
		return cert, nil
	}
}

func (r *crAdmission) setup(mgr ctrl.Manager) error {
	b := ctrl.NewControllerManagedBy(mgr).Named("cr-authorization").
		For(&admissionv1.ValidatingWebhookConfiguration{})
	if r.policy {
		// Bootstrap already verified enforcement. Register /readyz without
		// starting the webhook server or probing the API on every health check.
		if err := mgr.AddReadyzCheck("authorization-policy", healthz.Ping); err != nil {
			return err
		}
		// All three cluster-scoped objects have the same name.
		return b.Watches(&admissionv1.ValidatingAdmissionPolicy{}, &handler.EnqueueRequestForObject{}).
			Watches(&admissionv1.ValidatingAdmissionPolicyBinding{}, &handler.EnqueueRequestForObject{}).
			Complete(r)
	}

	authorizer, err := newCRWriteAuthorizer(mgr.GetClient())
	if err != nil {
		return fmt.Errorf("compile write authorization: %w", err)
	}
	server := mgr.GetWebhookServer()
	server.Register(authorizationWebhookPath, &admission.Webhook{Handler: authorizer})
	if err := mgr.AddReadyzCheck("authorization-webhook", server.StartedChecker()); err != nil {
		return err
	}

	enqueue := handler.EnqueueRequestsFromMapFunc(func(_ context.Context, obj client.Object) []ctrl.Request {
		if obj.GetNamespace() != r.namespace {
			return nil
		}
		switch obj.GetName() {
		case webhookServiceName, serviceCASecretName:
			return []ctrl.Request{{NamespacedName: client.ObjectKey{Name: authorizationName}}}
		}
		return nil
	})
	return b.Watches(&corev1.Service{}, enqueue).
		Watches(&corev1.Secret{}, enqueue).
		Complete(r)
}

func (r *crAdmission) Reconcile(ctx context.Context, _ ctrl.Request) (ctrl.Result, error) {
	// Deleting the webhook and Service can enqueue another request before the
	// manager finishes shutting down.
	if r.migrating.Load() {
		return ctrl.Result{}, nil
	}
	return r.reconcile(ctx, false)
}

func (r *crAdmission) reconcile(ctx context.Context, startup bool) (ctrl.Result, error) {
	deployment := &appsv1.Deployment{}
	if err := r.client.Get(ctx, client.ObjectKey{Namespace: r.namespace, Name: util.OpName}, deployment); err != nil {
		return ctrl.Result{}, err
	}
	if !deployment.DeletionTimestamp.IsZero() {
		if startup {
			return ctrl.Result{}, fmt.Errorf("operator deployment %s is being deleted", deployment.Name)
		}
		return ctrl.Result{}, nil
	}
	owner, err := installationOwner(ctx, r.client, deployment)
	if err != nil {
		return ctrl.Result{}, err
	}
	// Recheck the control plane while serving the legacy webhook to detect
	// upgrades. Once on the policy path, API errors must not reinstall a webhook.
	if !r.policy {
		usePolicy, err := r.usePolicy(ctx)
		if err != nil {
			return ctrl.Result{}, err
		}
		if !usePolicy {
			return r.reconcileWebhook(ctx, deployment, owner, startup)
		}
		if !startup && r.cancel == nil {
			return ctrl.Result{}, fmt.Errorf("cannot switch to policy admission without a manager restart")
		}
	}

	if err := r.applyPolicy(ctx, owner); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.verifyPolicyAndRetireWebhook(ctx, deployment); err != nil {
		return ctrl.Result{}, err
	}
	if startup {
		r.policy = true
	} else if !r.policy {
		// Keep serving until the API server no longer depends on the webhook.
		// Restart to install the policy watches without an HTTPS listener.
		ctrl.LoggerFrom(ctx).Info("Admission policy is enforcing; webhook retired, restarting")
		r.migrating.Store(true)
		r.cancel()
	}
	return ctrl.Result{}, nil
}

// Named server-side apply lets RBAC restrict writes to one resource name.
// The cluster-scoped owner is set explicitly; the updater uses the operator
// name only for the app.kubernetes.io/part-of label.
func (r *crAdmission) applyAdmissionResource(ctx context.Context, obj client.Object) error {
	return reconciler.NewUnmanagedUpdater(obj, &metav1.ObjectMeta{Name: util.OpName}).Reconcile(ctx, r.client, r.client.Scheme())
}

func (r *crAdmission) reconcileWebhook(ctx context.Context, deployment *appsv1.Deployment, owner metav1.OwnerReference, startup bool) (ctrl.Result, error) {
	svc := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Namespace: r.namespace, Name: webhookServiceName}}
	if _, err := controllerutil.CreateOrUpdate(ctx, r.client, svc, func() error {
		util.AddCommonLabels(svc, util.OpName)
		svc.Labels["app.kubernetes.io/name"] = util.OpName
		if svc.Annotations == nil {
			svc.Annotations = map[string]string{}
		}
		svc.Annotations[servingCertAnnotation] = serviceCASecretName
		svc.Spec.Selector = deployment.Spec.Selector.MatchLabels
		svc.Spec.Ports = []corev1.ServicePort{{
			Name: "https", Protocol: corev1.ProtocolTCP, Port: 443, TargetPort: intstr.FromInt32(9443),
		}}
		return controllerutil.SetControllerReference(deployment, svc, r.client.Scheme(), controllerutil.WithBlockOwnerDeletion(false))
	}); err != nil {
		return ctrl.Result{}, fmt.Errorf("reconcile authorization service: %w", err)
	}

	config := newWebhookConfiguration(r.namespace, owner)
	if startup {
		// The manager and its watches have not started yet. Wait for
		// service-ca to supply a trusted keypair before opening the listener.
		err := wait.PollUntilContextTimeout(ctx, time.Second, 30*time.Second, true, func(ctx context.Context) (bool, error) {
			return r.registerWebhook(ctx, config)
		})
		if err != nil {
			return ctrl.Result{}, fmt.Errorf("wait for service-ca serving certificate and CA bundle: %w", err)
		}
		return ctrl.Result{}, nil
	}

	ready, err := r.registerWebhook(ctx, config)
	if err != nil {
		return ctrl.Result{}, err
	}
	if !ready {
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	}
	// Detect a cluster upgrade even when the webhook resources don't change.
	return ctrl.Result{RequeueAfter: 10 * time.Minute}, nil
}

func protectedResources() []admissionv1.RuleWithOperations {
	rule := func(group string, resources ...string) admissionv1.RuleWithOperations {
		return admissionv1.RuleWithOperations{
			Operations: []admissionv1.OperationType{admissionv1.Create, admissionv1.Update, admissionv1.Delete},
			Rule: admissionv1.Rule{
				APIGroups: []string{group}, APIVersions: []string{"*"}, Resources: resources,
				Scope: ptr.To(admissionv1.NamespacedScope),
			},
		}
	}
	return []admissionv1.RuleWithOperations{
		rule("monitoring.rhobs", "monitoringstacks", "servicemonitors", "prometheuses", "prometheusagents", "alertmanagers", "thanosrulers"),
		rule("observability.openshift.io", "observabilityinstallers"),
		rule("perses.dev", "perses", "persesdatasources", "persesdashboards"),
	}
}

func newWebhookConfiguration(namespace string, owner metav1.OwnerReference) *admissionv1.ValidatingWebhookConfiguration {
	return &admissionv1.ValidatingWebhookConfiguration{
		TypeMeta: metav1.TypeMeta{APIVersion: admissionv1.SchemeGroupVersion.String(), Kind: "ValidatingWebhookConfiguration"},
		ObjectMeta: metav1.ObjectMeta{
			Name:            authorizationName,
			OwnerReferences: []metav1.OwnerReference{owner},
			Annotations:     map[string]string{injectCAAnnotation: "true"},
		},
		Webhooks: []admissionv1.ValidatingWebhook{{
			Name: authorizationName, AdmissionReviewVersions: []string{"v1"},
			ClientConfig: admissionv1.WebhookClientConfig{Service: &admissionv1.ServiceReference{
				Namespace: namespace, Name: webhookServiceName, Path: ptr.To(authorizationWebhookPath), Port: ptr.To[int32](443),
			}},
			FailurePolicy: ptr.To(admissionv1.Fail), SideEffects: ptr.To(admissionv1.SideEffectClassNone),
			MatchPolicy:    ptr.To(admissionv1.Exact),
			TimeoutSeconds: ptr.To[int32](5),
			Rules:          protectedResources(),
		}},
	}
}
