package capability

import (
	"fmt"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/rhobs/observability-operator/pkg/controllers/util"
)

// Naming conventions for objects a capability creates for an installer. Every
// name is derived from the installer, so installers never collide, and is
// bounded with util.ResourceName, so long installer names stay valid.
//
// Parts are joined with "-", for example a component and an optional suffix:
// OperandName(inst, "loki") or InternalName(inst, "loki", "storage-ca").

// OperandName names a namespaced object that users work with, such as an
// operand custom resource or a service account: <installer>-<parts>.
func OperandName(installer metav1.Object, parts ...string) string {
	return join(installer.GetName(), parts)
}

// InternalName names a namespaced object that COO maintains for its own use,
// such as a copy of user-provided storage credentials: coo-<installer>-<parts>.
func InternalName(installer metav1.Object, parts ...string) string {
	return join("coo-"+installer.GetName(), parts)
}

// ClusterName names a cluster-scoped object that belongs to one installer, such
// as RBAC for its collector: coo-<len(namespace)>-<namespace>-<installer>-<parts>.
// The namespace length prefix keeps names distinct when hyphens could make
// different namespace/name pairs produce the same string.
func ClusterName(installer metav1.Object, parts ...string) string {
	ns := installer.GetNamespace()
	return join(fmt.Sprintf("coo-%d-%s-%s", len(ns), ns, installer.GetName()), parts)
}

func join(prefix string, parts []string) string {
	return util.ResourceName(strings.Join(append([]string{prefix}, parts...), "-"))
}
