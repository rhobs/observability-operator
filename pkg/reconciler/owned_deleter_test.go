package reconciler

import (
	"context"
	"errors"
	"testing"

	"gotest.tools/v3/assert"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func TestOwnedDeleter(t *testing.T) {
	owner := metav1.OwnerReference{APIVersion: "observability.openshift.io/v1alpha1", Kind: "UIPlugin", Name: "monitoring", UID: "owner"}
	for _, tt := range []struct {
		name      string
		owners    []metav1.OwnerReference
		wantError bool
	}{
		{name: "legacy controller", owners: []metav1.OwnerReference{{APIVersion: owner.APIVersion, Kind: owner.Kind, Name: owner.Name, UID: owner.UID, Controller: ptr.To(true)}}},
		{name: "non-controller", owners: []metav1.OwnerReference{owner}},
		{name: "older API version", owners: []metav1.OwnerReference{{APIVersion: "observability.openshift.io/v1beta1", Kind: owner.Kind, Name: owner.Name, UID: owner.UID}}},
		{name: "unowned with spoofed labels", wantError: true},
		{name: "recreated contributor", owners: []metav1.OwnerReference{{APIVersion: owner.APIVersion, Kind: owner.Kind, Name: owner.Name, UID: "old-owner"}}, wantError: true},
		{name: "foreign kind", owners: []metav1.OwnerReference{{APIVersion: owner.APIVersion, Kind: "Other", Name: owner.Name, UID: owner.UID}}, wantError: true},
		{name: "foreign group", owners: []metav1.OwnerReference{{APIVersion: "other.io/v1", Kind: owner.Kind, Name: owner.Name, UID: owner.UID}}, wantError: true},
		{name: "foreign name", owners: []metav1.OwnerReference{{APIVersion: owner.APIVersion, Kind: owner.Kind, Name: "other", UID: owner.UID}}, wantError: true},
		{name: "co-owned", owners: []metav1.OwnerReference{owner, {APIVersion: owner.APIVersion, Kind: owner.Kind, Name: "other", UID: "other"}}, wantError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			object := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "old-sa", Namespace: "operator", UID: "resource", OwnerReferences: tt.owners, Labels: map[string]string{"app.kubernetes.io/managed-by": "observability-operator"}}}
			c := fake.NewClientBuilder().WithObjects(object).Build()
			deleter := NewOwnedDeleter(object, owner, c)
			err := deleter.Reconcile(t.Context(), c, nil)
			if tt.wantError {
				assert.ErrorContains(t, err, "ownership conflict")
				assert.NilError(t, c.Get(t.Context(), client.ObjectKeyFromObject(object), &corev1.ServiceAccount{}))
				return
			}
			assert.NilError(t, err)
			assert.Assert(t, apierrors.IsNotFound(c.Get(t.Context(), client.ObjectKeyFromObject(object), &corev1.ServiceAccount{})))
			assert.NilError(t, deleter.Reconcile(t.Context(), c, nil))
		})
	}
}

func TestOwnedDeleterGuardsRaces(t *testing.T) {
	owner := metav1.OwnerReference{APIVersion: "observability.openshift.io/v1alpha1", Kind: "UIPlugin", Name: "monitoring", UID: "owner"}
	for _, change := range []string{"update", "replace", "delete"} {
		t.Run(change, func(t *testing.T) {
			object := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "old-sa", Namespace: "operator", UID: "resource", OwnerReferences: []metav1.OwnerReference{owner}}}
			c := fake.NewClientBuilder().WithObjects(object).WithInterceptorFuncs(interceptor.Funcs{
				Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
					options := &client.DeleteOptions{}
					options.ApplyOptions(opts)
					assert.Assert(t, options.Preconditions != nil && options.Preconditions.UID != nil && options.Preconditions.ResourceVersion != nil)
					assert.Equal(t, *options.Preconditions.UID, obj.GetUID())
					assert.Equal(t, *options.Preconditions.ResourceVersion, obj.GetResourceVersion())
					live := object.DeepCopy()
					assert.NilError(t, c.Get(ctx, client.ObjectKeyFromObject(obj), live))
					if change == "update" {
						live.OwnerReferences = nil
						assert.NilError(t, c.Update(ctx, live))
					} else {
						assert.NilError(t, c.Delete(ctx, live))
					}
					if change == "replace" {
						live.UID, live.ResourceVersion = types.UID("replacement"), ""
						assert.NilError(t, c.Create(ctx, live))
					}
					// Model API-server preconditions explicitly: fake-client delete
					// does not enforce resourceVersion in every version.
					if change != "delete" {
						return apierrors.NewConflict(corev1.Resource("serviceaccounts"), obj.GetName(), errors.New("precondition failed"))
					}
					return c.Delete(ctx, obj, opts...)
				},
			}).Build()
			err := NewOwnedDeleter(object, owner, c).Reconcile(t.Context(), c, nil)
			if change == "delete" {
				assert.NilError(t, err)
				return
			}
			assert.Assert(t, apierrors.IsConflict(err))
			assert.NilError(t, c.Get(t.Context(), client.ObjectKeyFromObject(object), &corev1.ServiceAccount{}))
		})
	}
}

func TestSharedDeleterRequiresExactOwnerSet(t *testing.T) {
	a := metav1.OwnerReference{APIVersion: "observability.openshift.io/v1alpha1", Kind: "UIPlugin", Name: "a", UID: "a"}
	b := a
	b.Name, b.UID = "b", "b"
	for _, tt := range []struct {
		name      string
		actual    []metav1.OwnerReference
		expected  []metav1.OwnerReference
		wantError bool
	}{
		{name: "equal", actual: []metav1.OwnerReference{b, a}, expected: []metav1.OwnerReference{a, b}},
		{name: "owner added", actual: []metav1.OwnerReference{a, b}, expected: []metav1.OwnerReference{a}, wantError: true},
		{name: "owner removed", actual: []metav1.OwnerReference{a}, expected: []metav1.OwnerReference{a, b}, wantError: true},
		{name: "duplicate actual", actual: []metav1.OwnerReference{a, a}, expected: []metav1.OwnerReference{a, b}, wantError: true},
		{name: "duplicate expected", actual: []metav1.OwnerReference{a}, expected: []metav1.OwnerReference{a, a}, wantError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			object := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "shared", UID: "resource", OwnerReferences: tt.actual}}
			c := fake.NewClientBuilder().WithObjects(object).Build()
			err := NewSharedDeleter(object, tt.expected, c).Reconcile(t.Context(), c, nil)
			assert.Equal(t, err != nil, tt.wantError)
			readErr := c.Get(t.Context(), client.ObjectKeyFromObject(object), object)
			assert.Equal(t, apierrors.IsNotFound(readErr), !tt.wantError)
		})
	}
}

func TestOwnedDeleterReadValidation(t *testing.T) {
	object := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "old-sa"}}
	owner := metav1.OwnerReference{APIVersion: "observability.openshift.io/v1alpha1", Kind: "UIPlugin", Name: "monitoring", UID: "owner"}
	c := fake.NewClientBuilder().Build()
	assert.ErrorContains(t, NewOwnedDeleter(object, owner, nil).Reconcile(t.Context(), c, runtime.NewScheme()), "uncached reader")
	assert.ErrorContains(t, NewOwnedDeleter(object, metav1.OwnerReference{}, c).Reconcile(t.Context(), c, nil), "identity must be complete")
	failure := errors.New("read denied")
	reader := interceptor.NewClient(c, interceptor.Funcs{Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
		return failure
	}})
	assert.Assert(t, errors.Is(NewOwnedDeleter(object, owner, reader).Reconcile(t.Context(), c, nil), failure))
}
