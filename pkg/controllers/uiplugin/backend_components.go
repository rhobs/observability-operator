package uiplugin

import (
	"github.com/go-logr/logr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
	"github.com/rhobs/observability-operator/pkg/reconciler"
)

type backendFeatures struct {
	healthAnalyzer bool
	perses         bool
}

func pluginBackendFeatures(plugin *uiv1alpha1.UIPlugin, info UIPluginInfo) backendFeatures {
	var features backendFeatures
	config := plugin.Spec.Monitoring
	if plugin.Spec.Type != uiv1alpha1.TypeMonitoring || config == nil {
		return features
	}
	healthAnalyzerEnabled, _ := validateHealthanalyzerConfig(config)
	incidentsEnabled, _ := validateIncidentsConfig(config)
	persesEnabled, _ := validatePersesConfig(config)
	features.healthAnalyzer = (healthAnalyzerEnabled || incidentsEnabled) && info.HealthAnalyzerImage != ""
	features.perses = persesEnabled
	return features
}

// korrel8rRequired reports whether a contributor needs the Korrel8r workload to
// exist. Only TroubleshootingPanel configures it.
func korrel8rRequired(plugin *uiv1alpha1.UIPlugin, info UIPluginInfo) bool {
	return plugin.Spec.Type == uiv1alpha1.TypeTroubleshootingPanel && info.Korrel8rImage != ""
}

// sharedBackendReconcilers assembles the backends for the shared path. Korrel8r
// is excluded, policy included: applySharedKorrel8r reconciles one instance
// owned by the shared TroubleshootingPanel contributor.
func sharedBackendReconcilers(plugin *uiv1alpha1.UIPlugin, info UIPluginInfo, logger logr.Logger, apiReader client.Reader) []reconciler.Reconciler {
	return backendReconcilers(plugin, info, logger, apiReader, pluginBackendFeatures(plugin, info))
}

func backendReconcilers(plugin *uiv1alpha1.UIPlugin, info UIPluginInfo, logger logr.Logger, apiReader client.Reader, features backendFeatures) []reconciler.Reconciler {
	components := pluginBackendNetworkPolicyReconcilers(plugin, info, apiReader, features)
	switch plugin.Spec.Type {
	case uiv1alpha1.TypeLogging:
		for _, role := range info.ClusterRoles {
			if role == nil {
				continue
			}
			components = append(components, reconciler.NewUpdater(role, plugin))
		}
	case uiv1alpha1.TypeMonitoring:
		components = append(components, healthAnalyzerComponentReconcilers(plugin, info, features.healthAnalyzer)...)
		components = append(components, persesComponentReconcilers(plugin, info, logger, features.perses)...)
	}
	return components
}

// korrel8rBackendObjects omits the workload when its configuration cannot be built,
// so korrel8r never starts without its ConfigMap.
func korrel8rBackendObjects(namespace string, info UIPluginInfo) []client.Object {
	objects := []client.Object{newKorrel8rService(korrel8rName, namespace)}
	config, err := newKorrel8rConfigMap(korrel8rName, namespace, info)
	if err != nil || config == nil {
		return objects
	}
	return append(objects, config, newKorrel8rDeployment(korrel8rName, namespace, info))
}

func healthAnalyzerComponentReconcilers(plugin *uiv1alpha1.UIPlugin, info UIPluginInfo, enabled bool) []reconciler.Reconciler {
	namespace := info.ResourceNamespace
	serviceAccountName := plugin.Name + serviceAccountSuffix
	return []reconciler.Reconciler{
		reconciler.NewOptionalUpdater(componentsHealthClusterRole("components-health-view"), plugin, enabled),
		reconciler.NewOptionalUpdater(newClusterRoleBinding(namespace, serviceAccountName, "components-health-view", plugin.Name+"-components-health-view"), plugin, enabled),
		reconciler.NewOptionalUpdater(newComponentHealthConfig(namespace), plugin, enabled),
		reconciler.NewOptionalUpdater(newClusterRoleBinding(namespace, serviceAccountName, "cluster-monitoring-view", plugin.Name+"cluster-monitoring-view"), plugin, enabled),
		reconciler.NewOptionalUpdater(newClusterRoleBinding(namespace, serviceAccountName, "system:auth-delegator", serviceAccountName+"-system-auth-delegator"), plugin, enabled),
		reconciler.NewOptionalUpdater(newAlertManagerViewRoleBinding(serviceAccountName, namespace), plugin, enabled),
		reconciler.NewOptionalUpdater(newHealthAnalyzerPrometheusRole(namespace), plugin, enabled),
		reconciler.NewOptionalUpdater(newHealthAnalyzerPrometheusRoleBinding(namespace), plugin, enabled),
		reconciler.NewOptionalUpdater(newHealthAnalyzerService(namespace), plugin, enabled),
		reconciler.NewOptionalUpdater(newHealthAnalyzerDeployment(namespace, serviceAccountName, info), plugin, enabled),
		reconciler.NewOptionalUpdater(newHealthAnalyzerServiceMonitor(namespace), plugin, enabled),
	}
}

func persesComponentReconcilers(plugin *uiv1alpha1.UIPlugin, info UIPluginInfo, logger logr.Logger, enabled bool) []reconciler.Reconciler {
	namespace := info.ResourceNamespace
	serviceAccountName := "perses" + serviceAccountSuffix
	components := []reconciler.Reconciler{
		reconciler.NewOptionalUpdater(newServiceAccount("perses", namespace), plugin, enabled),
		reconciler.NewOptionalUpdater(newClusterRoleBinding(namespace, serviceAccountName, "system:auth-delegator", serviceAccountName+"-system-auth-delegator"), plugin, enabled),
		reconciler.NewOptionalUpdater(newPersesClusterRole(), plugin, enabled),
		reconciler.NewOptionalUpdater(newClusterRoleBinding(namespace, serviceAccountName, "perses-cr", serviceAccountName+"-perses-cr"), plugin, enabled),
		reconciler.NewOptionalUpdater(newPerses(namespace, info.PersesImage), plugin, enabled),
		reconciler.NewOptionalUpdater(newPrometheusGlobalDatasource(), plugin, enabled),
		reconciler.NewOptionalUpdater(newAcceleratorsDatasource(namespace), plugin, enabled),
	}
	acceleratorsDashboard, err := newAcceleratorsDashboard(namespace)
	if err != nil {
		logger.Error(err, "Cannot build Accelerators dashboard")
	} else {
		components = append(components, reconciler.NewOptionalUpdater(acceleratorsDashboard, plugin, enabled))
	}
	apmDashboard, err := newAPMDashboard(namespace)
	if err != nil {
		logger.Error(err, "Cannot build APM dashboard")
	} else {
		components = append(components, reconciler.NewOptionalUpdater(apmDashboard, plugin, enabled))
	}
	return components
}
