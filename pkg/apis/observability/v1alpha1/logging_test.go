package v1alpha1

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/google/cel-go/cel"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// extractLoggingSpecValidationRules extracts every XValidation rule from the
// LoggingSpec struct annotations. All rules must hold for a spec to be valid.
func extractLoggingSpecValidationRules() ([]string, error) {
	// Read the source file directly since kubebuilder annotations are in comments
	data, err := os.ReadFile("logging.go")
	if err != nil {
		return nil, fmt.Errorf("failed to read source file: %v", err)
	}

	// Find the LoggingSpec comment block, then every XValidation rule in it.
	block := regexp.MustCompile(`(?s)// LoggingSpec .*?\ntype LoggingSpec struct`).Find(data)
	if block == nil {
		return nil, fmt.Errorf("LoggingSpec not found in source")
	}
	var rules []string
	for _, match := range regexp.MustCompile(`// \+kubebuilder:validation:XValidation:rule="([^"]+)"`).FindAllSubmatch(block, -1) {
		rules = append(rules, string(match[1]))
	}
	if len(rules) == 0 {
		return nil, fmt.Errorf("XValidation rules not found in source")
	}
	return rules, nil
}

func TestLoggingSpecValidation(t *testing.T) {
	// Extract the validation rules directly from the source code annotations
	validationRules, err := extractLoggingSpecValidationRules()
	require.NoError(t, err, "Failed to extract validation rules from source annotations")
	require.Len(t, validationRules, 4)

	env, err := cel.NewEnv(cel.Variable("self", cel.MapType(cel.StringType, cel.DynType)))
	require.NoError(t, err)

	var programs []cel.Program
	for _, rule := range validationRules {
		ast, issues := env.Compile(rule)
		require.Empty(t, issues)
		program, err := env.Program(ast)
		require.NoError(t, err)
		programs = append(programs, program)
	}

	azureWIF := func(subscriptionID string) *LokiStackSpec {
		return &LokiStackSpec{
			StorageClassName: "gp3",
			Size:             "1x.small",
			Schemas:          testSchemas,
			ObjectStorage: &LokiObjectStorageSpec{
				AzureWIF: &AzureWIFSpec{
					Container:      "container",
					AccountName:    "account",
					ClientID:       "client",
					TenantID:       "tenant",
					SubscriptionID: subscriptionID,
				},
			},
		}
	}

	withStorage := func(storage *LokiObjectStorageSpec) *LokiStackSpec {
		return &LokiStackSpec{StorageClassName: "gp3", Size: "1x.small", Schemas: testSchemas, ObjectStorage: storage}
	}
	enabled := CommonCapabilitiesSpec{Enabled: true}

	tests := []struct {
		name        string
		spec        LoggingSpec
		expectValid bool
	}{
		{
			name:        "logging enabled with s3STS and region - valid",
			spec:        LoggingSpec{CommonCapabilitiesSpec: enabled, LokiStack: withStorage(&LokiObjectStorageSpec{S3STS: &S3STSpec{Bucket: "b", RoleARN: "arn", Region: "us-east-1"}})},
			expectValid: true,
		},
		{
			name:        "logging enabled with s3STS without region - invalid",
			spec:        LoggingSpec{CommonCapabilitiesSpec: enabled, LokiStack: withStorage(&LokiObjectStorageSpec{S3STS: &S3STSpec{Bucket: "b", RoleARN: "arn"}})},
			expectValid: false,
		},
		{
			name:        "logging enabled with s3CCO and region - valid",
			spec:        LoggingSpec{CommonCapabilitiesSpec: enabled, LokiStack: withStorage(&LokiObjectStorageSpec{S3CCO: &S3CCOSpec{Bucket: "b", Region: "us-east-1"}})},
			expectValid: true,
		},
		{
			name:        "logging enabled with s3CCO without region - invalid",
			spec:        LoggingSpec{CommonCapabilitiesSpec: enabled, LokiStack: withStorage(&LokiObjectStorageSpec{S3CCO: &S3CCOSpec{Bucket: "b"}})},
			expectValid: false,
		},
		{
			name: "logging enabled with azureWIF and subscriptionID - valid",
			spec: LoggingSpec{
				CommonCapabilitiesSpec: CommonCapabilitiesSpec{Enabled: true},
				LokiStack:              azureWIF("subscription"),
			},
			expectValid: true,
		},
		{
			name: "logging enabled with azureWIF without subscriptionID - invalid",
			spec: LoggingSpec{
				CommonCapabilitiesSpec: CommonCapabilitiesSpec{Enabled: true},
				LokiStack:              azureWIF(""),
			},
			expectValid: false,
		},
		{
			name: "logging disabled with azureWIF without subscriptionID - invalid",
			spec: LoggingSpec{
				CommonCapabilitiesSpec: CommonCapabilitiesSpec{Enabled: false},
				LokiStack:              azureWIF(""),
			},
			expectValid: false,
		},
		{
			name: "logging disabled - valid",
			spec: LoggingSpec{
				CommonCapabilitiesSpec: CommonCapabilitiesSpec{
					Enabled: false,
				},
			},
			expectValid: true,
		},
		{
			name: "logging disabled without lokiStack - valid",
			spec: LoggingSpec{
				CommonCapabilitiesSpec: CommonCapabilitiesSpec{
					Enabled: false,
				},
				LokiStack: &LokiStackSpec{
					StorageClassName: "gp3",
					Size:             "1x.small",
					Schemas:          testSchemas,
				},
			},
			expectValid: true,
		},
		{
			name: "logging enabled with lokiStack and object storage - valid",
			spec: LoggingSpec{
				CommonCapabilitiesSpec: CommonCapabilitiesSpec{
					Enabled: true,
				},
				LokiStack: &LokiStackSpec{
					StorageClassName: "gp3",
					Size:             "1x.small",
					Schemas:          testSchemas,
					ObjectStorage: &LokiObjectStorageSpec{
						S3: &S3Spec{
							Bucket:          "test-bucket",
							Endpoint:        "test-endpoint",
							AccessKeyID:     "test-access-key",
							AccessKeySecret: SecretKeySelector{Name: "test-secret", Key: "key"},
						},
					},
				},
			},
			expectValid: true,
		},
		{
			name: "logging enabled without lokiStack - invalid",
			spec: LoggingSpec{
				CommonCapabilitiesSpec: CommonCapabilitiesSpec{
					Enabled: true,
				},
			},
			expectValid: false,
		},
		{
			name: "logging enabled with lokiStack but no object storage - invalid",
			spec: LoggingSpec{
				CommonCapabilitiesSpec: CommonCapabilitiesSpec{
					Enabled: true,
				},
				LokiStack: &LokiStackSpec{
					StorageClassName: "gp3",
					Size:             "1x.small",
					Schemas:          testSchemas,
				},
			},
			expectValid: false,
		},
		{
			name: "logging enabled with lokiStack and empty object storage - invalid",
			spec: LoggingSpec{
				CommonCapabilitiesSpec: CommonCapabilitiesSpec{
					Enabled: true,
				},
				LokiStack: &LokiStackSpec{
					StorageClassName: "gp3",
					Size:             "1x.small",
					Schemas:          testSchemas,
					ObjectStorage:    &LokiObjectStorageSpec{},
				},
			},
			expectValid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Convert the struct to a map for CEL evaluation
			selfMap, err := structToMap(tt.spec)
			require.NoError(t, err, "Failed to convert struct to map")

			result := true
			for _, program := range programs {
				out, _, err := program.Eval(map[string]interface{}{
					"self": selfMap,
				})
				require.NoError(t, err)
				result = result && out.Value().(bool)
			}

			if tt.expectValid {
				assert.True(t, result, "Expected configuration to be valid")
			} else {
				assert.False(t, result, "Expected configuration to be invalid")
			}
		})
	}
}

var testSchemas = []ObjectStorageSchema{{Version: ObjectStorageSchemaV13, EffectiveDate: "2026-09-01"}}
