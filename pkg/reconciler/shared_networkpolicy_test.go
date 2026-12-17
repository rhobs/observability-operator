package reconciler

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func sharedPolicyTestOwners() []metav1.OwnerReference {
	return []metav1.OwnerReference{
		{APIVersion: "v1", Kind: "ConfigMap", Name: "owner", UID: "owner-uid"},
		{APIVersion: "v1", Kind: "ConfigMap", Name: "second", UID: "second-uid"},
	}
}

func TestSharedNetworkPolicyUpdater(t *testing.T) {
	for _, initial := range []string{"missing", "legacy", "shared", "remove owner", "add owner"} {
		for _, cacheMiss := range []bool{false, true} {
			t.Run(initial+map[bool]string{false: "", true: "/cache miss"}[cacheMiss], func(t *testing.T) {
				ctx := context.Background()
				scheme, owner, desired := networkPolicyTestObjects(t)
				base := networkPolicyTestClient(t, scheme)
				owners := sharedPolicyTestOwners()
				switch initial {
				case "legacy":
					require.NoError(t, NewNetworkPolicyUpdater(desired, owner, base).Reconcile(ctx, base, scheme))
				case "shared", "remove owner", "add owner":
					before := desired.DeepCopy()
					before.OwnerReferences = owners
					if initial == "add owner" {
						before.OwnerReferences = owners[:1]
					}
					require.NoError(t, NewSharedNetworkPolicyUpdater(before, base).Reconcile(ctx, base, scheme))
				}
				desired.OwnerReferences = owners
				if initial == "remove owner" {
					desired.OwnerReferences = owners[1:]
				}
				original := desired.DeepCopy()
				cached := base
				if cacheMiss {
					cached = networkPolicyCacheMissClient(base)
				}
				r := NewSharedNetworkPolicyUpdater(desired, base)
				require.NoError(t, r.Reconcile(ctx, cached, scheme))
				current := &networkingv1.NetworkPolicy{}
				require.NoError(t, base.Get(ctx, client.ObjectKeyFromObject(desired), current))
				require.Equal(t, desired.Spec, current.Spec)
				require.ElementsMatch(t, desired.OwnerReferences, current.OwnerReferences)
				require.Equal(t, "observability-operator", current.Labels["app.kubernetes.io/managed-by"])
				require.Nil(t, metav1.GetControllerOf(current))
				require.NoError(t, r.Reconcile(ctx, cached, scheme))
				require.Equal(t, original, desired)
			})
		}
	}
}

func TestSharedNetworkPolicyCollisions(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*networkingv1.NetworkPolicy)
	}{
		{"unowned spoofed labels", func(p *networkingv1.NetworkPolicy) {
			p.OwnerReferences = nil
			p.Labels = map[string]string{"app.kubernetes.io/managed-by": "observability-operator"}
		}},
		{"old UID", func(p *networkingv1.NetworkPolicy) { p.OwnerReferences[0].UID = "old-uid" }},
		{"foreign name", func(p *networkingv1.NetworkPolicy) { p.OwnerReferences[0].Name = "foreign" }},
		{"foreign kind", func(p *networkingv1.NetworkPolicy) { p.OwnerReferences[0].Kind = "Secret" }},
		{"foreign group", func(p *networkingv1.NetworkPolicy) { p.OwnerReferences[0].APIVersion = "foreign/v1" }},
		{"foreign co-owner", func(p *networkingv1.NetworkPolicy) {
			p.OwnerReferences = append(p.OwnerReferences, metav1.OwnerReference{APIVersion: "v1", Kind: "Secret", Name: "foreign", UID: "foreign"})
		}},
		{"foreign controller with shared owner", func(p *networkingv1.NetworkPolicy) {
			p.OwnerReferences = append(p.OwnerReferences, metav1.OwnerReference{APIVersion: "v1", Kind: "ConfigMap", Name: "foreign", UID: "foreign", Controller: ptr.To(true)})
		}},
	} {
		for _, cacheMiss := range []bool{false, true} {
			t.Run(tc.name+map[bool]string{false: "", true: "/cache miss"}[cacheMiss], func(t *testing.T) {
				scheme, _, desired := networkPolicyTestObjects(t)
				desired.OwnerReferences = sharedPolicyTestOwners()[:1]
				current := desired.DeepCopy()
				tc.mutate(current)
				base := networkPolicyTestClient(t, scheme, current)
				cached := base
				if cacheMiss {
					cached = networkPolicyCacheMissClient(base)
				}
				c := interceptor.NewClient(cached, interceptor.Funcs{
					Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
						t.Fatal("must not apply a colliding policy")
						return nil
					},
				})
				err := NewSharedNetworkPolicyUpdater(desired, base).Reconcile(context.Background(), c, scheme)
				require.ErrorContains(t, err, "ownership conflict")
			})
		}
	}
}

func TestSharedNetworkPolicyValidatesDesiredOwners(t *testing.T) {
	for _, mutate := range []func(*networkingv1.NetworkPolicy){
		func(p *networkingv1.NetworkPolicy) { p.OwnerReferences = nil },
		func(p *networkingv1.NetworkPolicy) { p.OwnerReferences[0].UID = "" },
		func(p *networkingv1.NetworkPolicy) { p.OwnerReferences[0].Name = "" },
		func(p *networkingv1.NetworkPolicy) { p.OwnerReferences[0].Kind = "" },
		func(p *networkingv1.NetworkPolicy) { p.OwnerReferences[0].APIVersion = "" },
		func(p *networkingv1.NetworkPolicy) { p.OwnerReferences[0].APIVersion = "not/a/version" },
		func(p *networkingv1.NetworkPolicy) { p.OwnerReferences[0].Controller = ptr.To(true) },
		func(p *networkingv1.NetworkPolicy) { p.OwnerReferences[0].BlockOwnerDeletion = ptr.To(true) },
		func(p *networkingv1.NetworkPolicy) {
			p.OwnerReferences = append(p.OwnerReferences, p.OwnerReferences[0])
		},
	} {
		scheme, _, desired := networkPolicyTestObjects(t)
		desired.OwnerReferences = sharedPolicyTestOwners()
		mutate(desired)
		base := networkPolicyTestClient(t, scheme)
		require.Error(t, NewSharedNetworkPolicyUpdater(desired, base).Reconcile(context.Background(), base, scheme))
		require.True(t, apierrors.IsNotFound(base.Get(context.Background(), client.ObjectKeyFromObject(desired), &networkingv1.NetworkPolicy{})))
	}
}

func TestSharedNetworkPolicyWriteGuards(t *testing.T) {
	for _, operation := range []string{"create race", "admission", "patch race", "patch admission"} {
		t.Run(operation, func(t *testing.T) {
			scheme, _, desired := networkPolicyTestObjects(t)
			desired.OwnerReferences = sharedPolicyTestOwners()
			base := networkPolicyTestClient(t, scheme)
			if operation == "patch race" || operation == "patch admission" {
				require.NoError(t, NewSharedNetworkPolicyUpdater(desired, base).Reconcile(t.Context(), base, scheme))
				desired.OwnerReferences = desired.OwnerReferences[1:]
			}
			c := interceptor.NewClient(base, interceptor.Funcs{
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
					current := &networkingv1.NetworkPolicy{}
					require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(desired), current))
					current.OwnerReferences[0].UID = "foreign"
					require.NoError(t, c.Update(ctx, current))
					return c.Patch(ctx, obj, patch, opts...)
				},
				Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
					t.Fatal("must stop before apply when ownership changes")
					return nil
				},
			})
			err := NewSharedNetworkPolicyUpdater(desired, base).Reconcile(t.Context(), c, scheme)
			if operation == "patch race" {
				require.True(t, apierrors.IsConflict(err), "%v", err)
			} else {
				require.ErrorContains(t, err, "ownership conflict")
			}
		})
	}
}

func TestSharedNetworkPolicyConcurrentChange(t *testing.T) {
	for _, replacement := range []bool{false, true} {
		scheme, _, desired := networkPolicyTestObjects(t)
		desired.OwnerReferences = sharedPolicyTestOwners()
		base := networkPolicyTestClient(t, scheme)
		require.NoError(t, NewSharedNetworkPolicyUpdater(desired, base).Reconcile(context.Background(), base, scheme))
		c := interceptor.NewClient(base, interceptor.Funcs{
			Apply: func(ctx context.Context, c client.WithWatch, config runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
				current := &networkingv1.NetworkPolicy{}
				require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(desired), current))
				if replacement {
					require.NoError(t, c.Delete(ctx, current))
					current.UID, current.ResourceVersion = "replacement", ""
					require.NoError(t, c.Create(ctx, current))
				} else {
					current.OwnerReferences[0].UID = "foreign"
					require.NoError(t, c.Update(ctx, current))
				}
				return c.Apply(ctx, config, opts...)
			},
		})
		err := NewSharedNetworkPolicyUpdater(desired, base).Reconcile(context.Background(), c, scheme)
		require.True(t, apierrors.IsConflict(err), "%v", err)
	}
}
