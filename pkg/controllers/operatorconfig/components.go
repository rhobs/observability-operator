package operatorconfig

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	configv1 "github.com/openshift/api/config/v1"
	"github.com/openshift/library-go/pkg/crypto"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	kflag "k8s.io/component-base/cli/flag"
)

const (
	// name is the name of the controller.
	name = "operator-config"

	// AdmissionWebhookEnvVarsConfigMapName is the name of the ConfigMap
	// maintained by the operator and consumed by the prometheus-operator
	// admission webhook deployment through envFrom. Every key is always
	// present, so that the $(VAR) references in the deployment arguments
	// always resolve.
	AdmissionWebhookEnvVarsConfigMapName = "admission-webhook-envvars"

	// TLSMinVersionKey holds the value of the --web.tls-min-version argument
	// of the admission webhook.
	TLSMinVersionKey = "TLS_MIN_VERSION"

	// TLSCipherSuitesKey holds the value of the --web.tls-cipher-suites
	// argument of the admission webhook.
	TLSCipherSuitesKey = "TLS_CIPHER_SUITES"

	// ConfigHashAnnotation records the hash of the ConfigMap data.
	ConfigHashAnnotation = "observability.openshift.io/config-hash"

	// ConfigUpdatedAtAnnotation records when the ConfigMap data last changed
	// (RFC 3339). Admission webhook containers started before this time run
	// with outdated values.
	ConfigUpdatedAtAnnotation = "observability.openshift.io/config-updated-at"

	// AdmissionWebhookName is the value of the app.kubernetes.io/name label of
	// the admission webhook pods as well as the name of their container.
	AdmissionWebhookName = "prometheus-operator-admission-webhook"

	// The admission webhook supports only TLS versions >= 1.2.
	minSupportedTLSVersion = tls.VersionTLS12
)

// webhookTLSConfig is the TLS configuration of the admission webhook.
type webhookTLSConfig struct {
	minVersion   string
	cipherSuites []string
	// warnings lists the adjustments made to the cluster profile.
	warnings []string
}

func defaultTLSProfile() configv1.TLSProfileSpec {
	return *configv1.TLSProfiles[configv1.TLSProfileIntermediateType]
}

// newWebhookTLSConfig maps a TLS profile to the admission webhook arguments.
//
// The mapping follows the one of the cluster-monitoring-operator for the
// in-cluster admission webhook. An empty profile (e.g. when not running on
// OpenShift) means the default (Intermediate) profile. The returned values
// are always accepted by the admission webhook, the minimum version being
// raised to TLS 1.2 when the profile asks for less.
//
// A profile for which no cipher suite is supported returns an error rather
// than a default list: an empty --web.tls-cipher-suites value prevents the
// webhook from starting, and silently serving cipher suites that the cluster
// administrator excluded would weaken the configuration they asked for.
func newWebhookTLSConfig(profile configv1.TLSProfileSpec) (webhookTLSConfig, error) {
	var cfg webhookTLSConfig

	if profile.MinTLSVersion == "" && len(profile.Ciphers) == 0 {
		profile = defaultTLSProfile()
	}

	minVersion := string(profile.MinTLSVersion)
	if minVersion == "" {
		minVersion = string(defaultTLSProfile().MinTLSVersion)
	}
	id, err := crypto.TLSVersion(minVersion)
	if err != nil {
		return cfg, fmt.Errorf("invalid minimum TLS version %q: %w", minVersion, err)
	}
	if id < minSupportedTLSVersion {
		cfg.warnings = append(cfg.warnings, fmt.Sprintf("minimum TLS version %s isn't supported, using %s instead", minVersion, crypto.TLSVersionToNameOrDie(minSupportedTLSVersion)))
		minVersion = crypto.TLSVersionToNameOrDie(minSupportedTLSVersion)
	}
	cfg.minVersion = minVersion

	// Convert the OpenSSL cipher names to the IANA names and keep only the
	// ones accepted by the admission webhook, preserving the order.
	accepted := sets.New(kflag.TLSCipherPossibleValues()...)
	seen := sets.New[string]()
	for _, c := range profile.Ciphers {
		iana := crypto.OpenSSLToIANACipherSuites([]string{c})
		if len(iana) == 0 || !accepted.Has(iana[0]) {
			cfg.warnings = append(cfg.warnings, fmt.Sprintf("cipher suite %q isn't supported, ignoring it", c))
			continue
		}
		if seen.Has(iana[0]) {
			continue
		}
		seen.Insert(iana[0])
		cfg.cipherSuites = append(cfg.cipherSuites, iana[0])
	}
	if len(cfg.cipherSuites) == 0 {
		return cfg, fmt.Errorf("the TLS profile has no cipher suite supported by the admission webhook (ciphers: %q)", profile.Ciphers)
	}

	return cfg, nil
}

// newEnvVarsConfigMap renders the ConfigMap consumed by the admission webhook
// deployment. updatedAt is recorded in the ConfigUpdatedAtAnnotation
// annotation.
func newEnvVarsConfigMap(namespace string, cfg webhookTLSConfig, updatedAt string) *corev1.ConfigMap {
	data := map[string]string{
		TLSMinVersionKey:   cfg.minVersion,
		TLSCipherSuitesKey: strings.Join(cfg.cipherSuites, ","),
	}

	return &corev1.ConfigMap{
		TypeMeta: metav1.TypeMeta{
			APIVersion: corev1.SchemeGroupVersion.String(),
			Kind:       "ConfigMap",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      AdmissionWebhookEnvVarsConfigMapName,
			Namespace: namespace,
			Annotations: map[string]string{
				ConfigHashAnnotation:      hashData(data),
				ConfigUpdatedAtAnnotation: updatedAt,
			},
		},
		Data: data,
	}
}

// hashData returns a stable hash of the ConfigMap data.
func hashData(data map[string]string) string {
	// encoding/json sorts the map keys.
	b, err := json.Marshal(data)
	if err != nil {
		// Marshaling a map of strings can't fail.
		panic(err)
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
