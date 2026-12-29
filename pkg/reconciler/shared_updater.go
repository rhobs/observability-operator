package reconciler

import (
	"context"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"

	"github.com/rhobs/observability-operator/pkg/controllers/util"
)

type sharedUpdater struct {
	resource      client.Object
	componentName string
	apiReader     client.Reader
	check         WithdrawnOwnerCheck
}

// NewSharedOwnedUpdater requires prepared non-controller references to owners whose
// scope permits owning the resource. Matching live owner identity authorizes
// legacy conversion; labels alone never authorize adoption. apiReader must be
// uncached, since managed resources can leave the cache's label selector.
//
// check is consulted only when the live owner set is fully disjoint from the
// desired set; it must prove every exact live owner identity withdrawn. Without
// it, or without a non-empty live set, a disjoint handoff is rejected.
func NewSharedOwnedUpdater(resource client.Object, componentName string, apiReader client.Reader, check WithdrawnOwnerCheck) Reconciler {
	return sharedUpdater{resource: resource, componentName: componentName, apiReader: apiReader, check: check}
}

func (r sharedUpdater) Reconcile(ctx context.Context, c client.Client, scheme *runtime.Scheme) error {
	desired, err := r.desiredResource(scheme)
	if err != nil {
		return err
	}
	current, err := r.readOrReserve(ctx, c, desired)
	if err != nil {
		return err
	}
	if err := RefreshSharedOwners(ctx, c, current, desired.GetOwnerReferences(), r.check); err != nil {
		return err
	}
	if err := upgradeManagedFields(ctx, c, current); err != nil {
		return fmt.Errorf("upgrade managed fields for %s: %w", client.ObjectKeyFromObject(current), err)
	}
	if !exactOwnerSet(current.GetOwnerReferences(), desired.GetOwnerReferences()) {
		return fmt.Errorf("shared resource %s: ownership conflict after managed-fields upgrade", client.ObjectKeyFromObject(current))
	}
	desired.SetUID(current.GetUID())
	desired.SetResourceVersion(current.GetResourceVersion())
	return applyWithExactOwners(ctx, c, desired)
}

func (r sharedUpdater) desiredResource(scheme *runtime.Scheme) (client.Object, error) {
	desired := r.resource.DeepCopyObject().(client.Object)
	if desired.GetName() == "" {
		return nil, fmt.Errorf("shared resource name must be set")
	}
	if err := validateSharedOwners(desired.GetOwnerReferences()); err != nil {
		return nil, err
	}
	gvk, err := apiutil.GVKForObject(desired, scheme)
	if err != nil {
		return nil, err
	}
	desired.GetObjectKind().SetGroupVersionKind(gvk)
	util.AddCommonLabels(desired, r.componentName)
	return desired, nil
}

func (r sharedUpdater) readOrReserve(ctx context.Context, c client.Client, desired client.Object) (client.Object, error) {
	key := client.ObjectKeyFromObject(desired)
	gvk := desired.GetObjectKind().GroupVersionKind()
	current := &unstructured.Unstructured{}
	current.SetGroupVersionKind(gvk)
	// Always read live: an unlabeled resource must not look like a free name.
	err := r.apiReader.Get(ctx, key, current)
	var live client.Object = current
	if apierrors.IsNotFound(err) {
		live, _, err = reserveName(ctx, c, r.apiReader, desired, current)
	}
	if err != nil {
		return nil, fmt.Errorf("%s %s: failed to read or reserve shared resource: %w", gvk.Kind, key, err)
	}
	return live, nil
}

// reserveName creates desired after a read miss. Apply is an upsert and would take
// over a resource created after the read, so the name is reserved with an atomic
// Create instead. A lost race re-reads the winner through the uncached reader into
// live without modifying it. It returns the live object and whether it was created.
func reserveName(ctx context.Context, c client.Client, reader client.Reader, desired, live client.Object) (client.Object, bool, error) {
	created := desired.DeepCopyObject().(client.Object)
	err := c.Create(ctx, created, client.FieldOwner(fieldManager))
	if err == nil {
		return created, true, nil
	}
	if !apierrors.IsAlreadyExists(err) {
		return nil, false, err
	}
	key := client.ObjectKeyFromObject(desired)
	err = reader.Get(ctx, key, live)
	if apierrors.IsNotFound(err) {
		// Created and deleted by someone else since our Create: report a
		// conflict so the controller quietly retries.
		gvk := desired.GetObjectKind().GroupVersionKind()
		return nil, false, apierrors.NewConflict(schema.GroupResource{Group: gvk.Group, Resource: gvk.Kind}, key.Name,
			fmt.Errorf("deleted while being created"))
	}
	if err != nil {
		return nil, false, err
	}
	return live, false, nil
}
