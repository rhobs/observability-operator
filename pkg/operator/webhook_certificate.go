package operator

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"

	admissionv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func (r *crAdmission) serviceDNSName() string {
	return webhookServiceName + "." + r.namespace + ".svc"
}

func (r *crAdmission) registerWebhook(ctx context.Context, hook *admissionv1.ValidatingWebhookConfiguration) (bool, error) {
	// Don't register a fail-closed webhook before service-ca issues its keypair.
	secret := &corev1.Secret{}
	key := client.ObjectKey{Namespace: r.namespace, Name: serviceCASecretName}
	if err := r.client.Get(ctx, key, secret); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	if len(secret.Data[corev1.TLSCertKey]) == 0 || len(secret.Data[corev1.TLSPrivateKeyKey]) == 0 {
		return false, nil
	}

	// Apply once per reconciliation, leaving caBundle to service-ca. During
	// bootstrap, subsequent polls only read the registration for CA injection.
	if hook.ResourceVersion == "" {
		if err := r.applyAdmissionResource(ctx, hook); err != nil {
			return false, err
		}
	} else if err := r.client.Get(ctx, client.ObjectKeyFromObject(hook), hook); err != nil {
		return false, err
	}
	var ca []byte
	for _, webhook := range hook.Webhooks {
		if webhook.Name == authorizationName {
			ca = webhook.ClientConfig.CABundle
			break
		}
	}
	if len(ca) == 0 {
		return false, nil
	}
	pair, err := r.servingCertificate(secret, ca)
	if err != nil {
		return false, fmt.Errorf("load authorization certificate: %w", err)
	}
	r.cert.Store(pair)
	return true, nil
}

// Only switch the listener to a certificate that matches the Service and the
// CA bundle currently published to the API server.
func (r *crAdmission) servingCertificate(secret *corev1.Secret, ca []byte) (*tls.Certificate, error) {
	pair, err := tls.X509KeyPair(secret.Data[corev1.TLSCertKey], secret.Data[corev1.TLSPrivateKeyKey])
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return nil, fmt.Errorf("invalid authorization webhook CA bundle")
	}
	if pair.Leaf == nil {
		pair.Leaf, err = x509.ParseCertificate(pair.Certificate[0])
		if err != nil {
			return nil, err
		}
	}
	if _, err := pair.Leaf.Verify(x509.VerifyOptions{DNSName: r.serviceDNSName(), Roots: roots}); err != nil {
		return nil, err
	}
	return &pair, nil
}
