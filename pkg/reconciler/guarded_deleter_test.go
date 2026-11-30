package reconciler

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func TestGuardedDeleter(t *testing.T) {
	const key, value = "app.kubernetes.io/managed-by", "observability-operator"
	target := func(labels map[string]string) *corev1.ConfigMap {
		return &corev1.ConfigMap{
			TypeMeta:   metav1.TypeMeta{Kind: "ConfigMap", APIVersion: "v1"},
			ObjectMeta: metav1.ObjectMeta{Name: "shared", Namespace: "test", Labels: labels},
		}
	}
	getErr := errors.New("API unavailable")

	for _, tt := range []struct {
		name        string
		existing    *corev1.ConfigMap
		getErr      error
		wantErr     error
		wantDeleted bool
	}{
		{name: "matching label is deleted", existing: target(map[string]string{key: value}), wantDeleted: true},
		{name: "missing label is preserved", existing: target(nil)},
		{name: "other label value is preserved", existing: target(map[string]string{key: "someone-else"})},
		{name: "missing object is ignored"},
		{name: "missing kind is ignored", getErr: &meta.NoKindMatchError{GroupKind: schema.GroupKind{Kind: "ConfigMap"}}},
		{name: "other read errors are returned", existing: target(map[string]string{key: value}), getErr: getErr, wantErr: getErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			builder := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{
				Get: func(ctx context.Context, c client.WithWatch, k client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
					if tt.getErr != nil {
						return tt.getErr
					}
					return c.Get(ctx, k, obj, opts...)
				},
			})
			if tt.existing != nil {
				builder = builder.WithObjects(tt.existing)
			}
			c := builder.Build()

			// The deleter only knows the resource identity, not its live labels.
			err := NewGuardedDeleter(target(nil), key, value).Reconcile(context.Background(), c, c.Scheme())
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			if tt.existing == nil {
				return
			}
			err = c.Get(context.Background(), client.ObjectKeyFromObject(tt.existing), &corev1.ConfigMap{})
			if tt.wantDeleted {
				require.True(t, apierrors.IsNotFound(err), "expected deletion, got %v", err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

// The deleter checks the label, then deletes. An object relabelled or replaced
// in between must not be deleted.
func TestGuardedDeleterPreconditions(t *testing.T) {
	const key, value = "app.kubernetes.io/managed-by", "observability-operator"
	ctx := context.Background()
	for _, tt := range []struct {
		name   string
		change func(ctx context.Context, c client.WithWatch, obj client.Object) error
	}{
		{name: "relabelled", change: func(ctx context.Context, c client.WithWatch, obj client.Object) error {
			live := &corev1.ConfigMap{}
			if err := c.Get(ctx, client.ObjectKeyFromObject(obj), live); err != nil {
				return err
			}
			live.Labels = nil
			return c.Update(ctx, live)
		}},
		{name: "replaced", change: func(ctx context.Context, c client.WithWatch, obj client.Object) error {
			if err := c.Delete(ctx, obj); err != nil {
				return err
			}
			return c.Create(ctx, &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: obj.GetName(), Namespace: obj.GetNamespace()}})
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			existing := &corev1.ConfigMap{
				TypeMeta:   metav1.TypeMeta{Kind: "ConfigMap", APIVersion: "v1"},
				ObjectMeta: metav1.ObjectMeta{Name: "shared", Namespace: "test", Labels: map[string]string{key: value}},
			}
			changed := false
			c := fake.NewClientBuilder().WithObjects(existing).WithInterceptorFuncs(interceptor.Funcs{
				Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
					if !changed {
						changed = true
						if err := tt.change(ctx, c, obj); err != nil {
							return err
						}
					}
					return c.Delete(ctx, obj, opts...)
				},
			}).Build()

			err := NewGuardedDeleter(existing.DeepCopy(), key, value).Reconcile(ctx, c, c.Scheme())
			require.True(t, apierrors.IsConflict(err), "expected conflict, got %v", err)
			live := &corev1.ConfigMap{}
			require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(existing), live))
			require.Empty(t, live.Labels[key])
		})
	}
}
