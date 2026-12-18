package operator

import (
	"context"
	"fmt"
	"strings"
	"time"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/version"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	stack "github.com/rhobs/observability-operator/pkg/apis/monitoring/v1alpha1"
	"github.com/rhobs/observability-operator/pkg/controllers/util"
)

func (r *crAdmission) usePolicy(ctx context.Context) (bool, error) {
	// The v1 policy APIs became stable in Kubernetes 1.30. Only older
	// OpenShift releases need the service-ca webhook.
	info, err := r.discovery.ServerVersionWithContext(ctx)
	if err != nil {
		return false, fmt.Errorf("get Kubernetes server version: %w", err)
	}
	v, err := version.ParseMajorMinor(info.GitVersion)
	if err != nil {
		return false, fmt.Errorf("parse Kubernetes server version: %w", err)
	}
	if v.AtLeast(version.MajorMinor(1, 30)) {
		return true, nil
	}
	if !r.openShift {
		return false, fmt.Errorf("CR write authorization requires Kubernetes 1.30 or later outside OpenShift, got %s", info.GitVersion)
	}
	return false, nil
}

func (r *crAdmission) applyPolicy(ctx context.Context, owner metav1.OwnerReference) error {
	constraints := &admissionv1.MatchResources{}
	for _, rule := range protectedResources() {
		constraints.ResourceRules = append(constraints.ResourceRules, admissionv1.NamedRuleWithOperations{RuleWithOperations: rule})
	}
	policy := &admissionv1.ValidatingAdmissionPolicy{
		TypeMeta: metav1.TypeMeta{APIVersion: admissionv1.SchemeGroupVersion.String(), Kind: "ValidatingAdmissionPolicy"},
		ObjectMeta: metav1.ObjectMeta{
			Name: authorizationName, OwnerReferences: []metav1.OwnerReference{owner},
		},
		Spec: admissionv1.ValidatingAdmissionPolicySpec{
			MatchConstraints: constraints,
			FailurePolicy:    ptr.To(admissionv1.Fail),
			Variables: []admissionv1.Variable{
				{Name: "verb", Expression: `request.operation == 'CREATE' ? 'create' : 'update'`},
				{
					Name: "decision",
					Expression: `authorizer.group('` + crAuthorizationGroup + `')
						.resource(request.resource.resource).namespace(request.namespace)
						.name(request.operation == 'UPDATE' ? request.name : '').check(variables.verb)`,
				},
			},
			Validations: []admissionv1.Validation{{
				Expression: `!variables.decision.errored() && variables.decision.allowed()`,
				Reason:     ptr.To(metav1.StatusReasonForbidden),
				Message:    "COO requires additional write permission",
				MessageExpression: `'COO requires ' + variables.verb + ' permission on ' + request.resource.resource +
					'.` + crAuthorizationGroup + ` in namespace "' + request.namespace + '"'`,
			}},
		},
	}
	binding := &admissionv1.ValidatingAdmissionPolicyBinding{
		TypeMeta: metav1.TypeMeta{APIVersion: admissionv1.SchemeGroupVersion.String(), Kind: "ValidatingAdmissionPolicyBinding"},
		ObjectMeta: metav1.ObjectMeta{
			Name: authorizationName, OwnerReferences: []metav1.OwnerReference{owner},
		},
		Spec: admissionv1.ValidatingAdmissionPolicyBindingSpec{
			PolicyName:        policy.Name,
			ValidationActions: []admissionv1.ValidationAction{admissionv1.Deny},
		},
	}
	for _, obj := range []client.Object{policy, binding} {
		if err := r.applyAdmissionResource(ctx, obj); err != nil {
			return err
		}
	}
	return nil
}

// The operator has create on the real MonitoringStack API but only update in
// the authorization group. A dry run must be denied specifically by our policy,
// not by normal RBAC, a customer policy, or our still-active legacy webhook.
func (r *crAdmission) verifyPolicy(ctx context.Context) error {
	const denial = "COO requires create permission on monitoringstacks." + crAuthorizationGroup
	var lastErr error
	err := wait.PollUntilContextTimeout(ctx, 500*time.Millisecond, 10*time.Second, true, func(ctx context.Context) (bool, error) {
		probe := &stack.MonitoringStack{
			ObjectMeta: metav1.ObjectMeta{Namespace: r.namespace, GenerateName: "coo-admission-check-"},
			Spec:       stack.MonitoringStackSpec{CreateClusterRoleBindings: stack.NoClusterRoleBindings},
		}
		lastErr = r.client.Create(ctx, probe, client.DryRunAll)
		return apierrors.IsForbidden(lastErr) && strings.Contains(lastErr.Error(), "ValidatingAdmissionPolicy '"+authorizationName+"'") &&
			strings.Contains(lastErr.Error(), denial), nil
	})
	if err != nil {
		if lastErr == nil {
			return fmt.Errorf("COO policy probe was admitted: %w", err)
		}
		return fmt.Errorf("waiting for COO policy denial: %w (last response: %w)", err, lastErr)
	}
	return nil
}

func (r *crAdmission) verifyPolicyAndRetireWebhook(ctx context.Context, deployment *appsv1.Deployment) error {
	hook := &admissionv1.ValidatingWebhookConfiguration{}
	key := client.ObjectKey{Name: authorizationName}
	err := r.client.Get(ctx, key, hook)
	if err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	registered := err == nil
	if registered && hook.Labels[util.ResourceLabel] != util.OpName {
		return fmt.Errorf("refusing to remove unmanaged webhook configuration %s", hook.Name)
	}
	// Require a policy-specific denial on startup and before every handoff,
	// but not on routine reconciliation of an already verified policy.
	if !r.policy || registered {
		if err := r.verifyPolicy(ctx); err != nil {
			return err
		}
	}
	if registered {
		if err := r.client.Delete(ctx, hook, client.Preconditions{UID: &hook.UID}); client.IgnoreNotFound(err) != nil {
			return err
		}
		// A successful DELETE can leave a finalizing registration in place.
		if err := r.client.Get(ctx, key, hook); err == nil {
			return fmt.Errorf("waiting for webhook configuration %s to be deleted", hook.Name)
		} else if !apierrors.IsNotFound(err) {
			return err
		}
	}
	// The serving Secret is owned by the Service.
	svc := &corev1.Service{}
	if err := r.client.Get(ctx, client.ObjectKey{Namespace: r.namespace, Name: webhookServiceName}, svc); err != nil {
		return client.IgnoreNotFound(err)
	}
	if metav1.IsControlledBy(svc, deployment) {
		return client.IgnoreNotFound(r.client.Delete(ctx, svc, client.Preconditions{UID: &svc.UID}))
	}
	return nil
}
