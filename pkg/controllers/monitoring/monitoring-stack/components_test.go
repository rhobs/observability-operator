package monitoringstack

import (
	"strings"
	"testing"

	monv1 "github.com/rhobs/obo-prometheus-operator/pkg/apis/monitoring/v1"
	v1 "github.com/rhobs/obo-prometheus-operator/pkg/apis/monitoring/v1"
	"gotest.tools/v3/assert"
	"gotest.tools/v3/golden"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"

	stack "github.com/rhobs/observability-operator/pkg/apis/monitoring/v1alpha1"
	"github.com/rhobs/observability-operator/pkg/controllers/util"
)

func TestPodLabelsAreValidForLongNames(t *testing.T) {
	msName := strings.Repeat("m", 100)
	labels := podLabels("prometheus", msName)
	assert.Equal(t, util.LabelValue(msName), labels[util.PartOfLabel])
	for key, value := range labels {
		assert.Assert(t, len(validation.IsValidLabelValue(value)) == 0, "label %s=%s", key, value)
	}
}

func TestStorageSpec(t *testing.T) {
	validPVCSpec := &corev1.PersistentVolumeClaimSpec{
		AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
		Resources: corev1.VolumeResourceRequirements{
			Requests: corev1.ResourceList{
				corev1.ResourceStorage: resource.MustParse("200Mi"),
			},
		},
	}

	tt := []struct {
		pvc      *corev1.PersistentVolumeClaimSpec
		expected *monv1.StorageSpec
	}{
		{pvc: nil, expected: nil},
		{pvc: &corev1.PersistentVolumeClaimSpec{}, expected: nil},
		{
			pvc: validPVCSpec,
			expected: &monv1.StorageSpec{
				VolumeClaimTemplate: v1.EmbeddedPersistentVolumeClaim{
					Spec: *validPVCSpec,
				},
			},
		},
	}

	for _, tc := range tt {
		actual := storageForPVC(tc.pvc)
		assert.DeepEqual(t, tc.expected, actual)
	}
}

func TestNewAlertmanagerSetsResources(t *testing.T) {
	amResources := corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("50m"),
			corev1.ResourceMemory: resource.MustParse("128Mi"),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("250m"),
			corev1.ResourceMemory: resource.MustParse("256Mi"),
		},
	}
	ms := &stack.MonitoringStack{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test",
			Namespace: "ns",
		},
		Spec: stack.MonitoringStackSpec{
			AlertmanagerConfig: stack.AlertmanagerConfig{
				Resources: amResources,
			},
		},
	}

	am := newAlertmanager(ms, "test-alertmanager", AlertmanagerConfiguration{})
	assert.DeepEqual(t, amResources, am.Spec.Resources)
}

func TestNewPrometheusSetsThanosSidecarResources(t *testing.T) {
	promResources := corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("100m"),
			corev1.ResourceMemory: resource.MustParse("256Mi"),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("500m"),
			corev1.ResourceMemory: resource.MustParse("512Mi"),
		},
	}
	thanosResources := corev1.ResourceRequirements{
		Requests: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("50m"),
			corev1.ResourceMemory: resource.MustParse("128Mi"),
		},
		Limits: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("250m"),
			corev1.ResourceMemory: resource.MustParse("256Mi"),
		},
	}
	ms := &stack.MonitoringStack{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test",
			Namespace: "ns",
		},
		Spec: stack.MonitoringStackSpec{
			Resources: promResources,
			PrometheusConfig: &stack.PrometheusConfig{
				ThanosResources: thanosResources,
			},
			AlertmanagerConfig: stack.AlertmanagerConfig{Disabled: true},
		},
	}

	prom := newPrometheus(ms, "test-prometheus", "test-scrape",
		ThanosConfiguration{Image: "thanos:latest"},
		PrometheusConfiguration{})

	assert.DeepEqual(t, thanosResources, prom.Spec.Thanos.Resources)
	assert.DeepEqual(t, promResources, prom.Spec.Resources)
}

func TestClusterScopedRBACName(t *testing.T) {
	tt := []struct {
		name      string
		namespace string
		stackName string
		component string
		want      string
	}{
		{
			name:      "includes namespace",
			namespace: "monitoring-test-a",
			stackName: "duplicate-stack",
			component: "prometheus",
			want:      "monitoring-test-a-duplicate-stack-prometheus",
		},
		{
			name:      "different namespaces are unique",
			namespace: "monitoring-test-b",
			stackName: "duplicate-stack",
			component: "alertmanager",
			want:      "monitoring-test-b-duplicate-stack-alertmanager",
		},
		{
			name:      "truncates long names",
			namespace: strings.Repeat("n", 40),
			stackName: strings.Repeat("s", 40),
			component: "prometheus",
			want:      "", // checked separately for length + stability
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			got := ClusterScopedRBACName(tc.namespace, tc.stackName, tc.component)
			assert.Assert(t, len(got) <= 63, "name %q exceeds 63 chars", got)
			if tc.want != "" {
				assert.Equal(t, tc.want, got)
				return
			}
			// Truncated names must be stable for the same inputs.
			assert.Equal(t, got, ClusterScopedRBACName(tc.namespace, tc.stackName, tc.component))
			other := ClusterScopedRBACName(tc.namespace+"x", tc.stackName, tc.component)
			assert.Assert(t, got != other, "expected distinct truncated names")
		})
	}
}

func TestClusterScopedRBACNamesDifferAcrossNamespaces(t *testing.T) {
	a := &stack.MonitoringStack{
		ObjectMeta: metav1.ObjectMeta{Name: "duplicate-stack", Namespace: "ns-a"},
		Spec:       stack.MonitoringStackSpec{PrometheusConfig: &stack.PrometheusConfig{}},
	}
	b := &stack.MonitoringStack{
		ObjectMeta: metav1.ObjectMeta{Name: "duplicate-stack", Namespace: "ns-b"},
		Spec:       stack.MonitoringStackSpec{PrometheusConfig: &stack.PrometheusConfig{}},
	}

	namesA := []string{
		ClusterScopedRBACName(a.Namespace, a.Name, prometheusComponent),
		ClusterScopedRBACName(a.Namespace, a.Name, alertmanagerComponent),
	}
	namesB := []string{
		ClusterScopedRBACName(b.Namespace, b.Name, prometheusComponent),
		ClusterScopedRBACName(b.Namespace, b.Name, alertmanagerComponent),
	}
	for _, nameA := range namesA {
		for _, nameB := range namesB {
			assert.Assert(t, nameA != nameB, "ClusterRole names collide: %q", nameA)
		}
	}

	crbA := newClusterRoleBinding(a, serviceAccountName(a.Name, prometheusComponent), namesA[0])
	crbB := newClusterRoleBinding(b, serviceAccountName(b.Name, prometheusComponent), namesB[0])
	assert.Assert(t, crbA.Name != crbB.Name, "ClusterRoleBindings must be unique per namespace")
	assert.Equal(t, a.Name+"-prometheus", crbA.Subjects[0].Name)
	assert.Equal(t, namesA[0], crbA.RoleRef.Name)

	rb := newRoleBindingForClusterRole(a, serviceAccountName(a.Name, prometheusComponent), namesA[0])
	assert.Equal(t, a.Name+"-prometheus", rb.Name)
	assert.Equal(t, namesA[0], rb.RoleRef.Name)
	assert.Equal(t, "ClusterRole", rb.RoleRef.Kind)
	assert.Equal(t, rbacv1.SchemeGroupVersion.Group, rb.RoleRef.APIGroup)
}

func TestNewAdditionalScrapeConfigsSecret(t *testing.T) {
	for _, tc := range []struct {
		name       string
		spec       stack.MonitoringStackSpec
		goldenFile string
	}{
		{
			name: "no-tls",
			spec: stack.MonitoringStackSpec{
				PrometheusConfig:   &stack.PrometheusConfig{},
				AlertmanagerConfig: stack.AlertmanagerConfig{},
			},
			goldenFile: "no-tls",
		},
		{
			name: "with-tls",
			spec: stack.MonitoringStackSpec{
				PrometheusConfig: &stack.PrometheusConfig{
					WebTLSConfig: &stack.WebTLSConfig{
						PrivateKey: stack.SecretKeySelector{
							Name: "prometheus-tls",
							Key:  "key.pem",
						},
						Certificate: stack.SecretKeySelector{
							Name: "prometheus-tls",
							Key:  "cert.pem",
						},
						CertificateAuthority: stack.SecretKeySelector{
							Name: "prometheus-tls",
							Key:  "ca.pem",
						},
					},
				},
				AlertmanagerConfig: stack.AlertmanagerConfig{
					WebTLSConfig: &stack.WebTLSConfig{
						PrivateKey: stack.SecretKeySelector{
							Name: "alertmanager-tls",
							Key:  "key.pem",
						},
						Certificate: stack.SecretKeySelector{
							Name: "alertmanager-tls",
							Key:  "cert.pem",
						},
						CertificateAuthority: stack.SecretKeySelector{
							Name: "alertmanager-tls",
							Key:  "ca.pem",
						},
					},
				},
			},
			goldenFile: "tls",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ms := stack.MonitoringStack{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "ms-" + tc.name,
					Namespace: "ns-" + tc.name,
				},
				Spec: tc.spec,
			}
			s := newAdditionalScrapeConfigsSecret(&ms, tc.name)
			assert.Equal(t, s.Name, tc.name)
			golden.Assert(t, s.StringData[AdditionalScrapeConfigsSelfScrapeKey], tc.goldenFile)
		})
	}
}
