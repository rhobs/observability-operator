package observability

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	obsv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/observability/v1alpha1"
	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
	"github.com/rhobs/observability-operator/pkg/controllers/util"
)

func testOptions() Options {
	return Options{
		OpenTelemetryOperator:  OperatorInstallConfig{PackageName: "opentelemetry-product"},
		TempoOperator:          OperatorInstallConfig{PackageName: "tempo-product"},
		LokiOperator:           OperatorInstallConfig{PackageName: "loki-operator"},
		ClusterLoggingOperator: OperatorInstallConfig{PackageName: "cluster-logging"},
	}
}

func installer(name, namespace string, capabilities *obsv1alpha1.CapabilitiesSpec) obsv1alpha1.ObservabilityInstaller {
	return obsv1alpha1.ObservabilityInstaller{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec:       obsv1alpha1.ObservabilityInstallerSpec{Capabilities: capabilities},
	}
}

func tracingEnabled() *obsv1alpha1.CapabilitiesSpec {
	return &obsv1alpha1.CapabilitiesSpec{
		Tracing: &obsv1alpha1.TracingSpec{CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{Enabled: true}},
	}
}

func loggingEnabled() *obsv1alpha1.CapabilitiesSpec {
	return &obsv1alpha1.CapabilitiesSpec{
		Logging: &obsv1alpha1.LoggingSpec{CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{Enabled: true}},
	}
}

func TestSharedPluginsFromCapabilities(t *testing.T) {
	logging := installer("logging", "ns", loggingEnabled())
	disabled := installer("disabled", "ns", nil)

	// Every plugin is always inventoried, so it is cleaned up once unused.
	plan, err := aggregateShared(capabilities(testOptions()), []obsv1alpha1.ObservabilityInstaller{logging, disabled})
	require.NoError(t, err)
	require.Len(t, plan.owned, 2)
	require.Len(t, plan.desired, 1)
	plugin, ok := plan.desired[0].(*uiv1alpha1.UIPlugin)
	require.True(t, ok)
	require.Equal(t, uiv1alpha1.LoggingPluginName, plugin.Name)

	// Duplicate requests desire each shared plugin only once.
	logging.Spec.Capabilities.Tracing = &obsv1alpha1.TracingSpec{CommonCapabilitiesSpec: obsv1alpha1.CommonCapabilitiesSpec{Enabled: true}}
	plan, err = aggregateShared(capabilities(testOptions()), []obsv1alpha1.ObservabilityInstaller{logging, logging})
	require.NoError(t, err)
	require.Len(t, plan.desired, 2)
	require.Len(t, plan.owned, 2)

	now := metav1.Now()
	logging.DeletionTimestamp = &now
	plan, err = aggregateShared(capabilities(testOptions()), []obsv1alpha1.ObservabilityInstaller{logging, disabled})
	require.NoError(t, err)
	require.Empty(t, plan.desired, "a deleting installer must not desire plugins")
	require.Len(t, plan.owned, 2, "unused plugins are cleaned up")
}

// Two installers enabling logging share one cluster-scoped plugin. The first
// installer in list order supplies its configuration, so all installers
// reconcile the same plugin and do not overwrite each other.
func TestSharedPluginConfigIsStableAcrossInstallers(t *testing.T) {
	first, second := installer("first", "ns-a", loggingEnabled()), installer("second", "ns-b", loggingEnabled())
	for _, instances := range [][]obsv1alpha1.ObservabilityInstaller{{first, second}, {second, first}} {
		plan, err := aggregateShared(capabilities(testOptions()), instances)
		require.NoError(t, err)
		require.Len(t, plan.desired, 1)
		plugin, ok := plan.desired[0].(*uiv1alpha1.UIPlugin)
		require.True(t, ok)
		require.Equal(t, instances[0].Name+"-loki", plugin.Spec.Logging.LokiStack.Name)
		require.Equal(t, instances[0].Namespace, plugin.Spec.Logging.LokiStack.Namespace)
	}
}

func TestOperatorsDesiredAcrossInstallers(t *testing.T) {
	instances := []obsv1alpha1.ObservabilityInstaller{installer("enabled", "ns", loggingEnabled()), installer("disabled", "ns", nil)}
	plan, err := aggregateShared(capabilities(testOptions()), instances)
	require.NoError(t, err)
	require.Len(t, plan.operators, 4)
	for _, operator := range plan.operators {
		require.Equal(t, operator.Name == "loki" || operator.Name == "cluster-logging", operator.desired, operator.Name)
	}
}

// appliedObjects records the objects sent to the API server with server-side
// apply or create, keyed by kind and name. Applies are recorded, not performed.
type appliedObjects map[string]*unstructured.Unstructured

func (a appliedObjects) record(obj any) error {
	data, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	u := &unstructured.Unstructured{}
	if err := u.UnmarshalJSON(data); err != nil {
		return err
	}
	a[u.GetKind()+"/"+u.GetName()] = u
	return nil
}

func (a appliedObjects) client() client.Client {
	return fake.NewClientBuilder().WithScheme(getScheme()).WithInterceptorFuncs(interceptor.Funcs{
		Apply: func(_ context.Context, _ client.WithWatch, obj runtime.ApplyConfiguration, _ ...client.ApplyOption) error {
			return a.record(obj)
		},
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if err := a.record(obj); err != nil {
				return err
			}
			return c.Create(ctx, obj, opts...)
		},
	}).Build()
}

// A shared resource is not owned by the installer that applies it: it has no
// owner reference and no part-of label, so every installer applies an
// identical object. It is still labelled as managed by COO, which shared
// cleanup relies on. Per-installer resources keep both.
func TestSharedResourcesAreNotOwnedByAnInstaller(t *testing.T) {
	instances := []obsv1alpha1.ObservabilityInstaller{installer("first", "ns-a", tracingEnabled()), installer("second", "ns-b", tracingEnabled())}
	var plugins []*unstructured.Unstructured
	for i := range instances {
		applied := appliedObjects{}
		c := applied.client()
		reconcilers, err := getReconcilers(context.Background(), c, &instances[i], capabilities(testOptions()), operatorsStatus{}, instances)
		require.NoError(t, err)
		for _, rec := range reconcilers {
			require.NoError(t, rec.Reconcile(context.Background(), c, getScheme()))
		}

		plugin := applied["UIPlugin/"+uiv1alpha1.DistributedTracingPluginName]
		require.NotNil(t, plugin, "the shared plugin is written by every installer that requests it")
		require.Empty(t, plugin.GetOwnerReferences())
		require.Equal(t, util.OpName, plugin.GetLabels()[util.ResourceLabel])
		require.NotContains(t, plugin.GetLabels(), util.PartOfLabel)
		plugins = append(plugins, plugin)

		tempoStack := applied["TempoStack/"+instances[i].Name]
		require.NotNil(t, tempoStack)
		require.Equal(t, instances[i].Name, tempoStack.GetLabels()[util.PartOfLabel])
		require.Len(t, tempoStack.GetOwnerReferences(), 1)
		require.Equal(t, instances[i].Name, tempoStack.GetOwnerReferences()[0].Name)
	}
	require.Equal(t, plugins[0].Object, plugins[1].Object, "installers must apply an identical shared object")
}

// Shared plugins have well-known names. Enabling a capability must update only
// plugins COO created and leave user-created plugins with the same name
// untouched.
func TestSharedApplyIsLabelGuarded(t *testing.T) {
	for _, tt := range []struct {
		name        string
		labels      map[string]string
		wantApplied bool
	}{
		{name: "created by COO", labels: map[string]string{util.ResourceLabel: util.OpName}, wantApplied: true},
		{name: "created by a user", labels: nil},
		{name: "managed by another tool", labels: map[string]string{util.ResourceLabel: "Helm"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			instance := installer("test", "test", tracingEnabled())
			existing := &uiv1alpha1.UIPlugin{
				TypeMeta:   metav1.TypeMeta{Kind: "UIPlugin", APIVersion: uiv1alpha1.GroupVersion.String()},
				ObjectMeta: metav1.ObjectMeta{Name: uiv1alpha1.DistributedTracingPluginName, Labels: tt.labels},
				Spec:       uiv1alpha1.UIPluginSpec{Type: uiv1alpha1.TypeDistributedTracing},
			}
			applied := appliedObjects{}
			c := applied.client()
			require.NoError(t, c.Create(ctx, existing))
			clear(applied) // Record only writes made by the reconcile.

			reconcilers, err := getReconcilers(ctx, c, &instance, capabilities(testOptions()), operatorsStatus{}, []obsv1alpha1.ObservabilityInstaller{instance})
			require.NoError(t, err)
			for _, rec := range reconcilers {
				require.NoError(t, rec.Reconcile(ctx, c, getScheme()))
			}

			_, ok := applied["UIPlugin/"+uiv1alpha1.DistributedTracingPluginName]
			require.Equal(t, tt.wantApplied, ok)
		})
	}
}

// Shared plugins have well-known names. Cleanup must delete only plugins COO
// created and leave user-created plugins with the same name untouched.
func TestSharedCleanupIsLabelGuarded(t *testing.T) {
	plugin := func(name string, pluginType uiv1alpha1.UIPluginType, labels map[string]string) *uiv1alpha1.UIPlugin {
		return &uiv1alpha1.UIPlugin{
			TypeMeta:   metav1.TypeMeta{Kind: "UIPlugin", APIVersion: uiv1alpha1.GroupVersion.String()},
			ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels},
			Spec:       uiv1alpha1.UIPluginSpec{Type: pluginType},
		}
	}
	for _, tt := range []struct {
		name        string
		labels      map[string]string
		wantDeleted bool
	}{
		{name: "created by COO", labels: map[string]string{util.ResourceLabel: util.OpName, util.PartOfLabel: util.OpName}, wantDeleted: true},
		// Released COO versions labelled shared plugins part of the applying installer.
		{name: "created by an older COO", labels: map[string]string{util.ResourceLabel: util.OpName, util.PartOfLabel: "my-installer"}, wantDeleted: true},
		{name: "created by a user", labels: nil},
		{name: "managed by another tool", labels: map[string]string{util.ResourceLabel: "Helm"}},
		// part-of alone does not mean COO manages the resource.
		{name: "part of COO but not managed by it", labels: map[string]string{util.PartOfLabel: util.OpName}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			instance := installer("test", "test", nil)
			existing := []client.Object{
				plugin(uiv1alpha1.LoggingPluginName, uiv1alpha1.TypeLogging, tt.labels),
				plugin(uiv1alpha1.DistributedTracingPluginName, uiv1alpha1.TypeDistributedTracing, tt.labels),
			}
			c := fake.NewClientBuilder().WithScheme(getScheme()).WithObjects(existing...).Build()

			reconcilers, err := getReconcilers(ctx, c, &instance, capabilities(testOptions()), operatorsStatus{}, []obsv1alpha1.ObservabilityInstaller{instance})
			require.NoError(t, err)
			for _, rec := range reconcilers {
				require.NoError(t, rec.Reconcile(ctx, c, getScheme()))
			}

			for _, object := range existing {
				err := c.Get(ctx, client.ObjectKeyFromObject(object), &uiv1alpha1.UIPlugin{})
				if tt.wantDeleted {
					require.True(t, apierrors.IsNotFound(err), "%s: expected deletion, got %v", object.GetName(), err)
				} else {
					require.NoError(t, err, object.GetName())
				}
			}
		})
	}
}

// Released COO versions applied shared plugins with the plain Updater, which
// labelled them part of the applying installer. It set no owner reference
// because the installer is namespaced and the plugin cluster-scoped. The next
// apply must drop the part-of label: server-side apply removes it because the
// same field manager owned it and no longer applies it.
func TestSharedApplyRemovesOldInstallerLabel(t *testing.T) {
	ctx := context.Background()
	owner := installer("old-owner", "ns-a", tracingEnabled())
	existing := &uiv1alpha1.UIPlugin{
		TypeMeta: metav1.TypeMeta{Kind: "UIPlugin", APIVersion: uiv1alpha1.GroupVersion.String()},
		ObjectMeta: metav1.ObjectMeta{
			Name:   uiv1alpha1.DistributedTracingPluginName,
			Labels: map[string]string{util.ResourceLabel: util.OpName, util.PartOfLabel: owner.Name, util.NameLabel: uiv1alpha1.DistributedTracingPluginName},
		},
		Spec: uiv1alpha1.UIPluginSpec{Type: uiv1alpha1.TypeDistributedTracing},
	}
	var applied *unstructured.Unstructured
	applyOpts := &client.ApplyOptions{}
	c := fake.NewClientBuilder().WithScheme(getScheme()).WithObjects(existing).WithInterceptorFuncs(interceptor.Funcs{
		Apply: func(_ context.Context, _ client.WithWatch, obj runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
			data, err := json.Marshal(obj)
			if err != nil {
				return err
			}
			u := &unstructured.Unstructured{}
			if err := u.UnmarshalJSON(data); err != nil {
				return err
			}
			if u.GetKind() == "UIPlugin" {
				applied = u
				applyOpts.ApplyOptions(opts)
			}
			return nil
		},
	}).Build()

	instance := installer("new", "ns-b", tracingEnabled())
	reconcilers, err := getReconcilers(ctx, c, &instance, capabilities(testOptions()), operatorsStatus{}, []obsv1alpha1.ObservabilityInstaller{owner, instance})
	require.NoError(t, err)
	for _, rec := range reconcilers {
		require.NoError(t, rec.Reconcile(ctx, c, getScheme()))
	}

	require.NotNil(t, applied, "a plugin applied by an older COO is managed and must be updated")
	require.NotContains(t, applied.GetLabels(), util.PartOfLabel)
	require.Empty(t, applied.GetOwnerReferences())
	require.Equal(t, util.OpName, applied.GetLabels()[util.ResourceLabel])
	require.Equal(t, util.OpName, applyOpts.FieldManager, "the old label is removed only if the same manager applies")
	require.True(t, *applyOpts.Force)
}
