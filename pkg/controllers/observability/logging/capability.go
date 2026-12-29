package logging

import (
	"context"
	"fmt"
	"time"

	lokiv1 "github.com/grafana/loki/operator/api/loki/v1"
	clfv1 "github.com/openshift/cluster-logging-operator/api/observability/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	obsv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/observability/v1alpha1"
	"github.com/rhobs/observability-operator/pkg/controllers/observability/capability"
)

// sourceRefreshInterval is how often copies of referenced credentials and CA
// are refreshed. Referenced Secrets and ConfigMaps are not watched, so this
// bounds how long a rotated credential takes to reach LokiStack.
const sourceRefreshInterval = 5 * time.Minute

type Options struct {
	LokiOperator           capability.OperatorConfig
	ClusterLoggingOperator capability.OperatorConfig
}

type loggingCapability struct{ opts Options }

func New(opts Options) capability.Capability { return loggingCapability{opts: opts} }
func (loggingCapability) Name() string       { return "logging" }
func (loggingCapability) WatchTypes() []client.Object {
	return []client.Object{&lokiv1.LokiStack{}, &clfv1.ClusterLogForwarder{}}
}
func (l loggingCapability) Operators() []capability.OperatorRequirement {
	return []capability.OperatorRequirement{capability.NewOperatorRequirement("loki", l.opts.LokiOperator), capability.NewOperatorRequirement("cluster-logging", l.opts.ClusterLoggingOperator)}
}
func (loggingCapability) OperatorsDesired(instance *obsv1alpha1.ObservabilityInstaller) bool {
	if loggingEnabled(instance) {
		return true
	}
	spec := instance.Spec.GetCapabilities().GetLogging()
	if spec == nil {
		return false
	}
	operators := spec.GetOperators()
	return operators != nil && operators.Install != nil && *operators.Install
}
func (loggingCapability) SharedInventory() []client.Object {
	return []client.Object{uiPlugin(&obsv1alpha1.ObservabilityInstaller{})}
}
func (loggingCapability) SharedDesired(instance *obsv1alpha1.ObservabilityInstaller) []client.Object {
	if !loggingEnabled(instance) {
		return nil
	}
	return []client.Object{uiPlugin(instance)}
}
func (loggingCapability) Inventory(instance *obsv1alpha1.ObservabilityInstaller) []client.Object {
	return append(operands(instance), storageInventory(instance)...)
}
func (loggingCapability) Desired(ctx context.Context, instance *obsv1alpha1.ObservabilityInstaller, reader client.Reader) ([]client.Object, error) {
	if !loggingEnabled(instance) {
		return nil, nil
	}
	if spec := instance.Spec.GetCapabilities().GetLogging().GetLokiStack().GetStorage(); spec == nil || toLokiStorageType(spec) == "" {
		return nil, fmt.Errorf("LokiStack requires exactly one object storage provider (s3, s3STS, s3CCO, azure, azureWIF, gcs or gcsWIF)")
	}
	if tls := instance.Spec.GetCapabilities().GetLogging().GetLokiStack().GetStorage().GetTLS(); tls != nil {
		if tls.CertSecret != nil || tls.KeySecret != nil {
			return nil, fmt.Errorf("LokiStack object storage TLS supports caConfigMap only, not certSecret or keySecret")
		}
		if tls.MinVersion != "" {
			return nil, fmt.Errorf("LokiStack object storage TLS does not support minVersion")
		}
	}
	storageObjects, err := lokiStorage(ctx, reader, instance)
	if err != nil {
		return nil, fmt.Errorf("create LokiStack storage resources: %w", err)
	}
	return append(operands(instance), storageObjects...), nil
}
func (loggingCapability) UpdateStatus(ctx context.Context, instance *obsv1alpha1.ObservabilityInstaller, reader client.Reader) capability.StatusResult {
	return updateLoggingStatus(ctx, instance, reader)
}
func updateLoggingStatus(ctx context.Context, instance *obsv1alpha1.ObservabilityInstaller, reader client.Reader) capability.StatusResult {
	instance.Status.LokiStack = ""
	instance.Status.Logging = ""
	if !loggingEnabled(instance) {
		return capability.StatusResult{}
	}
	stack := &lokiv1.LokiStack{}
	if err := reader.Get(ctx, types.NamespacedName{Namespace: instance.Namespace, Name: lokiStackName(instance)}, stack); err != nil {
		return capability.StatusReadError("LokiStack", err)
	}
	clf := &clfv1.ClusterLogForwarder{}
	if err := reader.Get(ctx, types.NamespacedName{Namespace: instance.Namespace, Name: clusterLogForwarderName(instance)}, clf); err != nil {
		return capability.StatusReadError("ClusterLogForwarder", err)
	}
	instance.Status.LokiStack = fmt.Sprintf("%s/%s", instance.Namespace, lokiStackName(instance))
	for _, condition := range clf.Status.Conditions {
		if condition.Type == clfv1.ConditionTypeReady && condition.Status == metav1.ConditionTrue {
			instance.Status.Logging = fmt.Sprintf("%s/%s", instance.Namespace, clusterLogForwarderName(instance))
			break
		}
	}
	if referencesSourceObjects(instance) {
		return capability.StatusResult{RequeueAfter: sourceRefreshInterval}
	}
	return capability.StatusResult{}
}

// referencesSourceObjects reports whether lokiStorage copies user-referenced
// Secrets or ConfigMaps, which must be re-read periodically.
func referencesSourceObjects(instance *obsv1alpha1.ObservabilityInstaller) bool {
	spec := instance.Spec.GetCapabilities().GetLogging().GetLokiStack().GetStorage()
	if spec == nil {
		return false
	}
	if tls := spec.GetTLS(); tls != nil && tls.CAConfigMap != nil {
		return true
	}
	return spec.S3 != nil || spec.Azure != nil || spec.GCS != nil || spec.GCSWIF != nil
}

// operands returns the per-installer resources other than storage.
func operands(instance *obsv1alpha1.ObservabilityInstaller) []client.Object {
	role, bindings := loggingCollectorRBAC(instance)
	objects := []client.Object{lokiStack(instance), clusterLogForwarder(instance), loggingServiceAccount(instance), role}
	for _, binding := range bindings {
		objects = append(objects, binding)
	}
	return objects
}
func loggingEnabled(instance *obsv1alpha1.ObservabilityInstaller) bool {
	spec := instance.Spec.GetCapabilities().GetLogging()
	return instance.DeletionTimestamp == nil && spec != nil && spec.Enabled
}
