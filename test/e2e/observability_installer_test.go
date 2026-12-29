package e2e

import (
	"context"
	_ "embed"
	"regexp"
	"strings"
	"testing"
	"time"

	olmv1alpha1 "github.com/operator-framework/api/pkg/operators/v1alpha1"
	"github.com/stretchr/testify/require"
	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	yamlutil "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/controller-runtime/pkg/client"

	obsv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/observability/v1alpha1"
)

var (
	//go:embed traces_seaweedfs.yaml
	seaweedfsManifests string
	//go:embed traces_telemetrygen.yaml
	telemetrygenManifest string
	//go:embed traces_verify.yaml
	verifyTracesManifests string
)

func TestObservabilityInstallerController(t *testing.T) {
	if !f.IsOpenshiftCluster {
		t.Skip("The tests are skipped on non-ocp cluster")
	}

	assertCRDExists(t, "observabilityinstallers.observability.openshift.io")

	// Deploy SeaweedFS once for all subtests: both the tracing and logging
	// capabilities use it as their S3 backend. It is cleaned up only after
	// all subtests have finished, so a subtest never races against a
	// terminating seaweedfs namespace when re-applying the manifests.
	ctx := context.Background()
	for _, doc := range strings.Split(seaweedfsManifests, "---") {
		if strings.TrimSpace(doc) == "" {
			continue
		}
		obj := deployManifest(t, doc)
		f.CleanUp(t, func() { f.K8sClient.Delete(ctx, obj) })
	}

	t.Run("ObservabilityInstallerTracing", testObservabilityInstallerTracing)
	t.Run("ObservabilityInstallerLogging", testObservabilityInstallerLogging)
	t.Run("ObservabilityInstallerEmptySpec", testObservabilityInstallerEmptySpec)
}

func testObservabilityInstallerTracing(t *testing.T) {
	f.DumpOnFailure(t, f.DebugNamespaces(f.OperatorNamespace, "tracing-observability"))
	ctx := context.Background()

	approveSubscriptionsAutomatically(t)

	operandNamespace := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "tracing-observability",
		},
	}
	err := f.K8sClient.Create(ctx, operandNamespace)
	require.NoError(t, err)
	f.CleanUp(t, func() { f.K8sClient.Delete(ctx, operandNamespace) })

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "seaweedfs",
			Namespace: operandNamespace.Name,
		},
		Data: map[string][]byte{
			"access_key_secret": []byte("supersecret"),
		},
	}
	err = f.K8sClient.Create(ctx, secret)
	require.NoError(t, err)
	f.CleanUp(t, func() { f.K8sClient.Delete(ctx, secret) })

	// Create ObservabilityInstaller resource
	obsInstaller := &obsv1alpha1.ObservabilityInstaller{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "coo",
			Namespace: operandNamespace.Name,
		},
		Spec: obsv1alpha1.ObservabilityInstallerSpec{
			Capabilities: &obsv1alpha1.CapabilitiesSpec{
				Tracing: &obsv1alpha1.TracingSpec{
					CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{
						Enabled: true,
					},
					Storage: &obsv1alpha1.TracingStorageSpec{
						ObjectStorageSpec: &obsv1alpha1.TracingObjectStorageSpec{
							S3: &obsv1alpha1.S3Spec{
								Bucket:      "tempo",
								Endpoint:    "http://seaweedfs.seaweedfs.svc:8333",
								AccessKeyID: "tempo",
								AccessKeySecret: obsv1alpha1.SecretKeySelector{
									Key:  "access_key_secret",
									Name: "seaweedfs",
								},
							},
						},
					},
				},
			},
		},
	}

	f.CleanUp(t, func() {
		f.K8sClient.Delete(ctx, obsInstaller)
	})

	// Create the resource
	err = f.K8sClient.Create(ctx, obsInstaller)
	assert.NilError(t, err, "Failed to create ObservabilityInstaller resource")

	// Verify resource exists
	var createdClusterObs obsv1alpha1.ObservabilityInstaller
	err = f.K8sClient.Get(ctx, types.NamespacedName{Name: "coo", Namespace: operandNamespace.Name}, &createdClusterObs)
	assert.NilError(t, err, "Failed to get ObservabilityInstaller resource")

	// Wait for Tempo to be ready
	err = wait.PollUntilContextTimeout(ctx, 1*time.Second, 5*time.Minute, true, func(ctx context.Context) (bool, error) {
		var instance obsv1alpha1.ObservabilityInstaller
		err := f.K8sClient.Get(ctx, types.NamespacedName{Name: "coo", Namespace: operandNamespace.Name}, &instance)
		if apierrors.IsNotFound(err) {
			return false, nil
		}

		t.Logf("Tempo status: %s\n", instance.Status.Tempo)
		r, _ := regexp.Compile(`tracing-observability/coo \([0-9]+.*\)`)
		if r.MatchString(instance.Status.Tempo) {
			return true, nil
		}

		return false, nil
	})
	require.NoError(t, err)

	// Wait for collector to be ready
	err = wait.PollUntilContextTimeout(ctx, 1*time.Second, 5*time.Minute, true, func(ctx context.Context) (bool, error) {
		var instance obsv1alpha1.ObservabilityInstaller
		err := f.K8sClient.Get(ctx, types.NamespacedName{Name: "coo", Namespace: operandNamespace.Name}, &instance)
		if apierrors.IsNotFound(err) {
			return false, nil
		}

		t.Logf("OTEL status: %s\n", instance.Status.OpenTelemetry)
		r, _ := regexp.Compile(`tracing-observability/coo \([0-9]+.*\)`)
		if r.MatchString(instance.Status.OpenTelemetry) {
			return true, nil
		}

		return false, nil
	})
	require.NoError(t, err)

	// Wait for tempo-coo-ingester StatefulSet to be ready
	err = wait.PollUntilContextTimeout(ctx, 1*time.Second, 5*time.Minute, true, func(ctx context.Context) (bool, error) {
		var sts appsv1.StatefulSet
		err := f.K8sClient.Get(ctx, types.NamespacedName{Name: "tempo-coo-ingester", Namespace: operandNamespace.Name}, &sts)
		if apierrors.IsNotFound(err) {
			t.Log("tempo-coo-ingester StatefulSet not found yet")
			return false, nil
		}
		if err != nil {
			return false, err
		}

		if sts.Status.ReadyReplicas == *sts.Spec.Replicas && sts.Status.ReadyReplicas > 0 {
			t.Logf("tempo-coo-ingester StatefulSet is ready (%d/%d replicas)", sts.Status.ReadyReplicas, *sts.Spec.Replicas)
			return true, nil
		}

		t.Logf("tempo-coo-ingester StatefulSet not ready yet (%d/%d replicas)", sts.Status.ReadyReplicas, *sts.Spec.Replicas)
		return false, nil
	})
	require.NoError(t, err)

	telemetrygenObj := deployManifest(t, telemetrygenManifest)
	f.CleanUp(t, func() { f.K8sClient.Delete(ctx, telemetrygenObj) })
	f.CleanUp(t, func() { f.K8sClient.Delete(ctx, telemetrygenObj) })
	err = jobHasCompleted(t, telemetrygenObj.GetName(), operandNamespace.Name, time.Minute)
	require.NoError(t, err)

	for _, doc := range strings.Split(verifyTracesManifests, "---") {
		if strings.TrimSpace(doc) == "" {
			continue
		}
		obj := deployManifest(t, doc)
		f.CleanUp(t, func() { f.K8sClient.Delete(ctx, obj) })
	}
	// The verify job retries internally for up to ~5 minutes: traces are not
	// immediately searchable after generation (eventual consistency in Tempo).
	err = jobHasCompleted(t, "verify-traces-traceql-grpc", operandNamespace.Name, 7*time.Minute)
	require.NoError(t, err)

	// Delete the resource
	err = f.K8sClient.Delete(ctx, &createdClusterObs)
	assert.NilError(t, err, "Failed to delete ObservabilityInstaller resource")

	// Verify resource is deleted
	err = wait.PollUntilContextTimeout(ctx, 1*time.Second, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		var deletedClusterObs obsv1alpha1.ObservabilityInstaller
		err := f.K8sClient.Get(ctx, types.NamespacedName{Name: "coo", Namespace: operandNamespace.Name}, &deletedClusterObs)
		if apierrors.IsNotFound(err) {
			return true, nil
		}

		return false, nil
	})
	require.NoError(t, err)
}

// testObservabilityInstallerEmptySpec verifies that the controller handles an
// ObservabilityInstaller with spec: {} gracefully — no panic, no operands deployed.
//
// Regression test for: nil pointer dereference when Capabilities is nil.
func testObservabilityInstallerEmptySpec(t *testing.T) {
	ctx := context.Background()

	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{GenerateName: "obs-empty-spec-test-"},
	}
	err := f.K8sClient.Create(ctx, ns)
	require.NoError(t, err)
	f.CleanUp(t, func() { f.K8sClient.Delete(ctx, ns) })

	obsInstaller := &obsv1alpha1.ObservabilityInstaller{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "empty-spec",
			Namespace: ns.Name,
		},
		Spec: obsv1alpha1.ObservabilityInstallerSpec{},
	}
	f.CleanUp(t, func() { f.K8sClient.Delete(ctx, obsInstaller) })

	err = f.K8sClient.Create(ctx, obsInstaller)
	require.NoError(t, err, "creating ObservabilityInstaller with empty spec should succeed")

	// Give the controller time to reconcile. A panic would restart the pod;
	// a nil-pointer dereference in updateStatus would show up as a crash loop.
	time.Sleep(30 * time.Second)

	// Operator deployment must still be available — if the controller panicked
	// it would be crash-looping and AvailableReplicas would drop to zero.
	var operatorDeploy appsv1.Deployment
	err = f.K8sClient.Get(ctx, types.NamespacedName{
		Name:      "observability-operator",
		Namespace: f.OperatorNamespace,
	}, &operatorDeploy)
	require.NoError(t, err, "observability-operator deployment must exist")
	require.Greater(t, operatorDeploy.Status.AvailableReplicas, int32(0),
		"observability-operator must have available replicas (controller must not be crash-looping)")

	// No TempoStack should exist in the test namespace — tracing is not enabled.
	var stsList appsv1.StatefulSetList
	err = f.K8sClient.List(ctx, &stsList, client.InNamespace(ns.Name))
	require.NoError(t, err)
	for _, sts := range stsList.Items {
		t.Errorf("unexpected StatefulSet %q in namespace %q — no operands should be deployed for empty spec", sts.Name, ns.Name)
	}

	// No OpenTelemetryCollector Deployment should exist in the test namespace.
	var deployList appsv1.DeploymentList
	err = f.K8sClient.List(ctx, &deployList, client.InNamespace(ns.Name))
	require.NoError(t, err)
	for _, d := range deployList.Items {
		t.Errorf("unexpected Deployment %q in namespace %q — no operands should be deployed for empty spec", d.Name, ns.Name)
	}

	// Status fields must remain empty — tracing.enabled is false.
	var current obsv1alpha1.ObservabilityInstaller
	err = f.K8sClient.Get(ctx, types.NamespacedName{Name: obsInstaller.Name, Namespace: ns.Name}, &current)
	require.NoError(t, err)
	assert.Equal(t, "", current.Status.Tempo, "Status.Tempo must be empty when tracing is not enabled")
	assert.Equal(t, "", current.Status.OpenTelemetry, "Status.OpenTelemetry must be empty when tracing is not enabled")

	// Clean deletion must work without errors.
	err = f.K8sClient.Delete(ctx, obsInstaller)
	require.NoError(t, err, "deleting ObservabilityInstaller with empty spec should succeed")

	err = wait.PollUntilContextTimeout(ctx, 1*time.Second, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		var deleted obsv1alpha1.ObservabilityInstaller
		err := f.K8sClient.Get(ctx, types.NamespacedName{Name: obsInstaller.Name, Namespace: ns.Name}, &deleted)
		if err == nil {
			return false, nil
		}
		if apierrors.IsNotFound(err) {
			return true, nil
		}
		return false, err
	})
	require.NoError(t, err, "ObservabilityInstaller with empty spec should be fully deleted")
}

func TestObservabilityInstallerValidation(t *testing.T) {
	assertCRDExists(t, "observabilityinstallers.observability.openshift.io")

	ctx := context.Background()
	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{GenerateName: "obs-installer-validation-"},
	}
	err := f.K8sClient.Create(ctx, ns)
	require.NoError(t, err)
	f.CleanUp(t, func() { f.K8sClient.Delete(ctx, ns) })

	s3Spec := &obsv1alpha1.S3Spec{
		Bucket:          "test-bucket",
		Endpoint:        "test-endpoint",
		AccessKeyID:     "test-access-key",
		AccessKeySecret: obsv1alpha1.SecretKeySelector{Name: "test-secret", Key: "key"},
	}

	tests := []struct {
		name        string
		spec        obsv1alpha1.ObservabilityInstallerSpec
		expectValid bool
	}{
		{
			name: "tracing disabled - valid",
			spec: obsv1alpha1.ObservabilityInstallerSpec{
				Capabilities: &obsv1alpha1.CapabilitiesSpec{
					Tracing: &obsv1alpha1.TracingSpec{
						CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{Enabled: false},
					},
				},
			},
			expectValid: true,
		},
		{
			name: "tracing disabled with storage - valid",
			spec: obsv1alpha1.ObservabilityInstallerSpec{
				Capabilities: &obsv1alpha1.CapabilitiesSpec{
					Tracing: &obsv1alpha1.TracingSpec{
						CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{Enabled: false},
						Storage: &obsv1alpha1.TracingStorageSpec{
							ObjectStorageSpec: &obsv1alpha1.TracingObjectStorageSpec{S3: s3Spec},
						},
					},
				},
			},
			expectValid: true,
		},
		{
			name: "tracing enabled with storage - valid",
			spec: obsv1alpha1.ObservabilityInstallerSpec{
				Capabilities: &obsv1alpha1.CapabilitiesSpec{
					Tracing: &obsv1alpha1.TracingSpec{
						CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{Enabled: true},
						Storage: &obsv1alpha1.TracingStorageSpec{
							ObjectStorageSpec: &obsv1alpha1.TracingObjectStorageSpec{S3: s3Spec},
						},
					},
				},
			},
			expectValid: true,
		},
		{
			name: "tracing enabled without storage - invalid",
			spec: obsv1alpha1.ObservabilityInstallerSpec{
				Capabilities: &obsv1alpha1.CapabilitiesSpec{
					Tracing: &obsv1alpha1.TracingSpec{
						CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{Enabled: true},
					},
				},
			},
			expectValid: false,
		},
		{
			name: "tracing enabled with empty storage - invalid",
			spec: obsv1alpha1.ObservabilityInstallerSpec{
				Capabilities: &obsv1alpha1.CapabilitiesSpec{
					Tracing: &obsv1alpha1.TracingSpec{
						CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{Enabled: true},
						Storage: &obsv1alpha1.TracingStorageSpec{
							ObjectStorageSpec: &obsv1alpha1.TracingObjectStorageSpec{},
						},
					},
				},
			},
			expectValid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			installer := &obsv1alpha1.ObservabilityInstaller{
				ObjectMeta: metav1.ObjectMeta{
					GenerateName: "validation-",
					Namespace:    ns.Name,
				},
				Spec: tt.spec,
			}
			err := f.K8sClient.Create(ctx, installer)
			if tt.expectValid {
				assert.NilError(t, err, "expected ObservabilityInstaller to be created successfully")
				f.CleanUp(t, func() { f.K8sClient.Delete(ctx, installer) })
			} else {
				assert.ErrorContains(t, err, "Storage configuration is required when tracing is enabled")
			}
		})
	}
}

// approveSubscriptionsAutomatically sets Automatic install plan approval on
// the subscriptions in the operator namespace. The ObservabilityInstaller
// installs operators via subscriptions in the same namespace, and OLM approves
// install plans per namespace.
func approveSubscriptionsAutomatically(t *testing.T) {
	ctx := context.Background()
	subs := &olmv1alpha1.SubscriptionList{}
	require.NoError(t, f.K8sClient.List(ctx, subs, client.InNamespace(f.OperatorNamespace)))
	for _, sub := range subs.Items {
		sub.Spec.InstallPlanApproval = olmv1alpha1.ApprovalAutomatic
		require.NoError(t, f.K8sClient.Update(ctx, &sub))
	}
}

func deployManifest(t *testing.T, manifest string) client.Object {
	// Create an unstructured object to decode the YAML into
	obj := &unstructured.Unstructured{}
	// Use the YAML decoder to convert the YAML string into the unstructured object
	decoder := yamlutil.NewYAMLOrJSONDecoder(strings.NewReader(manifest), 100)
	err := decoder.Decode(&obj)
	require.NoError(t, err)

	// Use the client to create the object in the Kubernetes cluster
	err = f.K8sClient.Create(context.Background(), obj)
	if !apierrors.IsAlreadyExists(err) {
		require.NoError(t, err)
	}
	return obj
}

func jobHasCompleted(t *testing.T, name, ns string, timeout time.Duration) error {
	return wait.PollUntilContextTimeout(t.Context(), 1*time.Second, timeout, true, func(ctx context.Context) (bool, error) {
		var job batchv1.Job
		err := f.K8sClient.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &job)
		if apierrors.IsNotFound(err) {
			t.Logf("job %s not found", name)
			return false, nil
		}

		if job.Status.Succeeded > 0 {
			return true, nil
		}

		t.Logf("job %s didn't succeed yet", name)
		return false, nil
	})
}
