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

	t.Run("ObservabilityInstallerTracing", testObservabilityInstallerTracing)
}

func testObservabilityInstallerTracing(t *testing.T) {
	ctx := context.Background()

	// The ObservabilityInstaller installs operators via subscriptions,
	// therefore it is necessary to change the COO subscription to Automatic approval
	subs := &olmv1alpha1.SubscriptionList{}
	errSubs := f.K8sClient.List(ctx, subs, &client.ListOptions{
		Namespace: f.OperatorNamespace,
	})
	require.NoError(t, errSubs)
	for _, sub := range subs.Items {
		sub.Spec.InstallPlanApproval = olmv1alpha1.ApprovalAutomatic
		err := f.K8sClient.Update(ctx, &sub)
		require.NoError(t, err)
	}

	for _, doc := range strings.Split(seaweedfsManifests, "---") {
		if strings.TrimSpace(doc) == "" {
			continue
		}
		obj := deployManifest(t, doc)
		f.CleanUp(t, func() { f.K8sClient.Delete(ctx, obj) })
	}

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

	t.Run("ObservabilityInstallerPatchAndDeleteAuthorization", func(t *testing.T) {
		const resource = "observabilityinstallers"
		writer, role := newCRWriter(t, operandNamespace.Name, "authz-installer", "observability.openshift.io", resource)
		grantCRWrite(t, role, resource, "create")
		checkCRPatchAndDelete(t, writer, role, resource, &createdClusterObs)
	})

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
	err = jobHasCompleted(t, "verify-traces-traceql-grpc", operandNamespace.Name, time.Minute)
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
