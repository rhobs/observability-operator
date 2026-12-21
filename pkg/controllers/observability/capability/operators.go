package capability

import (
	olmv1alpha1 "github.com/operator-framework/api/pkg/operators/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Subscription returns the OLM subscription for an operator. The channel is
// left empty so OLM uses the package's default channel from the catalog.
// COO creates the subscription but never updates it, so the channel resolved
// at creation does not change when the catalog changes its default.
func Subscription(config OperatorConfig) *olmv1alpha1.Subscription {
	return &olmv1alpha1.Subscription{
		TypeMeta: metav1.TypeMeta{
			Kind:       olmv1alpha1.SubscriptionKind,
			APIVersion: olmv1alpha1.SchemeGroupVersion.String(),
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      config.PackageName,
			Namespace: config.Namespace,
		},
		Spec: &olmv1alpha1.SubscriptionSpec{
			CatalogSource:          "redhat-operators",
			CatalogSourceNamespace: "openshift-marketplace",
			Package:                config.PackageName,
			InstallPlanApproval:    olmv1alpha1.ApprovalAutomatic,
		},
	}
}

// OperatorConfig describes an OLM subscription requested by a capability.
type OperatorConfig struct {
	Namespace   string
	PackageName string
	// EquivalentPackages are other packages providing the same operator, for
	// example the community build. A subscription to any of them means the
	// operator is already installed and COO must not install its own.
	EquivalentPackages []string
}
