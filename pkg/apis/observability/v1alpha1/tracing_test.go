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

func TestTracingSpecValidation(t *testing.T) {
	// Extract the validation rule directly from the source code annotation
	validationRule, err := extractTracingSpecValidationRule()
	require.NoError(t, err, "Failed to extract validation rule from source annotation")

	env, err := cel.NewEnv(cel.Variable("self", cel.MapType(cel.StringType, cel.DynType)))
	require.NoError(t, err)

	ast, issues := env.Compile(validationRule)
	require.Empty(t, issues)

	program, err := env.Program(ast)
	require.NoError(t, err)

	tests := []struct {
		name        string
		spec        TracingSpec
		expectValid bool
	}{
		{
			name: "tracing disabled - valid",
			spec: TracingSpec{
				CommonCapabilitiesSpec: CommonCapabilitiesSpec{
					Enabled: false,
				},
			},
			expectValid: true,
		},
		{
			name: "tracing disabled with storage - valid",
			spec: TracingSpec{
				CommonCapabilitiesSpec: CommonCapabilitiesSpec{
					Enabled: false,
				},
				Storage: &TracingStorageSpec{
					ObjectStorageSpec: &ObjectStorageSpec{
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
			name: "tracing enabled with storage - valid",
			spec: TracingSpec{
				CommonCapabilitiesSpec: CommonCapabilitiesSpec{
					Enabled: true,
				},
				Storage: &TracingStorageSpec{
					ObjectStorageSpec: &ObjectStorageSpec{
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
			name: "tracing enabled without storage - invalid",
			spec: TracingSpec{
				CommonCapabilitiesSpec: CommonCapabilitiesSpec{
					Enabled: true,
				},
			},
			expectValid: false,
		},
		{
			name: "tracing enabled with empty storage - invalid",
			spec: TracingSpec{
				CommonCapabilitiesSpec: CommonCapabilitiesSpec{
					Enabled: true,
				},
				Storage: &TracingStorageSpec{
					ObjectStorageSpec: &ObjectStorageSpec{},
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

			out, _, err := program.Eval(map[string]interface{}{
				"self": selfMap,
			})
			require.NoError(t, err)

			result := out.Value().(bool)
			if tt.expectValid {
				assert.True(t, result, "Expected configuration to be valid")
			} else {
				assert.False(t, result, "Expected configuration to be invalid")
			}
		})
	}
}

// extractTracingSpecValidationRule extracts the XValidation rule from the TracingSpec struct annotation
func extractTracingSpecValidationRule() (string, error) {
	// Read the source file directly since kubebuilder annotations are in comments
	sourceFile := "tracing.go"

	data, err := os.ReadFile(sourceFile)
	if err != nil {
		return "", fmt.Errorf("failed to read source file: %v", err)
	}

	content := string(data)

	// Find the TracingSpec struct and extract the XValidation rule
	structPattern := regexp.MustCompile(`// TracingSpec[^{]*?// \+kubebuilder:validation:XValidation:rule="([^"]+)"`)
	match := structPattern.FindStringSubmatch(content)
	if len(match) < 2 {
		return "", fmt.Errorf("XValidation rule not found in source")
	}

	return match[1], nil
}
