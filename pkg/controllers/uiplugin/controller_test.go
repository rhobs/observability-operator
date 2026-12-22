package uiplugin

import (
	"context"
	"errors"
	"testing"

	operatorv1 "github.com/openshift/api/operator/v1"
	"gotest.tools/v3/assert"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func TestDeprecatedDashboardsCleanup(t *testing.T) {
	//nolint:staticcheck // Upgrades may still encounter this retired type.
	plugin := cleanupTestSignalPlugin("dashboards", uiv1alpha1.TypeDashboards)
	plugin.Finalizers = []string{finalizerName}
	rm := sharedReconcileTestManager(t, plugin)
	assert.NilError(t, rm.registerPluginWithConsole(t.Context(), &UIPluginInfo{ConsoleName: ConsoleNameForType(plugin.Spec.Type)}), "seed old registration")
	for range 2 {
		_, err := liveReconcile(t, rm, plugin.Name)
		assert.NilError(t, err, "retire dashboards CR")
	}
	assert.DeepEqual(t, consolePlugins(t, rm), []string{"logging-view-plugin"})
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), client.ObjectKeyFromObject(plugin), plugin)), "finalizer must not block deletion")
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
	err := rm.reconcileRequestedUIPlugin(t.Context(), req)
	assert.Assert(t, errors.Is(err, unavailable))
	assert.NilError(t, rm.apiReader.Get(t.Context(), req.NamespacedName, logging))
	assert.Assert(t, controllerutil.ContainsFinalizer(logging, finalizerName))

	rm.k8sClient = original
	err = rm.reconcileRequestedUIPlugin(t.Context(), req)
	assert.NilError(t, err)
	assert.Equal(t, len(consolePlugins(t, rm)), 0)
	assert.Assert(t, apierrors.IsNotFound(rm.apiReader.Get(t.Context(), req.NamespacedName, logging)))
}
