package logging

import (
	"context"
	"errors"
	"testing"
	"time"

	lokiv1 "github.com/grafana/loki/operator/api/loki/v1"
	clfv1 "github.com/openshift/cluster-logging-operator/api/observability/v1"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	obsv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/observability/v1alpha1"
	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func testScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(lokiv1.AddToScheme(scheme))
	utilruntime.Must(clfv1.AddToScheme(scheme))
	return scheme
}

func enabledInstance() *obsv1alpha1.ObservabilityInstaller {
	return &obsv1alpha1.ObservabilityInstaller{
		ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "observability"},
		Spec: obsv1alpha1.ObservabilityInstallerSpec{Capabilities: &obsv1alpha1.CapabilitiesSpec{
			Logging: &obsv1alpha1.LoggingSpec{CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{Enabled: true}},
		}},
	}
}

func TestUpdateStatus(t *testing.T) {
	const lokiStackStatus, loggingStatus = "observability/test-loki", "observability/test-logging"
	lokiStack := &lokiv1.LokiStack{ObjectMeta: metav1.ObjectMeta{Name: "test-loki", Namespace: "observability"}}
	clf := func(ready metav1.ConditionStatus) *clfv1.ClusterLogForwarder {
		return &clfv1.ClusterLogForwarder{
			ObjectMeta: metav1.ObjectMeta{Name: "test-logging", Namespace: "observability"},
			Status: clfv1.ClusterLogForwarderStatus{Conditions: []metav1.Condition{
				{Type: "Ready", Status: ready, Reason: "Test", LastTransitionTime: metav1.Now()},
			}},
		}
	}
	apiErr := errors.New("API unavailable")

	for _, tt := range []struct {
		name          string
		disabled      bool
		objects       []client.Object
		getErr        error
		wantLokiStack string
		wantLogging   string
		wantRequeue   bool
		wantErr       error
	}{
		{name: "disabled clears stale status", disabled: true, objects: []client.Object{lokiStack, clf(metav1.ConditionTrue)}},
		{name: "missing LokiStack retries without error", wantRequeue: true},
		{name: "missing ClusterLogForwarder retries without error", objects: []client.Object{lokiStack}, wantRequeue: true},
		{name: "ClusterLogForwarder not ready", objects: []client.Object{lokiStack, clf(metav1.ConditionFalse)}, wantLokiStack: lokiStackStatus},
		{name: "ClusterLogForwarder ready", objects: []client.Object{lokiStack, clf(metav1.ConditionTrue)}, wantLokiStack: lokiStackStatus, wantLogging: loggingStatus},
		{name: "read errors are reported", getErr: apiErr, wantRequeue: true, wantErr: apiErr},
	} {
		t.Run(tt.name, func(t *testing.T) {
			instance := enabledInstance()
			if tt.disabled {
				instance.Spec.Capabilities.Logging.Enabled = false
			}
			instance.Status.LokiStack, instance.Status.Logging = "stale", "stale"
			instance.Status.Tempo = "tracing status is not owned by logging"
			reader := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(tt.objects...).
				WithInterceptorFuncs(interceptor.Funcs{
					Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
						if tt.getErr != nil {
							return tt.getErr
						}
						return c.Get(ctx, key, obj, opts...)
					},
				}).Build()

			result := New(Options{}).UpdateStatus(context.Background(), instance, reader)
			require.Equal(t, tt.wantLokiStack, instance.Status.LokiStack)
			require.Equal(t, tt.wantLogging, instance.Status.Logging)
			require.Equal(t, "tracing status is not owned by logging", instance.Status.Tempo)
			if tt.wantRequeue {
				require.Equal(t, 2*time.Second, result.RequeueAfter)
			} else {
				require.Zero(t, result.RequeueAfter)
			}
			if tt.wantErr != nil {
				require.ErrorIs(t, result.Err, tt.wantErr)
			} else {
				require.NoError(t, result.Err)
			}
		})
	}
}

func TestUpdateStatusRefreshesSourceObjects(t *testing.T) {
	sel := obsv1alpha1.SecretKeySelector{Name: "s", Key: "k"}
	for _, tt := range []struct {
		name    string
		storage obsv1alpha1.LokiObjectStorageSpec
		want    time.Duration
	}{
		{name: "S3 secret", storage: obsv1alpha1.LokiObjectStorageSpec{S3: &obsv1alpha1.S3Spec{AccessKeySecret: sel}}, want: sourceRefreshInterval},
		{name: "CA configmap", storage: obsv1alpha1.LokiObjectStorageSpec{
			S3STS: &obsv1alpha1.S3STSpec{},
			TLS:   &obsv1alpha1.TLSSpec{CAConfigMap: &obsv1alpha1.ConfigMapKeySelector{Name: "c", Key: "ca"}},
		}, want: sourceRefreshInterval},
		{name: "STS references nothing", storage: obsv1alpha1.LokiObjectStorageSpec{S3STS: &obsv1alpha1.S3STSpec{}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			instance := enabledInstance()
			instance.Spec.Capabilities.Logging.LokiStack = &obsv1alpha1.LokiStackSpec{ObjectStorage: &tt.storage}
			stack := &lokiv1.LokiStack{ObjectMeta: metav1.ObjectMeta{Name: lokiStackName(instance), Namespace: instance.Namespace}}
			clf := &clfv1.ClusterLogForwarder{ObjectMeta: metav1.ObjectMeta{Name: clusterLogForwarderName(instance), Namespace: instance.Namespace}}
			reader := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(stack, clf).Build()
			result := New(Options{}).UpdateStatus(context.Background(), instance, reader)
			require.NoError(t, result.Err)
			require.Equal(t, tt.want, result.RequeueAfter)
		})
	}
}

func keys(objects []client.Object) map[string]bool {
	result := map[string]bool{}
	for _, object := range objects {
		result[object.GetObjectKind().GroupVersionKind().Kind+"/"+object.GetNamespace()+"/"+object.GetName()] = true
	}
	return result
}

// Every desired object, including materialized storage resources, must be in
// the inventory so that it is cleaned up when logging is disabled.
func TestDesiredIsInInventory(t *testing.T) {
	instance := enabledInstance()
	instance.Spec.Capabilities.Logging.LokiStack = &obsv1alpha1.LokiStackSpec{ObjectStorage: &obsv1alpha1.LokiObjectStorageSpec{
		S3: &obsv1alpha1.S3Spec{Bucket: "logs", Endpoint: "https://s3", AccessKeyID: "id",
			AccessKeySecret: obsv1alpha1.SecretKeySelector{Name: "s3", Key: "secret"}},
		TLS: &obsv1alpha1.TLSSpec{CAConfigMap: &obsv1alpha1.ConfigMapKeySelector{Name: "ca", Key: "ca.crt"}},
	}}
	reader := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "s3", Namespace: "observability"}, Data: map[string][]byte{"secret": []byte("s")}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "ca", Namespace: "observability"}, Data: map[string]string{"ca.crt": "pem"}},
	).Build()

	c := New(Options{})
	desired, err := c.Desired(context.Background(), instance, reader)
	require.NoError(t, err)
	desiredKeys, inventoryKeys := keys(desired), keys(c.Inventory(instance))
	for _, want := range []string{"Secret/observability/coo-test-loki", "ConfigMap/observability/coo-test-loki-storage-ca", "LokiStack/observability/test-loki", "ClusterLogForwarder/observability/test-logging"} {
		require.True(t, desiredKeys[want], "%s is not desired", want)
	}
	for key := range desiredKeys {
		require.True(t, inventoryKeys[key], "%s is not in the inventory", key)
	}

	// Inventory does not read referenced credentials, so cleanup works when they are gone.
	require.Equal(t, inventoryKeys, keys(c.Inventory(instance)))
}

func TestSharedUIPlugin(t *testing.T) {
	c := New(Options{})
	inventory := c.SharedInventory()
	require.Len(t, inventory, 1)
	require.Equal(t, uiv1alpha1.LoggingPluginName, inventory[0].GetName())

	instance := enabledInstance()
	desired := c.SharedDesired(instance)
	require.Len(t, desired, 1)
	require.Equal(t, keys(inventory), keys(desired))
	plugin := desired[0].(*uiv1alpha1.UIPlugin)
	require.Equal(t, "test-loki", plugin.Spec.Logging.LokiStack.Name)
	require.Equal(t, "observability", plugin.Spec.Logging.LokiStack.Namespace)

	instance.Spec.Capabilities.Logging.Enabled = false
	require.Empty(t, c.SharedDesired(instance))
}
