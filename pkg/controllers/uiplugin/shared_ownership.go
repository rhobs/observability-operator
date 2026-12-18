package uiplugin

import (
	"context"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
	"github.com/rhobs/observability-operator/pkg/reconciler"
)

// Every effective contributor is an equal GC owner, never a controller owner.
func sharedOwners(signals []sharedSignal) ([]metav1.OwnerReference, error) {
	contributors, err := validateSharedSignals(signals)
	if err != nil {
		return nil, err
	}
	if len(contributors) == 0 {
		return nil, fmt.Errorf("cannot apply shared resource without effective owners")
	}
	owners := make([]metav1.OwnerReference, 0, len(contributors))
	seen := map[types.UID]bool{}
	for _, signal := range contributors {
		plugin := signal.Plugin
		if plugin.UID == "" {
			return nil, fmt.Errorf("UIPlugin %s has no UID for shared ownership", plugin.Name)
		}
		if !plugin.DeletionTimestamp.IsZero() {
			return nil, fmt.Errorf("deleting UIPlugin %s cannot own desired shared resources", plugin.Name)
		}
		if seen[plugin.UID] {
			return nil, fmt.Errorf("duplicate UIPlugin UID %s for shared ownership", plugin.UID)
		}
		seen[plugin.UID] = true
		owners = append(owners, metav1.OwnerReference{
			APIVersion: uiv1alpha1.GroupVersion.String(),
			Kind:       "UIPlugin",
			Name:       plugin.Name,
			UID:        plugin.UID,
		})
	}
	return owners, nil
}

// Missing objects and same-name replacements are not proof of a previous
// contributor's identity. In those cases let GC release the dependent's name.
func (rm resourceManager) provenWithdrawnSharedOwner(plan *sharedPlan) reconciler.WithdrawnOwnerCheck {
	return func(ctx context.Context, owner metav1.OwnerReference) error {
		signalType := perTypeFrontendSignals[owner.Name]
		if owner.Name == uiv1alpha1.MonitoringPluginName {
			signalType = uiv1alpha1.TypeMonitoring
		}
		entry, err := lookupImageAndFeatures(signalType, rm.clusterVersion)
		if err != nil || !entry.SharedDeployment || owner.APIVersion != uiv1alpha1.GroupVersion.String() || owner.Kind != "UIPlugin" {
			return fmt.Errorf("not a shared UIPlugin owner: %v", owner)
		}
		plugin := &uiv1alpha1.UIPlugin{}
		if err := rm.apiReader.Get(ctx, client.ObjectKey{Name: owner.Name}, plugin); err != nil {
			if apierrors.IsNotFound(err) {
				return fmt.Errorf("UIPlugin %s (UID %s) is gone; a name alone cannot prove an exact shared owner withdrew", owner.Name, owner.UID)
			}
			return err
		}
		if plugin.UID != owner.UID || plugin.Spec.Type != signalType {
			return fmt.Errorf("live UIPlugin %s does not match withdrawn owner %v", plugin.Name, owner)
		}
		if !plugin.DeletionTimestamp.IsZero() {
			return nil
		}
		for _, signal := range plan.Signals {
			if signal.Plugin.UID == plugin.UID && signal.Plugin.ResourceVersion == plugin.ResourceVersion && signal.Info != nil && signal.Info.AreMonitoringFeatsDisabled {
				return nil
			}
		}
		return fmt.Errorf("UIPlugin %s (UID %s) still holds an effective shared contribution at resource version %s", plugin.Name, plugin.UID, plugin.ResourceVersion)
	}
}
