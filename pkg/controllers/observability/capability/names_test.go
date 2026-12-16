package capability

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/validation"
)

func installer(namespace, name string) metav1.Object {
	return &metav1.ObjectMeta{Namespace: namespace, Name: name}
}

func TestNames(t *testing.T) {
	inst := installer("ns", "inst")
	require.Equal(t, "inst-loki", OperandName(inst, "loki"))
	require.Equal(t, "coo-inst-loki", InternalName(inst, "loki"))
	require.Equal(t, "coo-inst-loki-storage-ca", InternalName(inst, "loki", "storage-ca"))
	require.Equal(t, "coo-2-ns-inst-logging", ClusterName(inst, "logging"))
	require.Equal(t, "coo-2-ns-inst-otelcol-tempo", ClusterName(inst, "otelcol", "tempo"))
}

func TestClusterNameIncludesNamespace(t *testing.T) {
	// Same installer name in different namespaces.
	require.NotEqual(t, ClusterName(installer("a", "x"), "c"), ClusterName(installer("b", "x"), "c"))
	// Hyphens must not make different namespace/name pairs collide.
	require.NotEqual(t, ClusterName(installer("a-b", "c"), "d"), ClusterName(installer("a", "b-c"), "d"))
}

func TestNamesAreBounded(t *testing.T) {
	inst := installer(strings.Repeat("n", 63), strings.Repeat("i", 253))
	for _, name := range []string{
		OperandName(inst, "loki"),
		InternalName(inst, "loki", "storage-ca"),
		ClusterName(inst, "logging", "collect-application"),
	} {
		require.Empty(t, validation.IsDNS1123Subdomain(name), name)
	}
	// Bounded names that share a long prefix stay distinct.
	require.NotEqual(t, ClusterName(inst, "logging"), ClusterName(inst, "logging", "collect-application"))
}
