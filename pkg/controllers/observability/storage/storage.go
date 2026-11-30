// Package storage materializes object-storage credentials and TLS resources for
// ObservabilityInstaller capabilities.
package storage

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	obsv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/observability/v1alpha1"
)

// Names identifies the generated storage resources.
type Names struct {
	Secret      string // Object storage credentials.
	TLSSecret   string // Client TLS certificate and key.
	CAConfigMap string // CA bundle for the object storage endpoint.
}

func newSecret(namespace, name string) *corev1.Secret {
	return &corev1.Secret{
		TypeMeta:   metav1.TypeMeta{Kind: "Secret", APIVersion: corev1.SchemeGroupVersion.String()},
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
	}
}

func newConfigMap(namespace, name string) *corev1.ConfigMap {
	return &corev1.ConfigMap{
		TypeMeta:   metav1.TypeMeta{Kind: "ConfigMap", APIVersion: corev1.SchemeGroupVersion.String()},
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
	}
}

// Inventory returns every object Materialize may create, for cleanup.
func Inventory(namespace string, names Names) []client.Object {
	return []client.Object{
		newSecret(namespace, names.Secret),
		newSecret(namespace, names.TLSSecret),
		newConfigMap(namespace, names.CAConfigMap),
	}
}

// Materialize copies referenced credentials and TLS material into objects
// owned by the operator, using the secret key names expected by tempo-operator.
// The credentials secret is always returned; TLS objects only when configured.
func Materialize(ctx context.Context, reader client.Reader, namespace string, spec *obsv1alpha1.ObjectStorageSpec, names Names) ([]client.Object, error) {
	getSecretKey := func(ref obsv1alpha1.SecretKeySelector) ([]byte, error) {
		secret := &corev1.Secret{}
		if err := reader.Get(ctx, client.ObjectKey{Namespace: namespace, Name: ref.Name}, secret); err != nil {
			return nil, fmt.Errorf("get secret %s: %w", ref.Name, err)
		}
		value, ok := secret.Data[ref.Key]
		if !ok {
			return nil, fmt.Errorf("secret %s missing key %q", ref.Name, ref.Key)
		}
		return value, nil
	}
	getConfigMapKey := func(ref obsv1alpha1.ConfigMapKeySelector) (string, error) {
		configMap := &corev1.ConfigMap{}
		if err := reader.Get(ctx, client.ObjectKey{Namespace: namespace, Name: ref.Name}, configMap); err != nil {
			return "", fmt.Errorf("get configmap %s: %w", ref.Name, err)
		}
		value, ok := configMap.Data[ref.Key]
		if !ok {
			return "", fmt.Errorf("configmap %s missing key %q", ref.Name, ref.Key)
		}
		return value, nil
	}

	credentials := newSecret(namespace, names.Secret)
	objects := []client.Object{credentials}
	if spec == nil {
		return objects, nil
	}

	if tls := spec.TLS; tls != nil {
		if tls.CAConfigMap != nil {
			ca, err := getConfigMapKey(*tls.CAConfigMap)
			if err != nil {
				return nil, fmt.Errorf("object storage CA: %w", err)
			}
			configMap := newConfigMap(namespace, names.CAConfigMap)
			configMap.Data = map[string]string{"service-ca.crt": ca}
			objects = append(objects, configMap)
		}
		data := map[string][]byte{}
		if tls.CertSecret != nil {
			cert, err := getSecretKey(*tls.CertSecret)
			if err != nil {
				return nil, fmt.Errorf("object storage TLS cert: %w", err)
			}
			data["tls.crt"] = cert
		}
		if tls.KeySecret != nil {
			key, err := getSecretKey(*tls.KeySecret)
			if err != nil {
				return nil, fmt.Errorf("object storage TLS key: %w", err)
			}
			data["tls.key"] = key
		}
		if len(data) > 0 {
			secret := newSecret(namespace, names.TLSSecret)
			secret.Data = data
			objects = append(objects, secret)
		}
	}

	var err error
	credentials.Data, err = credentialsData(spec, getSecretKey)
	if err != nil {
		return nil, fmt.Errorf("object storage credentials: %w", err)
	}
	return objects, nil
}

func credentialsData(spec *obsv1alpha1.ObjectStorageSpec, getSecretKey func(obsv1alpha1.SecretKeySelector) ([]byte, error)) (map[string][]byte, error) {
	var data map[string][]byte
	setOptional := func(key, value string) {
		if value != "" {
			data[key] = []byte(value)
		}
	}
	switch {
	case spec.S3 != nil:
		secret, err := getSecretKey(spec.S3.AccessKeySecret)
		if err != nil {
			return nil, err
		}
		data = map[string][]byte{
			"bucket":            []byte(spec.S3.Bucket),
			"endpoint":          []byte(spec.S3.Endpoint),
			"access_key_id":     []byte(spec.S3.AccessKeyID),
			"access_key_secret": secret,
		}
		setOptional("region", spec.S3.Region)
	case spec.S3STS != nil:
		data = map[string][]byte{
			"bucket":   []byte(spec.S3STS.Bucket),
			"role_arn": []byte(spec.S3STS.RoleARN),
			"region":   []byte(spec.S3STS.Region),
		}
	case spec.S3CCO != nil:
		data = map[string][]byte{
			"bucket": []byte(spec.S3CCO.Bucket),
			"region": []byte(spec.S3CCO.Region),
		}
	case spec.Azure != nil:
		key, err := getSecretKey(spec.Azure.AccountKeySecret)
		if err != nil {
			return nil, err
		}
		data = map[string][]byte{
			"container":    []byte(spec.Azure.Container),
			"account_name": []byte(spec.Azure.AccountName),
			"account_key":  key,
		}
	case spec.AzureWIF != nil:
		data = map[string][]byte{
			"container":    []byte(spec.AzureWIF.Container),
			"account_name": []byte(spec.AzureWIF.AccountName),
			"client_id":    []byte(spec.AzureWIF.ClientID),
			"tenant_id":    []byte(spec.AzureWIF.TenantID),
		}
		setOptional("audience", spec.AzureWIF.Audience)
	case spec.GCS != nil:
		key, err := getSecretKey(spec.GCS.KeyJSONSecret)
		if err != nil {
			return nil, err
		}
		data = map[string][]byte{
			"bucketname": []byte(spec.GCS.Bucket),
			"key.json":   key,
		}
	case spec.GCSWIF != nil:
		key, err := getSecretKey(spec.GCSWIF.KeyJSONSecret)
		if err != nil {
			return nil, err
		}
		data = map[string][]byte{
			"bucketname": []byte(spec.GCSWIF.Bucket),
			"key.json":   key,
		}
		setOptional("audience", spec.GCSWIF.Audience)
	}
	return data, nil
}
