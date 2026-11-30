package storage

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

const ns = "test"

var names = Names{Secret: "creds", TLSSecret: "tls", CAConfigMap: "ca"}

func newReader(objects ...client.Object) client.Reader {
	return fake.NewClientBuilder().WithObjects(objects...).Build()
}

func byName(objects []client.Object) map[string]client.Object {
	m := map[string]client.Object{}
	for _, o := range objects {
		m[o.GetName()] = o
	}
	return m
}

func TestInventory(t *testing.T) {
	objects := Inventory(ns, names)
	require.Len(t, objects, 3)
	for _, o := range objects {
		require.Equal(t, ns, o.GetNamespace())
	}
	require.Contains(t, byName(objects), "creds")
	require.Contains(t, byName(objects), "tls")
	require.Contains(t, byName(objects), "ca")
}

func TestMaterializeCredentials(t *testing.T) {
	reader := newReader(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "source", Namespace: ns},
		Data:       map[string][]byte{"key": []byte("secret")},
	})
	ref := obsv1alpha1.SecretKeySelector{Name: "source", Key: "key"}

	tests := []struct {
		name string
		spec *obsv1alpha1.ObjectStorageSpec
		want map[string]string
	}{
		{name: "nil", spec: nil, want: nil},
		{name: "empty", spec: &obsv1alpha1.ObjectStorageSpec{}, want: nil},
		{
			name: "S3",
			spec: &obsv1alpha1.ObjectStorageSpec{S3: &obsv1alpha1.S3Spec{
				Bucket: "b", Endpoint: "https://s3.example", AccessKeyID: "id", Region: "r", AccessKeySecret: ref,
			}},
			want: map[string]string{"bucket": "b", "endpoint": "https://s3.example", "access_key_id": "id", "access_key_secret": "secret", "region": "r"},
		},
		{
			name: "S3STS",
			spec: &obsv1alpha1.ObjectStorageSpec{S3STS: &obsv1alpha1.S3STSpec{Bucket: "b", RoleARN: "arn", Region: "r"}},
			want: map[string]string{"bucket": "b", "role_arn": "arn", "region": "r"},
		},
		{
			name: "S3CCO",
			spec: &obsv1alpha1.ObjectStorageSpec{S3CCO: &obsv1alpha1.S3CCOSpec{Bucket: "b", Region: "r"}},
			want: map[string]string{"bucket": "b", "region": "r"},
		},
		{
			name: "Azure",
			spec: &obsv1alpha1.ObjectStorageSpec{Azure: &obsv1alpha1.AzureSpec{Container: "c", AccountName: "a", AccountKeySecret: ref}},
			want: map[string]string{"container": "c", "account_name": "a", "account_key": "secret"},
		},
		{
			name: "AzureWIF",
			spec: &obsv1alpha1.ObjectStorageSpec{AzureWIF: &obsv1alpha1.AzureWIFSpec{
				Container: "c", AccountName: "a", ClientID: "cid", TenantID: "tid", Audience: "aud",
			}},
			want: map[string]string{"container": "c", "account_name": "a", "client_id": "cid", "tenant_id": "tid", "audience": "aud"},
		},
		{
			name: "GCS",
			spec: &obsv1alpha1.ObjectStorageSpec{GCS: &obsv1alpha1.GCSSpec{Bucket: "b", KeyJSONSecret: ref}},
			want: map[string]string{"bucketname": "b", "key.json": "secret"},
		},
		{
			name: "GCSWIF",
			spec: &obsv1alpha1.ObjectStorageSpec{GCSWIF: &obsv1alpha1.GCSWIFSpec{Bucket: "b", KeyJSONSecret: ref, Audience: "aud"}},
			want: map[string]string{"bucketname": "b", "key.json": "secret", "audience": "aud"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			objects, err := Materialize(context.Background(), reader, ns, tt.spec, names)
			require.NoError(t, err)
			require.Len(t, objects, 1)
			secret := objects[0].(*corev1.Secret)
			require.Equal(t, "creds", secret.Name)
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

func TestMaterializeTLS(t *testing.T) {
	reader := newReader(
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "tls-src", Namespace: ns}, Data: map[string][]byte{"crt": []byte("cert"), "key": []byte("private")}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "ca-src", Namespace: ns}, Data: map[string]string{"ca.crt": "ca"}},
	)
	objects, err := Materialize(context.Background(), reader, ns, &obsv1alpha1.ObjectStorageSpec{
		TLS: &obsv1alpha1.TLSSpec{
			CAConfigMap: &obsv1alpha1.ConfigMapKeySelector{Name: "ca-src", Key: "ca.crt"},
			CertSecret:  &obsv1alpha1.SecretKeySelector{Name: "tls-src", Key: "crt"},
			KeySecret:   &obsv1alpha1.SecretKeySelector{Name: "tls-src", Key: "key"},
		},
	}, names)
	require.NoError(t, err)
	got := byName(objects)
	require.Len(t, got, 3)
	require.Equal(t, map[string][]byte{"tls.crt": []byte("cert"), "tls.key": []byte("private")}, got["tls"].(*corev1.Secret).Data)
	require.Equal(t, map[string]string{"service-ca.crt": "ca"}, got["ca"].(*corev1.ConfigMap).Data)
}

func TestMaterializeErrors(t *testing.T) {
	reader := newReader(
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "source", Namespace: ns}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "ca-src", Namespace: ns}},
	)
	tests := []struct {
		name    string
		spec    *obsv1alpha1.ObjectStorageSpec
		wantErr string
	}{
		{
			name:    "missing secret key",
			spec:    &obsv1alpha1.ObjectStorageSpec{S3: &obsv1alpha1.S3Spec{AccessKeySecret: obsv1alpha1.SecretKeySelector{Name: "source", Key: "missing-secret-key"}}},
			wantErr: "missing-secret-key",
		},
		{
			name:    "missing secret",
			spec:    &obsv1alpha1.ObjectStorageSpec{GCS: &obsv1alpha1.GCSSpec{KeyJSONSecret: obsv1alpha1.SecretKeySelector{Name: "nonexistent", Key: "k"}}},
			wantErr: "nonexistent",
		},
		{
			name:    "missing CA key",
			spec:    &obsv1alpha1.ObjectStorageSpec{TLS: &obsv1alpha1.TLSSpec{CAConfigMap: &obsv1alpha1.ConfigMapKeySelector{Name: "ca-src", Key: "missing-ca-key"}}},
			wantErr: "missing-ca-key",
		},
		{
			name:    "missing TLS key",
			spec:    &obsv1alpha1.ObjectStorageSpec{TLS: &obsv1alpha1.TLSSpec{KeySecret: &obsv1alpha1.SecretKeySelector{Name: "source", Key: "missing-tls-key"}}},
			wantErr: "missing-tls-key",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Materialize(context.Background(), reader, ns, tt.spec, names)
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}
