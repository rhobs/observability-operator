package logging

import (
	"strings"
	"testing"

	lokiv1 "github.com/grafana/loki/operator/api/loki/v1"
	clfv1 "github.com/openshift/cluster-logging-operator/api/observability/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"

	obsv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/observability/v1alpha1"
	"github.com/rhobs/observability-operator/pkg/controllers/util"
)

func TestLokiStack(t *testing.T) {
	newInstance := func(capabilities *obsv1alpha1.CapabilitiesSpec) *obsv1alpha1.ObservabilityInstaller {
		return &obsv1alpha1.ObservabilityInstaller{
			ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "test-ns"},
			Spec:       obsv1alpha1.ObservabilityInstallerSpec{Capabilities: capabilities},
		}
	}
	withStorage := func(storage *obsv1alpha1.LokiObjectStorageSpec) *obsv1alpha1.ObservabilityInstaller {
		return newInstance(&obsv1alpha1.CapabilitiesSpec{Logging: &obsv1alpha1.LoggingSpec{
			LokiStack: &obsv1alpha1.LokiStackSpec{Size: obsv1alpha1.SizeOneXPico, StorageClassName: "standard", Schemas: testSchemas, ObjectStorage: storage},
		}})
	}
	s3 := func(endpoint string) *obsv1alpha1.S3Spec {
		return &obsv1alpha1.S3Spec{Bucket: "test-bucket", Endpoint: endpoint}
	}

	tests := []struct {
		name            string
		instance        *obsv1alpha1.ObservabilityInstaller
		wantStorageType lokiv1.ObjectStorageSecretType
		wantMode        lokiv1.CredentialMode
		wantTLSCA       string
	}{
		{name: "nil capabilities", instance: newInstance(nil)},
		{name: "nil logging", instance: newInstance(&obsv1alpha1.CapabilitiesSpec{})},
		{name: "nil lokiStack", instance: newInstance(&obsv1alpha1.CapabilitiesSpec{Logging: &obsv1alpha1.LoggingSpec{}})},
		{name: "nil storage", instance: withStorage(nil)},
		{
			name:            "S3 storage",
			instance:        withStorage(&obsv1alpha1.LokiObjectStorageSpec{S3: s3("http://minio:9000")}),
			wantStorageType: lokiv1.ObjectStorageSecretS3,
			wantMode:        lokiv1.CredentialModeStatic,
		},
		{name: "S3STS", instance: withStorage(&obsv1alpha1.LokiObjectStorageSpec{S3STS: &obsv1alpha1.S3STSpec{}}), wantStorageType: lokiv1.ObjectStorageSecretS3, wantMode: lokiv1.CredentialModeToken},
		{name: "S3CCO", instance: withStorage(&obsv1alpha1.LokiObjectStorageSpec{S3CCO: &obsv1alpha1.S3CCOSpec{}}), wantStorageType: lokiv1.ObjectStorageSecretS3, wantMode: lokiv1.CredentialModeTokenCCO},
		{name: "Azure", instance: withStorage(&obsv1alpha1.LokiObjectStorageSpec{Azure: &obsv1alpha1.AzureSpec{}}), wantStorageType: lokiv1.ObjectStorageSecretAzure, wantMode: lokiv1.CredentialModeStatic},
		{name: "AzureWIF", instance: withStorage(&obsv1alpha1.LokiObjectStorageSpec{AzureWIF: &obsv1alpha1.AzureWIFSpec{}}), wantStorageType: lokiv1.ObjectStorageSecretAzure, wantMode: lokiv1.CredentialModeToken},
		{name: "GCS", instance: withStorage(&obsv1alpha1.LokiObjectStorageSpec{GCS: &obsv1alpha1.GCSSpec{}}), wantStorageType: lokiv1.ObjectStorageSecretGCS, wantMode: lokiv1.CredentialModeStatic},
		{name: "GCSWIF", instance: withStorage(&obsv1alpha1.LokiObjectStorageSpec{GCSWIF: &obsv1alpha1.GCSWIFSpec{}}), wantStorageType: lokiv1.ObjectStorageSecretGCS, wantMode: lokiv1.CredentialModeToken},
		{
			// Loki's TLS spec requires a CA configmap name, so an HTTPS endpoint
			// without a user CA must leave TLS unset and use the system CAs.
			name:            "S3 with HTTPS endpoint and no CA - leaves TLS unset",
			instance:        withStorage(&obsv1alpha1.LokiObjectStorageSpec{S3: s3("https://s3.amazonaws.com")}),
			wantStorageType: lokiv1.ObjectStorageSecretS3,
			wantMode:        lokiv1.CredentialModeStatic,
		},
		{
			name: "S3 with explicit TLS CA configmap - sets TLS CA reference",
			instance: withStorage(&obsv1alpha1.LokiObjectStorageSpec{
				S3:  s3("http://minio:9000"),
				TLS: &obsv1alpha1.TLSSpec{CAConfigMap: &obsv1alpha1.ConfigMapKeySelector{Name: "ca-configmap", Key: "ca.crt"}},
			}),
			wantStorageType: lokiv1.ObjectStorageSecretS3,
			wantMode:        lokiv1.CredentialModeStatic,
			wantTLSCA:       "coo-test-loki-storage-ca",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := lokiStack(tt.instance)

			require.NotNil(t, result)
			assert.Equal(t, lokiStackName(tt.instance), result.Name)
			assert.Equal(t, tt.instance.Namespace, result.Namespace)
			assert.Equal(t, tt.wantStorageType, result.Spec.Storage.Secret.Type)
			assert.Equal(t, tt.wantMode, result.Spec.Storage.Secret.CredentialMode)
			if tt.instance.Spec.GetCapabilities().GetLogging().GetLokiStack() != nil {
				assert.Equal(t, lokiv1.SizeOneXPico, result.Spec.Size)
				assert.Equal(t, "standard", result.Spec.StorageClassName)
				assert.Equal(t, []lokiv1.ObjectStorageSchema{{Version: lokiv1.ObjectStorageSchemaV13, EffectiveDate: "2026-09-01"}}, result.Spec.Storage.Schemas)
			}
			if tt.wantTLSCA == "" {
				assert.Nil(t, result.Spec.Storage.TLS)
			} else {
				require.NotNil(t, result.Spec.Storage.TLS)
				assert.Equal(t, tt.wantTLSCA, result.Spec.Storage.TLS.CA)
			}
		})
	}
}

func TestClusterLogForwarder(t *testing.T) {
	instance := &obsv1alpha1.ObservabilityInstaller{
		ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "test-ns"},
		Spec: obsv1alpha1.ObservabilityInstallerSpec{
			Capabilities: &obsv1alpha1.CapabilitiesSpec{
				Logging: &obsv1alpha1.LoggingSpec{
					CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{
						Enabled: true,
					},
					LokiStack: &obsv1alpha1.LokiStackSpec{
						Size:             obsv1alpha1.SizeOneXPico,
						StorageClassName: "standard",
						Schemas:          testSchemas,
					},
				},
			},
		},
	}

	result := clusterLogForwarder(instance)

	require.NotNil(t, result)
	assert.Equal(t, clusterLogForwarderName(instance), result.Name)
	assert.Equal(t, instance.Namespace, result.Namespace)
	assert.Equal(t, instance.Name+"-logging-collector", result.Spec.ServiceAccount.Name)

	require.Len(t, result.Spec.Outputs, 1)
	assert.Equal(t, "default-lokistack", result.Spec.Outputs[0].Name)
	assert.Equal(t, clfv1.OutputTypeLokiStack, result.Spec.Outputs[0].Type)
	assert.Equal(t, lokiStackName(instance), result.Spec.Outputs[0].LokiStack.Target.Name)
	assert.Equal(t, instance.Namespace, result.Spec.Outputs[0].LokiStack.Target.Namespace)

	require.Len(t, result.Spec.Pipelines, 1)
	assert.Equal(t, "default-logstore", result.Spec.Pipelines[0].Name)
	assert.Equal(t, []string{"application", "infrastructure"}, result.Spec.Pipelines[0].InputRefs)
	assert.Equal(t, []string{"default-lokistack"}, result.Spec.Pipelines[0].OutputRefs)
}

func TestLoggingServiceAccount(t *testing.T) {
	instance := &obsv1alpha1.ObservabilityInstaller{
		ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "test-ns"},
	}

	result := loggingServiceAccount(instance)

	require.NotNil(t, result)
	assert.Equal(t, "test-logging-collector", result.Name)
	assert.Equal(t, "test-ns", result.Namespace)
}

func TestLoggingCollectorRBAC(t *testing.T) {
	instance := &obsv1alpha1.ObservabilityInstaller{
		ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "test-ns"},
	}

	role, bindings := loggingCollectorRBAC(instance)

	require.NotNil(t, role)
	require.Len(t, bindings, 3)

	assert.Equal(t, "coo-7-test-ns-test-logging", role.Name)
	require.Len(t, role.Rules, 1)
	assert.Equal(t, []string{"loki.grafana.com"}, role.Rules[0].APIGroups)
	assert.Equal(t, []string{"application", "audit", "infrastructure"}, role.Rules[0].Resources)
	assert.Equal(t, []string{"create"}, role.Rules[0].Verbs)

	wantBindings := []struct {
		name    string
		roleRef string
	}{
		{name: "coo-7-test-ns-test-logging", roleRef: "coo-7-test-ns-test-logging"},
		{name: "coo-7-test-ns-test-logging-collect-application", roleRef: "collect-application-logs"},
		{name: "coo-7-test-ns-test-logging-collect-infrastructure", roleRef: "collect-infrastructure-logs"},
	}
	for i, want := range wantBindings {
		assert.Equal(t, want.name, bindings[i].Name)
		assert.Equal(t, want.roleRef, bindings[i].RoleRef.Name)
		require.Len(t, bindings[i].Subjects, 1)
		assert.Equal(t, "test-logging-collector", bindings[i].Subjects[0].Name)
		assert.Equal(t, "test-ns", bindings[i].Subjects[0].Namespace)
	}
}

// Generated names combine the namespace and installer name, so they can exceed
// name and label limits, or collide, even when both inputs are valid.
func TestGeneratedNames(t *testing.T) {
	long := func(nameLen int) *obsv1alpha1.ObservabilityInstaller {
		return &obsv1alpha1.ObservabilityInstaller{ObjectMeta: metav1.ObjectMeta{
			Namespace: strings.Repeat("n", 63), Name: strings.Repeat("i", nameLen),
		}}
	}

	// Labels stay valid for the longest namespaced object names.
	instance := long(63)
	for _, object := range append(New(Options{}).Inventory(instance), uiPlugin(instance)) {
		for key, value := range util.AddCommonLabels(object, instance.Name).GetLabels() {
			assert.Empty(t, validation.IsValidLabelValue(value), "%T %s label %s", object, object.GetName(), key)
		}
	}

	// Cluster-scoped RBAC names are bounded and distinct.
	role, bindings := loggingCollectorRBAC(long(253))
	assert.Empty(t, validation.IsDNS1123Subdomain(role.Name))
	names := map[string]bool{}
	for _, binding := range bindings {
		assert.Empty(t, validation.IsDNS1123Subdomain(binding.Name), binding.Name)
		names[binding.Name] = true
	}
	assert.Len(t, names, len(bindings), "binding names must be distinct")
	assert.Equal(t, role.Name, bindings[0].RoleRef.Name)

	// Hyphens cannot make different namespace/name pairs collide.
	firstRole, firstBindings := loggingCollectorRBAC(&obsv1alpha1.ObservabilityInstaller{ObjectMeta: metav1.ObjectMeta{Namespace: "a-b", Name: "c"}})
	secondRole, secondBindings := loggingCollectorRBAC(&obsv1alpha1.ObservabilityInstaller{ObjectMeta: metav1.ObjectMeta{Namespace: "a", Name: "b-c"}})
	assert.NotEqual(t, firstRole.Name, secondRole.Name)
	for i := range firstBindings {
		assert.NotEqual(t, firstBindings[i].Name, secondBindings[i].Name)
	}
}

var testSchemas = []obsv1alpha1.ObjectStorageSchema{{Version: obsv1alpha1.ObjectStorageSchemaV13, EffectiveDate: "2026-09-01"}}
