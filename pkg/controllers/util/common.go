package util

import (
	"crypto/sha256"
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	ResourceLabel = "app.kubernetes.io/managed-by"
	PartOfLabel   = "app.kubernetes.io/part-of"
	NameLabel     = "app.kubernetes.io/name"
	OpName        = "observability-operator"
)

func AddCommonLabels(obj client.Object, name string) client.Object {
	return addMissingLabels(obj, map[string]string{
		PartOfLabel:   LabelValue(name),
		NameLabel:     LabelValue(obj.GetName()),
		ResourceLabel: OpName,
	})
}

// AddManagedLabels adds the common labels except part-of. It is for resources
// that are not part of any single owner, such as resources shared between
// several owners.
func AddManagedLabels(obj client.Object) client.Object {
	return addMissingLabels(obj, map[string]string{
		NameLabel:     LabelValue(obj.GetName()),
		ResourceLabel: OpName,
	})
}

// LabelValue returns a valid label value for an object name. Object names can
// be longer than the 63-character label value limit, for example when derived
// from a user-provided custom resource name. Longer names are truncated and
// suffixed with a hash of the full name, so distinct names stay distinct.
func LabelValue(name string) string {
	if len(name) <= validation.LabelValueMaxLength {
		return name
	}
	hash := sha256.Sum256([]byte(name))
	return fmt.Sprintf("%s-%x", name[:validation.LabelValueMaxLength-9], hash[:4])
}

// ResourceName returns a valid DNS subdomain object name for name. Generated
// names, such as cluster-scoped names combining a namespace and a name, can be
// longer than the 253-character limit. Longer names are truncated and suffixed
// with a hash of the full name, so distinct names stay distinct.
func ResourceName(name string) string {
	if len(name) <= validation.DNS1123SubdomainMaxLength {
		return name
	}
	hash := sha256.Sum256([]byte(name))
	// A subdomain label must end with an alphanumeric character.
	prefix := strings.TrimRight(name[:validation.DNS1123SubdomainMaxLength-9], "-.")
	return fmt.Sprintf("%s-%x", prefix, hash[:4])
}

// addMissingLabels sets each wanted label that obj does not already have.
func addMissingLabels(obj client.Object, want map[string]string) client.Object {
	labels := obj.GetLabels()
	if labels == nil {
		labels = map[string]string{}
	}
	for name, val := range want {
		if _, ok := labels[name]; !ok {
			labels[name] = val
		}
	}
	obj.SetLabels(labels)
	return obj
}
