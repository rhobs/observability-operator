package uiplugin

import (
	"context"
	"errors"
	"testing"

	"github.com/go-logr/logr"
	operatorv1 "github.com/openshift/api/operator/v1"
	"gotest.tools/v3/assert"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func TestLegacyConsoleConflictBeforeFinalization(t *testing.T) {
	for _, alreadyRemoved := range []bool{false, true} {
		name := "concurrent registration"
		if alreadyRemoved {
			name = "concurrent removal"
		}
		t.Run(name, func(t *testing.T) {
			logging := cleanupTestSignalPlugin(uiv1alpha1.LoggingPluginName, uiv1alpha1.TypeLogging)
			logging.Finalizers = []string{finalizerName}
			rm := sharedReconcileTestManager(t, logging)
			assert.NilError(t, rm.k8sClient.Delete(t.Context(), logging))
			edited := false
			rm.k8sClient = interceptor.NewClient(rm.k8sClient.(client.WithWatch), interceptor.Funcs{
				Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
					if _, ok := obj.(*operatorv1.Console); ok && !edited {
						edited = true
						current := &operatorv1.Console{}
						assert.NilError(t, c.Get(ctx, client.ObjectKeyFromObject(obj), current))
						if alreadyRemoved {
							current.Spec.Plugins = nil
						}
						current.Spec.Plugins = append(current.Spec.Plugins, "other-plugin")
						assert.NilError(t, c.Update(ctx, current))
					}
					return c.Patch(ctx, obj, p, opts...)
				},
			})
			_, err := rm.reconcileRequestedUIPlugin(t.Context(), ctrl.Request{NamespacedName: client.ObjectKeyFromObject(logging)}, false)
			assert.NilError(t, err)
			assert.DeepEqual(t, consolePlugins(t, rm), []string{"other-plugin"})
			assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(logging), logging)))
		})
	}
}

func TestWithdrawnLoggingKeepsFinalizerUntilDeregistered(t *testing.T) {
	logging := cleanupTestSignalPlugin(uiv1alpha1.LoggingPluginName, uiv1alpha1.TypeLogging)
	logging.Finalizers = []string{finalizerName}
	rm := sharedReconcileTestManager(t, logging)
	assert.NilError(t, rm.k8sClient.Delete(t.Context(), logging))

	req := ctrl.Request{NamespacedName: client.ObjectKeyFromObject(logging)}
	original := rm.k8sClient
	unavailable := errors.New("Console write unavailable")
	rm.k8sClient = interceptor.NewClient(original.(client.WithWatch), interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, p client.Patch, opts ...client.PatchOption) error {
			if _, ok := obj.(*operatorv1.Console); ok {
				return unavailable
			}
			return c.Patch(ctx, obj, p, opts...)
		},
	})
	_, err := rm.reconcileRequestedUIPlugin(t.Context(), req, true)
	assert.Assert(t, errors.Is(err, unavailable))
	assert.NilError(t, rm.apiReader.Get(t.Context(), req.NamespacedName, logging))
	assert.Assert(t, controllerutil.ContainsFinalizer(logging, finalizerName))

	rm.k8sClient = original
	_, err = rm.reconcileRequestedUIPlugin(t.Context(), req, true)
	assert.NilError(t, err)
	assert.Equal(t, len(consolePlugins(t, rm)), 0)
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), req.NamespacedName, logging)))
}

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
