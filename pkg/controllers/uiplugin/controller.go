package uiplugin

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/go-logr/logr"
	configv1 "github.com/openshift/api/config/v1"
	osv1 "github.com/openshift/api/console/v1"
	operatorv1 "github.com/openshift/api/operator/v1"
	persesv1alpha2 "github.com/rhobs/perses-operator/api/v1alpha2"
	appsv1 "k8s.io/api/apps/v1"
	v1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metaerrors "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/util/retry"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/predicate"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

type resourceManager struct {
	k8sClient        client.Client
	k8sDynamicClient dynamic.Interface
	scheme           *runtime.Scheme
	logger           logr.Logger
	pluginConf       UIPluginsConfiguration
	clusterVersion   string
	apiReader        client.Reader
}

type UIPluginsConfiguration struct {
	Images             map[string]string
	ResourcesNamespace string
	TLSProfile         configv1.TLSProfileSpec
}

type Options struct {
	PluginsConf    UIPluginsConfiguration
	ClusterVersion string
}

const (
	AvailableReason         = "UIPluginAvailable"
	ReconciledReason        = "UIPluginReconciled"
	FailedToReconcileReason = "UIPluginFailedToReconcile"
	ReconciledMessage       = "Plugin reconciled successfully"
	NoReason                = "None"
)

// RBAC for managing UIPlugins
// +kubebuilder:rbac:groups=observability.openshift.io,resources=uiplugins,verbs=get;list;watch;create;update;delete;patch
// +kubebuilder:rbac:groups=observability.openshift.io,resources=uiplugins/status;uiplugins/finalizers,verbs=get;update

// RBAC for managing observability ui plugin objects
//+kubebuilder:rbac:groups=apps,resources=deployments,verbs=list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=rbac.authorization.k8s.io,resources=roles;rolebindings;clusterroles;clusterrolebindings,verbs=list;watch;create;update;delete;patch
//+kubebuilder:rbac:groups="",resources=serviceaccounts;services;configmaps,verbs=get;list;watch;create;update;patch;delete

// RBAC for managing Console CRs
// +kubebuilder:rbac:groups=operator.openshift.io,resources=consoles,verbs=get;patch;list;watch
// +kubebuilder:rbac:groups=console.openshift.io,resources=consoleplugins,verbs=get;list;watch;create;update;delete;patch

// RBAC for reading cluster version
// +kubebuilder:rbac:groups=config.openshift.io,resources=clusterversions,verbs=get;list;watch

// RBAC for reading TLS security profile from APIServer
// +kubebuilder:rbac:groups=config.openshift.io,resources=apiservers,verbs=get;list;watch

// RBAC for distributed tracing
// +kubebuilder:rbac:groups=tempo.grafana.com,resources=tempostacks;tempomonolithics,verbs=list

// RBAC for logging view plugin
// +kubebuilder:rbac:groups=loki.grafana.com,resources=application;infrastructure;audit,verbs=get
// +kubebuilder:rbac:groups=loki.grafana.com,resources=lokistacks,verbs=list;get

// RBAC for perses
// +kubebuilder:rbac:groups=perses.dev,resources=perses;persesdatasources;persesdashboards;persesglobaldatasources,verbs=get;list;watch;create;update;delete;patch
// +kubebuilder:rbac:groups=perses.dev,resources=perses/status;persesdatasources/status;persesglobaldatasources/status;persesdashboards/status,verbs=get;patch;update
// +kubebuilder:rbac:groups=perses.dev,resources=perses/finalizers;persesglobaldatasources/finalizers;persesdashboards/finalizers;persesdatasources/finalizers;persesdashboards/finalizers,verbs=update

// RBAC for delegating the use of SCC nonroot-v2 for Perses
//+kubebuilder:rbac:groups="security.openshift.io",resources=securitycontextconstraints,resourceNames=nonroot-v2,verbs=use

// RBAC for korrel8r
//+kubebuilder:rbac:groups=apps,resources=daemonsets;deployments;replicasets;statefulsets,verbs=get;list;watch
//+kubebuilder:rbac:groups=rbac.authorization.k8s.io,resources=roles;rolebindings;clusterroles;clusterrolebindings,verbs=get;list;watch
//+kubebuilder:rbac:groups="",resources=configmaps;endpoints;events;namespaces;nodes;persistentvolumeclaims;persistentvolumes;pods;replicationcontrollers;secrets;serviceaccounts;services,verbs=get;list;watch
//+kubebuilder:rbac:groups=discovery.k8s.io,resources=endpointslices,verbs=get;list;watch
//+kubebuilder:rbac:groups=batch,resources=cronjobs;jobs,verbs=get;list;watch
//+kubebuilder:rbac:groups=autoscaling,resources=horizontalpodautoscalers,verbs=get;list;watch
//+kubebuilder:rbac:groups=policy,resources=poddisruptionbudgets,verbs=get;list;watch
//+kubebuilder:rbac:groups=storage.k8s.io,resources=storageclasses;volumeattachments,verbs=get;list;watch
//+kubebuilder:rbac:groups=networking.k8s.io,resources=networkpolicies,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=networking.k8s.io,resources=ingresses,verbs=get;list;watch
//+kubebuilder:rbac:groups=loki.grafana.com,resources=application;infrastructure;audit;network,verbs=get
//+kubebuilder:rbac:groups=monitoring.coreos.com,resources=prometheuses/api,resourceNames=k8s,verbs=get;create;update
//+kubebuilder:rbac:groups=monitoring.coreos.com,resources=alertmanagers/api,resourceNames=main,verbs=get;list

// RBAC for Korrel8r and Health Analyzer
//+kubebuilder:rbac:groups=authentication.k8s.io,resources=tokenreviews,verbs=create

// RBAC for Health Analyzer
//+kubebuilder:rbac:groups=authorization.k8s.io,resources=subjectaccessreviews,verbs=create
//+kubebuilder:rbac:groups=monitoring.coreos.com,resources=servicemonitors,verbs=get;create;update;patch;delete
//+kubebuilder:rbac:groups=config.openshift.io,resources=clusteroperators,verbs=get;list
//+kubebuilder:rbac:groups=machineconfiguration.openshift.io,resources=machineconfigpools,verbs=get;list
//+kubebuilder:rbac:groups=kubevirt.io,resources=kubevirts,verbs=get;list

const finalizerName = "uiplugin.observability.openshift.io/finalizer"

// RegisterWithManager registers the controller with Manager
func RegisterWithManager(mgr ctrl.Manager, opts Options) error {
	logger := ctrl.Log.WithName("observability-ui")

	dynamicClient, err := dynamic.NewForConfig(mgr.GetConfig())
	if err != nil {
		return err
	}

	rm := &resourceManager{
		k8sClient:        mgr.GetClient(),
		k8sDynamicClient: dynamicClient,
		scheme:           mgr.GetScheme(),
		logger:           logger,
		pluginConf:       opts.PluginsConf,
		clusterVersion:   opts.ClusterVersion,
		apiReader:        mgr.GetAPIReader(),
	}

	generationChanged := builder.WithPredicates(predicate.GenerationChangedPredicate{})
	resourceVersionChanged := builder.WithPredicates(predicate.ResourceVersionChangedPredicate{})

	ctrlBuilder := ctrl.NewControllerManagedBy(mgr).
		For(&uiv1alpha1.UIPlugin{}).
		// Shared frontend resources have non-controller owners. Match every
		// contributing CR, including for Deployment availability transitions.
		Owns(&appsv1.Deployment{}, resourceVersionChanged, builder.MatchEveryOwner).
		Owns(&v1.Service{}, generationChanged, builder.MatchEveryOwner).
		Owns(&v1.ServiceAccount{}, generationChanged, builder.MatchEveryOwner).
		Owns(&v1.ConfigMap{}, resourceVersionChanged, builder.MatchEveryOwner).
		Owns(&networkingv1.NetworkPolicy{}, resourceVersionChanged, builder.MatchEveryOwner).
		Owns(&rbacv1.Role{}, generationChanged, builder.MatchEveryOwner).
		Owns(&rbacv1.RoleBinding{}, generationChanged, builder.MatchEveryOwner).
		Owns(&rbacv1.ClusterRole{}, generationChanged, builder.MatchEveryOwner).
		Owns(&rbacv1.ClusterRoleBinding{}, generationChanged, builder.MatchEveryOwner).
		Owns(&persesv1alpha2.Perses{}, generationChanged).
		Owns(&persesv1alpha2.PersesDashboard{}, generationChanged).
		Owns(&persesv1alpha2.PersesDatasource{}, generationChanged).
		Owns(&persesv1alpha2.PersesGlobalDatasource{}, generationChanged).
		Owns(&osv1.ConsolePlugin{}, generationChanged, builder.MatchEveryOwner)

	return ctrlBuilder.Complete(rm)
}

func (rm resourceManager) consolePluginCapabilityEnabled(ctx context.Context, name types.NamespacedName) bool {
	consolePlugin := &osv1.ConsolePlugin{}
	err := rm.k8sClient.Get(ctx, name, consolePlugin)

	return err == nil || !metaerrors.IsNoMatchError(err)
}

func (rm resourceManager) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := rm.logger.WithValues("plugin", req.NamespacedName)

	if !rm.consolePluginCapabilityEnabled(ctx, req.NamespacedName) {
		logger.Info("Cluster console plugin not supported or not accessible. Skipping observability UI plugin reconciliation")
		return ctrl.Result{}, nil
	}

	logger.Info("Reconciling observability UI plugin")

	// No compatible shared signal means no shared writes, including empty-plan teardown.
	sharedEnabled := sharedDeploymentEnabled(rm.clusterVersion)
	var sharedResult ctrl.Result
	var sharedErr error
	if sharedEnabled {
		sharedResult, sharedErr = rm.reconcileSharedUIPlugins(ctx)
	}
	requestedResult, requestedErr := rm.reconcileRequestedUIPlugin(ctx, req, sharedEnabled)
	if sharedResult.RequeueAfter > 0 && (requestedResult.RequeueAfter == 0 || sharedResult.RequeueAfter < requestedResult.RequeueAfter) {
		requestedResult.RequeueAfter = sharedResult.RequeueAfter
	}
	return requestedResult, errors.Join(sharedErr, requestedErr)
}

func (rm resourceManager) reconcileRequestedUIPlugin(ctx context.Context, req ctrl.Request, sharedEnabled bool) (ctrl.Result, error) {
	// A cache miss must not withdraw a live or recently recreated CR's registration.
	plugin := &uiv1alpha1.UIPlugin{}
	if err := rm.apiReader.Get(ctx, req.NamespacedName, plugin); err != nil {
		if sharedEnabled && apierrors.IsNotFound(err) {
			return ctrl.Result{}, rm.retireWithdrawnRegistration(ctx, req.Name, "")
		}
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	entry, lookupErr := lookupImageAndFeatures(plugin.Spec.Type, rm.clusterVersion)
	if sharedEnabled && routesToShared(plugin.Spec.Type, entry, lookupErr) {
		// The obsolete finalizer must not block GC while a new sole owner
		// waits for shared resource names to become available.
		if !plugin.DeletionTimestamp.IsZero() {
			if err := rm.retireWithdrawnRegistration(ctx, plugin.Name, plugin.UID); err != nil {
				return ctrl.Result{}, err
			}
			return ctrl.Result{}, rm.removeLegacyFinalizer(ctx, plugin)
		}
		return ctrl.Result{}, nil
	}
	logger := rm.logger.WithValues("plugin", req.NamespacedName)
	if !plugin.DeletionTimestamp.IsZero() {
		return ctrl.Result{}, rm.reconcileLegacyDeletion(ctx, plugin)
	}

	//nolint:staticcheck // Retained to remove deprecated CRs during upgrades.
	if plugin.Spec.Type == uiv1alpha1.TypeDashboards {
		logger.Info("Dashboards UIPlugin type is deprecated; deleting CR to clean up resources")
		return ctrl.Result{}, client.IgnoreNotFound(rm.k8sClient.Delete(ctx, plugin))
	}

	if err := rm.removeLegacyFinalizer(ctx, plugin); err != nil {
		return ctrl.Result{}, err
	}

	if lookupErr != nil {
		return rm.updateStatus(ctx, req, plugin, lookupErr), lookupErr
	}

	if changed, err := rm.updateSupportAnnotation(ctx, plugin, entry.SupportLevel); changed || err != nil {
		return ctrl.Result{}, err
	}

	return rm.reconcileLegacyFrontend(ctx, req, plugin, entry)
}

func (rm resourceManager) reconcileLegacyDeletion(ctx context.Context, plugin *uiv1alpha1.UIPlugin) error {
	if err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		return client.IgnoreNotFound(rm.deregisterPluginFromConsole(ctx, pluginTypeToConsoleName[plugin.Spec.Type]))
	}); err != nil {
		return err
	}
	return rm.removeLegacyFinalizer(ctx, plugin)
}

func (rm resourceManager) reconcileLegacyFrontend(ctx context.Context, req ctrl.Request, plugin *uiv1alpha1.UIPlugin, entry CompatibilityEntry) (ctrl.Result, error) {
	pluginInfo, pluginInfoErr := PluginInfoBuilder(ctx, rm.k8sClient, rm.k8sDynamicClient, plugin, rm.pluginConf, entry, rm.logger)
	var applyErr error
	if pluginInfo != nil {
		applyErr = rm.applyComponents(ctx, pluginComponentReconcilers(plugin, *pluginInfo, rm.logger, rm.apiReader))
	}
	if apierrors.IsAlreadyExists(applyErr) || apierrors.IsConflict(applyErr) {
		return ctrl.Result{RequeueAfter: 2 * time.Second}, nil
	}
	if applyErr != nil {
		return rm.updateStatus(ctx, req, plugin, applyErr), applyErr
	}
	if pluginInfo != nil && pluginInfo.AreMonitoringFeatsDisabled {
		if err := rm.deregisterPluginFromConsole(ctx, pluginTypeToConsoleName[plugin.Spec.Type]); err != nil {
			return rm.updateStatus(ctx, req, plugin, err), err
		}
	}

	if pluginInfoErr != nil {
		// Disabled Monitoring still needs backend cleanup before reporting its legacy error.
		return rm.updateStatus(ctx, req, plugin, pluginInfoErr), pluginInfoErr
	}

	if err := rm.registerPluginWithConsole(ctx, pluginInfo); err != nil {
		return rm.updateStatus(ctx, req, plugin, err), err
	}

	return rm.updateStatus(ctx, req, plugin, nil), nil
}

func (rm resourceManager) updateStatus(ctx context.Context, req ctrl.Request, pl *uiv1alpha1.UIPlugin, recError error) ctrl.Result {
	logger := rm.logger.WithValues("plugin", req.NamespacedName)

	var changed bool

	if recError != nil {
		changed = meta.SetStatusCondition(&pl.Status.Conditions, metav1.Condition{
			Type:               string(uiv1alpha1.DegradedCondition),
			Status:             metav1.ConditionTrue,
			Reason:             FailedToReconcileReason,
			Message:            recError.Error(),
			ObservedGeneration: pl.Generation,
		}) || changed
		changed = meta.SetStatusCondition(&pl.Status.Conditions, metav1.Condition{
			Type:               string(uiv1alpha1.ReconciledCondition),
			Status:             metav1.ConditionFalse,
			Reason:             FailedToReconcileReason,
			Message:            recError.Error(),
			ObservedGeneration: pl.Generation,
		}) || changed

		changed = meta.SetStatusCondition(&pl.Status.Conditions, metav1.Condition{
			Type:               string(uiv1alpha1.AvailableCondition),
			Status:             metav1.ConditionFalse,
			Reason:             FailedToReconcileReason,
			ObservedGeneration: pl.Generation,
		}) || changed
	} else {
		changed = meta.SetStatusCondition(&pl.Status.Conditions, metav1.Condition{
			Type:               string(uiv1alpha1.ReconciledCondition),
			Status:             metav1.ConditionTrue,
			Reason:             ReconciledReason,
			Message:            ReconciledMessage,
			ObservedGeneration: pl.Generation,
		}) || changed
		changed = meta.SetStatusCondition(&pl.Status.Conditions, metav1.Condition{
			Type:               string(uiv1alpha1.DegradedCondition),
			Status:             metav1.ConditionFalse,
			Reason:             ReconciledReason,
			ObservedGeneration: pl.Generation,
		}) || changed

		changed = meta.SetStatusCondition(&pl.Status.Conditions, metav1.Condition{
			Type:               string(uiv1alpha1.AvailableCondition),
			Status:             metav1.ConditionTrue,
			Reason:             AvailableReason,
			ObservedGeneration: pl.Generation,
		}) || changed
	}

	if !changed {
		return ctrl.Result{}
	}

	err := rm.k8sClient.Status().Update(ctx, pl)
	if err != nil {
		logger.Info("Failed to update status", "err", err)
		return ctrl.Result{RequeueAfter: 2 * time.Second}
	}

	return ctrl.Result{}
}

func (rm resourceManager) registerPluginWithConsole(ctx context.Context, pluginInfo *UIPluginInfo) error {
	cluster := &operatorv1.Console{}
	if err := rm.apiReader.Get(ctx, client.ObjectKey{Name: "cluster"}, cluster); err != nil {
		return err
	}

	if slices.Contains(cluster.Spec.Plugins, pluginInfo.ConsoleName) {
		return nil
	}

	patch := client.MergeFromWithOptions(cluster.DeepCopy(), client.MergeFromWithOptimisticLock{})
	cluster.Spec.Plugins = append(cluster.Spec.Plugins, pluginInfo.ConsoleName)
	return rm.k8sClient.Patch(ctx, cluster, patch)
}

func (rm resourceManager) deregisterPluginFromConsole(ctx context.Context, pluginConsoleName string) error {
	cluster := &operatorv1.Console{}
	if err := rm.apiReader.Get(ctx, client.ObjectKey{Name: "cluster"}, cluster); err != nil {
		return err
	}

	if !slices.Contains(cluster.Spec.Plugins, pluginConsoleName) {
		return nil
	}

	patch := client.MergeFromWithOptions(cluster.DeepCopy(), client.MergeFromWithOptimisticLock{})
	cluster.Spec.Plugins = slices.DeleteFunc(cluster.Spec.Plugins, func(currentPluginName string) bool {
		return currentPluginName == pluginConsoleName
	})
	return rm.k8sClient.Patch(ctx, cluster, patch)
}

func (rm resourceManager) removeLegacyFinalizer(ctx context.Context, plugin *uiv1alpha1.UIPlugin) error {
	if !controllerutil.ContainsFinalizer(plugin, finalizerName) {
		return nil
	}
	patch := client.MergeFromWithOptions(plugin.DeepCopy(), client.MergeFromWithOptimisticLock{})
	controllerutil.RemoveFinalizer(plugin, finalizerName)
	if err := rm.k8sClient.Patch(ctx, plugin, patch); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		return err
	}
	return nil
}

// Admission fixes each CR name, even when the delete event arrives after GC.
// Monitoring's registration belongs to the shared frontend, not the deleted CR.
var perTypeFrontendSignals = map[string]uiv1alpha1.UIPluginType{
	uiv1alpha1.LoggingPluginName:              uiv1alpha1.TypeLogging,
	uiv1alpha1.DistributedTracingPluginName:   uiv1alpha1.TypeDistributedTracing,
	uiv1alpha1.TroubleshootingPanelPluginName: uiv1alpha1.TypeTroubleshootingPanel,
}

func (rm resourceManager) retireWithdrawnRegistration(ctx context.Context, name string, uid types.UID) error {
	signal, ok := perTypeFrontendSignals[name]
	if !ok {
		return nil
	}
	entry, err := lookupImageAndFeatures(signal, rm.clusterVersion)
	if err != nil || !entry.SharedDeployment {
		return nil
	}
	_, err = rm.retireLegacyRegistration(ctx, ConsoleNameForType(signal), name, uid)
	return err
}
