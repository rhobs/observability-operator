package operator

import (
	"context"
	"fmt"
	"slices"

	appsv1 "k8s.io/api/apps/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	olmOwner          = "olm.owner"
	olmOwnerNamespace = "olm.owner.namespace"
	olmOwnerKind      = "olm.owner.kind"
)

// Neither the Deployment nor its CSV can own cluster-scoped objects. Use
// the ClusterExtension on OLM v1, or the operator's CSV-specific binding
// on OLM Classic. OLM removes that binding when it finalizes the CSV.
func installationOwner(ctx context.Context, reader client.Reader, deployment *appsv1.Deployment) (metav1.OwnerReference, error) {
	for _, ref := range deployment.OwnerReferences {
		if ref.Kind == "ClusterExtension" && ref.APIVersion == "olm.operatorframework.io/v1" {
			return metav1.OwnerReference{APIVersion: ref.APIVersion, Kind: ref.Kind, Name: ref.Name, UID: ref.UID}, nil
		}
	}
	csv := deployment.Labels[olmOwner]
	if csv == "" {
		return metav1.OwnerReference{}, fmt.Errorf("operator deployment has no OLM installation owner")
	}
	selector := client.MatchingLabels{
		olmOwner:          csv,
		olmOwnerNamespace: deployment.Namespace,
		olmOwnerKind:      "ClusterServiceVersion",
	}
	bindings := &rbacv1.ClusterRoleBindingList{}
	if err := reader.List(ctx, bindings, selector); err != nil {
		return metav1.OwnerReference{}, err
	}
	for _, binding := range bindings.Items {
		if binding.DeletionTimestamp.IsZero() && bindsOperator(&binding, deployment) {
			return metav1.OwnerReference{
				APIVersion: rbacv1.SchemeGroupVersion.String(), Kind: "ClusterRoleBinding",
				Name: binding.Name, UID: binding.UID,
			}, nil
		}
	}
	return metav1.OwnerReference{}, fmt.Errorf("no cluster role binding for the COO installation in %s", deployment.Namespace)
}

func bindsOperator(binding *rbacv1.ClusterRoleBinding, deployment *appsv1.Deployment) bool {
	return slices.ContainsFunc(binding.Subjects, func(subject rbacv1.Subject) bool {
		return subject.Kind == "ServiceAccount" && subject.Namespace == deployment.Namespace &&
			subject.Name == deployment.Spec.Template.Spec.ServiceAccountName
	})
}
