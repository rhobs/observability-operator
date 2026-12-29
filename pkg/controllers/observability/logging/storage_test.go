package logging

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	obsv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/observability/v1alpha1"
)

func storageInstance(spec *obsv1alpha1.LokiObjectStorageSpec) *obsv1alpha1.ObservabilityInstaller {
	instance := enabledInstance()
	instance.Spec.Capabilities.Logging.LokiStack = &obsv1alpha1.LokiStackSpec{ObjectStorage: spec}
	return instance
}

func storageReader(objects ...client.Object) client.Reader {
	return fake.NewClientBuilder().WithObjects(objects...).Build()
}

func TestLokiStorageCredentials(t *testing.T) {
	reader := storageReader(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "source", Namespace: "observability"},
		Data:       map[string][]byte{"key": []byte("secret")},
	})
	ref := obsv1alpha1.SecretKeySelector{Name: "source", Key: "key"}

	tests := []struct {
		name string
		spec *obsv1alpha1.LokiObjectStorageSpec
		want map[string]string
	}{
		{name: "nil", spec: nil, want: nil},
		{
			name: "S3",
			spec: &obsv1alpha1.LokiObjectStorageSpec{S3: &obsv1alpha1.S3Spec{
				Bucket: "b", Endpoint: "https://s3.example", AccessKeyID: "id", Region: "r", AccessKeySecret: ref,
			}},
			want: map[string]string{"bucketnames": "b", "endpoint": "https://s3.example", "access_key_id": "id", "access_key_secret": "secret", "region": "r"},
		},
		{
			name: "S3STS",
			spec: &obsv1alpha1.LokiObjectStorageSpec{S3STS: &obsv1alpha1.S3STSpec{Bucket: "b", RoleARN: "arn", Region: "r"}},
			want: map[string]string{"bucketnames": "b", "role_arn": "arn", "region": "r"},
		},
		{
			name: "S3CCO",
			spec: &obsv1alpha1.LokiObjectStorageSpec{S3CCO: &obsv1alpha1.S3CCOSpec{Bucket: "b", Region: "r"}},
			want: map[string]string{"bucketnames": "b", "region": "r"},
		},
		{
			name: "S3STS without region omits key",
			spec: &obsv1alpha1.LokiObjectStorageSpec{S3STS: &obsv1alpha1.S3STSpec{Bucket: "b", RoleARN: "arn"}},
			want: map[string]string{"bucketnames": "b", "role_arn": "arn"},
		},
		{
			name: "Azure",
			spec: &obsv1alpha1.LokiObjectStorageSpec{Azure: &obsv1alpha1.AzureSpec{Container: "c", AccountName: "a", AccountKeySecret: ref}},
			want: map[string]string{"container": "c", "account_name": "a", "account_key": "secret", "environment": "AzureGlobal"},
		},
		{
			name: "AzureWIF",
			spec: &obsv1alpha1.LokiObjectStorageSpec{AzureWIF: &obsv1alpha1.AzureWIFSpec{
				Container: "c", AccountName: "a", ClientID: "cid", TenantID: "tid", SubscriptionID: "sub", Audience: "aud",
			}},
			want: map[string]string{"container": "c", "account_name": "a", "client_id": "cid", "tenant_id": "tid", "subscription_id": "sub", "audience": "aud", "environment": "AzureGlobal"},
		},
		{
			name: "GCS",
			spec: &obsv1alpha1.LokiObjectStorageSpec{GCS: &obsv1alpha1.GCSSpec{Bucket: "b", KeyJSONSecret: ref}},
			want: map[string]string{"bucketname": "b", "key.json": "secret"},
		},
		{
			name: "GCSWIF",
			spec: &obsv1alpha1.LokiObjectStorageSpec{GCSWIF: &obsv1alpha1.GCSWIFSpec{Bucket: "b", KeyJSONSecret: ref, Audience: "aud"}},
			want: map[string]string{"bucketname": "b", "key.json": "secret", "audience": "aud"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			objects, err := lokiStorage(context.Background(), reader, storageInstance(tt.spec))
			require.NoError(t, err)
			require.Len(t, objects, 1)
			secret := objects[0].(*corev1.Secret)
			require.Equal(t, "coo-test-loki", secret.Name)
			var got map[string]string
			for k, v := range secret.Data {
				if got == nil {
					got = map[string]string{}
				}
				got[k] = string(v)
			}
			require.Equal(t, tt.want, got)
		})
	}
}

func TestLokiStorageCA(t *testing.T) {
	reader := storageReader(&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "ca-src", Namespace: "observability"}, Data: map[string]string{"ca.crt": "ca"}})
	objects, err := lokiStorage(context.Background(), reader, storageInstance(&obsv1alpha1.LokiObjectStorageSpec{
		S3CCO: &obsv1alpha1.S3CCOSpec{Bucket: "b", Region: "r"},
		TLS:   &obsv1alpha1.TLSSpec{CAConfigMap: &obsv1alpha1.ConfigMapKeySelector{Name: "ca-src", Key: "ca.crt"}},
	}))
	require.NoError(t, err)
	require.Len(t, objects, 2)
	ca := objects[1].(*corev1.ConfigMap)
	require.Equal(t, "coo-test-loki-storage-ca", ca.Name)
	require.Equal(t, map[string]string{"service-ca.crt": "ca"}, ca.Data)
}

func TestLokiStorageErrors(t *testing.T) {
	reader := storageReader(
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "source", Namespace: "observability"}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "ca-src", Namespace: "observability"}},
	)
	tests := []struct {
		name    string
		spec    *obsv1alpha1.LokiObjectStorageSpec
		wantErr string
	}{
		{
			name:    "missing secret key",
			spec:    &obsv1alpha1.LokiObjectStorageSpec{S3: &obsv1alpha1.S3Spec{AccessKeySecret: obsv1alpha1.SecretKeySelector{Name: "source", Key: "missing-secret-key"}}},
			wantErr: "missing-secret-key",
		},
		{
			name:    "missing secret",
			spec:    &obsv1alpha1.LokiObjectStorageSpec{GCS: &obsv1alpha1.GCSSpec{KeyJSONSecret: obsv1alpha1.SecretKeySelector{Name: "nonexistent", Key: "k"}}},
			wantErr: "nonexistent",
		},
		{
			name:    "missing CA key",
			spec:    &obsv1alpha1.LokiObjectStorageSpec{TLS: &obsv1alpha1.TLSSpec{CAConfigMap: &obsv1alpha1.ConfigMapKeySelector{Name: "ca-src", Key: "missing-ca-key"}}},
			wantErr: "missing-ca-key",
		},
		{
			name:    "no provider",
			spec:    &obsv1alpha1.LokiObjectStorageSpec{},
			wantErr: "no object storage provider configured",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := lokiStorage(context.Background(), reader, storageInstance(tt.spec))
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}
