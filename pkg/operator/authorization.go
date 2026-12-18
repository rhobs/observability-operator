package operator

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	admissionv1 "k8s.io/api/admission/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

// Use a virtual API group so even wildcard verbs granted on the real CRs
// through OLM role aggregation cannot satisfy this additional check.
const crAuthorizationGroup = "authorization.observability.openshift.io"

type crWriteAuthorizer struct {
	client client.Writer
}

func (a *crWriteAuthorizer) Handle(ctx context.Context, req admission.Request) admission.Response {
	write := req.Operation == admissionv1.Create || req.Operation == admissionv1.Update || req.Operation == admissionv1.Delete
	if !write || req.Namespace == "" || req.UserInfo.Username == "" || req.Resource.Resource == "" || req.SubResource != "" {
		return admission.Denied("expected a namespaced custom resource create, update or delete")
	}

	// Use the authenticated admission attributes, never the submitted object's metadata.
	attrs := &authorizationv1.ResourceAttributes{
		Namespace: req.Namespace,
		Verb:      strings.ToLower(string(req.Operation)),
		Group:     crAuthorizationGroup,
		Resource:  req.Resource.Resource,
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
		return admission.Denied(fmt.Sprintf("COO requires %s permission on %s.%s in namespace %q",
			attrs.Verb, attrs.Resource, attrs.Group, attrs.Namespace))
	}
	return admission.Allowed("")
}
