package reconciler

import (
	"context"
	"encoding/json"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/util/csaupgrade"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/rhobs/observability-operator/pkg/controllers/util"
)

const (
	// OpenshiftMonitoringNamespace is the namespace in which the OpenShift
	// monitoring components are deployed.
	OpenshiftMonitoringNamespace = "openshift-monitoring"

	// fieldManager is the server-side apply field manager for all writes.
	fieldManager = util.OpName
)

// This interface is used by the resourceManagers to reconcile the resources they
// watch. If any component needs special treatment in the reconcile loop, create
// a new type that implements this interface.
type Reconciler interface {
	Reconcile(ctx context.Context, c client.Client, scheme *runtime.Scheme) error
}

// Updater simply updates a resource by setting a controller reference
// for resourceOwner and calling Patch on it.
type Updater struct {
	resourceOwner          metav1.Object
	resource               client.Object
	shouldBypassSetCtrlRef bool
}

func (r Updater) Reconcile(ctx context.Context, c client.Client, scheme *runtime.Scheme) error {
	// Only set the controller reference if the bypass flag is false.
	// Bypassing allows other operators to own the resource
	// (e.g. Observability-operator creates the perses instance. But Perses-operator manages the perses instance)
	if !r.shouldBypassSetCtrlRef {
		// If the resource owner is in the same namespace as the resource, or if the resource owner is cluster scoped set the owner reference.
		if r.resourceOwner.GetNamespace() == r.resource.GetNamespace() || r.resourceOwner.GetNamespace() == "" {
			if err := controllerutil.SetControllerReference(r.resourceOwner, r.resource, scheme); err != nil {
				return fmt.Errorf("%s/%s (%s): updater failed to set owner reference: %w",
					r.resource.GetNamespace(), r.resource.GetName(),
					r.resource.GetObjectKind().GroupVersionKind().String(), err)
			}
		}
	}

	if err := c.Apply(ctx, &clientObjectApplyConfig{obj: r.resource}, client.ForceOwnership, client.FieldOwner(fieldManager)); err != nil {
		return fmt.Errorf("%s/%s (%s): updater failed to apply: %w",
			r.resource.GetNamespace(), r.resource.GetName(),
			r.resource.GetObjectKind().GroupVersionKind().String(), err)
	}

	return nil
}

func NewUpdater(resource client.Object, owner metav1.Object) Updater {
	return newUpdater(resource, owner, false)
}

// NewUnmanagedUpdater creates an Updater that does not set a controller reference.
func NewUnmanagedUpdater(resource client.Object, owner metav1.Object) Updater {
	return newUpdater(resource, owner, true)
}

// NewOwnerlessUpdater creates an Updater for a resource that has no owner
// object, such as a singleton the operator maintains for itself. It sets no
// controller reference and no part-of label, but still sets the managed-by
// label so the resource stays within the operator cache's label selector.
func NewOwnerlessUpdater(resource client.Object) Updater {
	return Updater{
		resource:               util.AddManagedLabels(resource),
		shouldBypassSetCtrlRef: true,
	}
}

// SharedUpdater applies a resource that is not owned by any single object,
// such as a resource shared between several owners. Shared resources usually
// have well-known names that a user or another tool may already have taken,
// so it only creates a missing resource or updates one carrying the
// managed-by label; any other existing resource is left untouched.
type SharedUpdater struct {
	resource  client.Object
	apiReader client.Reader
}

// NewSharedUpdater creates a SharedUpdater. It sets no controller reference
// and no part-of label, so the applied object is the same whichever owner
// requests it. The managed-by label is still set. apiReader must bypass the
// cache, which may not contain resources missing the managed-by label.
func NewSharedUpdater(resource client.Object, apiReader client.Reader) SharedUpdater {
	return SharedUpdater{resource: util.AddManagedLabels(resource), apiReader: apiReader}
}

func (r SharedUpdater) Reconcile(ctx context.Context, c client.Client, scheme *runtime.Scheme) error {
	id := fmt.Sprintf("%s/%s (%s)", r.resource.GetNamespace(), r.resource.GetName(), r.resource.GetObjectKind().GroupVersionKind().String())
	key := client.ObjectKeyFromObject(r.resource)
	live := r.resource.DeepCopyObject().(client.Object)
	justCreated := false
	err := r.apiReader.Get(ctx, key, live)
	if apierrors.IsNotFound(err) {
		// Apply is an upsert and would take over a resource created after the
		// Get. Reserve the name with an atomic Create instead.
		created := r.resource.DeepCopyObject().(client.Object)
		err = c.Create(ctx, created, client.FieldOwner(fieldManager))
		if apierrors.IsAlreadyExists(err) {
			err = r.apiReader.Get(ctx, key, live)
			if apierrors.IsNotFound(err) {
				// Created and deleted by someone else since our Create: report a
				// conflict so the controller quietly retries.
				gvk := r.resource.GetObjectKind().GroupVersionKind()
				return apierrors.NewConflict(schema.GroupResource{Group: gvk.Group, Resource: gvk.Kind}, key.Name,
					fmt.Errorf("%s: deleted while being created", id))
			}
		} else if err != nil {
			return fmt.Errorf("%s: shared updater failed to create: %w", id, err)
		} else {
			live, justCreated = created, true
		}
	}
	if err != nil {
		return fmt.Errorf("%s: shared updater failed to get: %w", id, err)
	}
	if live.GetLabels()[util.ResourceLabel] != util.OpName {
		log.FromContext(ctx).Info("not updating shared resource that is not managed by "+util.OpName, "resource", id)
		return nil
	}
	// Create records field ownership as an Update, not an Apply. Fields owned
	// by an Update are not removed when a later apply omits them, so convert
	// the ownership to Apply. This runs on every reconcile, so a conversion
	// interrupted after the Create is retried.
	if err := upgradeManagedFields(ctx, c, live); err != nil {
		return fmt.Errorf("%s: shared updater failed to upgrade managed fields: %w", id, err)
	}
	if justCreated {
		// The created object is the desired object; applying it again is a no-op.
		return nil
	}
	// The resource version makes the apply fail with a conflict if the object
	// was replaced or relabelled since it was checked; the controller retries.
	desired := r.resource.DeepCopyObject().(client.Object)
	desired.SetResourceVersion(live.GetResourceVersion())
	return Updater{resource: desired, shouldBypassSetCtrlRef: true}.Reconcile(ctx, c, scheme)
}

// upgradeManagedFields converts field ownership that fieldManager recorded with
// Update operations, such as Create, into its Apply ownership, so later applies
// can remove fields they no longer set. obj must include its managed fields and
// is updated from the response. The patch is conditional on obj's resource
// version, so it fails with a conflict if obj changed.
func upgradeManagedFields(ctx context.Context, c client.Client, obj client.Object) error {
	patch, err := csaupgrade.UpgradeManagedFieldsPatch(obj, sets.New(fieldManager), fieldManager)
	if err != nil || patch == nil {
		return err
	}
	return c.Patch(ctx, obj, client.RawPatch(types.JSONPatchType, patch))
}

func newUpdater(resource client.Object, owner metav1.Object, bypassOwnerRef bool) Updater {
	return Updater{
		resourceOwner:          owner,
		resource:               util.AddCommonLabels(resource, owner.GetName()),
		shouldBypassSetCtrlRef: bypassOwnerRef,
	}
}

// Deleter deletes a resource and ignores NotFound errors.
type Deleter struct {
	resource client.Object
}

func (r Deleter) Reconcile(ctx context.Context, c client.Client, scheme *runtime.Scheme) error {
	if err := c.Delete(ctx, r.resource); client.IgnoreNotFound(err) != nil {
		return fmt.Errorf("%s/%s (%s): deleter failed to delete: %w",
			r.resource.GetNamespace(), r.resource.GetName(),
			r.resource.GetObjectKind().GroupVersionKind().String(), err)
	}
	return nil
}

func NewDeleter(r client.Object) Deleter {
	return Deleter{resource: r}
}

// GuardedDeleter deletes a resource only if its live labels[labelKey] equals
// labelValue. A missing resource, or one whose kind is not served, is treated
// as already deleted.
//
// It reads through the controller client, whose cache may hold only resources
// labelled managed-by=observability-operator. That is safe when the guard is
// that label: a resource missing from the cache is not COO's to delete. A
// stale cached copy is also safe, because the delete is conditional on the
// UID and resource version that were checked.
type GuardedDeleter struct {
	resource   client.Object
	labelKey   string
	labelValue string
}

func (r GuardedDeleter) Reconcile(ctx context.Context, c client.Client, scheme *runtime.Scheme) error {
	live := r.resource.DeepCopyObject().(client.Object)
	if err := c.Get(ctx, client.ObjectKeyFromObject(r.resource), live); err != nil {
		if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) {
			return nil
		}
		return fmt.Errorf("%s/%s (%s): guarded deleter failed to get: %w",
			r.resource.GetNamespace(), r.resource.GetName(),
			r.resource.GetObjectKind().GroupVersionKind().String(), err)
	}
	if live.GetLabels()[r.labelKey] != r.labelValue {
		return nil
	}
	// Delete only the object that was checked. If it was replaced or relabelled
	// since, the delete fails with a conflict and the controller retries.
	uid, resourceVersion := live.GetUID(), live.GetResourceVersion()
	if err := c.Delete(ctx, live, client.Preconditions{UID: &uid, ResourceVersion: &resourceVersion}); client.IgnoreNotFound(err) != nil {
		return fmt.Errorf("%s/%s (%s): guarded deleter failed to delete: %w",
			r.resource.GetNamespace(), r.resource.GetName(),
			r.resource.GetObjectKind().GroupVersionKind().String(), err)
	}
	return nil
}

// NewGuardedDeleter returns a deleter for r that leaves it untouched unless its
// live labels[labelKey] == labelValue.
func NewGuardedDeleter(r client.Object, labelKey, labelValue string) GuardedDeleter {
	return GuardedDeleter{resource: r, labelKey: labelKey, labelValue: labelValue}
}

// NewOptionalUpdater ensures that a resource is present or absent depending on the `cond` value (true: present).
func NewOptionalUpdater(r client.Object, c metav1.Object, cond bool) Reconciler {
	if cond {
		return NewUpdater(r, c)
	}
	return NewDeleter(r)
}

func NewOptionalUnmanagedUpdater(r client.Object, c metav1.Object, cond bool) Reconciler {
	if cond {
		return NewUnmanagedUpdater(r, c)
	}
	return NewDeleter(r)
}

// clientObjectApplyConfig wraps a client.Object so it satisfies runtime.ApplyConfiguration,
// allowing Updater to use client.Client.Apply() instead of the deprecated
// client.Client.Patch(..., client.Apply, ...) path.
//
// The object is held as a plain field (not embedded) so the wrapper does NOT
// satisfy runtime.Object. Without this, the typed client's type-switch would
// hit the runtime.Object branch and try to look up *clientObjectApplyConfig
// in the scheme, causing "no kind is registered" errors at runtime.
//
// JSON serialisation and deserialisation both delegate to the underlying
// object.  Marshalling is used by apply.NewRequest to build the patch body;
// unmarshalling is used by the typed client to write the API-server response
// back into the wrapped object (preserving resourceVersion, generation, etc.).
type clientObjectApplyConfig struct {
	obj client.Object
}

func (a *clientObjectApplyConfig) IsApplyConfiguration() {}

func (a *clientObjectApplyConfig) GetName() *string {
	n := a.obj.GetName()
	return &n
}

func (a *clientObjectApplyConfig) GetNamespace() *string {
	ns := a.obj.GetNamespace()
	return &ns
}

func (a *clientObjectApplyConfig) GetKind() *string {
	k := a.obj.GetObjectKind().GroupVersionKind().Kind
	return &k
}

func (a *clientObjectApplyConfig) GetAPIVersion() *string {
	av := a.obj.GetObjectKind().GroupVersionKind().GroupVersion().String()
	return &av
}

func (a *clientObjectApplyConfig) MarshalJSON() ([]byte, error) {
	return json.Marshal(a.obj)
}

func (a *clientObjectApplyConfig) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, a.obj)
}
