package uiplugin

import (
	"fmt"
	"testing"

	"golang.org/x/mod/semver"
	"gotest.tools/v3/assert"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

// Ensure that all versions parse correctly.
func TestCompatibilityMatrixVersions(t *testing.T) {
	for _, v := range compatibilityMatrix {
		t.Run(string(v.PluginType), func(t *testing.T) {
			// MinClusterVersion is always required.
			assert.Assert(t, v.MinClusterVersion != "")
			assert.Equal(t, semver.IsValid(v.MinClusterVersion), true)

			if v.MaxClusterVersion != "" {
				assert.Equal(t, semver.IsValid(v.MaxClusterVersion), true)
			}

			if v.MinClusterVersion != "" && v.MaxClusterVersion != "" {
				assert.Equal(t, semver.Compare(v.MinClusterVersion, v.MaxClusterVersion), -1)
			}
		})
	}
}

// Ensure that there's only one empty max version per plugin.
func TestCompatibilityMatrixMaxVersions(t *testing.T) {
	cm := map[uiv1alpha1.UIPluginType]struct{}{}
	for _, v := range compatibilityMatrix {
		if v.MaxClusterVersion != "" {
			continue
		}

		_, found := cm[v.PluginType]
		assert.Assert(t, !found, string(v.PluginType))
		cm[v.PluginType] = struct{}{}
	}
}

var sharedSignalTypes = []uiv1alpha1.UIPluginType{
	uiv1alpha1.TypeMonitoring, uiv1alpha1.TypeLogging,
	uiv1alpha1.TypeDistributedTracing, uiv1alpha1.TypeTroubleshootingPanel,
}

// Every GA signal serves from the shared frontend.
func TestCompatibilityMatrixSharedDeployment(t *testing.T) {
	for _, tc := range []struct {
		clusterVersion string
		shared         bool
	}{
		{clusterVersion: "4.21.0", shared: false},
		{clusterVersion: "4.22.0-0.nightly-2026-01-01", shared: true},
		{clusterVersion: "4.22.0", shared: true},
		{clusterVersion: "4.24.0", shared: true},
		{clusterVersion: "5.2.0", shared: true},
	} {
		t.Run(tc.clusterVersion, func(t *testing.T) {
			assert.Equal(t, sharedDeploymentEnabled(tc.clusterVersion), tc.shared)
			for _, pluginType := range sharedSignalTypes {
				_, err := lookupImageAndFeatures(pluginType, tc.clusterVersion)
				assert.Equal(t, err == nil, tc.shared, "%s", pluginType)
			}
		})
	}
}

// Shared signals run in the merged frontend.
func TestSharedSignalsRenderTheMergedImage(t *testing.T) {
	for _, pluginType := range sharedSignalTypes {
		t.Run(string(pluginType), func(t *testing.T) {
			plugin := cleanupTestSignalPlugin(string(pluginType), pluginType)
			switch pluginType {
			case uiv1alpha1.TypeMonitoring:
				plugin = reconcileTestMonitoring("monitoring")
			case uiv1alpha1.TypeLogging:
				plugin = reconcileTestLogging(t, "logging")
			}
			rm := sharedReconcileTestManager(t, plugin)
			plan, err := rm.planSharedReconciliation(t.Context())
			assert.NilError(t, err)
			assert.Assert(t, plan.State != nil, "%v", plan.Errors)
			assert.Equal(t, plan.State.Info.Image, rm.pluginConf.Images["ui-monitoring"])
		})
	}
}

func TestLookupImageAndFeatures(t *testing.T) {
	for _, tc := range []struct {
		pluginType       uiv1alpha1.UIPluginType
		clusterVersion   string
		expectedErr      error
		expectedFeatures []string
		supportLevel     SupportLevel
	}{
		// errors before 4.22
		{
			pluginType:     uiv1alpha1.TypeLogging,
			clusterVersion: "4.21",
			expectedErr:    fmt.Errorf("dynamic plugins in this operator are not supported before 4.22"),
			supportLevel:   GeneralAvailability,
		},
		{
			pluginType:     uiv1alpha1.TypeTroubleshootingPanel,
			clusterVersion: "4.21",
			expectedErr:    fmt.Errorf("dynamic plugins in this operator are not supported before 4.22"),
			supportLevel:   GeneralAvailability,
		},
		{
			pluginType:     uiv1alpha1.TypeDistributedTracing,
			clusterVersion: "4.21",
			expectedErr:    fmt.Errorf("dynamic plugins in this operator are not supported before 4.22"),
			supportLevel:   GeneralAvailability,
		},
		{
			pluginType:     uiv1alpha1.TypeMonitoring,
			clusterVersion: "4.21",
			expectedErr:    fmt.Errorf("dynamic plugins in this operator are not supported before 4.22"),
			supportLevel:   GeneralAvailability,
		},
		// Nightly versions
		{
			pluginType:       uiv1alpha1.TypeLogging,
			clusterVersion:   "v4.22.0-0.nightly-2024-06-06-064349",
			expectedErr:      nil,
			expectedFeatures: []string{},
			supportLevel:     GeneralAvailability,
		},
		{
			pluginType:       uiv1alpha1.TypeLogging,
			clusterVersion:   "4.23.0",
			expectedFeatures: []string{},
			supportLevel:     GeneralAvailability,
		},
		{
			pluginType:     uiv1alpha1.TypeTroubleshootingPanel,
			clusterVersion: "4.24.0-0.nightly-2024-03-11-200348",
			expectedErr:    nil,
			supportLevel:   GeneralAvailability,
		},
		{
			pluginType:       uiv1alpha1.TypeMonitoring,
			clusterVersion:   "4.24.0-0.nightly-2024-03-11-200348",
			expectedFeatures: []string{},
			expectedErr:      nil,
			supportLevel:     GeneralAvailability,
		},
		{
			pluginType:     uiv1alpha1.TypeDistributedTracing,
			clusterVersion: "4.24.0-0.nightly-2024-03-11-200348",
			expectedErr:    nil,
			supportLevel:   GeneralAvailability,
		},
		// Errors
		{
			pluginType:     "non-existent-feature",
			clusterVersion: "4.24.0-0.nightly-2024-03-11-200348",
			expectedErr:    fmt.Errorf(`feature "non-existent-feature" is not supported on cluster version "v4.24.0-0.nightly-2024-03-11-200348"`),
			supportLevel:   "",
		},
		{
			pluginType:     uiv1alpha1.TypeDistributedTracing,
			clusterVersion: "4.10",
			expectedErr:    fmt.Errorf("dynamic plugins in this operator are not supported before 4.22"),
			supportLevel:   "",
		},
	} {
		t.Run(fmt.Sprintf("%s/%s", tc.pluginType, tc.clusterVersion), func(t *testing.T) {
			info, err := lookupImageAndFeatures(tc.pluginType, tc.clusterVersion)

			if tc.expectedErr != nil {
				assert.Error(t, err, tc.expectedErr.Error())
				return
			}

			assert.NilError(t, err)

			assert.Equal(t, tc.supportLevel, info.SupportLevel)

			if tc.expectedFeatures != nil {
				assert.DeepEqual(t, tc.expectedFeatures, info.Features)
			}
		})
	}
}
