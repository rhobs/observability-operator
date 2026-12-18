package e2e

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"net/http"
	"testing"
	"time"

	routev1 "github.com/openshift/api/route/v1"
	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"

	uiv1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
	"github.com/rhobs/observability-operator/test/e2e/framework"
)

var uiPluginInstallNS string

func TestUIPlugin(t *testing.T) {
	if !f.IsOpenshiftCluster {
		t.Skip("The tests are skipped on non-ocp cluster")
	}

	flag.Parse()
	uiPluginInstallNS = *operatorInstallNS

	assertCRDExists(t, "uiplugins.observability.openshift.io")

	ts := []testCase{
		{
			name:     "Cluster health analyzer",
			scenario: clusterHealthAnalyzer,
		},
		{
			name:     "Create troubleshooting-panel UIPlugin",
			scenario: troubleshootingPanelUIPlugin,
		},
	}

	for _, tc := range ts {
		t.Run(tc.name, tc.scenario)
	}
}

func troubleshootingPanelUIPlugin(t *testing.T) {
	f.SkipIfClusterVersionBelow(t, "4.22")

	f.DumpOnFailure(t, f.DebugNamespaces(uiPluginInstallNS))

	tp := newTroubleshootingPanelUIPlugin(t)
	err := f.K8sClient.Create(t.Context(), tp)
	assert.NilError(t, err, "failed to create a troubleshooting-panel UIPlugin")

	tpDeployment := appsv1.Deployment{}
	f.GetResourceWithRetry(t, uiv1.TroubleshootingPanelPluginName, uiPluginInstallNS, &tpDeployment)
	f.AssertDeploymentReady(uiv1.TroubleshootingPanelPluginName, uiPluginInstallNS, framework.WithTimeout(5*time.Minute))(t)

	korrel8rDeployment := appsv1.Deployment{}
	f.GetResourceWithRetry(t, "korrel8r", uiPluginInstallNS, &korrel8rDeployment)
	f.AssertDeploymentReady("korrel8r", uiPluginInstallNS, framework.WithTimeout(5*time.Minute))(t)

	korrel8rRoute := routev1.Route{}
	f.GetResourceWithRetry(t, "korrel8r", uiPluginInstallNS, &korrel8rRoute)
	assert.Equal(t, korrel8rRoute.Spec.To.Name, "korrel8r")
	assert.Assert(t, korrel8rRoute.Spec.Port != nil, "korrel8r route has no target port")
	assert.Equal(t, korrel8rRoute.Spec.Port.TargetPort.StrVal, "web")
	assert.Assert(t, korrel8rRoute.Spec.TLS != nil, "korrel8r route has no TLS configuration")
	assert.Equal(t, korrel8rRoute.Spec.TLS.Termination, routev1.TLSTerminationReencrypt)

	var lastErr error
	err = wait.PollUntilContextTimeout(t.Context(), 5*time.Second, 2*time.Minute, true, func(ctx context.Context) (bool, error) {
		if err := f.K8sClient.Get(ctx, client.ObjectKey{Name: "korrel8r", Namespace: uiPluginInstallNS}, &korrel8rRoute); err != nil {
			// Transient API-server errors shouldn't abort the polling; remember
			// the last error so it can be reported if the route never admits.
			lastErr = err
			return false, nil
		}
		for _, ingress := range korrel8rRoute.Status.Ingress {
			for _, condition := range ingress.Conditions {
				if condition.Type == routev1.RouteAdmitted && condition.Status == "True" {
					return true, nil
				}
			}
		}
		return false, nil
	})
	if lastErr != nil {
		err = fmt.Errorf("%w: last observed error: %w", err, lastErr)
	}
	assert.NilError(t, err, "korrel8r route was not admitted")

	// The ingress certificate may not be trusted by the test host. Metrics needs no authentication.
	httpClient := &http.Client{
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, //nolint:gosec
		Timeout:   30 * time.Second,
	}
	assert.Assert(t, korrel8rRoute.Spec.Host != "", "korrel8r route has no host")
	url := "https://" + korrel8rRoute.Spec.Host + "/metrics"
	err = wait.PollUntilContextTimeout(t.Context(), 5*time.Second, 2*time.Minute, true, func(ctx context.Context) (bool, error) {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			// NewRequestWithContext does no I/O: it only fails on invalid
			// method or URL, which is deterministic. Failing fast is
			// intentional.
			return false, err
		}
		response, err := httpClient.Do(request)
		if err != nil {
			t.Logf("korrel8r route request to %s failed: %v", url, err)
			return false, nil
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Logf("korrel8r route request to %s returned %s", url, response.Status)
		}
		return response.StatusCode == http.StatusOK, nil
	})
	assert.NilError(t, err, "korrel8r /metrics route did not return HTTP 200")
}

func newTroubleshootingPanelUIPlugin(t *testing.T) *uiv1.UIPlugin {
	plugin := &uiv1.UIPlugin{
		ObjectMeta: metav1.ObjectMeta{
			Name: uiv1.TroubleshootingPanelPluginName,
		},
		Spec: uiv1.UIPluginSpec{
			Type: uiv1.TypeTroubleshootingPanel,
		},
	}

	deleteUIPluginIfExists(t, plugin.Name)

	f.CleanUp(t, func() {
		ctx := context.WithoutCancel(t.Context())
		if err := f.K8sClient.Delete(ctx, plugin); err != nil && !errors.IsNotFound(err) {
			t.Logf("warning: failed to delete troubleshooting-panel UIPlugin during cleanup: %v", err)
		}
		waitForUIPluginDeletion(plugin)
	})
	return plugin
}

func waitForUIPluginDeletion(db *uiv1.UIPlugin) error {
	return wait.PollUntilContextTimeout(context.Background(), 5*time.Second, wait.ForeverTestTimeout, true, func(ctx context.Context) (done bool, err error) {
		err = f.K8sClient.Get(context.Background(),
			client.ObjectKey{Name: db.Name},
			db)
		return errors.IsNotFound(err), nil
	})
}
