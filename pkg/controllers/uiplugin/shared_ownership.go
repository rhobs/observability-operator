package uiplugin

import (
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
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
