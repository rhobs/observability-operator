package uiplugin

import (
	"testing"

	"github.com/go-logr/logr"
	operatorv1 "github.com/openshift/api/operator/v1"
	"gotest.tools/v3/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func TestLegacyDisabledMonitoringReconciliation(t *testing.T) {
	plugin := planTestMonitoring("monitoring")
	plugin.Spec.Monitoring = &uiv1alpha1.MonitoringConfig{}
	plugin.Annotations = map[string]string{"observability.openshift.io/api-support": string(GeneralAvailability)}
	c := newComponentRecordingClient(t)
	assert.NilError(t, operatorv1.AddToScheme(c.scheme))
	assert.NilError(t, c.Client.Create(t.Context(), plugin))
	console := &operatorv1.Console{ObjectMeta: metav1.ObjectMeta{Name: "cluster"}, Spec: operatorv1.ConsoleSpec{
		Plugins: []string{"monitoring-console-plugin", "logging-view-plugin"},
	}}
	assert.NilError(t, c.Client.Create(t.Context(), console))
	rm := resourceManager{
		k8sClient: c, apiReader: c, scheme: c.scheme, logger: logr.Discard(), clusterVersion: "4.22.0",
		pluginConf: UIPluginsConfiguration{ResourcesNamespace: "operator", Images: map[string]string{"ui-monitoring": "image"}},
	}
	_, err := rm.reconcileRequestedUIPlugin(t.Context(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(plugin)}, false)
	assert.ErrorContains(t, err, "all uiplugin monitoring configurations are invalid")
	assert.Equal(t, len(c.applied), 0)
	assert.Assert(t, len(c.deleted) > 0)
	assert.NilError(t, c.Get(t.Context(), client.ObjectKey{Name: "cluster"}, console))
	assert.DeepEqual(t, console.Spec.Plugins, []string{"logging-view-plugin"})
}
