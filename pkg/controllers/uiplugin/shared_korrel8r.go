package uiplugin

import (
	"context"
	"slices"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
	"github.com/rhobs/observability-operator/pkg/controllers/util"
	"github.com/rhobs/observability-operator/pkg/reconciler"
)

// applySharedKorrel8r reconciles the single Korrel8r workload for the shared
// TroubleshootingPanel contributor. The merged frontend calls Korrel8r only for the
// troubleshooting feature, so that contributor is its sole owner and configurator;
// without it, an instance left by former shared users is removed.
func (rm resourceManager) applySharedKorrel8r(ctx context.Context, plan *sharedPlan) error {
	// A legacy TroubleshootingPanel controls its own per-CR instance.
	if legacyRoutesTroubleshootingPanel(plan) {
		return nil
	}
	namespace := rm.pluginConf.ResourcesNamespace
	user, ok := sharedKorrel8rUser(plan.Signals)
	if !ok {
		return rm.removeSharedKorrel8r(ctx)
	}
	// The policy precedes the workload it selects, as on the frontend path.
	policy := newKorrel8rNetworkPolicy(namespace)
	policy.Labels = map[string]string{util.PartOfLabel: policy.Name}
	objects := append([]client.Object{policy}, korrel8rBackendObjects(namespace, sharedKorrel8rInfo(*user.Info))...)
	components, err := sharedReconcilers(objects, []sharedSignal{user}, korrel8rName, rm.apiReader, nil)
	if err != nil {
		return err
	}
	return rm.applyComponents(ctx, components)
}

// sharedKorrel8rUser returns the TroubleshootingPanel contributor that enables
// Korrel8r. Shared signals are unique per type, so there is at most one.
func sharedKorrel8rUser(signals []sharedSignal) (sharedSignal, bool) {
	for _, signal := range signals {
		if signal.Info != nil && korrel8rRequired(signal.Plugin, *signal.Info) {
			return signal, true
		}
	}
	return sharedSignal{}, false
}

// removeSharedKorrel8r deletes the Korrel8r objects that only UIPlugins own as
// shared, non-controller owners, under the exact live owner set. Unowned, foreign
// and controller-owned (legacy per-CR) objects are left alone.
func (rm resourceManager) removeSharedKorrel8r(ctx context.Context) error {
	for _, object := range korrel8rObjects(rm.pluginConf.ResourcesNamespace) {
		err := rm.apiReader.Get(ctx, client.ObjectKeyFromObject(object), object)
		if apierrors.IsNotFound(err) {
			continue
		}
		if err != nil {
			return err
		}
		owners := object.GetOwnerReferences()
		if !sharedUIPluginOwners(owners) {
			continue
		}
		if err := reconciler.NewSharedDeleter(object, owners, rm.apiReader).Reconcile(ctx, rm.k8sClient, rm.scheme); err != nil {
			return err
		}
	}
	return nil
}

func sharedUIPluginOwners(owners []metav1.OwnerReference) bool {
	return len(owners) > 0 && !slices.ContainsFunc(owners, func(owner metav1.OwnerReference) bool {
		return owner.Kind != "UIPlugin" || owner.APIVersion != uiv1alpha1.GroupVersion.String() ||
			ptr.Deref(owner.Controller, false) || ptr.Deref(owner.BlockOwnerDeletion, false)
	})
}

func legacyRoutesTroubleshootingPanel(plan *sharedPlan) bool {
	return slices.ContainsFunc(plan.Legacy, func(plugin *uiv1alpha1.UIPlugin) bool {
		return plugin.Spec.Type == uiv1alpha1.TypeTroubleshootingPanel
	})
}

// sharedKorrel8rInfo renders the workload as the shared frontend service account:
// monitoring-sa carries the TroubleshootingPanel RBAC rebound from its per-CR
// service account.
func sharedKorrel8rInfo(info UIPluginInfo) UIPluginInfo {
	info.Name = sharedPluginName
	return info
}
