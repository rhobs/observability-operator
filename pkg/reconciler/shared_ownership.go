package reconciler

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func validateSharedOwners(owners []metav1.OwnerReference) error {
	if len(owners) == 0 {
		return fmt.Errorf("shared resource must have effective owners")
	}
	seen := map[types.UID]bool{}
	for _, owner := range owners {
		if owner.Name == "" || owner.UID == "" || owner.APIVersion == "" || owner.Kind == "" {
			return fmt.Errorf("shared resource owner identity must be complete")
		}
		if _, err := schema.ParseGroupVersion(owner.APIVersion); err != nil {
			return fmt.Errorf("invalid shared resource owner API version: %w", err)
		}
		if (owner.Controller != nil && *owner.Controller) || (owner.BlockOwnerDeletion != nil && *owner.BlockOwnerDeletion) {
			return fmt.Errorf("shared resource owners cannot control or block deletion")
		}
		if seen[owner.UID] {
			return fmt.Errorf("duplicate shared resource owner UID %s", owner.UID)
		}
		seen[owner.UID] = true
	}
	return nil
}

// CheckSharedOwners lets callers preflight ownership before changing dependent
// resources. Labels alone do not authorize adoption of a shared resource.
func CheckSharedOwners(current client.Object, desired []metav1.OwnerReference) error {
	if err := validateSharedOwners(desired); err != nil {
		return err
	}
	matched := false
	for _, actual := range current.GetOwnerReferences() {
		allowedKind := slices.ContainsFunc(desired, func(expected metav1.OwnerReference) bool {
			return ownerGroupKind(actual) == ownerGroupKind(expected)
		})
		if !allowedKind || actual.Name == "" || actual.UID == "" {
			return fmt.Errorf("shared resource %s: ownership conflict: foreign shared owner %v", client.ObjectKeyFromObject(current), actual)
		}
		sameOwner := slices.ContainsFunc(desired, func(expected metav1.OwnerReference) bool {
			return actual.Name == expected.Name && actual.UID == expected.UID && ownerGroupKind(actual) == ownerGroupKind(expected)
		})
		if actual.Controller != nil && *actual.Controller && !sameOwner {
			return fmt.Errorf("shared resource %s: ownership conflict: foreign controller %v", client.ObjectKeyFromObject(current), actual)
		}
		matched = matched || sameOwner
	}
	if !matched {
		return fmt.Errorf("shared resource %s: ownership conflict: no shared owner identity matches", client.ObjectKeyFromObject(current))
	}
	return nil
}

func replaceSharedOwners(ctx context.Context, c client.Client, current client.Object, owners []metav1.OwnerReference) error {
	if equality.Semantic.DeepEqual(current.GetOwnerReferences(), owners) {
		return nil
	}
	// SSA merges ownerReferences by UID, and cannot remove entries held by a
	// different field manager. Replace the list explicitly under the same
	// identity/version guard used for apply, without touching the spec.
	patch, err := json.Marshal(map[string]any{"metadata": map[string]any{
		"uid": current.GetUID(), "resourceVersion": current.GetResourceVersion(), "ownerReferences": owners,
	}})
	if err != nil {
		return err
	}
	if err := c.Patch(ctx, current, client.RawPatch(types.MergePatchType, patch), client.FieldOwner(fieldManager)); err != nil {
		return fmt.Errorf("shared resource %s: failed to replace shared owners: %w", client.ObjectKeyFromObject(current), err)
	}
	if !equality.Semantic.DeepEqual(current.GetOwnerReferences(), owners) {
		return fmt.Errorf("shared resource %s: ownership conflict: admission changed shared owners", client.ObjectKeyFromObject(current))
	}
	return nil
}

func ownerGroupKind(owner metav1.OwnerReference) schema.GroupKind {
	return schema.FromAPIVersionAndKind(owner.APIVersion, owner.Kind).GroupKind()
}
