package e2e

import (
	"context"
	_ "embed"
	"testing"
	"time"

	lokiv1 "github.com/grafana/loki/operator/api/loki/v1"
	clfv1 "github.com/openshift/cluster-logging-operator/api/observability/v1"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"

	obsv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/observability/v1alpha1"
	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
	"github.com/rhobs/observability-operator/pkg/controllers/observability/capability"
	"github.com/rhobs/observability-operator/pkg/controllers/util"
)

const loggingNamespace = "logging-observability"

//go:embed logging_seaweedfs_bucket.yaml
var lokiBucketManifest string

// testObservabilityInstallerLogging enables the logging capability with
// SeaweedFS S3 storage and verifies that COO installs the Loki and
// cluster-logging operators, creates a ready LokiStack and
// ClusterLogForwarder, the collector RBAC and the shared logging UIPlugin,
// and removes them all when the installer is deleted.
func testObservabilityInstallerLogging(t *testing.T) {
	f.DumpOnFailure(t, f.DebugNamespaces(f.OperatorNamespace, loggingNamespace))
	ctx := context.Background()

	approveSubscriptionsAutomatically(t)

	// The shared SeaweedFS instance is deployed by the parent test
	// (TestObservabilityInstallerController) and outlives this subtest;
	// Loki uses it with its own bucket.
	bucketJob := deployManifest(t, lokiBucketManifest)
	f.CleanUp(t, func() {
		f.K8sClient.Delete(ctx, bucketJob, client.PropagationPolicy(metav1.DeletePropagationBackground))
	})
	require.NoError(t, jobHasCompleted(t, bucketJob.GetName(), bucketJob.GetNamespace(), 5*time.Minute),
		"failed to create the loki bucket")

	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: loggingNamespace}}
	require.NoError(t, f.K8sClient.Create(ctx, ns))
	f.CleanUp(t, func() { f.K8sClient.Delete(ctx, ns) })

	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "seaweedfs", Namespace: ns.Name},
		Data:       map[string][]byte{"access_key_secret": []byte("supersecret")},
	}
	require.NoError(t, f.K8sClient.Create(ctx, secret))
	f.CleanUp(t, func() { f.K8sClient.Delete(ctx, secret) })

	installer := &obsv1alpha1.ObservabilityInstaller{
		ObjectMeta: metav1.ObjectMeta{Name: "coo", Namespace: ns.Name},
		Spec: obsv1alpha1.ObservabilityInstallerSpec{
			Capabilities: &obsv1alpha1.CapabilitiesSpec{
				Logging: &obsv1alpha1.LoggingSpec{
					CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{Enabled: true},
					LokiStack: &obsv1alpha1.LokiStackSpec{
						Size:             obsv1alpha1.SizeOneXDemo,
						StorageClassName: defaultStorageClass(t),
						Schemas: []obsv1alpha1.ObjectStorageSchema{{
							Version: obsv1alpha1.ObjectStorageSchemaV13,
							EffectiveDate: obsv1alpha1.StorageSchemaEffectiveDate(
								time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")),
						}},
						ObjectStorage: &obsv1alpha1.LokiObjectStorageSpec{
							S3: &obsv1alpha1.S3Spec{
								Bucket:      "loki",
								Endpoint:    "http://seaweedfs.seaweedfs.svc:8333",
								AccessKeyID: "tempo",
								AccessKeySecret: obsv1alpha1.SecretKeySelector{
									Name: secret.Name,
									Key:  "access_key_secret",
								},
							},
						},
					},
				},
			},
		},
	}
	require.NoError(t, f.K8sClient.Create(ctx, installer))
	f.CleanUp(t, func() { f.K8sClient.Delete(ctx, installer) })

	lokiStackName := capability.OperandName(installer, "loki")
	clfName := capability.OperandName(installer, "logging")
	wantLogging := ns.Name + "/" + clfName

	// Operator installation and LokiStack startup can be slow.
	poll := func(timeout time.Duration, cond wait.ConditionWithContextFunc) error {
		return wait.PollUntilContextTimeout(ctx, 5*time.Second, timeout, true, cond)
	}

	err := poll(10*time.Minute, func(ctx context.Context) (bool, error) {
		stack := &lokiv1.LokiStack{}
		if err := f.K8sClient.Get(ctx, types.NamespacedName{Name: lokiStackName, Namespace: ns.Name}, stack); err != nil {
			t.Logf("LokiStack not available yet: %v", err)
			return false, nil
		}
		ready := meta.IsStatusConditionTrue(stack.Status.Conditions, string(lokiv1.ConditionReady))
		t.Logf("LokiStack ready: %v", ready)
		return ready, nil
	})
	require.NoError(t, err, "LokiStack did not become ready")

	err = poll(5*time.Minute, func(ctx context.Context) (bool, error) {
		current := &obsv1alpha1.ObservabilityInstaller{}
		if err := f.K8sClient.Get(ctx, client.ObjectKeyFromObject(installer), current); err != nil {
			return false, nil
		}
		t.Logf("status: lokistack=%q logging=%q", current.Status.LokiStack, current.Status.Logging)
		return current.Status.LokiStack == ns.Name+"/"+lokiStackName && current.Status.Logging == wantLogging, nil
	})
	require.NoError(t, err, "installer status did not report a ready ClusterLogForwarder")

	clf := &clfv1.ClusterLogForwarder{}
	require.NoError(t, f.K8sClient.Get(ctx, types.NamespacedName{Name: clfName, Namespace: ns.Name}, clf))
	require.Equal(t, capability.OperandName(installer, "logging", "collector"), clf.Spec.ServiceAccount.Name)

	clusterName := func(parts ...string) string { return capability.ClusterName(installer, parts...) }
	for _, name := range []string{
		clusterName("logging"),
		clusterName("logging", "collect-application"),
		clusterName("logging", "collect-infrastructure"),
	} {
		f.AssertClusterRoleBindingExists(name)(t)
	}

	plugin := &uiv1alpha1.UIPlugin{}
	f.AssertResourceEventuallyExists(uiv1alpha1.LoggingPluginName, "", plugin)(t)
	require.NoError(t, f.K8sClient.Get(ctx, types.NamespacedName{Name: uiv1alpha1.LoggingPluginName}, plugin))
	require.Equal(t, util.OpName, plugin.Labels[util.ResourceLabel])
	require.NotNil(t, plugin.Spec.Logging)
	require.NotNil(t, plugin.Spec.Logging.LokiStack)
	require.Equal(t, lokiStackName, plugin.Spec.Logging.LokiStack.Name)
	require.Equal(t, ns.Name, plugin.Spec.Logging.LokiStack.Namespace)

	// Deleting the installer removes its operands and the shared plugin.
	require.NoError(t, f.K8sClient.Delete(ctx, installer))
	err = poll(2*time.Minute, func(ctx context.Context) (bool, error) {
		err := f.K8sClient.Get(ctx, client.ObjectKeyFromObject(installer), &obsv1alpha1.ObservabilityInstaller{})
		return apierrors.IsNotFound(err), nil
	})
	require.NoError(t, err, "ObservabilityInstaller was not deleted")

	f.AssertResourceAbsent(lokiStackName, ns.Name, &lokiv1.LokiStack{})(t)
	f.AssertResourceAbsent(clfName, ns.Name, &clfv1.ClusterLogForwarder{})(t)
	f.AssertResourceAbsent(clusterName("logging"), "", &rbacv1.ClusterRole{})(t)
	f.AssertClusterRoleBindingAbsent(clusterName("logging"))(t)
	f.AssertResourceAbsent(uiv1alpha1.LoggingPluginName, "", &uiv1alpha1.UIPlugin{})(t)
}

// defaultStorageClass returns the cluster's default storage class name, which
// LokiStack needs for its PVCs.
func defaultStorageClass(t *testing.T) string {
	classes := &storagev1.StorageClassList{}
	require.NoError(t, f.K8sClient.List(context.Background(), classes))
	for _, sc := range classes.Items {
		if sc.Annotations["storageclass.kubernetes.io/is-default-class"] == "true" {
			return sc.Name
		}
	}
	t.Fatal("no default storage class found")
	return ""
}
