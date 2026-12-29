package uiplugin

import (
	"context"
	"fmt"

	osv1 "github.com/openshift/api/console/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
	"github.com/rhobs/observability-operator/pkg/reconciler"
)

func (rm resourceManager) cleanupObsoleteFrontends(ctx context.Context, plan *sharedPlan) error {
	for _, signal := range plan.Signals {
		// Monitoring is adopted in place; all contributor RBAC is either
		// rebound in place, retired by marker, or kept with its backend.
		if signal.Info == nil || signal.Plugin.Spec.Type == uiv1alpha1.TypeMonitoring {
			continue
		}
		if err := rm.cleanupObsoleteFrontend(ctx, signal); err != nil {
			return fmt.Errorf("UIPlugin %s obsolete frontend: %w", signal.Plugin.Name, err)
		}
	}
	return nil
}

func (rm resourceManager) cleanupObsoleteFrontend(ctx context.Context, signal sharedSignal) error {
	info := signal.Info
	retired, err := rm.retireLegacyRegistration(ctx, info.ConsoleName, signal.Plugin.Name, signal.Plugin.UID)
	if err != nil {
		return err
	}
	if !retired {
		return fmt.Errorf("ConsolePlugin %s: ownership conflict", info.ConsoleName)
	}
	owner := metav1.OwnerReference{APIVersion: uiv1alpha1.GroupVersion.String(), Kind: "UIPlugin", Name: signal.Plugin.Name, UID: signal.Plugin.UID}
	for _, object := range frontendObjectKeys(info.ResourceNamespace, signal.Plugin.Name, signal.Plugin.Name, info.ConsoleName) {
		if err := reconciler.NewOwnedDeleter(object, owner, rm.apiReader).Reconcile(ctx, rm.k8sClient, rm.scheme); err != nil {
			return err
		}
	}
	return nil
}

// A deleted CR's ConsolePlugin may already have been collected. If the
// plugin still exists, never remove traffic from another owner's frontend.
func (rm resourceManager) retireLegacyRegistration(ctx context.Context, consoleName, ownerName string, uid types.UID) (bool, error) {
	plugin := &osv1.ConsolePlugin{}
	err := rm.apiReader.Get(ctx, client.ObjectKey{Name: consoleName}, plugin)
	if err != nil && !apierrors.IsNotFound(err) {
		return false, err
	}
	if err == nil {
		owner := metav1.GetControllerOf(plugin)
		if len(plugin.OwnerReferences) != 1 || owner == nil || owner.APIVersion != uiv1alpha1.GroupVersion.String() ||
			owner.Kind != "UIPlugin" || owner.Name != ownerName || owner.UID == "" || (uid != "" && owner.UID != uid) {
			return false, nil
		}
	}
	err = client.IgnoreNotFound(rm.deregisterPluginFromConsole(ctx, consoleName))
	return err == nil, err
}

// Only these frontend identities change in a 1.6 cutover. All three per-type
// ConfigMaps use the CR name; the shared frontend uses monitoring-config.
func frontendObjectKeys(namespace, name, configName, consoleName string) []client.Object {
	meta := func(name string) metav1.ObjectMeta { return metav1.ObjectMeta{Namespace: namespace, Name: name} }
	return []client.Object{
		&appsv1.Deployment{ObjectMeta: meta(name)},
		&corev1.Service{ObjectMeta: meta(name)},
		&corev1.ServiceAccount{ObjectMeta: meta(name + serviceAccountSuffix)},
		&osv1.ConsolePlugin{ObjectMeta: metav1.ObjectMeta{Name: consoleName}},
		&networkingv1.NetworkPolicy{ObjectMeta: meta(name + networkPolicyNameSuffix)},
		&corev1.ConfigMap{ObjectMeta: meta(configName)},
	}
}

// korrel8rObjects identifies the shared Korrel8r workload and its policy, without
// rendering a configuration.
func korrel8rObjects(namespace string) []client.Object {
	meta := metav1.ObjectMeta{Name: korrel8rName, Namespace: namespace}
	return []client.Object{
		newKorrel8rNetworkPolicy(namespace),
		newKorrel8rService(korrel8rName, namespace),
		&corev1.ConfigMap{ObjectMeta: meta},
		&appsv1.Deployment{ObjectMeta: meta},
	}
}
