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
//
// check proves that exact live owner identities that are not desired owners have
// withdrawn. It is consulted only for a fully disjoint live set; an overlapping
// live owner authorizes normally. Foreign group/kinds and foreign controller
// references are rejected before any proof, so an arbitrary identity can never
// authorize a handoff. It must return nil only for the exact identity it is given.
func CheckSharedOwners(ctx context.Context, current client.Object, desired []metav1.OwnerReference, check WithdrawnOwnerCheck) error {
	if err := validateSharedOwners(desired); err != nil {
		return err
	}
	currentOwners := current.GetOwnerReferences()
	matched := false
	for _, actual := range currentOwners {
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
	if matched {
		return nil
	}
	if check == nil || len(currentOwners) == 0 {
		return fmt.Errorf("shared resource %s: ownership conflict: no shared owner identity matches", client.ObjectKeyFromObject(current))
	}
	for _, actual := range currentOwners {
		if err := check(ctx, actual); err != nil {
			return fmt.Errorf("shared resource %s: ownership conflict: exact shared owner %v is not confirmed withdrawn: %w", client.ObjectKeyFromObject(current), actual, err)
		}
	}
	return nil
}

// WithdrawnOwnerCheck proves an exact live owner identity withdrawn. A missing
// object at the owner's name is not enough: a caller must prove the identity was
// a contributor that withdrew, not that the name is free.
type WithdrawnOwnerCheck func(ctx context.Context, owner metav1.OwnerReference) error

// RefreshSharedOwners updates only ownership on an uncached, pre-existing object.
func RefreshSharedOwners(ctx context.Context, c client.Client, current client.Object, owners []metav1.OwnerReference, check WithdrawnOwnerCheck) error {
	if err := CheckSharedOwners(ctx, current, owners, check); err != nil {
		return err
	}
	return replaceSharedOwners(ctx, c, current, owners)
}

// Keep the Apply request and response separate: decoding a response without
// ownerReferences into the submitted object would leave its old slice intact.
type ownedApplyConfig struct {
	clientObjectApplyConfig
	applied metav1.PartialObjectMetadata
}

func (a *ownedApplyConfig) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &a.applied)
}

func applyWithExactOwners(ctx context.Context, c client.Client, desired client.Object) error {
	config := &ownedApplyConfig{clientObjectApplyConfig: clientObjectApplyConfig{obj: desired}}
	if err := c.Apply(ctx, config, client.ForceOwnership, client.FieldOwner(fieldManager)); err != nil {
		return fmt.Errorf("apply %s: %w", client.ObjectKeyFromObject(desired), err)
	}
	if config.applied.UID != desired.GetUID() || !exactOwnerSet(config.applied.OwnerReferences, desired.GetOwnerReferences()) {
		return fmt.Errorf("resource %s: ownership conflict after apply", client.ObjectKeyFromObject(desired))
	}
	return nil
}

func exactOwnerSet(actual, desired []metav1.OwnerReference) bool {
	if len(actual) != len(desired) {
		return false
	}
	for _, owner := range desired {
		if !slices.ContainsFunc(actual, func(ref metav1.OwnerReference) bool { return equality.Semantic.DeepEqual(ref, owner) }) {
			return false
		}
	}
	return true
}

func replaceSharedOwners(ctx context.Context, c client.Client, current client.Object, owners []metav1.OwnerReference) error {
	if exactOwnerSet(current.GetOwnerReferences(), owners) {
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
	if !exactOwnerSet(current.GetOwnerReferences(), owners) {
		return fmt.Errorf("shared resource %s: ownership conflict: admission changed shared owners", client.ObjectKeyFromObject(current))
	}
	return nil
}

func ownerGroupKind(owner metav1.OwnerReference) schema.GroupKind {
	return schema.FromAPIVersionAndKind(owner.APIVersion, owner.Kind).GroupKind()
}
