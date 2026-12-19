package uiplugin

import (
	"fmt"
	"maps"
	"testing"

	"gotest.tools/v3/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

func placementPlugin(name string, selectors map[string]string, tolerations ...corev1.Toleration) *uiv1alpha1.UIPlugin {
	return &uiv1alpha1.UIPlugin{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: uiv1alpha1.UIPluginSpec{Deployment: &uiv1alpha1.DeploymentConfig{
			NodeSelector: selectors,
			Tolerations:  tolerations,
		}},
	}
}

type mergeCase struct {
	name      string
	plugins   []*uiv1alpha1.UIPlugin
	want      *uiv1alpha1.DeploymentConfig
	conflicts []placementConflict
}

// mergeCases returns one case per subset of the four supported signal types, in
// which every contributing CR states a distinct selector key.
func mergeCases() []mergeCase {
	names := []string{"monitoring", "logging", "distributed-tracing", "troubleshooting-panel"}
	cases := make([]mergeCase, 0, 1<<len(names))
	for mask := 0; mask < 1<<len(names); mask++ {
		var plugins []*uiv1alpha1.UIPlugin
		want := &uiv1alpha1.DeploymentConfig{}
		for i, name := range names {
			if mask&(1<<i) == 0 {
				continue
			}
			plugins = append(plugins, placementPlugin(name, map[string]string{name: "enabled"}))
			if want.NodeSelector == nil {
				want.NodeSelector = map[string]string{}
			}
			want.NodeSelector[name] = "enabled"
		}
		cases = append(cases, mergeCase{
			name:    fmt.Sprintf("presence-%04b", mask),
			plugins: plugins,
			want:    want,
		})
	}
	return cases
}

func TestMergeSharedPlacementPresenceCombinations(t *testing.T) {
	runMergeCases(t, mergeCases())
}

func TestMergeSharedPlacement(t *testing.T) {
	dedicated := corev1.Toleration{Key: "dedicated", Operator: corev1.TolerationOpExists}
	draining := corev1.Toleration{Key: "draining", Effect: corev1.TaintEffectNoExecute, TolerationSeconds: ptr.To[int64](30)}
	tt := []mergeCase{
		{
			name: "omitted placement does not impose defaults",
			plugins: []*uiv1alpha1.UIPlugin{nil, {}, placementPlugin("logging", nil),
				placementPlugin("monitoring", map[string]string{"zone": "east"})},
			want: &uiv1alpha1.DeploymentConfig{NodeSelector: map[string]string{"zone": "east"}},
		},
		{
			name: "matching selectors and exact tolerations are deduplicated",
			plugins: []*uiv1alpha1.UIPlugin{
				placementPlugin("monitoring", map[string]string{"zone": "east"}, dedicated, draining),
				placementPlugin("logging", map[string]string{"zone": "east"}, dedicated, draining),
			},
			want: &uiv1alpha1.DeploymentConfig{
				NodeSelector: map[string]string{"zone": "east"},
				Tolerations:  []corev1.Toleration{dedicated, draining},
			},
		},
		{
			name: "toleration durations are distinct including absent and zero",
			plugins: []*uiv1alpha1.UIPlugin{placementPlugin("logging", nil,
				corev1.Toleration{Key: "a", TolerationSeconds: ptr.To[int64](0)},
				corev1.Toleration{Key: "a", TolerationSeconds: nil})},
			want: &uiv1alpha1.DeploymentConfig{Tolerations: []corev1.Toleration{
				{Key: "a"}, {Key: "a", TolerationSeconds: ptr.To[int64](0)},
			}},
		},
		{
			name: "all participants in all conflicting keys are reported",
			plugins: []*uiv1alpha1.UIPlugin{
				placementPlugin("monitoring", map[string]string{"zone": "east", "pool": "a"}),
				placementPlugin("logging", map[string]string{"zone": "west", "pool": "b"}),
				placementPlugin("troubleshooting-panel", map[string]string{"zone": "east"}),
				placementPlugin("distributed-tracing", map[string]string{"unrelated": "value"}),
			},
			conflicts: []placementConflict{
				{Key: "pool", Contributors: []placementContributor{
					{Name: "logging", Value: "b"},
					{Name: "monitoring", Value: "a"},
				}},
				{Key: "zone", Contributors: []placementContributor{
					{Name: "logging", Value: "west"},
					{Name: "monitoring", Value: "east"},
					{Name: "troubleshooting-panel", Value: "east"},
				}},
			},
		},
		{
			name: "three distinct values on one key are all reported",
			plugins: []*uiv1alpha1.UIPlugin{
				placementPlugin("monitoring", map[string]string{"zone": "east"}),
				placementPlugin("logging", map[string]string{"zone": "west"}),
				placementPlugin("troubleshooting-panel", map[string]string{"zone": "north"}),
			},
			conflicts: []placementConflict{
				{Key: "zone", Contributors: []placementContributor{
					{Name: "logging", Value: "west"},
					{Name: "monitoring", Value: "east"},
					{Name: "troubleshooting-panel", Value: "north"},
				}},
			},
		},
		{
			name: "agreeing keys do not conflict with a conflicting key",
			plugins: []*uiv1alpha1.UIPlugin{
				placementPlugin("monitoring", map[string]string{"zone": "east", "pool": "a"}),
				placementPlugin("logging", map[string]string{"zone": "west", "pool": "a"}),
			},
			conflicts: []placementConflict{
				{Key: "zone", Contributors: []placementContributor{
					{Name: "logging", Value: "west"},
					{Name: "monitoring", Value: "east"},
				}},
			},
		},
	}
	runMergeCases(t, tt)
}

func runMergeCases(t *testing.T, tt []mergeCase) {
	t.Helper()
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			defaults := maps.Clone(defaultNodeSelector)

			before := deepCopyPlugins(tc.plugins)
			got, conflicts := mergeSharedPlacement(tc.plugins)
			assert.DeepEqual(t, got, tc.want)
			assert.DeepEqual(t, conflicts, tc.conflicts)
			assert.DeepEqual(t, tc.plugins, before)

			reversed := make([]*uiv1alpha1.UIPlugin, len(tc.plugins))
			for i, plugin := range tc.plugins {
				reversed[len(tc.plugins)-1-i] = plugin
			}
			again, againConflicts := mergeSharedPlacement(reversed)
			assert.DeepEqual(t, again, got)
			assert.DeepEqual(t, againConflicts, conflicts)

			if got != nil {
				for key := range got.NodeSelector {
					got.NodeSelector[key] = "changed"
				}
				for i := range got.Tolerations {
					if got.Tolerations[i].TolerationSeconds != nil {
						*got.Tolerations[i].TolerationSeconds = 999
					}
				}
				assert.DeepEqual(t, tc.plugins, before)
			}
			assert.DeepEqual(t, defaultNodeSelector, defaults)
		})
	}
}

func deepCopyPlugins(plugins []*uiv1alpha1.UIPlugin) []*uiv1alpha1.UIPlugin {
	if plugins == nil {
		return nil
	}
	copies := make([]*uiv1alpha1.UIPlugin, len(plugins))
	for i, plugin := range plugins {
		if plugin != nil {
			copies[i] = plugin.DeepCopy()
		}
	}
	return copies
}

func TestPlacementConflictError(t *testing.T) {
	_, conflicts := mergeSharedPlacement([]*uiv1alpha1.UIPlugin{
		placementPlugin("logging", map[string]string{"zone": "west"}),
		placementPlugin("monitoring", map[string]string{"zone": "east"}),
	})
	assert.Equal(t, len(conflicts), 1)
	assert.Equal(t,
		conflicts[0].Error(),
		`conflicting nodeSelector key "zone": logging=west, monitoring=east`)
}
