package uiplugin

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

// placementContributor is one UIPlugin's stated value for a disputed selector key.
type placementContributor struct {
	Name  string
	Value string
}

// placementConflict lists every contributor to a disputed nodeSelector key,
// including contributors that agree with one another: a pure render cannot know
// which CRs match the retained placement, so it reports all of them.
type placementConflict struct {
	Key          string
	Contributors []placementContributor // Sorted by Name.
}

func (c placementConflict) Error() string {
	contributors := make([]string, 0, len(c.Contributors))
	for _, contributor := range c.Contributors {
		contributors = append(contributors, contributor.Name+"="+contributor.Value)
	}
	return fmt.Sprintf("conflicting nodeSelector key %q: %s", c.Key, strings.Join(contributors, ", "))
}

// selectorClaim is one UIPlugin's stated value for one nodeSelector key.
type selectorClaim struct {
	key   string
	value string
	name  string
}

// mergeSharedPlacement unions the explicit placement of every contributing CR.
// An omitted selector contributes nothing and never conflicts; defaults stay with
// createNodeSelectorAndTolerations. The result is order-independent and aliases
// neither the input CRs nor defaultNodeSelector. A conflict yields a nil
// placement: the caller keeps the last known good Deployment.
func mergeSharedPlacement(plugins []*uiv1alpha1.UIPlugin) (*uiv1alpha1.DeploymentConfig, []placementConflict) {
	var claims []selectorClaim
	var tolerations []*corev1.Toleration
	for _, plugin := range plugins {
		if plugin == nil || plugin.Spec.Deployment == nil {
			continue
		}
		for key, value := range plugin.Spec.Deployment.NodeSelector {
			claims = append(claims, selectorClaim{key: key, value: value, name: plugin.Name})
		}
		for i := range plugin.Spec.Deployment.Tolerations {
			tolerations = append(tolerations, &plugin.Spec.Deployment.Tolerations[i])
		}
	}
	slices.SortFunc(claims, func(a, b selectorClaim) int {
		return cmp.Or(cmp.Compare(a.key, b.key), cmp.Compare(a.value, b.value), cmp.Compare(a.name, b.name))
	})
	slices.SortFunc(tolerations, compareTolerations)

	nodeSelector := make(map[string]string, len(claims))
	var conflicts []placementConflict
	for i := 0; i < len(claims); {
		j := i
		for j < len(claims) && claims[j].key == claims[i].key {
			j++
		}
		group := claims[i:j]
		if groupClaimsAgree(group) {
			nodeSelector[group[0].key] = group[0].value
		} else {
			conflicts = append(conflicts, newPlacementConflict(group))
		}
		i = j
	}
	if len(conflicts) > 0 {
		return nil, conflicts
	}

	// A nil selector means "use the defaults"; an empty one would suppress them.
	placement := &uiv1alpha1.DeploymentConfig{}
	if len(nodeSelector) > 0 {
		placement.NodeSelector = nodeSelector
	}
	for _, toleration := range slices.CompactFunc(tolerations, func(a, b *corev1.Toleration) bool { return compareTolerations(a, b) == 0 }) {
		placement.Tolerations = append(placement.Tolerations, *toleration.DeepCopy())
	}
	return placement, nil
}

// compareTolerations orders tolerations field by field, so the merged list does
// not depend on input order. An absent TolerationSeconds stays distinct from an
// explicit zero and sorts first.
func compareTolerations(a, b *corev1.Toleration) int {
	if ordered := cmp.Or(
		cmp.Compare(a.Key, b.Key),
		cmp.Compare(a.Operator, b.Operator),
		cmp.Compare(a.Value, b.Value),
		cmp.Compare(a.Effect, b.Effect),
	); ordered != 0 {
		return ordered
	}
	if (a.TolerationSeconds == nil) != (b.TolerationSeconds == nil) {
		if a.TolerationSeconds == nil {
			return -1
		}
		return 1
	}
	if a.TolerationSeconds == nil {
		return 0
	}
	return cmp.Compare(*a.TolerationSeconds, *b.TolerationSeconds)
}

// groupClaimsAgree reports whether every claim for one key states the same value.
func groupClaimsAgree(group []selectorClaim) bool {
	for _, claim := range group[1:] {
		if claim.value != group[0].value {
			return false
		}
	}
	return true
}

// newPlacementConflict flattens one disputed key into contributors sorted by name.
func newPlacementConflict(group []selectorClaim) placementConflict {
	conflict := placementConflict{Key: group[0].key}
	for _, claim := range group {
		conflict.Contributors = append(conflict.Contributors, placementContributor{Name: claim.name, Value: claim.value})
	}
	slices.SortFunc(conflict.Contributors, func(a, b placementContributor) int {
		return cmp.Compare(a.Name, b.Name)
	})
	return conflict
}
