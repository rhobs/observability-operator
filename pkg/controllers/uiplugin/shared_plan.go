package uiplugin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

type sharedPlan struct {
	Signals []sharedSignal
	Legacy  []*uiv1alpha1.UIPlugin
	State   *sharedState
	Errors  []error
}

// Read all contributors even for a missing request key. Destructive operations
// call this again before committing to an empty or changed contributor set.
func (rm resourceManager) planSharedReconciliation(ctx context.Context) (*sharedPlan, error) {
	plugins := &uiv1alpha1.UIPluginList{}
	if err := rm.apiReader.List(ctx, plugins); err != nil {
		return nil, fmt.Errorf("list UIPlugins for shared reconciliation: %w", err)
	}
	return rm.resolveSharedPlan(ctx, plugins.Items), nil
}

func (rm resourceManager) resolveSharedPlan(ctx context.Context, plugins []uiv1alpha1.UIPlugin) *sharedPlan {
	slices.SortFunc(plugins, func(a, b uiv1alpha1.UIPlugin) int { return cmp.Compare(a.Name, b.Name) })
	plan := &sharedPlan{}
	for i := range plugins {
		plugin := &plugins[i]
		if !plugin.DeletionTimestamp.IsZero() {
			continue
		}
		entry, err := lookupImageAndFeatures(plugin.Spec.Type, rm.clusterVersion)
		if !routesToShared(plugin.Spec.Type, entry, err) {
			plan.Legacy = append(plan.Legacy, plugin)
			continue
		}
		signal := sharedSignal{Plugin: plugin}
		if err == nil {
			signal.Support = entry.SupportLevel
			signal.Info, err = rm.sharedPluginInfo(ctx, plugin, entry)
		}
		plan.Signals = append(plan.Signals, signal)
		if err != nil {
			plan.Errors = append(plan.Errors, fmt.Errorf("UIPlugin %s: %w", plugin.Name, err))
		}
	}
	if len(plan.Errors) != 0 {
		return plan
	}
	plan.State, plan.Errors = renderSharedState(plan.Signals, rm.pluginConf.ResourcesNamespace, rm.pluginConf.Images["ui-monitoring"])
	return plan
}

func (rm resourceManager) sharedPluginInfo(ctx context.Context, plugin *uiv1alpha1.UIPlugin, entry CompatibilityEntry) (*UIPluginInfo, error) {
	info, err := PluginInfoBuilder(ctx, rm.k8sClient, rm.k8sDynamicClient, plugin, rm.pluginConf, entry, rm.logger)
	// Legacy builders report disabled Monitoring as an error, but it is a
	// valid withdrawal rather than an invalid shared contribution.
	if info != nil && info.AreMonitoringFeatsDisabled {
		return info, nil
	}
	return info, err
}

// Failed compatibility lookup must not make a shared CR look absent and permit
// cleanup. Legacy compatibility errors remain with the legacy reconciliation.
func routesToShared(pluginType uiv1alpha1.UIPluginType, entry CompatibilityEntry, lookupErr error) bool {
	if lookupErr == nil {
		return entry.SharedDeployment
	}
	return slices.ContainsFunc(compatibilityMatrix, func(entry CompatibilityEntry) bool {
		return entry.PluginType == pluginType && entry.SharedDeployment
	})
}

func (plan sharedPlan) errorFor(name string) error {
	var applicable []error
	for _, err := range plan.Errors {
		var conflict placementConflict
		if errors.As(err, &conflict) && !slices.ContainsFunc(conflict.Contributors, func(contributor placementContributor) bool {
			return contributor.Name == name
		}) {
			continue
		}
		applicable = append(applicable, err)
	}
	return errors.Join(applicable...)
}
