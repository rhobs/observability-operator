package reconciler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	osv1 "github.com/openshift/api/console/v1"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	kubescheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/rhobs/observability-operator/pkg/controllers/util"
)

func sharedUpdaterOwners() []metav1.OwnerReference {
	return []metav1.OwnerReference{
		{APIVersion: "v1", Kind: "Namespace", Name: "first", UID: "first-uid"},
		{APIVersion: "v1", Kind: "Namespace", Name: "second", UID: "second-uid"},
	}
}

func sharedUpdaterResources() []client.Object {
	meta := metav1.ObjectMeta{Name: "frontend", Namespace: "operator"}
	clusterMeta := metav1.ObjectMeta{Name: "frontend"}
	return []client.Object{
		&appsv1.Deployment{ObjectMeta: meta, Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "retained"}},
			Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "retained"}},
				Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "frontend", Image: "image"}}}},
		}},
		&corev1.Service{ObjectMeta: meta, Spec: corev1.ServiceSpec{Ports: []corev1.ServicePort{{Name: "https", Port: 9443}}}},
		&corev1.ServiceAccount{ObjectMeta: meta},
		&networkingv1.NetworkPolicy{ObjectMeta: meta, Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{MatchLabels: map[string]string{"app": "frontend"}},
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress},
		}},
		&corev1.ConfigMap{ObjectMeta: meta, Data: map[string]string{"config.yaml": "{}"}},
		&rbacv1.Role{ObjectMeta: meta, Rules: []rbacv1.PolicyRule{{APIGroups: []string{""}, Resources: []string{"pods"}, Verbs: []string{"get"}}}},
		&rbacv1.RoleBinding{ObjectMeta: meta, RoleRef: rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: "view"}},
		&rbacv1.ClusterRole{ObjectMeta: clusterMeta, Rules: []rbacv1.PolicyRule{{APIGroups: []string{""}, Resources: []string{"pods"}, Verbs: []string{"get"}}}},
		&rbacv1.ClusterRoleBinding{ObjectMeta: clusterMeta, RoleRef: rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "view"}},
		&osv1.ConsolePlugin{ObjectMeta: clusterMeta, Spec: osv1.ConsolePluginSpec{DisplayName: "shared"}},
	}
}

func TestSharedUpdaterResourceLifecycle(t *testing.T) {
	for _, resource := range sharedUpdaterResources() {
		for _, legacy := range []bool{false, true} {
			t.Run(fmt.Sprintf("%T/legacy=%t", resource, legacy), func(t *testing.T) {
				scheme, base := sharedUpdaterTestClient(t)
				desired := resource.DeepCopyObject().(client.Object)
				owners := sharedUpdaterOwners()
				if legacy {
					current := desired.DeepCopyObject().(client.Object)
					controller := owners[0]
					controller.Controller, controller.BlockOwnerDeletion = ptr.To(true), ptr.To(true)
					current.SetOwnerReferences([]metav1.OwnerReference{controller})
					current.SetLabels(map[string]string{"user": "preserved"})
					if service, ok := current.(*corev1.Service); ok {
						service.Spec.ClusterIP = "10.0.0.1"
					}
					require.NoError(t, base.Create(t.Context(), current, client.FieldOwner("legacy-manager")))
				}
				var uid types.UID
				for step := range 3 {
					if step == 1 {
						owners[1].UID = "recreated-second"
					}
					if step == 2 {
						owners = owners[1:]
					}
					desired.SetOwnerReferences(append([]metav1.OwnerReference(nil), owners...))
					original := desired.DeepCopyObject()
					r := NewSharedOwnedUpdater(desired, "monitoring", base, nil)
					require.NoError(t, r.Reconcile(t.Context(), base, scheme))
					require.NoError(t, r.Reconcile(t.Context(), base, scheme))
					current := resource.DeepCopyObject().(client.Object)
					require.NoError(t, base.Get(t.Context(), client.ObjectKeyFromObject(desired), current))
					require.ElementsMatch(t, owners, current.GetOwnerReferences())
					require.Nil(t, metav1.GetControllerOf(current))
					require.Equal(t, "observability-operator", current.GetLabels()["app.kubernetes.io/managed-by"])
					require.Equal(t, "monitoring", current.GetLabels()["app.kubernetes.io/part-of"])
					if uid != "" {
						require.Equal(t, uid, current.GetUID())
					}
					uid = current.GetUID()
					require.NotEmpty(t, uid)
					if legacy {
						require.Equal(t, "preserved", current.GetLabels()["user"])
					}
					if deployment, ok := current.(*appsv1.Deployment); ok {
						require.Equal(t, desired.(*appsv1.Deployment).Spec.Selector, deployment.Spec.Selector)
					}
					if service, ok := current.(*corev1.Service); ok && legacy {
						require.Equal(t, "10.0.0.1", service.Spec.ClusterIP)
					}
					if policy, ok := current.(*networkingv1.NetworkPolicy); ok {
						require.Equal(t, desired.(*networkingv1.NetworkPolicy).Spec, policy.Spec)
					}
					require.Equal(t, original, desired)
				}
			})
		}
	}
}

func TestSharedOwnedUpdaterRetriesManagedFieldsUpgrade(t *testing.T) {
	scheme, _ := sharedUpdaterTestClient(t)
	base := fake.NewClientBuilder().WithScheme(scheme).WithReturnManagedFields().Build()
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "frontend", Namespace: "operator", UID: "frontend", OwnerReferences: sharedUpdaterOwners()}, Data: map[string]string{"obsolete": "old"}}
	require.NoError(t, base.Create(t.Context(), cm.DeepCopy(), client.FieldOwner(fieldManager)))
	cm.Data = map[string]string{"config": "new"}
	updater := NewSharedOwnedUpdater(cm, "monitoring", base, nil)
	conflict := apierrors.NewConflict(schema.GroupResource{Resource: "configmaps"}, cm.Name, errors.New("concurrent write"))
	interrupted := interceptor.NewClient(base, interceptor.Funcs{
		Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			return conflict
		},
	})
	require.ErrorIs(t, updater.Reconcile(t.Context(), interrupted, scheme), conflict)

	c := interceptor.NewClient(base, interceptor.Funcs{Apply: fakeUnstructuredApply})
	require.NoError(t, updater.Reconcile(t.Context(), c, scheme))
	current := &corev1.ConfigMap{}
	require.NoError(t, base.Get(t.Context(), client.ObjectKeyFromObject(cm), current))
	require.Equal(t, cm.Data, current.Data)
	requireNoUpdateOwnership(t, current)
}

func TestOwnedApplyRejectsAdmissionChanges(t *testing.T) {
	for _, path := range []string{"shared", "network policy"} {
		for _, change := range []string{"omitted", "added"} {
			t.Run(path+"/"+change, func(t *testing.T) {
				scheme, owner, policy := networkPolicyTestObjects(t)
				base := networkPolicyTestClient(t, scheme)
				var updater Reconciler
				if path == "shared" {
					policy.OwnerReferences = sharedUpdaterOwners()
					updater = NewSharedOwnedUpdater(policy, "monitoring", base, nil)
				} else {
					updater = NewNetworkPolicyUpdater(policy, owner, base)
				}
				c := interceptor.NewClient(base, interceptor.Funcs{
					Apply: func(ctx context.Context, c client.WithWatch, config runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
						applied := decodeAppliedNetworkPolicy(t, config)
						if change == "omitted" {
							applied.OwnerReferences = nil
						} else {
							applied.OwnerReferences = append(applied.OwnerReferences, metav1.OwnerReference{APIVersion: "v1", Kind: "Namespace", Name: "foreign", UID: "foreign"})
						}
						response, err := json.Marshal(applied)
						require.NoError(t, err)
						return json.Unmarshal(response, config)
					},
				})
				require.ErrorContains(t, updater.Reconcile(t.Context(), c, scheme), "ownership conflict after apply")
			})
		}
	}
}

func TestSharedUpdaterRejectsOwnershipCollisions(t *testing.T) {
	for _, mutate := range []func(client.Object){
		func(o client.Object) { o.SetOwnerReferences(nil) },
		func(o client.Object) { o.GetOwnerReferences()[0].UID = "old-incarnation" },
		func(o client.Object) { o.GetOwnerReferences()[0].Name = "foreign" },
		func(o client.Object) { o.GetOwnerReferences()[0].Kind = "Secret" },
		func(o client.Object) { o.GetOwnerReferences()[0].APIVersion = "foreign/v1" },
		func(o client.Object) {
			o.SetOwnerReferences(append(o.GetOwnerReferences(), metav1.OwnerReference{APIVersion: "v1", Kind: "Secret", Name: "foreign", UID: "foreign"}))
		},
		func(o client.Object) {
			ref := o.GetOwnerReferences()[0]
			ref.UID, ref.Controller = "foreign", ptr.To(true)
			o.SetOwnerReferences(append(o.GetOwnerReferences(), ref))
		},
	} {
		scheme, base := sharedUpdaterTestClient(t)
		desired := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "frontend", Namespace: "operator", OwnerReferences: sharedUpdaterOwners()[:1]}}
		current := desired.DeepCopy()
		current.Labels = map[string]string{"app.kubernetes.io/managed-by": "observability-operator"}
		mutate(current)
		require.NoError(t, base.Create(t.Context(), current))
		c := interceptor.NewClient(base, interceptor.Funcs{
			Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
				t.Fatal("must not apply a colliding resource")
				return nil
			},
			Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
				t.Fatal("must not patch a colliding resource")
				return nil
			},
		})
		err := NewSharedOwnedUpdater(desired, "monitoring", base, nil).Reconcile(t.Context(), c, scheme)
		require.ErrorContains(t, err, "ownership conflict")
	}
}

func TestSharedUpdaterWriteGuards(t *testing.T) {
	for _, operation := range []string{"create race", "create admission", "patch ownership", "patch replacement", "patch admission", "apply ownership", "apply replacement", "apply deletion"} {
		t.Run(operation, func(t *testing.T) {
			scheme, base := sharedUpdaterTestClient(t)
			desired := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "frontend", Namespace: "operator", OwnerReferences: sharedUpdaterOwners()}, Data: map[string]string{"config": "new"}}
			if !strings.HasPrefix(operation, "create") {
				current := desired.DeepCopy()
				current.Data = map[string]string{"sentinel": "retained"}
				require.NoError(t, base.Create(t.Context(), current))
			}
			if strings.HasPrefix(operation, "patch") {
				desired.OwnerReferences = desired.OwnerReferences[1:]
			}
			c := interceptor.NewClient(base, interceptor.Funcs{
				Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
					t.Fatal("shared updater must read via the uncached reader")
					return nil
				},
				Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
					if operation == "create race" {
						foreign := desired.DeepCopy()
						foreign.OwnerReferences = nil
						require.NoError(t, c.Create(ctx, foreign))
					} else {
						obj.SetOwnerReferences(nil)
					}
					return c.Create(ctx, obj, opts...)
				},
				Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
					if operation == "patch admission" {
						require.NoError(t, c.Patch(ctx, obj, patch, opts...))
						obj.SetOwnerReferences(nil)
						return c.Update(ctx, obj)
					}
					mutateSharedUpdaterResource(t, c, operation)
					return c.Patch(ctx, obj, patch, opts...)
				},
				Apply: func(ctx context.Context, c client.WithWatch, config runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
					require.True(t, strings.HasPrefix(operation, "apply"), "must stop before applying: %s", operation)
					mutateSharedUpdaterResource(t, c, operation)
					return c.Apply(ctx, config, opts...)
				},
			})
			err := NewSharedOwnedUpdater(desired, "monitoring", base, nil).Reconcile(t.Context(), c, scheme)
			require.Error(t, err)
			current := &corev1.ConfigMap{}
			getErr := base.Get(t.Context(), client.ObjectKeyFromObject(desired), current)
			if operation == "apply deletion" {
				require.True(t, apierrors.IsNotFound(getErr), "%v", getErr)
				return
			}
			require.NoError(t, getErr)
			if strings.Contains(operation, "admission") || operation == "create race" {
				require.Empty(t, current.OwnerReferences)
				return
			}
			require.True(t, apierrors.IsConflict(err), "%v", err)
			require.Equal(t, "retained", current.Data["sentinel"])
		})
	}
}

func mutateSharedUpdaterResource(t *testing.T, c client.WithWatch, operation string) {
	t.Helper()
	current := &corev1.ConfigMap{}
	require.NoError(t, c.Get(t.Context(), client.ObjectKey{Name: "frontend", Namespace: "operator"}, current))
	if strings.Contains(operation, "ownership") {
		current.OwnerReferences[0].UID = "foreign"
		require.NoError(t, c.Update(t.Context(), current))
		return
	}
	require.NoError(t, c.Delete(t.Context(), current))
	if strings.Contains(operation, "replacement") {
		current.UID, current.ResourceVersion = "replacement", ""
		require.NoError(t, c.Create(t.Context(), current))
	}
}

func sharedUpdaterTestClient(t *testing.T) (*runtime.Scheme, client.WithWatch) {
	t.Helper()
	scheme := runtime.NewScheme()
	require.NoError(t, kubescheme.AddToScheme(scheme))
	require.NoError(t, osv1.AddToScheme(scheme))
	creates := 0
	c := fake.NewClientBuilder().WithScheme(scheme).WithGlobalResourceVersionCounter().WithInterceptorFuncs(interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, object client.Object, opts ...client.CreateOption) error {
			if object.GetUID() == "" {
				creates++
				object.SetUID(types.UID(fmt.Sprintf("created-%d", creates)))
			}
			return c.Create(ctx, object, opts...)
		},
		Apply: fakeUnstructuredApply,
	}).Build()
	return scheme, c
}

// The fake zeroes custom wrappers. Its unstructured adapter preserves the SSA
// response, which the REST client would decode back into config.
func fakeUnstructuredApply(ctx context.Context, c client.WithWatch, config runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
	raw, err := json.Marshal(config)
	if err != nil {
		return err
	}
	object := &unstructured.Unstructured{}
	if err := json.Unmarshal(raw, object); err != nil {
		return err
	}
	wire := client.ApplyConfigurationFromUnstructured(object)
	if err := c.Apply(ctx, wire, opts...); err != nil {
		return err
	}
	return decodeApplyResponse(wire, config)
}

func TestSharedUpdaterAPIErrors(t *testing.T) {
	for _, operation := range []string{"get", "create", "patch", "apply"} {
		t.Run(operation, func(t *testing.T) {
			scheme, base := sharedUpdaterTestClient(t)
			desired := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "frontend", Namespace: "operator", OwnerReferences: sharedUpdaterOwners()}}
			if operation != "create" {
				require.NoError(t, base.Create(t.Context(), desired.DeepCopy()))
			}
			if operation == "patch" {
				desired.OwnerReferences = desired.OwnerReferences[1:]
			}
			failure := apierrors.NewForbidden(schema.GroupResource{Resource: "configmaps"}, desired.Name, errors.New("denied"))
			funcs := interceptor.Funcs{}
			switch operation {
			case "get":
				funcs.Get = func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
					return failure
				}
			case "create":
				funcs.Create = func(context.Context, client.WithWatch, client.Object, ...client.CreateOption) error { return failure }
			case "patch":
				funcs.Patch = func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
					return failure
				}
			case "apply":
				funcs.Apply = func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
					return failure
				}
			}
			c := interceptor.NewClient(base, funcs)
			err := NewSharedOwnedUpdater(desired, "monitoring", c, nil).Reconcile(t.Context(), c, scheme)
			require.ErrorIs(t, err, failure)
			require.True(t, apierrors.IsForbidden(err))
		})
	}
}

func TestSharedUpdaterInvalidDesiredOwners(t *testing.T) {
	invalid := map[string]func(*corev1.ConfigMap){
		"missing owners":          func(o *corev1.ConfigMap) { o.OwnerReferences = nil },
		"missing UID":             func(o *corev1.ConfigMap) { o.OwnerReferences[0].UID = "" },
		"missing name":            func(o *corev1.ConfigMap) { o.OwnerReferences[0].Name = "" },
		"missing kind":            func(o *corev1.ConfigMap) { o.OwnerReferences[0].Kind = "" },
		"missing API version":     func(o *corev1.ConfigMap) { o.OwnerReferences[0].APIVersion = "" },
		"unparseable API version": func(o *corev1.ConfigMap) { o.OwnerReferences[0].APIVersion = "not/a/version" },
		"controller owner":        func(o *corev1.ConfigMap) { o.OwnerReferences[0].Controller = ptr.To(true) },
		"block owner deletion":    func(o *corev1.ConfigMap) { o.OwnerReferences[0].BlockOwnerDeletion = ptr.To(true) },
		"duplicate owner UID": func(o *corev1.ConfigMap) {
			o.OwnerReferences = append(o.OwnerReferences, o.OwnerReferences[0])
		},
	}
	for name, mutate := range invalid {
		t.Run(name, func(t *testing.T) {
			scheme, c := sharedUpdaterTestClient(t)
			desired := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "frontend", Namespace: "operator", OwnerReferences: sharedUpdaterOwners()}}
			mutate(desired)
			err := NewSharedOwnedUpdater(desired, "monitoring", c, nil).Reconcile(t.Context(), c, scheme)
			require.Error(t, err)
			require.True(t, apierrors.IsNotFound(c.Get(t.Context(), client.ObjectKeyFromObject(desired), &corev1.ConfigMap{})))
		})
	}
}

func TestSharedUpdater(t *testing.T) {
	configMap := func(labels map[string]string, data string) *corev1.ConfigMap {
		return &corev1.ConfigMap{
			TypeMeta:   metav1.TypeMeta{Kind: "ConfigMap", APIVersion: "v1"},
			ObjectMeta: metav1.ObjectMeta{Name: "shared", Namespace: "test", Labels: labels},
			Data:       map[string]string{"key": data},
		}
	}
	managed := map[string]string{util.ResourceLabel: util.OpName}

	for _, tt := range []struct {
		name string
		// existing is in the API server before reconcile.
		existing *corev1.ConfigMap
		// concurrent is created by someone else between the Get and the Create.
		concurrent  *corev1.ConfigMap
		wantApplied bool
		wantData    string
	}{
		// The created object is the desired object, so it is not applied again.
		{name: "missing resource is created", wantData: "desired"},
		{name: "managed resource is applied", existing: configMap(managed, "old"), wantApplied: true, wantData: "old"},
		{name: "user resource is preserved", existing: configMap(nil, "user"), wantData: "user"},
		{name: "resource managed by another tool is preserved", existing: configMap(map[string]string{util.ResourceLabel: "Helm"}, "helm"), wantData: "helm"},
		{name: "concurrently created user resource is preserved", concurrent: configMap(nil, "user"), wantData: "user"},
		{name: "concurrently created managed resource is applied", concurrent: configMap(managed, "other"), wantApplied: true, wantData: "other"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			applied := false
			appliedRV := ""
			builder := fake.NewClientBuilder().WithReturnManagedFields().WithInterceptorFuncs(interceptor.Funcs{
				Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
					if tt.concurrent != nil {
						if err := c.Create(ctx, tt.concurrent.DeepCopy()); err != nil {
							return err
						}
					}
					return c.Create(ctx, obj, opts...)
				},
				// The apply is recorded, not performed, so the live object keeps
				// the resource version the apply was conditioned on.
				Apply: func(_ context.Context, _ client.WithWatch, obj runtime.ApplyConfiguration, _ ...client.ApplyOption) error {
					applied = true
					data, err := json.Marshal(obj)
					if err != nil {
						return err
					}
					u := &unstructured.Unstructured{}
					if err := u.UnmarshalJSON(data); err != nil {
						return err
					}
					appliedRV = u.GetResourceVersion()
					return nil
				},
			})
			if tt.existing != nil {
				builder = builder.WithObjects(tt.existing)
			}
			c := builder.Build()

			err := NewSharedUpdater(configMap(nil, "desired"), c).Reconcile(ctx, c, c.Scheme())
			require.NoError(t, err)
			require.Equal(t, tt.wantApplied, applied)

			live := &corev1.ConfigMap{}
			require.NoError(t, c.Get(ctx, client.ObjectKey{Namespace: "test", Name: "shared"}, live))
			require.Equal(t, tt.wantData, live.Data["key"])
			if tt.wantApplied {
				// The apply fails if the object changed since its label was checked.
				require.NotEmpty(t, appliedRV)
				require.Equal(t, live.ResourceVersion, appliedRV)
			}
			requireNoUpdateOwnership(t, live)
		})
	}

	// A Create records ownership as an Update. If the conversion to Apply was
	// interrupted, for example by a conflict, the next reconcile completes it.
	t.Run("ownership recorded by an earlier create is converted", func(t *testing.T) {
		ctx := context.Background()
		c := fake.NewClientBuilder().WithReturnManagedFields().WithInterceptorFuncs(interceptor.Funcs{
			// The fake client cannot apply clientObjectApplyConfig; the apply is not under test.
			Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
				return nil
			},
		}).Build()
		require.NoError(t, c.Create(ctx, configMap(managed, "desired"), client.FieldOwner(fieldManager)))
		live := &corev1.ConfigMap{}
		require.NoError(t, c.Get(ctx, client.ObjectKey{Namespace: "test", Name: "shared"}, live))
		require.Equal(t, metav1.ManagedFieldsOperationUpdate, live.ManagedFields[0].Operation, "precondition")

		require.NoError(t, NewSharedUpdater(configMap(nil, "desired"), c).Reconcile(ctx, c, c.Scheme()))

		require.NoError(t, c.Get(ctx, client.ObjectKey{Namespace: "test", Name: "shared"}, live))
		requireNoUpdateOwnership(t, live)
		require.Len(t, live.ManagedFields, 1)
		require.Equal(t, fieldManager, live.ManagedFields[0].Manager)
		require.Equal(t, metav1.ManagedFieldsOperationApply, live.ManagedFields[0].Operation)
	})

	t.Run("conversion is conditional on the resource version", func(t *testing.T) {
		ctx := context.Background()
		c := fake.NewClientBuilder().WithReturnManagedFields().Build()
		require.NoError(t, c.Create(ctx, configMap(managed, "desired"), client.FieldOwner(fieldManager)))
		stale := &corev1.ConfigMap{}
		require.NoError(t, c.Get(ctx, client.ObjectKey{Namespace: "test", Name: "shared"}, stale))
		changed := stale.DeepCopy()
		changed.Data["key"] = "changed"
		require.NoError(t, c.Update(ctx, changed, client.FieldOwner("someone-else")))

		require.True(t, apierrors.IsConflict(upgradeManagedFields(ctx, c, stale)))
	})

	t.Run("resource deleted after a create conflict is retried", func(t *testing.T) {
		c := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{
			// Someone else created the resource, then deleted it before our re-read.
			Create: func(_ context.Context, _ client.WithWatch, obj client.Object, _ ...client.CreateOption) error {
				return apierrors.NewAlreadyExists(corev1.Resource("configmaps"), obj.GetName())
			},
		}).Build()
		err := NewSharedUpdater(configMap(nil, "desired"), c).Reconcile(context.Background(), c, c.Scheme())
		require.True(t, apierrors.IsConflict(err), "want conflict, got %v", err)
	})

	t.Run("read errors are returned", func(t *testing.T) {
		getErr := apierrors.NewServiceUnavailable("API unavailable")
		c := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{
			Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
				return getErr
			},
		}).Build()
		err := NewSharedUpdater(configMap(nil, "desired"), c).Reconcile(context.Background(), c, c.Scheme())
		require.ErrorIs(t, err, getErr)
	})
}

// requireNoUpdateOwnership checks that fieldManager owns no fields through an
// Update operation, which a later apply could not remove.
func requireNoUpdateOwnership(t *testing.T, obj client.Object) {
	t.Helper()
	for _, entry := range obj.GetManagedFields() {
		require.False(t, entry.Manager == fieldManager && entry.Operation == metav1.ManagedFieldsOperationUpdate,
			"%s owns fields through an Update: %+v", fieldManager, entry)
	}
}
