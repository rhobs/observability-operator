package e2e

import (
	"context"
	"testing"
	"time"

	v1 "github.com/rhobs/obo-prometheus-operator/pkg/apis/monitoring/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	eventsv1 "k8s.io/api/events/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rhobs/observability-operator/pkg/controllers/operatorconfig"
	"github.com/rhobs/observability-operator/test/e2e/framework"
)

var (
	prometheusStsName   = "prometheus-prometheus"
	alertmanagerStsName = "alertmanager-alertmanager"
	thanosRulerStsName  = "thanos-ruler-thanosruler"
	ownedResourceLabels = map[string]string{
		"app.kubernetes.io/managed-by": "observability-operator",
	}
)

type testCase struct {
	name     string
	scenario func(t *testing.T)
}

func TestPrometheusOperatorForNonOwnedResources(t *testing.T) {
	f.DumpOnFailure(t, f.DebugNamespaces(e2eTestNamespace))
	resources := []client.Object{
		newPrometheus(nil),
		newAlertmanager(nil),
		newThanosRuler(nil),
	}
	defer deleteResources(resources...)

	ts := []testCase{
		{
			name: "Operator should create Prometheus Operator CRDs",
			scenario: func(t *testing.T) {
				f.AssertResourceEventuallyExists("prometheuses.monitoring.rhobs", "", &apiextensionsv1.CustomResourceDefinition{})(t)
				f.AssertResourceEventuallyExists("alertmanagers.monitoring.rhobs", "", &apiextensionsv1.CustomResourceDefinition{})(t)
				f.AssertResourceEventuallyExists("thanosrulers.monitoring.rhobs", "", &apiextensionsv1.CustomResourceDefinition{})(t)
			},
		},
		{
			name:     "Create prometheus operator resources",
			scenario: createResources(resources...),
		},
		{
			name: "Operator should not reconcile resources which it does not own",
			scenario: func(t *testing.T) {
				t.Run("Prometheus never exists", func(t *testing.T) {
					f.AssertResourceNeverExists(prometheusStsName, e2eTestNamespace,
						&appsv1.StatefulSet{}, framework.WithTimeout(15*time.Second))(t)
				})
				t.Run("Alertmanager never exists", func(t *testing.T) {
					f.AssertResourceNeverExists(alertmanagerStsName, e2eTestNamespace,
						&appsv1.StatefulSet{}, framework.WithTimeout(15*time.Second))(t)
				})
				t.Run("Thanos Ruler never exists", func(t *testing.T) {
					f.AssertResourceNeverExists(thanosRulerStsName, e2eTestNamespace,
						&appsv1.StatefulSet{}, framework.WithTimeout(15*time.Second))(t)
				})
			},
		},
	}

	for _, tc := range ts {
		t.Run(tc.name, tc.scenario)
	}
}

func TestPrometheusOperatorForOwnedResources(t *testing.T) {
	f.DumpOnFailure(t, f.DebugNamespaces(e2eTestNamespace))
	resources := []client.Object{
		newPrometheus(ownedResourceLabels),
		newAlertmanager(ownedResourceLabels),
		newThanosRuler(ownedResourceLabels),
	}
	defer deleteResources(resources...)

	ts := []testCase{
		{
			name:     "Create prometheus operator resources",
			scenario: createResources(resources...),
		},
		{
			name: "Operator should reconcile resources which it does owns",
			scenario: func(t *testing.T) {
				t.Run("Prometheus eventually exists", func(t *testing.T) {
					t.Parallel()
					f.AssertResourceEventuallyExists(prometheusStsName, e2eTestNamespace, &appsv1.StatefulSet{})(t)
				})
				t.Run("Alertmanager eventually exists", func(t *testing.T) {
					t.Parallel()
					f.AssertResourceEventuallyExists(alertmanagerStsName, e2eTestNamespace, &appsv1.StatefulSet{})(t)
				})
				t.Run("Thanos Ruler eventually exists", func(t *testing.T) {
					t.Parallel()
					f.AssertResourceEventuallyExists(thanosRulerStsName, e2eTestNamespace, &appsv1.StatefulSet{})(t)
				})
			},
		},
	}

	for _, tc := range ts {
		t.Run(tc.name, tc.scenario)
	}
}

// TestPrometheusOperatorEnvVarsConfigMap checks that the operator maintains
// the ConfigMap holding the environment variables of the prometheus-operator
// deployment, and that it tracks the admin-provided ConfigMap.
func TestPrometheusOperatorEnvVarsConfigMap(t *testing.T) {
	f.DumpOnFailure(t, f.DebugNamespaces(f.OperatorNamespace))
	ctx := context.Background()

	assertEnvVars := func(t *testing.T, resourceNamespaces, workloadResourceNamespaces string) {
		t.Helper()
		err := wait.PollUntilContextTimeout(ctx, 5*time.Second, framework.DefaultTestTimeout, true, func(ctx context.Context) (bool, error) {
			cm := &corev1.ConfigMap{}
			key := types.NamespacedName{Name: operatorconfig.EnvVarsConfigMapName, Namespace: f.OperatorNamespace}
			if err := f.K8sClient.Get(ctx, key, cm); err != nil {
				return false, client.IgnoreNotFound(err)
			}
			// Both keys must always be present so that the $(VAR) references
			// in the deployment arguments resolve.
			resource, ok := cm.Data[operatorconfig.ResourceNamespacesKey]
			if !ok {
				return false, nil
			}
			workload, ok := cm.Data[operatorconfig.WorkloadResourceNamespacesKey]
			if !ok {
				return false, nil
			}
			return resource == resourceNamespaces && workload == workloadResourceNamespaces, nil
		})
		if err != nil {
			t.Fatalf("waiting for %s to hold %q/%q: %v",
				operatorconfig.EnvVarsConfigMapName, resourceNamespaces, workloadResourceNamespaces, err)
		}
	}

	t.Run("ConfigMap exists with empty values by default", func(t *testing.T) {
		assertEnvVars(t, "", "")
	})

	adminKey := types.NamespacedName{Name: operatorconfig.AdminConfigMapName, Namespace: f.OperatorNamespace}

	// setAdminData creates or updates the admin ConfigMap. It reads the live
	// object first so that consecutive updates don't conflict.
	setAdminData := func(t *testing.T, data map[string]string) {
		t.Helper()
		admin := &corev1.ConfigMap{
			TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "ConfigMap"},
			ObjectMeta: metav1.ObjectMeta{
				Name:      adminKey.Name,
				Namespace: adminKey.Namespace,
			},
			Data: data,
		}
		err := f.K8sClient.Get(ctx, adminKey, &corev1.ConfigMap{})
		if apierrors.IsNotFound(err) {
			if err := f.K8sClient.Create(ctx, admin); err != nil {
				t.Fatal(err)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := f.K8sClient.Update(ctx, admin); err != nil {
			t.Fatal(err)
		}
	}

	f.CleanUp(t, func() {
		f.K8sClient.Delete(ctx, &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: adminKey.Name, Namespace: adminKey.Namespace},
		})
	})

	// invalidConfigEvents returns how many times an InvalidConfiguration event
	// has been recorded on the admin ConfigMap, by event UID, along with the
	// note of each event.
	//
	// Events outlive the test, so a previous run against the same cluster
	// leaves some behind and their mere presence proves nothing. Comparing
	// counts taken before and after the faulty update identifies the new ones
	// without relying on timestamps, which would be subject to a clock skew
	// between the test and the cluster. Counting matters because an event
	// repeated within the aggregation window updates the series of the
	// existing event instead of recording a new one.
	invalidConfigEvents := func(ctx context.Context) (map[types.UID]int32, map[types.UID]string, error) {
		list := &eventsv1.EventList{}
		if err := f.K8sClient.List(ctx, list, client.InNamespace(f.OperatorNamespace)); err != nil {
			return nil, nil, err
		}

		counts := map[types.UID]int32{}
		notes := map[types.UID]string{}
		for _, evt := range list.Items {
			if evt.Reason != operatorconfig.InvalidConfigurationReason ||
				evt.Regarding.Kind != "ConfigMap" ||
				evt.Regarding.Name != adminKey.Name {
				continue
			}
			count := int32(1)
			if evt.Series != nil {
				count = evt.Series.Count
			}
			counts[evt.UID] = count
			notes[evt.UID] = evt.Note
		}
		return counts, notes, nil
	}

	t.Run("admin values are propagated", func(t *testing.T) {
		setAdminData(t, map[string]string{
			operatorconfig.ResourceNamespacesKey:         "ns-a,ns-b",
			operatorconfig.WorkloadResourceNamespacesKey: "ns-a",
		})
		assertEnvVars(t, "ns-a,ns-b", "ns-a")
	})

	t.Run("whitespace around items is trimmed", func(t *testing.T) {
		setAdminData(t, map[string]string{
			operatorconfig.ResourceNamespacesKey:         "ns-a, ns-b\n",
			operatorconfig.WorkloadResourceNamespacesKey: " ns-a ",
		})
		assertEnvVars(t, "ns-a,ns-b", "ns-a")
	})

	t.Run("invalid values are rejected and the previous ones kept", func(t *testing.T) {
		before, _, err := invalidConfigEvents(ctx)
		if err != nil {
			t.Fatal(err)
		}

		setAdminData(t, map[string]string{
			// A trailing comma would widen the scope to all namespaces.
			operatorconfig.ResourceNamespacesKey:         "ns-a,",
			operatorconfig.WorkloadResourceNamespacesKey: "Not A Namespace",
		})

		// The admin is told why through an event on their ConfigMap. Waiting
		// for it is also what makes the assertion below meaningful: it proves
		// that the operator has processed the faulty ConfigMap, so the values
		// can't still be the expected ones merely because the operator hasn't
		// caught up yet.
		var note string
		err = wait.PollUntilContextTimeout(ctx, 2*time.Second, framework.DefaultTestTimeout, true, func(ctx context.Context) (bool, error) {
			after, notes, err := invalidConfigEvents(ctx)
			if err != nil {
				return false, err
			}
			for uid, count := range after {
				// A new event has no entry in before, hence a count of 0.
				if count > before[uid] {
					note = notes[uid]
					return true, nil
				}
			}
			return false, nil
		})
		if err != nil {
			t.Fatalf("waiting for a %s event on the %s configmap: %v",
				operatorconfig.InvalidConfigurationReason, adminKey.Name, err)
		}
		t.Logf("event: %s", note)

		// The generated ConfigMap still holds the last valid values. Read it
		// once rather than polling: polling would return as soon as the
		// values match, which they already do.
		rendered := &corev1.ConfigMap{}
		key := types.NamespacedName{Name: operatorconfig.EnvVarsConfigMapName, Namespace: f.OperatorNamespace}
		if err := f.K8sClient.Get(ctx, key, rendered); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{
			operatorconfig.ResourceNamespacesKey:         "ns-a,ns-b",
			operatorconfig.WorkloadResourceNamespacesKey: "ns-a",
		}
		for k, v := range want {
			if got := rendered.Data[k]; got != v {
				t.Errorf("%s: got %q, want %q", k, got, v)
			}
		}

		// Restore a valid configuration for the subsequent subtests.
		setAdminData(t, want)
		assertEnvVars(t, "ns-a,ns-b", "ns-a")
	})

	t.Run("removed keys fall back to empty values", func(t *testing.T) {
		setAdminData(t, map[string]string{operatorconfig.ResourceNamespacesKey: "ns-a"})
		assertEnvVars(t, "ns-a", "")
	})

	t.Run("deleting the admin ConfigMap restores empty values", func(t *testing.T) {
		admin := &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: adminKey.Name, Namespace: adminKey.Namespace},
		}
		if err := f.K8sClient.Delete(ctx, admin); err != nil {
			t.Fatal(err)
		}
		assertEnvVars(t, "", "")
	})
}

func newPrometheus(labels map[string]string) *v1.Prometheus {
	return &v1.Prometheus{
		TypeMeta: metav1.TypeMeta{
			APIVersion: v1.SchemeGroupVersion.String(),
			Kind:       "Prometheus",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "prometheus",
			Namespace: e2eTestNamespace,
			Labels:    labels,
		},
	}
}

func newAlertmanager(labels map[string]string) *v1.Alertmanager {
	return &v1.Alertmanager{
		TypeMeta: metav1.TypeMeta{
			APIVersion: v1.SchemeGroupVersion.String(),
			Kind:       "Prometheus",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "alertmanager",
			Namespace: e2eTestNamespace,
			Labels:    labels,
		},
	}
}

func newThanosRuler(labels map[string]string) *v1.ThanosRuler {
	return &v1.ThanosRuler{
		TypeMeta: metav1.TypeMeta{
			APIVersion: v1.SchemeGroupVersion.String(),
			Kind:       "Prometheus",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "thanosruler",
			Namespace: e2eTestNamespace,
			Labels:    labels,
		},
		Spec: v1.ThanosRulerSpec{
			QueryEndpoints: []string{"127.0.0.1"},
		},
	}
}

func createResources(resource ...client.Object) func(t *testing.T) {
	return func(t *testing.T) {
		for _, resource := range resource {
			if err := f.K8sClient.Create(context.Background(), resource); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func deleteResources(resource ...client.Object) {
	for _, resource := range resource {
		f.K8sClient.Delete(context.Background(), resource)
	}
}
