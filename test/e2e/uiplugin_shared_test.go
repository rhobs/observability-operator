package e2e

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	osv1 "github.com/openshift/api/console/v1"
	operatorv1 "github.com/openshift/api/operator/v1"
	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"

	uiv1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
	"github.com/rhobs/observability-operator/test/e2e/framework"
)

// Fixed names of the shared frontend that serves every UIPlugin signal.
const (
	sharedFrontendName       = "monitoring"
	sharedFrontendSA         = "monitoring-sa"
	sharedFrontendConfigMap  = "monitoring-config"
	sharedConsolePlugin      = "monitoring-console-plugin"
	sharedFrontendRBACMarker = "observability.openshift.io/shared-frontend-rbac"
	korrel8rWorkload         = "korrel8r"
	sharedFrontendTimeout    = 5 * time.Minute
)

// Per-type console registrations that the shared frontend replaces.
var legacyConsolePlugins = []string{
	"distributed-tracing-console-plugin",
	"troubleshooting-panel-console-plugin",
	"logging-view-plugin",
}

// sharedFrontendContributors needs no Loki, Tempo, Perses or ACM: Monitoring is
// effective through the health analyzer and the other signals need no backend.
// Only tracing is configured, so the TroubleshootingPanel section is omitted.
func sharedFrontendContributors() []*uiv1.UIPlugin {
	return []*uiv1.UIPlugin{
		{
			ObjectMeta: metav1.ObjectMeta{Name: uiv1.MonitoringPluginName},
			Spec: uiv1.UIPluginSpec{
				Type:       uiv1.TypeMonitoring,
				Monitoring: &uiv1.MonitoringConfig{ClusterHealthAnalyzer: &uiv1.ClusterHealthAnalyzerReference{Enabled: true}},
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{Name: uiv1.DistributedTracingPluginName},
			Spec: uiv1.UIPluginSpec{
				Type:               uiv1.TypeDistributedTracing,
				DistributedTracing: &uiv1.DistributedTracingConfig{Timeout: "60s"},
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{Name: uiv1.TroubleshootingPanelPluginName},
			Spec:       uiv1.UIPluginSpec{Type: uiv1.TypeTroubleshootingPanel},
		},
	}
}

// sharedFrontendLifecycle installs every contributor, verifies the single shared
// frontend and the cutover, then deletes the contributors in the given order and
// verifies ownership after each step and the last-contributor teardown.
func sharedFrontendLifecycle(deletionOrder ...string) func(t *testing.T) {
	return func(t *testing.T) {
		f.SkipIfClusterVersionBelow(t, "4.22")
		f.DumpOnFailure(t, f.DebugNamespaces(uiPluginInstallNS))

		plugins := map[string]*uiv1.UIPlugin{}
		for _, plugin := range sharedFrontendContributors() {
			deleteUIPluginIfExists(t, plugin.Name)
			f.CleanUp(t, func() {
				ctx := context.WithoutCancel(t.Context())
				if err := f.K8sClient.Delete(ctx, plugin); err != nil && !apierrors.IsNotFound(err) {
					t.Logf("warning: failed to delete UIPlugin %s during cleanup: %v", plugin.Name, err)
				}
				waitForUIPluginDeletion(plugin)
			})
			assert.NilError(t, f.K8sClient.Create(t.Context(), plugin), "failed to create UIPlugin %s", plugin.Name)
			plugins[plugin.Name] = plugin
		}

		t.Run("fresh install", func(t *testing.T) {
			assertSharedFrontendInstalled(t, plugins)
		})

		for i, name := range deletionOrder {
			remaining := deletionOrder[i+1:]
			t.Run("delete "+name, func(t *testing.T) {
				plugin := plugins[name]
				assert.NilError(t, f.K8sClient.Delete(t.Context(), plugin))
				assert.NilError(t, waitForUIPluginDeletion(plugin))
				delete(plugins, name)
				if len(remaining) == 0 {
					assertSharedFrontendTornDown(t)
					return
				}
				f.AssertDeploymentReady(sharedFrontendName, uiPluginInstallNS, framework.WithTimeout(sharedFrontendTimeout))(t)
				assertSharedOwners(t, &appsv1.Deployment{}, sharedFrontendName, uiPluginInstallNS, plugins)
				assertSharedOwners(t, &osv1.ConsolePlugin{}, sharedConsolePlugin, "", plugins)
				if name == uiv1.TroubleshootingPanelPluginName {
					assertResourceGone(t, korrel8rWorkload, uiPluginInstallNS, &appsv1.Deployment{}, sharedFrontendTimeout)
				}
			})
		}
	}
}

func assertSharedFrontendInstalled(t *testing.T, plugins map[string]*uiv1.UIPlugin) {
	t.Helper()
	ns := uiPluginInstallNS
	f.AssertDeploymentReady(sharedFrontendName, ns, framework.WithTimeout(sharedFrontendTimeout))(t)
	for _, object := range []client.Object{&corev1.Service{}, &corev1.ServiceAccount{}, &corev1.ConfigMap{}} {
		name := sharedFrontendName
		switch object.(type) {
		case *corev1.ServiceAccount:
			name = sharedFrontendSA
		case *corev1.ConfigMap:
			name = sharedFrontendConfigMap
		}
		assertSharedOwners(t, object, name, ns, plugins)
	}
	assertSharedOwners(t, &appsv1.Deployment{}, sharedFrontendName, ns, plugins)
	assertSharedOwners(t, &osv1.ConsolePlugin{}, sharedConsolePlugin, "", plugins)

	deployment := &appsv1.Deployment{}
	assert.NilError(t, f.K8sClient.Get(t.Context(), client.ObjectKey{Name: sharedFrontendName, Namespace: ns}, deployment))
	args := strings.Join(deployment.Spec.Template.Spec.Containers[0].Args, " ")
	for _, feature := range []string{"tracing", "troubleshooting"} {
		assert.Assert(t, strings.Contains(args, feature), "shared frontend args %q miss feature %s", args, feature)
	}

	config := &corev1.ConfigMap{}
	assert.NilError(t, f.K8sClient.Get(t.Context(), client.ObjectKey{Name: sharedFrontendConfigMap, Namespace: ns}, config))
	data := config.Data["config.yaml"]
	assert.Assert(t, strings.Contains(data, "distributedTracing:") && strings.Contains(data, "timeout: 60s"), "config.yaml: %s", data)
	assert.Assert(t, !strings.Contains(data, "troubleshootingPanel"), "an unconfigured signal must not get a section: %s", data)

	// Korrel8r follows the TroubleshootingPanel alone.
	f.AssertDeploymentReady(korrel8rWorkload, ns, framework.WithTimeout(sharedFrontendTimeout))(t)
	assertSharedOwners(t, &appsv1.Deployment{}, korrel8rWorkload, ns,
		map[string]*uiv1.UIPlugin{uiv1.TroubleshootingPanelPluginName: plugins[uiv1.TroubleshootingPanelPluginName]})

	// Cutover: per-type frontends and registrations are gone, the shared one is registered.
	for _, name := range []string{uiv1.DistributedTracingPluginName, uiv1.TroubleshootingPanelPluginName} {
		assertResourceGone(t, name, ns, &appsv1.Deployment{}, sharedFrontendTimeout)
	}
	assertConsolePlugins(t, func(registered []string) bool {
		return slices.Contains(registered, sharedConsolePlugin) && !slices.ContainsFunc(registered, func(name string) bool {
			return slices.Contains(legacyConsolePlugins, name)
		})
	})

	for _, plugin := range plugins {
		assertUIPluginAvailable(t, plugin.Name)
	}
}

func assertSharedFrontendTornDown(t *testing.T) {
	t.Helper()
	ns := uiPluginInstallNS
	assertConsolePlugins(t, func(registered []string) bool {
		return !slices.Contains(registered, sharedConsolePlugin)
	})
	for _, check := range []struct {
		name, namespace string
		object          client.Object
	}{
		{sharedFrontendName, ns, &appsv1.Deployment{}},
		{sharedFrontendName, ns, &corev1.Service{}},
		{sharedFrontendSA, ns, &corev1.ServiceAccount{}},
		{sharedFrontendConfigMap, ns, &corev1.ConfigMap{}},
		{sharedConsolePlugin, "", &osv1.ConsolePlugin{}},
		{korrel8rWorkload, ns, &appsv1.Deployment{}},
	} {
		assertResourceGone(t, check.name, check.namespace, check.object, sharedFrontendTimeout)
	}
	err := wait.PollUntilContextTimeout(t.Context(), 5*time.Second, sharedFrontendTimeout, true, func(ctx context.Context) (bool, error) {
		roles := &rbacv1.ClusterRoleList{}
		bindings := &rbacv1.ClusterRoleBindingList{}
		marked := client.MatchingLabels{sharedFrontendRBACMarker: ns}
		if err := f.K8sClient.List(ctx, roles, marked); err != nil {
			return false, nil
		}
		if err := f.K8sClient.List(ctx, bindings, marked); err != nil {
			return false, nil
		}
		return len(roles.Items) == 0 && len(bindings.Items) == 0, nil
	})
	assert.NilError(t, err, "marked shared frontend RBAC was not retired")
}

// assertSharedOwners waits until the object is owned by exactly the given
// contributors, as non-controller owners.
func assertSharedOwners(t *testing.T, object client.Object, name, namespace string, plugins map[string]*uiv1.UIPlugin) {
	t.Helper()
	want := make([]types.UID, 0, len(plugins))
	for _, plugin := range plugins {
		want = append(want, plugin.UID)
	}
	slices.Sort(want)
	var got []types.UID
	err := wait.PollUntilContextTimeout(t.Context(), 5*time.Second, sharedFrontendTimeout, true, func(ctx context.Context) (bool, error) {
		if err := f.K8sClient.Get(ctx, client.ObjectKey{Name: name, Namespace: namespace}, object); err != nil {
			return false, nil
		}
		got = got[:0]
		for _, owner := range object.GetOwnerReferences() {
			if owner.Controller != nil && *owner.Controller {
				return false, nil
			}
			got = append(got, owner.UID)
		}
		slices.Sort(got)
		return slices.Equal(got, want), nil
	})
	assert.NilError(t, err, "%T %s: owners %v, want %v", object, name, got, want)
}

func assertConsolePlugins(t *testing.T, ok func(registered []string) bool) {
	t.Helper()
	var registered []string
	err := wait.PollUntilContextTimeout(t.Context(), 5*time.Second, sharedFrontendTimeout, true, func(ctx context.Context) (bool, error) {
		console := &operatorv1.Console{}
		if err := f.K8sClient.Get(ctx, client.ObjectKey{Name: "cluster"}, console); err != nil {
			return false, nil
		}
		registered = console.Spec.Plugins
		return ok(registered), nil
	})
	assert.NilError(t, err, "unexpected console plugin registrations %v", registered)
}

func assertUIPluginAvailable(t *testing.T, name string) {
	t.Helper()
	var conditions []metav1.Condition
	err := wait.PollUntilContextTimeout(t.Context(), 5*time.Second, sharedFrontendTimeout, true, func(ctx context.Context) (bool, error) {
		plugin := &uiv1.UIPlugin{}
		if err := f.K8sClient.Get(ctx, client.ObjectKey{Name: name}, plugin); err != nil {
			return false, nil
		}
		conditions = plugin.Status.Conditions
		return meta.IsStatusConditionTrue(conditions, string(uiv1.AvailableCondition)) &&
			meta.IsStatusConditionFalse(conditions, string(uiv1.DegradedCondition)), nil
	})
	assert.NilError(t, err, fmt.Sprintf("UIPlugin %s is not Available: %v", name, conditions))
}
