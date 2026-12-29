package e2e

import (
	"context"
	"crypto/tls"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	configv1 "github.com/openshift/api/config/v1"
	openshifttls "github.com/openshift/controller-runtime-common/pkg/tls"
	"gotest.tools/v3/assert"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rhobs/observability-operator/pkg/controllers/operatorconfig"
	"github.com/rhobs/observability-operator/test/e2e/framework"
)

const (
	admissionWebhookDeployment = "obo-prometheus-operator-admission-webhook"
	admissionWebhookPort       = 8443
)

func TestPrometheusOperatorAdmissionWebhookTLS(t *testing.T) {
	f.DumpOnFailure(t, f.DebugNamespaces(f.OperatorNamespace))

	ts := []testCase{{
		name:     "ConfigMap reflects the cluster TLS profile",
		scenario: admissionWebhookConfigMapMatchesProfile,
	}, {
		name:     "Webhook serves with the configured TLS settings",
		scenario: admissionWebhookServesConfiguredTLS,
	}, {
		name:     "Webhook pods are rolled out when the configuration changes",
		scenario: admissionWebhookRolloutOnConfigChange,
	}}

	for _, tc := range ts {
		t.Run(tc.name, tc.scenario)
	}
}

func getAdmissionWebhookConfigMap(t *testing.T) *corev1.ConfigMap {
	t.Helper()
	cm := &corev1.ConfigMap{}
	f.GetResourceWithRetry(t, operatorconfig.AdmissionWebhookEnvVarsConfigMapName, f.OperatorNamespace, cm)
	return cm
}

func admissionWebhookConfigMapMatchesProfile(t *testing.T) {
	cm := getAdmissionWebhookConfigMap(t)

	expectedMinVersion := "VersionTLS12"
	if f.IsOpenshiftCluster {
		profile, err := openshifttls.FetchAPIServerTLSProfile(context.Background(), f.K8sClient)
		assert.NilError(t, err)
		if profile.MinTLSVersion == configv1.VersionTLS13 {
			expectedMinVersion = "VersionTLS13"
		}
	}
	assert.Equal(t, cm.Data[operatorconfig.TLSMinVersionKey], expectedMinVersion)
	assert.Assert(t, cm.Data[operatorconfig.TLSCipherSuitesKey] != "")
	if !f.IsOpenshiftCluster {
		// Default (Intermediate) profile.
		assert.Assert(t, strings.Contains(cm.Data[operatorconfig.TLSCipherSuitesKey], "TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256"))
	}

	_, err := time.Parse(time.RFC3339, cm.Annotations[operatorconfig.ConfigUpdatedAtAnnotation])
	assert.NilError(t, err)
	assert.Assert(t, cm.Annotations[operatorconfig.ConfigHashAnnotation] != "")
}

func admissionWebhookServesConfiguredTLS(t *testing.T) {
	f.AssertDeploymentReady(admissionWebhookDeployment, f.OperatorNamespace, waitForWebhookRollout)(t)
	cm := getAdmissionWebhookConfigMap(t)
	waitForUpToDateWebhookPods(t, cm)

	pods := listAdmissionWebhookPods(t)
	assert.Assert(t, len(pods) > 0)

	stopChan := make(chan struct{})
	defer close(stopChan)
	localPort := 18443
	err := f.StartPortForward(pods[0].Name, f.OperatorNamespace, fmt.Sprintf("%d:%d", localPort, admissionWebhookPort), stopChan, nil)
	assert.NilError(t, err)

	handshake := func(minVersion, maxVersion uint16, ciphers []uint16) error {
		conn, err := tls.Dial("tcp", fmt.Sprintf("localhost:%d", localPort), &tls.Config{
			// The serving certificate isn't under test.
			InsecureSkipVerify: true, //nolint:gosec
			MinVersion:         minVersion,
			MaxVersion:         maxVersion,
			CipherSuites:       ciphers,
		})
		if err != nil {
			return err
		}
		return conn.Close()
	}

	// TLS < 1.2 is never accepted.
	assert.Assert(t, handshake(tls.VersionTLS10, tls.VersionTLS11, nil) != nil, "TLS 1.1 handshake should fail")

	if cm.Data[operatorconfig.TLSMinVersionKey] == "VersionTLS13" {
		assert.Assert(t, handshake(tls.VersionTLS12, tls.VersionTLS12, nil) != nil, "TLS 1.2 handshake should fail")
		assert.NilError(t, handshake(tls.VersionTLS13, tls.VersionTLS13, nil))
		return
	}

	allowed := strings.Split(cm.Data[operatorconfig.TLSCipherSuitesKey], ",")
	var allowedTLS12, deniedTLS12 []uint16
	for _, c := range tls.CipherSuites() {
		if !slices.Contains(c.SupportedVersions, tls.VersionTLS12) {
			continue
		}
		if slices.Contains(allowed, c.Name) {
			allowedTLS12 = append(allowedTLS12, c.ID)
			continue
		}
		deniedTLS12 = append(deniedTLS12, c.ID)
	}

	assert.Assert(t, len(allowedTLS12) > 0)
	assert.NilError(t, handshake(tls.VersionTLS12, tls.VersionTLS12, allowedTLS12))
	if len(deniedTLS12) > 0 {
		assert.Assert(t, handshake(tls.VersionTLS12, tls.VersionTLS12, deniedTLS12) != nil, "TLS 1.2 handshake with disallowed cipher suites should fail")
	}
}

func admissionWebhookRolloutOnConfigChange(t *testing.T) {
	f.AssertDeploymentReady(admissionWebhookDeployment, f.OperatorNamespace, waitForWebhookRollout)(t)
	cm := getAdmissionWebhookConfigMap(t)
	waitForUpToDateWebhookPods(t, cm)
	before := cm.Annotations[operatorconfig.ConfigUpdatedAtAnnotation]

	// The timestamp has a 1-second resolution: make sure that the new one
	// will be different.
	time.Sleep(time.Second)

	// Tamper with the data: the operator restores it, which counts as a
	// change of the configuration and triggers a rollout. Use a valid value
	// in case a webhook pod starts before the value is restored.
	expected := cm.Data[operatorconfig.TLSMinVersionKey]
	tampered := "VersionTLS13"
	if expected == tampered {
		tampered = "VersionTLS12"
	}
	patch := client.RawPatch(types.MergePatchType, []byte(fmt.Sprintf(`{"data":{%q:%q}}`, operatorconfig.TLSMinVersionKey, tampered)))
	err := f.K8sClient.Patch(context.Background(), cm, patch)
	assert.NilError(t, err)

	var lastErr error
	err = wait.PollUntilContextTimeout(context.Background(), time.Second, time.Minute, true, func(ctx context.Context) (bool, error) {
		cm = &corev1.ConfigMap{}
		if err := f.K8sClient.Get(ctx, types.NamespacedName{Name: operatorconfig.AdmissionWebhookEnvVarsConfigMapName, Namespace: f.OperatorNamespace}, cm); err != nil {
			lastErr = err
			return false, nil
		}
		if cm.Annotations[operatorconfig.ConfigUpdatedAtAnnotation] == before {
			lastErr = fmt.Errorf("configmap not updated yet")
			return false, nil
		}
		if cm.Data[operatorconfig.TLSMinVersionKey] != expected {
			lastErr = fmt.Errorf("configmap not restored yet")
			return false, nil
		}
		return true, nil
	})
	assert.NilError(t, err, "last error: %v", lastErr)

	// At least one webhook pod should stay ready while the pods are
	// replaced one at a time.
	updatedAt, err := time.Parse(time.RFC3339, cm.Annotations[operatorconfig.ConfigUpdatedAtAnnotation])
	assert.NilError(t, err)
	err = wait.PollUntilContextTimeout(context.Background(), time.Second, 5*time.Minute, true, func(ctx context.Context) (bool, error) {
		pods := listAdmissionWebhookPods(t)
		ready := 0
		for _, p := range pods {
			if isPodReady(&p) && p.DeletionTimestamp == nil {
				ready++
			}
		}
		if ready == 0 {
			return false, fmt.Errorf("no admission webhook pod ready during the rollout")
		}

		lastErr = podsUpToDate(pods, updatedAt)
		return lastErr == nil, nil
	})
	assert.NilError(t, err, "last error: %v", lastErr)

	f.AssertDeploymentReady(admissionWebhookDeployment, f.OperatorNamespace, waitForWebhookRollout)(t)
}

func waitForWebhookRollout(o *framework.AssertOption) {
	o.WaitTimeout = 5 * time.Minute
}

func listAdmissionWebhookPods(t *testing.T) []corev1.Pod {
	t.Helper()
	pods := &corev1.PodList{}
	err := f.K8sClient.List(context.Background(), pods,
		client.InNamespace(f.OperatorNamespace),
		client.MatchingLabels{"app.kubernetes.io/name": operatorconfig.AdmissionWebhookName},
	)
	assert.NilError(t, err)
	return pods.Items
}

// waitForUpToDateWebhookPods waits until all the admission webhook pods run
// with the configuration of the given ConfigMap.
func waitForUpToDateWebhookPods(t *testing.T, cm *corev1.ConfigMap) {
	t.Helper()
	updatedAt, err := time.Parse(time.RFC3339, cm.Annotations[operatorconfig.ConfigUpdatedAtAnnotation])
	assert.NilError(t, err)

	var lastErr error
	err = wait.PollUntilContextTimeout(context.Background(), 2*time.Second, 5*time.Minute, true, func(ctx context.Context) (bool, error) {
		lastErr = podsUpToDate(listAdmissionWebhookPods(t), updatedAt)
		return lastErr == nil, nil
	})
	assert.NilError(t, err, "last error: %v", lastErr)
}

func podsUpToDate(pods []corev1.Pod, updatedAt time.Time) error {
	for _, p := range pods {
		if p.DeletionTimestamp != nil {
			return fmt.Errorf("pod %s is terminating", p.Name)
		}
		if !isPodReady(&p) {
			return fmt.Errorf("pod %s isn't ready", p.Name)
		}
		for _, cs := range p.Status.ContainerStatuses {
			if cs.Name != operatorconfig.AdmissionWebhookName || cs.State.Running == nil {
				continue
			}
			if !cs.State.Running.StartedAt.After(updatedAt) {
				return fmt.Errorf("pod %s started at %s, before the configuration update at %s", p.Name, cs.State.Running.StartedAt, updatedAt)
			}
		}
	}
	return nil
}

func isPodReady(pod *corev1.Pod) bool {
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}
