package operator

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"gotest.tools/v3/assert"
	admissionv1 "k8s.io/api/admission/v1"
	authenticationv1 "k8s.io/api/authentication/v1"
	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"
)

type reviewClient struct {
	client.Writer
	got    *authorizationv1.SubjectAccessReview
	checks []authorizationv1.ResourceAttributes
	grants []authorizationv1.ResourceAttributes
	status authorizationv1.SubjectAccessReviewStatus
	err    error
}

func (c *reviewClient) Create(_ context.Context, obj client.Object, _ ...client.CreateOption) error {
	c.got = obj.(*authorizationv1.SubjectAccessReview)
	c.got.Status = c.status
	if c.grants != nil {
		attrs := *c.got.Spec.ResourceAttributes
		c.checks = append(c.checks, attrs)
		c.got.Status.Allowed = slices.Contains(c.grants, attrs)
	}
	return c.err
}

func TestCRWriteAuthorization(t *testing.T) {
	req := admission.Request{AdmissionRequest: admissionv1.AdmissionRequest{
		Operation: admissionv1.Create,
		Resource:  metav1.GroupVersionResource{Group: "monitoring.rhobs", Version: "v1alpha1", Resource: "monitoringstacks"},
		Namespace: "workloads",
		Name:      "main",
		Object:    runtime.RawExtension{Raw: []byte(`{"spec":{}}`)},
		UserInfo: authenticationv1.UserInfo{
			Username: "alice",
			UID:      "123",
			Groups:   []string{"monitoring-team", "system:authenticated"},
			Extra:    map[string]authenticationv1.ExtraValue{"scopes": {"example"}},
		},
	}}
	c := &reviewClient{}
	handler, err := newCRWriteAuthorizer(c)
	assert.NilError(t, err)
	resp := handler.Handle(t.Context(), req)
	assert.Assert(t, !resp.Allowed)
	assert.Equal(t, resp.Result.Code, int32(http.StatusForbidden))
	assert.DeepEqual(t, c.got.Spec, authorizationv1.SubjectAccessReviewSpec{
		User:   "alice",
		UID:    "123",
		Groups: []string{"monitoring-team", "system:authenticated"},
		Extra:  map[string]authorizationv1.ExtraValue{"scopes": {"example"}},
		ResourceAttributes: &authorizationv1.ResourceAttributes{
			Group:     "authorization.observability.openshift.io",
			Resource:  "monitoringstacks",
			Namespace: "workloads",
			Verb:      "create",
		},
	})

	req.Operation = admissionv1.Update
	req.OldObject = req.Object
	c.status.Allowed = true
	resp = handler.Handle(t.Context(), req)
	assert.Assert(t, resp.Allowed)
	assert.Equal(t, c.got.Spec.ResourceAttributes.Verb, "update")
	assert.Equal(t, c.got.Spec.ResourceAttributes.Name, "main")

	req.Operation = admissionv1.Delete
	c.status.Allowed = false
	resp = handler.Handle(t.Context(), req)
	assert.Assert(t, !resp.Allowed)
	assert.Equal(t, c.got.Spec.ResourceAttributes.Verb, "delete")
	assert.Equal(t, c.got.Spec.ResourceAttributes.Name, "main")
	assert.Equal(t, resp.Result.Message, `COO requires delete permission on monitoringstacks.authorization.observability.openshift.io in namespace "workloads"`)

	// A collection delete has no resource name in the admission attributes.
	req.Name = ""
	c.status.Allowed = true
	resp = handler.Handle(t.Context(), req)
	assert.Assert(t, resp.Allowed)
	assert.Equal(t, c.got.Spec.ResourceAttributes.Verb, "delete")
	assert.Equal(t, c.got.Spec.ResourceAttributes.Name, "")
}

func TestCRWriteAuthorizationFailsClosed(t *testing.T) {
	req := admission.Request{AdmissionRequest: admissionv1.AdmissionRequest{
		Operation: admissionv1.Create,
		Resource:  metav1.GroupVersionResource{Group: "perses.dev", Version: "v1alpha2", Resource: "perses"},
		Namespace: "workloads",
		UserInfo:  authenticationv1.UserInfo{Username: "system:serviceaccount:workloads:automation"},
	}}
	for _, tc := range []struct {
		name   string
		status authorizationv1.SubjectAccessReviewStatus
		err    error
		code   int32
	}{
		{"denied", authorizationv1.SubjectAccessReviewStatus{Denied: true}, nil, http.StatusForbidden},
		{"incomplete evaluation", authorizationv1.SubjectAccessReviewStatus{Allowed: true, EvaluationError: "failed"}, nil, http.StatusInternalServerError},
		{"unavailable", authorizationv1.SubjectAccessReviewStatus{}, errors.New("timeout"), http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler, err := newCRWriteAuthorizer(&reviewClient{status: tc.status, err: tc.err})
			assert.NilError(t, err)
			resp := handler.Handle(t.Context(), req)
			assert.Assert(t, !resp.Allowed)
			assert.Equal(t, resp.Result.Code, tc.code)
		})
	}
}

func TestWriteScopeRequiresBothObjectsOnUpdate(t *testing.T) {
	c := &reviewClient{status: authorizationv1.SubjectAccessReviewStatus{Allowed: true}}
	handler, err := newCRWriteAuthorizer(c)
	assert.NilError(t, err)
	req := admission.Request{AdmissionRequest: admissionv1.AdmissionRequest{
		Operation: admissionv1.Update, Namespace: "workloads", Name: "main",
		Resource: metav1.GroupVersionResource{Group: "monitoring.rhobs", Resource: "monitoringstacks"},
		UserInfo: authenticationv1.UserInfo{Username: "alice"},
		Object:   runtime.RawExtension{Raw: []byte(`{"spec":{}}`)},
	}}
	for _, raw := range []string{"", "null", "{"} {
		req.OldObject.Raw = []byte(raw)
		assert.Assert(t, !handler.Handle(t.Context(), req).Allowed)
	}
	req.OldObject = req.Object
	req.Object.Raw = nil
	assert.Assert(t, !handler.Handle(t.Context(), req).Allowed)
}
