package operatorconfig

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/go-logr/logr"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/rhobs/observability-operator/pkg/controllers/util"
)

const testNamespace = "test-ns"

func adminConfigMap(data map[string]string) *corev1.ConfigMap {
	return &corev1.ConfigMap{
		TypeMeta:   metav1.TypeMeta{Kind: "ConfigMap", APIVersion: "v1"},
		ObjectMeta: metav1.ObjectMeta{Name: AdminConfigMapName, Namespace: testNamespace},
		Data:       data,
	}
}

// newTestClient returns a fake client which emulates server-side apply by
// creating or updating the applied object. The fake client can't apply the
// apply configuration that the reconciler wraps the object into.
func newTestClient(objs ...client.Object) client.WithWatch {
	return fake.NewClientBuilder().
		WithInterceptorFuncs(interceptor.Funcs{
			Apply: func(ctx context.Context, c client.WithWatch, obj runtime.ApplyConfiguration, _ ...client.ApplyOption) error {
				data, err := json.Marshal(obj)
				if err != nil {
					return err
				}
				applied := &corev1.ConfigMap{}
				if err := json.Unmarshal(data, applied); err != nil {
					return err
				}

				live := &corev1.ConfigMap{}
				err = c.Get(ctx, client.ObjectKeyFromObject(applied), live)
				if apierrors.IsNotFound(err) {
					return c.Create(ctx, applied)
				}
				if err != nil {
					return err
				}
				applied.ResourceVersion = live.ResourceVersion
				return c.Update(ctx, applied)
			},
		}).
		WithObjects(objs...).
		Build()
}

// reconcileWithEvents runs a single reconciliation and returns the generated
// ConfigMap, which may be absent, along with the recorded events.
func reconcileWithEvents(t *testing.T, c client.WithWatch) (*corev1.ConfigMap, []string) {
	t.Helper()
	ctx := context.Background()

	fakeRecorder := events.NewFakeRecorder(10)
	rm := resourceManager{
		k8sClient: c,
		scheme:    c.Scheme(),
		logger:    logr.Discard(),
		recorder:  fakeRecorder,
		namespace: testNamespace,
	}
	_, err := rm.Reconcile(ctx, ctrl.Request{})
	require.NoError(t, err)

	close(fakeRecorder.Events)
	var recorded []string
	for evt := range fakeRecorder.Events {
		recorded = append(recorded, evt)
	}

	rendered := &corev1.ConfigMap{}
	err = c.Get(ctx, client.ObjectKey{Namespace: testNamespace, Name: EnvVarsConfigMapName}, rendered)
	if apierrors.IsNotFound(err) {
		return nil, recorded
	}
	require.NoError(t, err)
	return rendered, recorded
}

func reconcile(t *testing.T, c client.WithWatch) *corev1.ConfigMap {
	t.Helper()
	rendered, recorded := reconcileWithEvents(t, c)
	require.NotNil(t, rendered, "the generated configmap is missing")
	require.Empty(t, recorded, "unexpected events")
	return rendered
}

func TestReconcileRendersEveryKey(t *testing.T) {
	for _, tt := range []struct {
		name  string
		admin *corev1.ConfigMap
		want  map[string]string
	}{{
		name:  "missing admin configmap renders empty values",
		admin: nil,
		want:  map[string]string{ResourceNamespacesKey: "", WorkloadResourceNamespacesKey: ""},
	}, {
		name:  "admin configmap without data renders empty values",
		admin: adminConfigMap(nil),
		want:  map[string]string{ResourceNamespacesKey: "", WorkloadResourceNamespacesKey: ""},
	}, {
		name:  "missing key renders an empty value",
		admin: adminConfigMap(map[string]string{ResourceNamespacesKey: "ns-a,ns-b"}),
		want:  map[string]string{ResourceNamespacesKey: "ns-a,ns-b", WorkloadResourceNamespacesKey: ""},
	}, {
		name: "both keys are passed through",
		admin: adminConfigMap(map[string]string{
			ResourceNamespacesKey:         "ns-a,ns-b",
			WorkloadResourceNamespacesKey: "ns-a",
		}),
		want: map[string]string{ResourceNamespacesKey: "ns-a,ns-b", WorkloadResourceNamespacesKey: "ns-a"},
	}, {
		name: "surrounding whitespace is trimmed",
		admin: adminConfigMap(map[string]string{
			// What a YAML block scalar leaves behind.
			ResourceNamespacesKey:         "ns-a,ns-b\n",
			WorkloadResourceNamespacesKey: "  ns-a  ",
		}),
		want: map[string]string{ResourceNamespacesKey: "ns-a,ns-b", WorkloadResourceNamespacesKey: "ns-a"},
	}, {
		name:  "unknown keys are ignored",
		admin: adminConfigMap(map[string]string{"SOMETHING_ELSE": "value"}),
		want:  map[string]string{ResourceNamespacesKey: "", WorkloadResourceNamespacesKey: ""},
	}, {
		name:  "whitespace around items is trimmed",
		admin: adminConfigMap(map[string]string{ResourceNamespacesKey: "ns-a, ns-b ,\tns-c"}),
		want:  map[string]string{ResourceNamespacesKey: "ns-a,ns-b,ns-c", WorkloadResourceNamespacesKey: ""},
	}} {
		t.Run(tt.name, func(t *testing.T) {
			var objs []client.Object
			if tt.admin != nil {
				objs = append(objs, tt.admin)
			}

			rendered := reconcile(t, newTestClient(objs...))

			require.Equal(t, tt.want, rendered.Data)
			require.Equal(t, util.OpName, rendered.Labels[util.ResourceLabel])
		})
	}
}

func TestNormalizeNamespaceList(t *testing.T) {
	for _, tt := range []struct {
		name    string
		value   string
		want    string
		wantErr string
	}{
		{name: "empty value", value: "", want: ""},
		{name: "blank value", value: " \n", want: ""},
		{name: "single namespace", value: "ns-a", want: "ns-a"},
		{name: "several namespaces", value: "ns-a,ns-b", want: "ns-a,ns-b"},
		{name: "items are trimmed", value: " ns-a , ns-b ", want: "ns-a,ns-b"},
		{name: "digits and dashes are valid", value: "ns-1,2-ns", want: "ns-1,2-ns"},
		{
			// An empty item is corev1.NamespaceAll and would silently widen
			// the scope to every namespace.
			name:    "trailing comma",
			value:   "ns-a,",
			wantErr: "empty item",
		},
		{name: "empty item", value: "ns-a,,ns-b", wantErr: "empty item"},
		{name: "lone comma", value: ",", wantErr: "empty item"},
		{name: "uppercase letters", value: "NS-a", wantErr: "isn't a valid namespace name"},
		{name: "underscore", value: "ns_a", wantErr: "isn't a valid namespace name"},
		{name: "dot", value: "ns.a", wantErr: "isn't a valid namespace name"},
		{name: "leading dash", value: "-ns", wantErr: "isn't a valid namespace name"},
		{name: "space inside a name", value: "ns a", wantErr: "isn't a valid namespace name"},
		{name: "too long", value: strings.Repeat("a", 64), wantErr: "isn't a valid namespace name"},
		{name: "semicolon separated", value: "ns-a;ns-b", wantErr: "isn't a valid namespace name"},
		{name: "space separated", value: "ns-a ns-b", wantErr: "isn't a valid namespace name"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeNamespaceList(tt.value)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				require.Empty(t, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestReconcileRejectsInvalidValues(t *testing.T) {
	valid := map[string]string{
		ResourceNamespacesKey:         "ns-a",
		WorkloadResourceNamespacesKey: "ns-a",
	}
	invalid := map[string]string{
		ResourceNamespacesKey:         "ns-a,",
		WorkloadResourceNamespacesKey: "NS_B",
	}

	t.Run("previous values are kept", func(t *testing.T) {
		ctx := context.Background()
		admin := adminConfigMap(valid)
		c := newTestClient(admin)

		rendered := reconcile(t, c)
		require.Equal(t, valid, rendered.Data)

		admin.Data = invalid
		require.NoError(t, c.Update(ctx, admin))

		rendered, recorded := reconcileWithEvents(t, c)
		require.Equal(t, valid, rendered.Data, "the generated configmap must not change")
		require.Len(t, recorded, 1)
		require.Contains(t, recorded[0], corev1.EventTypeWarning)
		require.Contains(t, recorded[0], invalidConfigurationReason)
		// Both invalid values are reported.
		require.Contains(t, recorded[0], ResourceNamespacesKey)
		require.Contains(t, recorded[0], WorkloadResourceNamespacesKey)
	})

	t.Run("a single invalid value rejects the whole configmap", func(t *testing.T) {
		ctx := context.Background()
		admin := adminConfigMap(valid)
		c := newTestClient(admin)

		reconcile(t, c)

		admin.Data = map[string]string{
			ResourceNamespacesKey:         "ns-b",
			WorkloadResourceNamespacesKey: "NS_B",
		}
		require.NoError(t, c.Update(ctx, admin))

		rendered, recorded := reconcileWithEvents(t, c)
		require.Equal(t, valid, rendered.Data, "the valid value must not be applied either")
		require.Len(t, recorded, 1)
	})

	t.Run("configmap is created with empty values when there is nothing to keep", func(t *testing.T) {
		c := newTestClient(adminConfigMap(invalid))

		rendered, recorded := reconcileWithEvents(t, c)
		require.NotNil(t, rendered, "the configmap must exist so prometheus-operator can start")
		require.Equal(t, map[string]string{ResourceNamespacesKey: "", WorkloadResourceNamespacesKey: ""}, rendered.Data)
		require.Len(t, recorded, 1)
	})

	t.Run("a valid value isn't applied on its own when there is nothing to keep", func(t *testing.T) {
		c := newTestClient(adminConfigMap(map[string]string{
			ResourceNamespacesKey:         "ns-a",
			WorkloadResourceNamespacesKey: "NS_B",
		}))

		rendered, recorded := reconcileWithEvents(t, c)
		require.NotNil(t, rendered)
		// Half of a rejected configuration would scope prometheus-operator in
		// a way the admin never asked for.
		require.Equal(t, map[string]string{ResourceNamespacesKey: "", WorkloadResourceNamespacesKey: ""}, rendered.Data)
		require.Len(t, recorded, 1)
	})

	t.Run("fixing the configmap resumes reconciliation", func(t *testing.T) {
		ctx := context.Background()
		admin := adminConfigMap(invalid)
		c := newTestClient(admin)

		reconcileWithEvents(t, c)

		admin.Data = valid
		require.NoError(t, c.Update(ctx, admin))

		rendered := reconcile(t, c)
		require.Equal(t, valid, rendered.Data)
	})
}

func TestReconcileRecreatesDeletedConfigMap(t *testing.T) {
	ctx := context.Background()
	c := newTestClient(adminConfigMap(map[string]string{ResourceNamespacesKey: "ns-a"}))

	rendered := reconcile(t, c)
	require.Equal(t, "ns-a", rendered.Data[ResourceNamespacesKey])

	require.NoError(t, c.Delete(ctx, rendered))

	rendered = reconcile(t, c)
	require.Equal(t, "ns-a", rendered.Data[ResourceNamespacesKey])
}

func TestReconcileRevertsDrift(t *testing.T) {
	ctx := context.Background()
	c := newTestClient(adminConfigMap(map[string]string{ResourceNamespacesKey: "ns-a"}))

	rendered := reconcile(t, c)

	tampered := rendered.DeepCopy()
	tampered.Data[ResourceNamespacesKey] = "someone-elses-namespace"
	require.NoError(t, c.Update(ctx, tampered))

	rendered = reconcile(t, c)
	require.Equal(t, "ns-a", rendered.Data[ResourceNamespacesKey])
}
