/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

		http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package operatorconfig turns the optional admin-provided
// AdminConfigMapName ConfigMap into the configuration consumed by the
// operator and the components it deploys.
//
// Today it only renders the environment variables of the prometheus-operator
// deployment. That deployment is owned by OLM (or package-operator), so its
// arguments can't be edited in place. Instead they reference environment
// variables, e.g. --namespaces=$(RESOURCE_NAMESPACES), which are injected
// from the EnvVarsConfigMapName ConfigMap with envFrom. The controller always
// emits every supported key so that the $(VAR) references always resolve.
//
// Environment variables are only read when a container starts, so changes
// take effect after the prometheus-operator deployment is restarted.
package operatorconfig

import (
	"context"
	"fmt"
	"time"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/recorder"
	"sigs.k8s.io/controller-runtime/pkg/source"

	"github.com/rhobs/observability-operator/pkg/reconciler"
)

// invalidConfigurationReason is the reason of the event recorded on the admin
// ConfigMap when it holds a value which fails validation.
const invalidConfigurationReason = "InvalidConfiguration"

type resourceManager struct {
	k8sClient client.Client
	scheme    *runtime.Scheme
	logger    logr.Logger
	recorder  recorder.EventRecorder
	namespace string
}

// RBAC for managing the prometheus-operator environment variables ConfigMap
// and reporting invalid admin configuration.
//+kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch;create;update;patch
//+kubebuilder:rbac:groups=events.k8s.io,resources=events,verbs=create;patch

// RegisterWithManager registers the controller with Manager. namespace is the
// namespace in which the operator and the prometheus-operator deployment run;
// the controller watches and writes nothing outside of it.
func RegisterWithManager(mgr ctrl.Manager, namespace string) error {
	rm := &resourceManager{
		k8sClient: mgr.GetClient(),
		scheme:    mgr.GetScheme(),
		logger:    ctrl.Log.WithName(name),
		recorder:  mgr.GetEventRecorder(name),
		namespace: namespace,
	}

	// Reconcile on changes to the admin ConfigMap as well as to the generated
	// one, so that drift and deletion of the latter are corrected.
	watched := func(object client.Object) bool {
		if object.GetNamespace() != namespace {
			return false
		}
		switch object.GetName() {
		case AdminConfigMapName, EnvVarsConfigMapName:
			return true
		}
		return false
	}

	// Neither of the watched ConfigMaps is guaranteed to exist: on a fresh
	// install the admin didn't create one and the operator didn't render the
	// other yet, in which case the initial list yields no event at all. Seed
	// one event so that the generated ConfigMap is always created, otherwise
	// the prometheus-operator pods never start.
	bootstrap := make(chan event.TypedGenericEvent[*corev1.ConfigMap], 1)
	bootstrap <- event.TypedGenericEvent[*corev1.ConfigMap]{
		Object: &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: EnvVarsConfigMapName, Namespace: namespace},
		},
	}
	close(bootstrap)

	return ctrl.NewControllerManagedBy(mgr).
		For(
			&corev1.ConfigMap{},
			builder.WithPredicates(predicate.NewPredicateFuncs(watched)),
		).
		WatchesRawSource(source.Channel(
			(<-chan event.TypedGenericEvent[*corev1.ConfigMap])(bootstrap),
			&handler.TypedEnqueueRequestForObject[*corev1.ConfigMap]{},
		)).
		Named(name).
		Complete(rm)
}

func (rm resourceManager) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := rm.logger.WithValues("configmap", req.NamespacedName)
	logger.Info("Reconciling operator configuration")

	// The desired state is always derived from the admin ConfigMap, whichever
	// of the two watched ConfigMaps triggered this reconciliation.
	admin := &corev1.ConfigMap{}
	err := rm.k8sClient.Get(ctx, types.NamespacedName{Name: AdminConfigMapName, Namespace: rm.namespace}, admin)
	if err != nil && !errors.IsNotFound(err) {
		return ctrl.Result{}, fmt.Errorf("failed to get the %s configmap: %w", AdminConfigMapName, err)
	}
	if errors.IsNotFound(err) {
		// An absent ConfigMap is equivalent to one with no data.
		admin.Data = nil
	}

	desired, invalid := newEnvVarsConfigMap(rm.namespace, admin.Data)
	if invalid != nil {
		// Rather than narrowing or widening the scope of prometheus-operator
		// from a configuration that the admin didn't intend, leave the
		// generated ConfigMap as it is. Reconciliation resumes as soon as the
		// admin ConfigMap is fixed.
		logger.Error(invalid, "invalid prometheus-operator configuration, keeping the previous values")
		rm.recorder.Eventf(admin, nil, corev1.EventTypeWarning, invalidConfigurationReason, "Rendering", "%s", invalid.Error())

		exists, err := rm.envVarsConfigMapExists(ctx)
		if err != nil {
			return ctrl.Result{}, err
		}
		if exists {
			return ctrl.Result{}, nil
		}
		// There are no previous values to keep: create the ConfigMap with
		// empty values, otherwise the prometheus-operator pods can't start.
		logger.Info("creating the configmap with empty values", "configmap", EnvVarsConfigMapName)
	}

	r := reconciler.NewOwnerlessUpdater(desired)
	err = r.Reconcile(ctx, rm.k8sClient, rm.scheme)
	// Handle create / update errors that can happen due to a stale cache by
	// retrying after some time.
	if errors.IsAlreadyExists(err) || errors.IsConflict(err) {
		logger.V(3).Info("skipping reconcile error", "err", err)
		return ctrl.Result{RequeueAfter: 2 * time.Second}, nil
	}
	if err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

// envVarsConfigMapExists reports whether the generated ConfigMap is already
// present, meaning that it holds values which prometheus-operator may be
// running with.
func (rm resourceManager) envVarsConfigMapExists(ctx context.Context) (bool, error) {
	key := types.NamespacedName{Name: EnvVarsConfigMapName, Namespace: rm.namespace}
	err := rm.k8sClient.Get(ctx, key, &corev1.ConfigMap{})
	if errors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to get the %s configmap: %w", EnvVarsConfigMapName, err)
	}
	return true, nil
}
