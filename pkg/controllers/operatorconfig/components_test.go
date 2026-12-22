package operatorconfig

import (
	"strings"
	"testing"

	configv1 "github.com/openshift/api/config/v1"
	"gotest.tools/v3/assert"
	kflag "k8s.io/component-base/cli/flag"
)

var intermediateCiphers = []string{
	"TLS_AES_128_GCM_SHA256",
	"TLS_AES_256_GCM_SHA384",
	"TLS_CHACHA20_POLY1305_SHA256",
	"TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256",
	"TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256",
	"TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384",
	"TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384",
	"TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256",
	"TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305_SHA256",
}

func TestNewWebhookTLSConfig(t *testing.T) {
	for _, tc := range []struct {
		name           string
		profile        configv1.TLSProfileSpec
		expMinVersion  string
		expCiphers     []string
		expWarnings    int
		expError       bool
		checkCiphersFn func(*testing.T, []string)
	}{
		{
			name:          "empty profile defaults to intermediate",
			profile:       configv1.TLSProfileSpec{},
			expMinVersion: "VersionTLS12",
			expCiphers:    intermediateCiphers,
		},
		{
			name:          "intermediate profile",
			profile:       *configv1.TLSProfiles[configv1.TLSProfileIntermediateType],
			expMinVersion: "VersionTLS12",
			expCiphers:    intermediateCiphers,
		},
		{
			name:          "modern profile",
			profile:       *configv1.TLSProfiles[configv1.TLSProfileModernType],
			expMinVersion: "VersionTLS13",
			expCiphers: []string{
				"TLS_AES_128_GCM_SHA256",
				"TLS_AES_256_GCM_SHA384",
				"TLS_CHACHA20_POLY1305_SHA256",
			},
		},
		{
			name:          "old profile is raised to TLS 1.2",
			profile:       *configv1.TLSProfiles[configv1.TLSProfileOldType],
			expMinVersion: "VersionTLS12",
			checkCiphersFn: func(t *testing.T, ciphers []string) {
				assert.Assert(t, len(ciphers) > len(intermediateCiphers))
			},
			// At least the min version adjustment.
			expWarnings: -1,
		},
		{
			name: "custom profile with unsupported ciphers",
			profile: configv1.TLSProfileSpec{
				MinTLSVersion: configv1.VersionTLS12,
				Ciphers: []string{
					"ECDHE-RSA-AES128-GCM-SHA256",
					"FOO-BAR",
					"ECDHE-RSA-AES128-GCM-SHA256",
					"ECDHE-ECDSA-AES256-GCM-SHA384",
				},
			},
			expMinVersion: "VersionTLS12",
			expCiphers: []string{
				"TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256",
				"TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384",
			},
			expWarnings: 1,
		},
		{
			name: "custom profile without supported ciphers",
			profile: configv1.TLSProfileSpec{
				MinTLSVersion: configv1.VersionTLS12,
				Ciphers:       []string{"FOO-BAR"},
			},
			expError: true,
		},
		{
			// The ciphers of a custom profile are expressed with the OpenSSL
			// names, IANA names aren't recognized.
			name: "custom profile with IANA cipher names",
			profile: configv1.TLSProfileSpec{
				MinTLSVersion: configv1.VersionTLS12,
				Ciphers:       []string{"TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384"},
			},
			expError: true,
		},
		{
			name: "custom profile without ciphers",
			profile: configv1.TLSProfileSpec{
				MinTLSVersion: configv1.VersionTLS12,
			},
			expError: true,
		},
		{
			name: "custom profile without min version",
			profile: configv1.TLSProfileSpec{
				Ciphers: []string{"ECDHE-RSA-AES128-GCM-SHA256"},
			},
			expMinVersion: "VersionTLS12",
			expCiphers:    []string{"TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256"},
		},
		{
			name: "invalid min version",
			profile: configv1.TLSProfileSpec{
				MinTLSVersion: "VersionTLS99",
				Ciphers:       []string{"ECDHE-RSA-AES128-GCM-SHA256"},
			},
			expError: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := newWebhookTLSConfig(tc.profile)
			if tc.expError {
				assert.Assert(t, err != nil)
				return
			}
			assert.NilError(t, err)

			assert.Equal(t, cfg.minVersion, tc.expMinVersion)
			if tc.checkCiphersFn != nil {
				tc.checkCiphersFn(t, cfg.cipherSuites)
			} else {
				assert.DeepEqual(t, cfg.cipherSuites, tc.expCiphers)
			}
			switch {
			case tc.expWarnings < 0:
				assert.Assert(t, len(cfg.warnings) > 0)
			default:
				assert.Equal(t, len(cfg.warnings), tc.expWarnings, "warnings: %v", cfg.warnings)
			}

			// The values must be accepted by the admission webhook which
			// parses them with the same functions.
			cm := newEnvVarsConfigMap("ns", cfg, "")
			_, err = kflag.TLSVersion(cm.Data[TLSMinVersionKey])
			assert.NilError(t, err)
			assert.Assert(t, cm.Data[TLSCipherSuitesKey] != "")
			_, err = kflag.TLSCipherSuites(strings.Split(cm.Data[TLSCipherSuitesKey], ","))
			assert.NilError(t, err)
		})
	}
}

// TestNewWebhookTLSConfigWarnings checks that the warnings about the minimum
// TLS version and about the cipher suites are all reported.
func TestNewWebhookTLSConfigWarnings(t *testing.T) {
	cfg, err := newWebhookTLSConfig(configv1.TLSProfileSpec{
		MinTLSVersion: configv1.VersionTLS10,
		Ciphers:       []string{"FOO-BAR", "ECDHE-RSA-AES128-GCM-SHA256"},
	})
	assert.NilError(t, err)

	assert.Equal(t, len(cfg.warnings), 2, "warnings: %v", cfg.warnings)
	assert.Assert(t, strings.Contains(cfg.warnings[0], "minimum TLS version"), "warning: %s", cfg.warnings[0])
	assert.Assert(t, strings.Contains(cfg.warnings[1], "FOO-BAR"), "warning: %s", cfg.warnings[1])
}

func TestHashData(t *testing.T) {
	a := hashData(map[string]string{"a": "1", "b": "2"})
	assert.Equal(t, a, hashData(map[string]string{"b": "2", "a": "1"}))
	assert.Assert(t, a != hashData(map[string]string{"a": "1", "b": "3"}))
	// The key/value separator mustn't be ambiguous.
	assert.Assert(t, hashData(map[string]string{"a": "b=c"}) != hashData(map[string]string{"a=b": "c"}))
}
