package operator

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	configv1 "github.com/openshift/api/config/v1"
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
	if !v.AtLeast(version.MajorMinor(1, 30)) {
		if !r.openShift {
			return false, fmt.Errorf("CR write authorization requires Kubernetes 1.30 or later outside OpenShift, got %s", info.GitVersion)
		}
		return false, nil
	}
	if !r.openShift {
		return true, nil
	}

	// During a 4.16 -> 4.17 rollout, /version and the probe can both hit
	// an upgraded API server while others still rely on the webhook. History
	// is newest first; a later partial update doesn't undo a completed one.
	cv := &configv1.ClusterVersion{}
	if err := r.client.Get(ctx, client.ObjectKey{Name: "version"}, cv); err != nil {
		return false, fmt.Errorf("get OpenShift update history: %w", err)
	}
	for _, update := range cv.Status.History {
		if update.State != configv1.CompletedUpdate {
			continue
		}
		completed, err := version.ParseMajorMinor(update.Version)
		if err != nil {
			return false, fmt.Errorf("parse completed OpenShift version: %w", err)
		}
		return completed.AtLeast(version.MajorMinor(4, 17)), nil
	}
	return false, fmt.Errorf("OpenShift update history has no completed release")
}

func newAuthorizationPolicy(owner metav1.OwnerReference) *admissionv1.ValidatingAdmissionPolicy {
	constraints := &admissionv1.MatchResources{MatchPolicy: ptr.To(admissionv1.Exact)}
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
				{Name: "verb", Expression: `request.operation.lowerAscii()`},
				{
					// Collection deletes have no request name and require
					// namespace-wide delete permission, including any scopes.
					Name: "target",
					Expression: `authorizer.group('` + crAuthorizationGroup + `')
						.resource(request.resource.resource).namespace(request.namespace)
						.name(request.operation == 'CREATE' || !has(request.name) ? '' : request.name)`,
				},
			},
		},
	}
	// CEL variables are lazy: local writes need only the base authorization.
	require := func(subresource, condition string) {
		name := "decision" + subresource
		policy.Spec.Variables = append(policy.Spec.Variables, admissionv1.Variable{
			Name:       name,
			Expression: `variables.target.subresource('` + subresource + `').check(variables.verb)`,
		})
		expression := fmt.Sprintf("!variables.%[1]s.errored() && variables.%[1]s.allowed()", name)
		if condition != "" {
			// Use a conditional so a predicate error cannot be masked by an
			// affirmative authorization decision.
			expression = "(" + condition + ") ? (" + expression + ") : true"
		}
		message := `'COO requires ' + variables.verb + ' permission on ' + request.resource.resource +
			'` + permissionSuffix(subresource) + ` in namespace "' + request.namespace + '"'`
		if hints := permissionHints[subresource]; hints != nil {
			message += fmt.Sprintf(` + (variables.verb == 'create' ? %q : variables.verb == 'update' ? %q : %q)`,
				hints["create"], hints["update"], hints["delete"])
		}
		policy.Spec.Validations = append(policy.Spec.Validations, admissionv1.Validation{
			Expression:        expression,
			Reason:            ptr.To(metav1.StatusReasonForbidden),
			Message:           "COO requires additional write permission",
			MessageExpression: message,
		})
	}
	require("", "")
	policy.Spec.Validations = append(policy.Spec.Validations, admissionv1.Validation{
		Expression: `(request.operation == 'CREATE' || oldObject != null) && (request.operation == 'DELETE' || object != null)`,
		Reason:     ptr.To(metav1.StatusReasonForbidden),
		Message:    "COO requires the objects needed to determine write scope.",
	})
	for _, scope := range additionalWriteScopes {
		require(scope.subresource, scope.condition)
	}
	return policy
}

func (r *crAdmission) applyPolicy(ctx context.Context, owner metav1.OwnerReference) error {
	policy := newAuthorizationPolicy(owner)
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
func (r *crAdmission) verifyPolicy(ctx context.Context, retiringWebhook bool) error {
	const denial = "COO requires create permission on monitoringstacks." + crAuthorizationGroup
	namespace := cmp.Or(r.probeNamespace, r.namespace)
	var lastErr error
	var enforcingSince time.Time
	err := wait.PollUntilContextTimeout(ctx, 500*time.Millisecond, 10*time.Second, true, func(ctx context.Context) (bool, error) {
		probe := &stack.MonitoringStack{
			ObjectMeta: metav1.ObjectMeta{Namespace: namespace, GenerateName: "coo-admission-check-"},
			Spec:       stack.MonitoringStackSpec{CreateClusterRoleBindings: stack.NoClusterRoleBindings},
		}
		err := r.client.Create(ctx, probe, client.DryRunAll)
		if !apierrors.IsForbidden(err) || !strings.Contains(err.Error(), "ValidatingAdmissionPolicy '"+authorizationName+"'") ||
			!strings.Contains(err.Error(), denial) {
			lastErr = err
			if lastErr == nil {
				lastErr = fmt.Errorf("COO policy probe was admitted")
			}
			enforcingSince = time.Time{}
			return false, nil
		}
		if !retiringWebhook {
			return true, nil
		}
		// API servers refresh policy caches independently every second.
		// Keep the webhook for two refresh cycles of consistent denials.
		if enforcingSince.IsZero() {
			enforcingSince = time.Now()
		}
		return time.Since(enforcingSince) >= 2*time.Second, nil
	})
	if err != nil {
		if lastErr != nil {
			err = fmt.Errorf("%w (last unexpected response: %w)", err, lastErr)
		}
		return fmt.Errorf("waiting for COO policy denial in namespace %q: %w", namespace, err)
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
		if err := r.verifyPolicy(ctx, registered); err != nil {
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
