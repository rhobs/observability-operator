package uiplugin

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
	"sigs.k8s.io/controller-runtime/pkg/client"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

type SupportLevel string

var (
	DevPreview          SupportLevel = "DevPreview"
	TechPreview         SupportLevel = "TechPreview"
	GeneralAvailability SupportLevel = "GeneralAvailability"
	Experimental_SSA    SupportLevel = "Experimental-SSA"
)

type CompatibilityEntry struct {
	PluginType uiv1alpha1.UIPluginType
	// Minimal OpenShift version supporting this plugin (inclusive).
	MinClusterVersion string
	// Maximal OpenShift version supporting this plugin (exclusive).
	MaxClusterVersion string
	ImageKey          string
	// SharedDeployment routes this signal through the aggregated frontend.
	// It is explicit rather than inferred from ImageKey: Monitoring used the
	// ui-monitoring image before shared-deployment support existed.
	SharedDeployment bool
	SupportLevel     SupportLevel
	Features         []string
}

type ListFunction func(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error

var compatibilityMatrix = []CompatibilityEntry{
	{
		PluginType:        uiv1alpha1.TypeTroubleshootingPanel,
		MinClusterVersion: "v4.22",
		MaxClusterVersion: "",
		ImageKey:          "ui-troubleshooting-panel",
		SharedDeployment:  true,
		SupportLevel:      GeneralAvailability,
		Features:          []string{},
	},
	{
		PluginType:        uiv1alpha1.TypeDistributedTracing,
		MinClusterVersion: "v4.22",
		MaxClusterVersion: "",
		ImageKey:          "ui-distributed-tracing",
		SharedDeployment:  true,
		SupportLevel:      GeneralAvailability,
		Features:          []string{},
	},
	{
		PluginType:        uiv1alpha1.TypeLogging,
		MinClusterVersion: "v4.22",
		MaxClusterVersion: "",
		ImageKey:          "ui-logging",
		SharedDeployment:  true,
		SupportLevel:      GeneralAvailability,
		Features:          []string{},
	},
	{
		PluginType:        uiv1alpha1.TypeMonitoring,
		MinClusterVersion: "v4.22",
		MaxClusterVersion: "",
		ImageKey:          "ui-monitoring",
		SharedDeployment:  true,
		SupportLevel:      GeneralAvailability,
		// feature flags for monitoring are dynamically injected
		// based on the cluster version and and UIPlugin CR configurations
		Features: []string{},
	},
}

// sharedDeploymentEnabled reports whether any signal routes through the shared
// frontend on this cluster version.
func sharedDeploymentEnabled(clusterVersion string) bool {
	return slices.ContainsFunc(compatibilityMatrix, func(entry CompatibilityEntry) bool {
		matched, err := lookupImageAndFeatures(entry.PluginType, clusterVersion)
		return err == nil && matched.SharedDeployment
	})
}

func lookupImageAndFeatures(pluginType uiv1alpha1.UIPluginType, clusterVersion string) (CompatibilityEntry, error) {
	if !strings.HasPrefix(clusterVersion, "v") {
		clusterVersion = "v" + clusterVersion
	}

	// No console plugins are supported before 4.22 (pre-releases of 4.22 included)
	if semver.Compare(clusterVersion, "v4.22.0-0") < 0 {
		return CompatibilityEntry{}, fmt.Errorf("dynamic plugins in this operator are not supported before 4.22")
	}

	for _, entry := range compatibilityMatrix {
		if entry.PluginType != pluginType {
			continue
		}

		matchedVersion, err := compareClusterVersion(entry, clusterVersion, pluginType)

		if err == nil {
			return matchedVersion, nil
		}
	}
	return CompatibilityEntry{}, fmt.Errorf("plugin %q: no compatible image found for cluster version %q", pluginType, clusterVersion)
}

func compareClusterVersion(entry CompatibilityEntry, clusterVersion string, pluginType uiv1alpha1.UIPluginType) (CompatibilityEntry, error) {
	canonicalMinClusterVersion := fmt.Sprintf("%s-0", semver.Canonical(entry.MinClusterVersion))
	canonicalMaxClusterVersion := fmt.Sprintf("%s-0", semver.Canonical(entry.MaxClusterVersion))

	if entry.MaxClusterVersion == "" && semver.Compare(clusterVersion, canonicalMinClusterVersion) >= 0 {
		return entry, nil
	}

	if semver.Compare(clusterVersion, canonicalMinClusterVersion) >= 0 && semver.Compare(clusterVersion, canonicalMaxClusterVersion) < 0 {
		return entry, nil
	}
	return CompatibilityEntry{}, fmt.Errorf("plugin %q: no compatible image found for cluster version %q", pluginType, clusterVersion)
}
