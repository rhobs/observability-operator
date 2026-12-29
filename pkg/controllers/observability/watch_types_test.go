package observability_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"sigs.k8s.io/controller-runtime/pkg/client/apiutil"

	obsctrl "github.com/rhobs/observability-operator/pkg/controllers/observability"
	"github.com/rhobs/observability-operator/pkg/operator"
)

// The controller resolves each capability's watch types against the manager
// scheme before it can start watching them; an unregistered type is never
// watched, so status would only update on periodic requeues.
func TestWatchTypesAreRegisteredInOperatorScheme(t *testing.T) {
	scheme := operator.NewScheme(&operator.OperatorConfiguration{})
	kinds := map[string]bool{}
	for _, c := range obsctrl.Capabilities(obsctrl.Options{}) {
		require.NotEmpty(t, c.WatchTypes(), c.Name())
		for _, watchType := range c.WatchTypes() {
			gvk, err := apiutil.GVKForObject(watchType, scheme)
			require.NoError(t, err, "%s watch type %T", c.Name(), watchType)
			kinds[gvk.Kind] = true
		}
	}
	for _, kind := range []string{"OpenTelemetryCollector", "TempoStack", "LokiStack", "ClusterLogForwarder"} {
		require.True(t, kinds[kind], "%s is not watched", kind)
	}
}
