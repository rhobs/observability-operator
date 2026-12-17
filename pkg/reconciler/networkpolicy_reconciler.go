package reconciler

import (
	"context"
	"fmt"

	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/rhobs/observability-operator/pkg/controllers/util"
)

type networkPolicyReconciler struct {
	resource      *networkingv1.NetworkPolicy
	resourceOwner metav1.Object
	apiReader     client.Reader
	present       bool
	shared        bool
}

// NewNetworkPolicyUpdater reconciles a policy without adopting an existing policy
// unless its controller reference identifies the requested owner, including UID.
func NewNetworkPolicyUpdater(resource *networkingv1.NetworkPolicy, owner metav1.Object, apiReader client.Reader) Reconciler {
	return NewOptionalNetworkPolicyUpdater(resource, owner, apiReader, true)
}

// NewSharedNetworkPolicyUpdater requires prepared non-controller owner references.
// Existing policies must share an exact owner identity with the desired policy;
// a matching legacy controller owner can be converted in place. With no overlap,
// wait for GC rather than adopting a policy from a previous owner's incarnation.
// apiReader must bypass the cache, just as for NewNetworkPolicyUpdater.
func NewSharedNetworkPolicyUpdater(resource *networkingv1.NetworkPolicy, apiReader client.Reader) Reconciler {
	return networkPolicyReconciler{resource: resource, apiReader: apiReader, present: true, shared: true}
}

// NewNetworkPolicyDeleter deletes only a policy controlled by the requested owner.
// A missing policy is already reconciled; an ownership collision is an error.
func NewNetworkPolicyDeleter(resource *networkingv1.NetworkPolicy, owner metav1.Object, apiReader client.Reader) Reconciler {
	return NewOptionalNetworkPolicyUpdater(resource, owner, apiReader, false)
}

// NewOptionalNetworkPolicyUpdater ensures an owned policy is present or absent.
// Unlike NewOptionalUpdater, both paths check existing controller ownership.
// apiReader must bypass the cache to find policies missing the managed-by label.
func NewOptionalNetworkPolicyUpdater(resource *networkingv1.NetworkPolicy, owner metav1.Object, apiReader client.Reader, present bool) Reconciler {
	return networkPolicyReconciler{resource: resource, resourceOwner: owner, apiReader: apiReader, present: present}
}

func (r networkPolicyReconciler) Reconcile(ctx context.Context, c client.Client, scheme *runtime.Scheme) error {
	desired, err := r.desiredPolicy(scheme)
	if err != nil {
		return err
	}
	current, err := r.readOrReserve(ctx, c, desired)
	if err != nil || current == nil {
		return err
	}
	return r.reconcileExisting(ctx, c, current, desired)
}

func (r networkPolicyReconciler) desiredPolicy(scheme *runtime.Scheme) (*networkingv1.NetworkPolicy, error) {
	desired := r.resource.DeepCopy()
	key := client.ObjectKeyFromObject(desired)
	if desired.Name == "" || desired.Namespace == "" {
		return nil, fmt.Errorf("NetworkPolicy %s: name and namespace must be set", key)
	}
	if r.shared {
		if err := validateSharedOwners(desired.OwnerReferences); err != nil {
			return nil, fmt.Errorf("NetworkPolicy %s: %w", key, err)
		}
		util.AddCommonLabels(desired, desired.Name)
	} else {
		if r.resourceOwner.GetUID() == "" {
			return nil, fmt.Errorf("NetworkPolicy %s: controller owner UID must be set", key)
		}
		// Unlike the generic updater, reject cross-namespace owners.
		if err := controllerutil.SetControllerReference(r.resourceOwner, desired, scheme); err != nil {
			return nil, fmt.Errorf("NetworkPolicy %s: failed to set controller reference: %w", key, err)
		}
		util.AddCommonLabels(desired, r.resourceOwner.GetName())
	}
	desired.SetGroupVersionKind(networkingv1.SchemeGroupVersion.WithKind("NetworkPolicy"))
	return desired, nil
}

func (r networkPolicyReconciler) readOrReserve(ctx context.Context, c client.Client, desired *networkingv1.NetworkPolicy) (*networkingv1.NetworkPolicy, error) {
	key := client.ObjectKeyFromObject(desired)
	current := &networkingv1.NetworkPolicy{}
	err := c.Get(ctx, key, current)
	if err != nil && !apierrors.IsNotFound(err) {
		return nil, fmt.Errorf("NetworkPolicy %s: failed to get: %w", key, err)
	}
	if err == nil {
		return current, nil
	}
	// Policies outside the cache's label selector still exist on the API server:
	// reserveName re-reads them uncached after AlreadyExists, and a deletion
	// re-reads before treating a cache miss as completed.
	current = &networkingv1.NetworkPolicy{}
	if r.present {
		live, _, err := reserveName(ctx, c, r.apiReader, desired, current)
		if err != nil {
			return nil, fmt.Errorf("NetworkPolicy %s: failed to read or reserve: %w", key, err)
		}
		return live.(*networkingv1.NetworkPolicy), nil
	}
	err = r.apiReader.Get(ctx, key, current)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("NetworkPolicy %s: failed to get uncached: %w", key, err)
	}
	return current, nil
}

func (r networkPolicyReconciler) reconcileExisting(ctx context.Context, c client.Client, current, desired *networkingv1.NetworkPolicy) error {
	key := client.ObjectKeyFromObject(desired)
	// This includes Create responses: admission may have changed the owner.
	if err := r.checkOwners(current, desired); err != nil {
		return err
	}
	if !r.present {
		if err := c.Delete(ctx, current, client.Preconditions{
			UID: &current.UID, ResourceVersion: &current.ResourceVersion,
		}); client.IgnoreNotFound(err) != nil {
			return fmt.Errorf("NetworkPolicy %s: failed to delete: %w", key, err)
		}
		return nil
	}
	if r.shared {
		if err := replaceSharedOwners(ctx, c, current, desired.OwnerReferences); err != nil {
			return err
		}
	}
	// Guard against concurrent edits/replacement, and never recreate a policy
	// deleted after the ownership check.
	desired.UID = current.UID
	desired.ResourceVersion = current.ResourceVersion
	if err := c.Apply(ctx, &clientObjectApplyConfig{obj: desired}, client.ForceOwnership, client.FieldOwner(fieldManager)); err != nil {
		return fmt.Errorf("NetworkPolicy %s: failed to apply: %w", key, err)
	}
	return nil
}

func (r networkPolicyReconciler) checkOwners(current, desired *networkingv1.NetworkPolicy) error {
	if r.shared {
		return CheckSharedOwners(current, desired.OwnerReferences)
	}
	return checkNetworkPolicyController(current, *metav1.GetControllerOf(desired))
}
func checkNetworkPolicyController(policy *networkingv1.NetworkPolicy, expected metav1.OwnerReference) error {
	actual := metav1.GetControllerOf(policy)
	// API versions may change across an upgrade, but the GroupKind, name, and
	// UID must still identify the exact same controller object.
	if actual == nil || actual.UID != expected.UID || actual.Name != expected.Name ||
		ownerGroupKind(*actual) != ownerGroupKind(expected) {
		return fmt.Errorf("NetworkPolicy %s: ownership conflict: expected controller %s %s %s (UID %s), got %v",
			client.ObjectKeyFromObject(policy), expected.APIVersion, expected.Kind, expected.Name, expected.UID, actual)
	}
	return nil
}
