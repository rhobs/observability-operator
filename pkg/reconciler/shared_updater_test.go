package reconciler

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/rhobs/observability-operator/pkg/controllers/util"
)

func TestSharedUpdater(t *testing.T) {
	configMap := func(labels map[string]string, data string) *corev1.ConfigMap {
		return &corev1.ConfigMap{
			TypeMeta:   metav1.TypeMeta{Kind: "ConfigMap", APIVersion: "v1"},
			ObjectMeta: metav1.ObjectMeta{Name: "shared", Namespace: "test", Labels: labels},
			Data:       map[string]string{"key": data},
		}
	}
	managed := map[string]string{util.ResourceLabel: util.OpName}

	for _, tt := range []struct {
		name string
		// existing is in the API server before reconcile.
		existing *corev1.ConfigMap
		// concurrent is created by someone else between the Get and the Create.
		concurrent  *corev1.ConfigMap
		wantApplied bool
		wantData    string
	}{
		// The created object is the desired object, so it is not applied again.
		{name: "missing resource is created", wantData: "desired"},
		{name: "managed resource is applied", existing: configMap(managed, "old"), wantApplied: true, wantData: "old"},
		{name: "user resource is preserved", existing: configMap(nil, "user"), wantData: "user"},
		{name: "resource managed by another tool is preserved", existing: configMap(map[string]string{util.ResourceLabel: "Helm"}, "helm"), wantData: "helm"},
		{name: "concurrently created user resource is preserved", concurrent: configMap(nil, "user"), wantData: "user"},
		{name: "concurrently created managed resource is applied", concurrent: configMap(managed, "other"), wantApplied: true, wantData: "other"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			applied := false
			appliedRV := ""
			builder := fake.NewClientBuilder().WithReturnManagedFields().WithInterceptorFuncs(interceptor.Funcs{
				Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
					if tt.concurrent != nil {
						if err := c.Create(ctx, tt.concurrent.DeepCopy()); err != nil {
							return err
						}
					}
					return c.Create(ctx, obj, opts...)
				},
				// The apply is recorded, not performed, so the live object keeps
				// the resource version the apply was conditioned on.
				Apply: func(_ context.Context, _ client.WithWatch, obj runtime.ApplyConfiguration, _ ...client.ApplyOption) error {
					applied = true
					data, err := json.Marshal(obj)
					if err != nil {
						return err
					}
					u := &unstructured.Unstructured{}
					if err := u.UnmarshalJSON(data); err != nil {
						return err
					}
					appliedRV = u.GetResourceVersion()
					return nil
				},
			})
			if tt.existing != nil {
				builder = builder.WithObjects(tt.existing)
			}
			c := builder.Build()

			err := NewSharedUpdater(configMap(nil, "desired"), c).Reconcile(ctx, c, c.Scheme())
			require.NoError(t, err)
			require.Equal(t, tt.wantApplied, applied)

			live := &corev1.ConfigMap{}
			require.NoError(t, c.Get(ctx, client.ObjectKey{Namespace: "test", Name: "shared"}, live))
			require.Equal(t, tt.wantData, live.Data["key"])
			if tt.wantApplied {
				// The apply fails if the object changed since its label was checked.
				require.NotEmpty(t, appliedRV)
				require.Equal(t, live.ResourceVersion, appliedRV)
			}
			requireNoUpdateOwnership(t, live)
		})
	}

	// A Create records ownership as an Update. If the conversion to Apply was
	// interrupted, for example by a conflict, the next reconcile completes it.
	t.Run("ownership recorded by an earlier create is converted", func(t *testing.T) {
		ctx := context.Background()
		c := fake.NewClientBuilder().WithReturnManagedFields().WithInterceptorFuncs(interceptor.Funcs{
			// The fake client cannot apply clientObjectApplyConfig; the apply is not under test.
			Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
				return nil
			},
		}).Build()
		require.NoError(t, c.Create(ctx, configMap(managed, "desired"), client.FieldOwner(fieldManager)))
		live := &corev1.ConfigMap{}
		require.NoError(t, c.Get(ctx, client.ObjectKey{Namespace: "test", Name: "shared"}, live))
		require.Equal(t, metav1.ManagedFieldsOperationUpdate, live.ManagedFields[0].Operation, "precondition")

		require.NoError(t, NewSharedUpdater(configMap(nil, "desired"), c).Reconcile(ctx, c, c.Scheme()))

		require.NoError(t, c.Get(ctx, client.ObjectKey{Namespace: "test", Name: "shared"}, live))
		requireNoUpdateOwnership(t, live)
		require.Len(t, live.ManagedFields, 1)
		require.Equal(t, fieldManager, live.ManagedFields[0].Manager)
		require.Equal(t, metav1.ManagedFieldsOperationApply, live.ManagedFields[0].Operation)
	})

	t.Run("conversion is conditional on the resource version", func(t *testing.T) {
		ctx := context.Background()
		c := fake.NewClientBuilder().WithReturnManagedFields().Build()
		require.NoError(t, c.Create(ctx, configMap(managed, "desired"), client.FieldOwner(fieldManager)))
		stale := &corev1.ConfigMap{}
		require.NoError(t, c.Get(ctx, client.ObjectKey{Namespace: "test", Name: "shared"}, stale))
		changed := stale.DeepCopy()
		changed.Data["key"] = "changed"
		require.NoError(t, c.Update(ctx, changed, client.FieldOwner("someone-else")))

		require.True(t, apierrors.IsConflict(upgradeManagedFields(ctx, c, stale)))
	})

	t.Run("resource deleted after a create conflict is retried", func(t *testing.T) {
		c := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{
			// Someone else created the resource, then deleted it before our re-read.
			Create: func(_ context.Context, _ client.WithWatch, obj client.Object, _ ...client.CreateOption) error {
				return apierrors.NewAlreadyExists(corev1.Resource("configmaps"), obj.GetName())
			},
		}).Build()
		err := NewSharedUpdater(configMap(nil, "desired"), c).Reconcile(context.Background(), c, c.Scheme())
		require.True(t, apierrors.IsConflict(err), "want conflict, got %v", err)
	})

	t.Run("read errors are returned", func(t *testing.T) {
		getErr := apierrors.NewServiceUnavailable("API unavailable")
		c := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{
			Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
				return getErr
			},
		}).Build()
		err := NewSharedUpdater(configMap(nil, "desired"), c).Reconcile(context.Background(), c, c.Scheme())
		require.ErrorIs(t, err, getErr)
	})
}

// requireNoUpdateOwnership checks that fieldManager owns no fields through an
// Update operation, which a later apply could not remove.
func requireNoUpdateOwnership(t *testing.T, obj client.Object) {
	t.Helper()
	for _, entry := range obj.GetManagedFields() {
		require.False(t, entry.Manager == fieldManager && entry.Operation == metav1.ManagedFieldsOperationUpdate,
			"%s owns fields through an Update: %+v", fieldManager, entry)
	}
}
