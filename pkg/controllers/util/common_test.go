package util

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
)

func TestLabelValue(t *testing.T) {
	for _, tt := range []struct {
		name  string
		value string
	}{
		{name: "short", value: "test"},
		{name: "at limit", value: strings.Repeat("a", 63)},
		{name: "over limit", value: strings.Repeat("a", 64)},
		{name: "maximum object name", value: strings.Repeat("a", 253)},
		{name: "separator at truncation point", value: strings.Repeat("a", 53) + "-." + strings.Repeat("b", 20)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := LabelValue(tt.value)
			require.Empty(t, validation.IsValidLabelValue(got))
			if len(tt.value) <= 63 {
				require.Equal(t, tt.value, got)
			} else {
				require.Len(t, got, 63)
				require.True(t, strings.HasPrefix(got, tt.value[:54]+"-"))
			}
		})
	}

	// Long names that share a truncated prefix still get distinct values.
	prefix := strings.Repeat("a", 60)
	require.NotEqual(t, LabelValue(prefix+"-first"), LabelValue(prefix+"-second"))
}

func TestCommonLabelsAreValidForLongNames(t *testing.T) {
	longName := strings.Repeat("n", 63) + "-" + strings.Repeat("i", 63) + "-logging-collector"
	for _, tt := range []struct {
		name   string
		labels func(*corev1.ServiceAccount) map[string]string
	}{
		{name: "common", labels: func(obj *corev1.ServiceAccount) map[string]string {
			return AddCommonLabels(obj, longName).GetLabels()
		}},
		{name: "managed", labels: func(obj *corev1.ServiceAccount) map[string]string {
			return AddManagedLabels(obj).GetLabels()
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			labels := tt.labels(&corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: longName}})
			require.Equal(t, OpName, labels[ResourceLabel])
			require.Equal(t, LabelValue(longName), labels[NameLabel])
			for key, value := range labels {
				require.Empty(t, validation.IsValidLabelValue(value), "label %s", key)
			}
		})
	}
}

func TestCommonLabelsKeepExistingValues(t *testing.T) {
	obj := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{
		Name:   "test",
		Labels: map[string]string{NameLabel: "custom"},
	}}
	labels := AddCommonLabels(obj, "owner").GetLabels()
	require.Equal(t, "custom", labels[NameLabel])
	require.Equal(t, "owner", labels[PartOfLabel])
}

func TestResourceName(t *testing.T) {
	for _, tt := range []struct {
		name  string
		value string
	}{
		{name: "short", value: "test"},
		{name: "at limit", value: strings.Repeat("a", 253)},
		{name: "over limit", value: strings.Repeat("a", 254)},
		{name: "separator at truncation point", value: strings.Repeat("a", 242) + ".-" + strings.Repeat("b", 20)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := ResourceName(tt.value)
			require.Empty(t, validation.IsDNS1123Subdomain(got))
			if len(tt.value) <= 253 {
				require.Equal(t, tt.value, got)
			} else {
				require.LessOrEqual(t, len(got), 253)
			}
		})
	}

	// Long names that share a truncated prefix still get distinct values.
	prefix := strings.Repeat("a", 250)
	require.NotEqual(t, ResourceName(prefix+"-first"), ResourceName(prefix+"-second"))
}
