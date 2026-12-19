package operator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/cel-go/cel"
	admissionv1 "k8s.io/api/admission/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	celconfig "k8s.io/apiserver/pkg/apis/cel"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

// Use a virtual API group so even wildcard verbs granted on the real CRs
// through OLM role aggregation cannot satisfy this additional check.
const crAuthorizationGroup = "authorization.observability.openshift.io"

type crWriteAuthorizer struct {
	client client.Writer
	scopes []compiledScope
}

type compiledScope struct {
	subresource string
	required    cel.Program
}

func newCRWriteAuthorizer(c client.Writer) (*crWriteAuthorizer, error) {
	env, err := cel.NewEnv(
		cel.Variable("request", cel.DynType),
		cel.Variable("object", cel.DynType),
		cel.Variable("oldObject", cel.DynType),
	)
	if err != nil {
		return nil, err
	}
	compile := func(condition string) (cel.Program, error) {
		ast, issues := env.Compile(condition)
		if issues.Err() != nil {
			return nil, issues.Err()
		}
		if !ast.OutputType().IsExactType(cel.BoolType) {
			return nil, errors.New("expected a boolean condition")
		}
		return env.Program(ast, cel.CostLimit(celconfig.PerCallLimit), cel.InterruptCheckFrequency(celconfig.CheckFrequency))
	}
	a := &crWriteAuthorizer{client: c}
	for _, scope := range additionalWriteScopes {
		program, err := compile(scope.condition)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", scope.subresource, err)
		}
		a.scopes = append(a.scopes, compiledScope{scope.subresource, program})
	}
	return a, nil
}

func permissionSuffix(subresource string) string {
	if subresource == "" {
		return "." + crAuthorizationGroup
	}
	return "/" + subresource + "." + crAuthorizationGroup
}

func (a *crWriteAuthorizer) Handle(ctx context.Context, req admission.Request) admission.Response {
	write := req.Operation == admissionv1.Create || req.Operation == admissionv1.Update || req.Operation == admissionv1.Delete
	if !write || req.Namespace == "" || req.UserInfo.Username == "" || req.Resource.Resource == "" ||
		req.SubResource != "" || (req.Operation == admissionv1.Update && req.Name == "") {
		return admission.Denied("expected a namespaced custom resource create, update or delete")
	}

	if response := a.check(ctx, req, ""); !response.Allowed {
		return response
	}
	// Mirror the API server's CEL input. Only the object specs contribute to
	// scope; never trust submitted metadata for the identity or namespace.
	input := map[string]any{
		"request": map[string]any{
			"namespace": req.Namespace,
			"resource": map[string]any{
				"group":    req.Resource.Group,
				"resource": req.Resource.Resource,
			},
		},
		"object":    nil,
		"oldObject": nil,
	}
	if req.Operation != admissionv1.Delete {
		var obj map[string]any
		if err := json.Unmarshal(req.Object.Raw, &obj); err != nil || obj == nil {
			return admission.Denied("expected a custom resource object")
		}
		input["object"] = obj
	}
	if req.Operation != admissionv1.Create {
		var old map[string]any
		if err := json.Unmarshal(req.OldObject.Raw, &old); err != nil || old == nil {
			return admission.Denied("expected the previous custom resource object")
		}
		input["oldObject"] = old
	}
	for _, scope := range a.scopes {
		required, _, err := scope.required.ContextEval(ctx, input)
		if err != nil {
			ctrl.LoggerFrom(ctx).Error(err, "Failed to determine write scope", "scope", scope.subresource)
			return admission.Errored(http.StatusInternalServerError, errors.New("could not determine COO write scope"))
		}
		if required.Value() == false {
			continue
		}
		if response := a.check(ctx, req, scope.subresource); !response.Allowed {
			return response
		}
	}
	return admission.Allowed("")
}

func (a *crWriteAuthorizer) check(ctx context.Context, req admission.Request, subresource string) admission.Response {
	attrs := &authorizationv1.ResourceAttributes{
		Namespace:   req.Namespace,
		Verb:        strings.ToLower(string(req.Operation)),
		Group:       crAuthorizationGroup,
		Resource:    req.Resource.Resource,
		Subresource: subresource,
	}
	if req.Operation != admissionv1.Create {
		attrs.Name = req.Name
	}
	review := &authorizationv1.SubjectAccessReview{
		Spec: authorizationv1.SubjectAccessReviewSpec{
			ResourceAttributes: attrs,
			User:               req.UserInfo.Username,
			UID:                req.UserInfo.UID,
			Groups:             req.UserInfo.Groups,
		},
	}
	if req.UserInfo.Extra != nil {
		review.Spec.Extra = make(map[string]authorizationv1.ExtraValue, len(req.UserInfo.Extra))
		for key, values := range req.UserInfo.Extra {
			review.Spec.Extra[key] = authorizationv1.ExtraValue(values)
		}
	}

	err := a.client.Create(ctx, review)
	if err == nil && review.Status.EvaluationError != "" {
		err = errors.New(review.Status.EvaluationError)
	}
	if err != nil {
		ctrl.LoggerFrom(ctx).Error(err, "Failed to authorize custom resource write")
		return admission.Errored(http.StatusInternalServerError, errors.New("could not verify COO write permission"))
	}
	if !review.Status.Allowed || review.Status.Denied {
		return admission.Denied(fmt.Sprintf("COO requires %s permission on %s%s in namespace %q%s",
			attrs.Verb, attrs.Resource, permissionSuffix(subresource), attrs.Namespace, permissionHints[subresource][attrs.Verb]))
	}
	return admission.Allowed("")
}
