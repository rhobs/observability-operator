package logging

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	obsv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/observability/v1alpha1"
)

// storageInventory returns every storage object lokiStorage may create, for
// cleanup. LokiStack does not support client certificates, so there is no TLS
// secret.
func storageInventory(instance *obsv1alpha1.ObservabilityInstaller) []client.Object {
	return []client.Object{
		newSecret(instance.Namespace, lokiSecretName(instance)),
		newConfigMap(instance.Namespace, lokiStorageCAConfigMapName(instance)),
	}
}

// lokiStorage copies referenced credentials and the CA into objects owned by
// the operator, using the key names expected by loki-operator. The credentials
// secret is always returned; the CA ConfigMap only when configured.
// Unsupported TLS settings are rejected by Desired before this is called.
func lokiStorage(ctx context.Context, reader client.Reader, instance *obsv1alpha1.ObservabilityInstaller) ([]client.Object, error) {
	namespace := instance.Namespace
	spec := instance.Spec.GetCapabilities().GetLogging().GetLokiStack().GetStorage()
	credentials := newSecret(namespace, lokiSecretName(instance))
	objects := []client.Object{credentials}
	if spec == nil {
		return objects, nil
	}

	if tls := spec.GetTLS(); tls != nil && tls.CAConfigMap != nil {
		ref := tls.CAConfigMap
		configMap := &corev1.ConfigMap{}
		if err := reader.Get(ctx, client.ObjectKey{Namespace: namespace, Name: ref.Name}, configMap); err != nil {
			return nil, fmt.Errorf("object storage CA: get configmap %s: %w", ref.Name, err)
		}
		ca, ok := configMap.Data[ref.Key]
		if !ok {
			return nil, fmt.Errorf("object storage CA: configmap %s missing key %q", ref.Name, ref.Key)
		}
		caConfigMap := newConfigMap(namespace, lokiStorageCAConfigMapName(instance))
		caConfigMap.Data = map[string]string{"service-ca.crt": ca}
		objects = append(objects, caConfigMap)
	}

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
	var err error
	credentials.Data, err = credentialsData(spec, getSecretKey)
	if err != nil {
		return nil, fmt.Errorf("object storage credentials: %w", err)
	}
	return objects, nil
}

func credentialsData(spec *obsv1alpha1.LokiObjectStorageSpec, getSecretKey func(obsv1alpha1.SecretKeySelector) ([]byte, error)) (map[string][]byte, error) {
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
			"bucketnames":       []byte(spec.S3.Bucket),
			"endpoint":          []byte(spec.S3.Endpoint),
			"access_key_id":     []byte(spec.S3.AccessKeyID),
			"access_key_secret": secret,
		}
		setOptional("region", spec.S3.Region)
	case spec.S3STS != nil:
		data = map[string][]byte{
			"bucketnames": []byte(spec.S3STS.Bucket),
			"role_arn":    []byte(spec.S3STS.RoleARN),
		}
		setOptional("region", spec.S3STS.Region)
	case spec.S3CCO != nil:
		data = map[string][]byte{
			"bucketnames": []byte(spec.S3CCO.Bucket),
		}
		setOptional("region", spec.S3CCO.Region)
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
			"container":       []byte(spec.AzureWIF.Container),
			"account_name":    []byte(spec.AzureWIF.AccountName),
			"client_id":       []byte(spec.AzureWIF.ClientID),
			"tenant_id":       []byte(spec.AzureWIF.TenantID),
			"subscription_id": []byte(spec.AzureWIF.SubscriptionID),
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
	default:
		return nil, fmt.Errorf("no object storage provider configured")
	}
	if spec.Azure != nil || spec.AzureWIF != nil {
		// loki-operator requires the Azure cloud environment. The API has no environment field, so assume public Azure.
		data["environment"] = []byte("AzureGlobal")
	}
	return data, nil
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
