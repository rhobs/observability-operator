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

func TestLoggingCapabilityRejectsUnsupportedStorageTLS(t *testing.T) {
	instance := &obsv1alpha1.ObservabilityInstaller{
		ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "observability"},
		Spec: obsv1alpha1.ObservabilityInstallerSpec{Capabilities: &obsv1alpha1.CapabilitiesSpec{
			Logging: &obsv1alpha1.LoggingSpec{
				CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{Enabled: true},
				LokiStack: &obsv1alpha1.LokiStackSpec{ObjectStorage: &obsv1alpha1.LokiObjectStorageSpec{
					S3:   &obsv1alpha1.S3Spec{},
					TLS: &obsv1alpha1.TLSSpec{CertSecret: &obsv1alpha1.SecretKeySelector{Name: "cert", Key: "tls.crt"}},
				}},
			},
		}},
	}
	_, err := New(Options{}).Desired(context.Background(), instance, fake.NewClientBuilder().Build())
	require.ErrorContains(t, err, "caConfigMap only")

	instance.Spec.Capabilities.Logging.LokiStack.ObjectStorage.TLS = &obsv1alpha1.TLSSpec{MinVersion: "1.3"}
	_, err = New(Options{}).Desired(context.Background(), instance, fake.NewClientBuilder().Build())
	require.ErrorContains(t, err, "does not support minVersion")

	// A provider is required even though the CEL rules normally enforce it.
	instance.Spec.Capabilities.Logging.LokiStack.ObjectStorage.TLS = nil
	instance.Spec.Capabilities.Logging.LokiStack.ObjectStorage.S3 = nil
	_, err = New(Options{}).Desired(context.Background(), instance, fake.NewClientBuilder().Build())
	require.ErrorContains(t, err, "exactly one object storage provider")
}

func TestLoggingCapabilityPlan(t *testing.T) {
	trueValue := true
	tests := []struct {
		name          string
		logging       *obsv1alpha1.LoggingSpec
		wantOperators bool
		wantOperands  bool
		deleting      bool
	}{
		{name: "capability absent"},
		{name: "capability disabled", logging: &obsv1alpha1.LoggingSpec{}},
		{
			name: "disabled with missing storage credentials",
			logging: &obsv1alpha1.LoggingSpec{LokiStack: &obsv1alpha1.LokiStackSpec{ObjectStorage: &obsv1alpha1.LokiObjectStorageSpec{
				S3: &obsv1alpha1.S3Spec{AccessKeySecret: obsv1alpha1.SecretKeySelector{Name: "missing", Key: "key"}},
			}}},
		},
		{
			name:     "deleting with missing storage credentials",
			deleting: true,
			logging: &obsv1alpha1.LoggingSpec{CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{Enabled: true}, LokiStack: &obsv1alpha1.LokiStackSpec{ObjectStorage: &obsv1alpha1.LokiObjectStorageSpec{
				S3: &obsv1alpha1.S3Spec{AccessKeySecret: obsv1alpha1.SecretKeySelector{Name: "missing", Key: "key"}},
			}}},
		},
		{
			name: "operators only",
			logging: &obsv1alpha1.LoggingSpec{CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{
				Operators: &obsv1alpha1.OperatorsSpec{Install: &trueValue},
			}},
			wantOperators: true,
		},
		{
			name: "capability enabled",
			logging: &obsv1alpha1.LoggingSpec{CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{
				Enabled: true,
			}, LokiStack: &obsv1alpha1.LokiStackSpec{ObjectStorage: &obsv1alpha1.LokiObjectStorageSpec{
				S3: &obsv1alpha1.S3Spec{AccessKeySecret: obsv1alpha1.SecretKeySelector{Name: "creds", Key: "key"}},
			}}},
			wantOperators: true,
			wantOperands:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			instance := &obsv1alpha1.ObservabilityInstaller{
				ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "observability"},
				Spec: obsv1alpha1.ObservabilityInstallerSpec{Capabilities: &obsv1alpha1.CapabilitiesSpec{
					Logging: tt.logging,
				}},
			}
			if tt.deleting {
				now := metav1.Now()
				instance.DeletionTimestamp = &now
			}
			plan, err := New(Options{}).Desired(context.Background(), instance, fakeClient())
			require.NoError(t, err)
			require.Equal(t, "logging", New(Options{}).Name())
			require.Len(t, New(Options{}).Operators(), 2)
			require.Equal(t, tt.wantOperators, New(Options{}).OperatorsDesired(instance))
			require.NotEmpty(t, New(Options{}).Inventory(instance), "inventory is required for cleanup while disabled")
			if tt.wantOperands {
				require.NotEmpty(t, plan)
			} else {
				require.Empty(t, plan)
			}
		})
	}
}

// fakeClient returns a client with the storage credentials secret used by
// the "capability enabled" test case.
func fakeClient() client.Client {
	return fake.NewClientBuilder().WithObjects(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "creds", Namespace: "observability"},
		Data:       map[string][]byte{"key": []byte("value")},
	}).Build()
}
