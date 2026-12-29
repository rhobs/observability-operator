package reconciler

import (
	"context"
	"fmt"
	"slices"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type ownedDeleter struct {
	resource client.Object
	owners   []metav1.OwnerReference
	reader   client.Reader
}

// NewOwnedDeleter deletes only resources solely owned by the expected identity.
// An uncached read and delete preconditions prevent stale cutover plans from
// deleting resources whose ownership or identity changed in the meantime.
func NewOwnedDeleter(resource client.Object, owner metav1.OwnerReference, reader client.Reader) Reconciler {
	return NewSharedDeleter(resource, []metav1.OwnerReference{owner}, reader)
}

// NewSharedDeleter requires an exact owner identity set, not just the overlap
// sufficient for shared updates: a remaining co-owner may still need the resource.
func NewSharedDeleter(resource client.Object, owners []metav1.OwnerReference, reader client.Reader) Reconciler {
	return ownedDeleter{resource: resource, owners: slices.Clone(owners), reader: reader}
}

func (r ownedDeleter) Reconcile(ctx context.Context, c client.Client, _ *runtime.Scheme) error {
	if r.reader == nil {
		return fmt.Errorf("owned deletion requires an uncached reader")
	}
	if err := validateSharedOwners(r.owners); err != nil {
		return err
	}
	current := r.resource.DeepCopyObject().(client.Object)
	if err := r.reader.Get(ctx, client.ObjectKeyFromObject(current), current); err != nil {
		return client.IgnoreNotFound(err)
	}
	// A caller that preflighted a live object also authorized its metadata
	// (for example, a frontend marker). Do not widen that decision on reread.
	if (r.resource.GetUID() != "" && r.resource.GetUID() != current.GetUID()) ||
		(r.resource.GetResourceVersion() != "" && r.resource.GetResourceVersion() != current.GetResourceVersion()) {
		return fmt.Errorf("resource %s: identity or metadata changed since deletion planning", client.ObjectKeyFromObject(current))
	}
	if err := validateOwnedDeletion(current, r.owners); err != nil {
		return err
	}
	uid, version := current.GetUID(), current.GetResourceVersion()
	return client.IgnoreNotFound(c.Delete(ctx, current, client.Preconditions{UID: &uid, ResourceVersion: &version}))
}

func validateOwnedDeletion(current client.Object, expected []metav1.OwnerReference) error {
	owners := current.GetOwnerReferences()
	if len(owners) != len(expected) {
		return fmt.Errorf("resource %s: ownership conflict: owner set changed", client.ObjectKeyFromObject(current))
	}
	seen := map[types.UID]bool{}
	for _, actual := range owners {
		if seen[actual.UID] || !slices.ContainsFunc(expected, func(owner metav1.OwnerReference) bool {
			return actual.Name == owner.Name && actual.UID == owner.UID && ownerGroupKind(actual) == ownerGroupKind(owner)
		}) {
			return fmt.Errorf("resource %s: ownership conflict: unexpected owner %v", client.ObjectKeyFromObject(current), actual)
		}
		seen[actual.UID] = true
	}
	if current.GetUID() == "" || current.GetResourceVersion() == "" {
		return fmt.Errorf("resource %s: deletion requires UID and resource version", client.ObjectKeyFromObject(current))
	}
	return nil
}
