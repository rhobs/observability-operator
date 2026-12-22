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
	SupportLevel      SupportLevel
	Features          []string
}

type ListFunction func(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error

var compatibilityMatrix = []CompatibilityEntry{
	{
		PluginType:        uiv1alpha1.TypeTroubleshootingPanel,
		MinClusterVersion: "v4.22",
		MaxClusterVersion: "",
		SupportLevel:      GeneralAvailability,
		Features:          []string{},
	},
	{
		PluginType:        uiv1alpha1.TypeDistributedTracing,
		MinClusterVersion: "v4.22",
		MaxClusterVersion: "",
		SupportLevel:      GeneralAvailability,
		Features:          []string{},
	},
	{
		PluginType:        uiv1alpha1.TypeLogging,
		MinClusterVersion: "v4.22",
		MaxClusterVersion: "",
		SupportLevel:      GeneralAvailability,
		Features:          []string{},
	},
	{
		PluginType:        uiv1alpha1.TypeMonitoring,
		MinClusterVersion: "v4.22",
		MaxClusterVersion: "",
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
		_, err := lookupImageAndFeatures(entry.PluginType, clusterVersion)
		return err == nil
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

		if compareClusterVersion(entry, clusterVersion) {
			return entry, nil
		}
	}
	return CompatibilityEntry{}, fmt.Errorf("feature %q is not supported on cluster version %q", pluginType, clusterVersion)
}

func compareClusterVersion(entry CompatibilityEntry, clusterVersion string) bool {
	canonicalMinClusterVersion := fmt.Sprintf("%s-0", semver.Canonical(entry.MinClusterVersion))
	canonicalMaxClusterVersion := fmt.Sprintf("%s-0", semver.Canonical(entry.MaxClusterVersion))

	if entry.MaxClusterVersion == "" && semver.Compare(clusterVersion, canonicalMinClusterVersion) >= 0 {
		return true
	}

	if semver.Compare(clusterVersion, canonicalMinClusterVersion) >= 0 && semver.Compare(clusterVersion, canonicalMaxClusterVersion) < 0 {
		return true
	}
	return false
}
