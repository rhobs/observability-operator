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

// Package operatorconfig renders the configuration consumed by the
// components that the operator deploys but doesn't own.
//
// Today it only renders the TLS configuration of the prometheus-operator
// admission webhook from the cluster TLS profile. The webhook deployment is
// owned by OLM, so its arguments can't be edited in place. Instead they
// reference environment variables, e.g. --web.tls-min-version=$(TLS_MIN_VERSION),
// which are injected from the AdmissionWebhookEnvVarsConfigMapName ConfigMap
// with envFrom. The controller always emits every key so that the $(VAR)
// references always resolve.
//
// Environment variables are only read when a container starts. When the
// ConfigMap data changes, the controller evicts the admission webhook pods
// whose container started before the change, one at a time, so that the
// pod disruption budget of the webhook is honored.
//
// The TLS profile is read once at startup: the operator restarts whenever the
// cluster TLS profile changes.
package operatorconfig

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/go-logr/logr"
	configv1 "github.com/openshift/api/config/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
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

const (
	// RolloutBlockedReason is the reason of the event recorded on the
	// ConfigMap when the eviction of an admission webhook pod is refused,
	// typically because of the pod disruption budget.
	RolloutBlockedReason = "AdmissionWebhookRolloutBlocked"

	// PodEvictedReason is the reason of the event recorded on the ConfigMap
	// when an admission webhook pod running with outdated values is evicted.
	PodEvictedReason = "AdmissionWebhookPodEvicted"

	// TLSProfileAdjustedReason is the reason of the event recorded on the
	// ConfigMap when the cluster TLS profile can't be applied as-is to the
	// admission webhook.
	TLSProfileAdjustedReason = "TLSProfileAdjusted"

	// rolloutRequeueDelay is the delay before checking the progress of the
	// rollout again.
	rolloutRequeueDelay = 10 * time.Second

	// blockedRequeueDelay is the delay before retrying a refused eviction.
	blockedRequeueDelay = 30 * time.Second
)

// Options configures the controller.
type Options struct {
	// Namespace is the namespace in which the operator and the admission
	// webhook deployment run. The controller watches and writes nothing
	// outside of it.
	Namespace string
	// TLSProfile is the cluster TLS profile. An empty profile means the
	// default (Intermediate) profile.
	TLSProfile configv1.TLSProfileSpec
}

type resourceManager struct {
	k8sClient  client.Client
	apiReader  client.Reader
	scheme     *runtime.Scheme
	logger     logr.Logger
	recorder   recorder.EventRecorder
	namespace  string
	tlsProfile configv1.TLSProfileSpec
	now        func() time.Time
}

// RBAC for managing the admission webhook environment variables ConfigMap and
// rolling out the admission webhook pods. The controller reads and writes
// nothing outside of the operator namespace, hence the rules which aren't
// already granted cluster-wide to other controllers are namespaced. The
// namespace below is a placeholder: every overlay rewrites it and OLM creates
// the role in the namespace where the operator is installed.
//+kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch;create;update;patch
//+kubebuilder:rbac:groups="",resources=pods,verbs=get;list,namespace=observability-operator
//+kubebuilder:rbac:groups="",resources=pods/eviction,verbs=create,namespace=observability-operator
//+kubebuilder:rbac:groups=events.k8s.io,resources=events,verbs=create;patch,namespace=observability-operator

// RegisterWithManager registers the controller with Manager.
func RegisterWithManager(mgr ctrl.Manager, opts Options) error {
	rm := &resourceManager{
		k8sClient: mgr.GetClient(),
		// The admission webhook pods don't carry the managed-by label, so
		// they aren't in the cache.
		apiReader:  mgr.GetAPIReader(),
		scheme:     mgr.GetScheme(),
		logger:     ctrl.Log.WithName(name),
		recorder:   mgr.GetEventRecorder(name),
		namespace:  opts.Namespace,
		tlsProfile: opts.TLSProfile,
		now:        time.Now,
	}

	// Reconcile on changes to the generated ConfigMap, so that drift and
	// deletion are corrected.
	watched := func(object client.Object) bool {
		return object.GetNamespace() == opts.Namespace && object.GetName() == AdmissionWebhookEnvVarsConfigMapName
	}

	// The generated ConfigMap doesn't exist on a fresh install, in which case
	// the initial list yields no event at all. Seed one event so that the
	// ConfigMap is always created, otherwise the admission webhook pods never
	// start.
	bootstrap := make(chan event.TypedGenericEvent[*corev1.ConfigMap], 1)
	bootstrap <- event.TypedGenericEvent[*corev1.ConfigMap]{
		Object: &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: AdmissionWebhookEnvVarsConfigMapName, Namespace: opts.Namespace},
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
	logger.V(1).Info("Reconciling operator configuration")

	// An unusable TLS profile is never fixed by a retry since the profile is
	// read once at startup. The error is returned anyway, so that it shows up
	// in the logs and in the controller-runtime error metrics, and the
	// ConfigMap is left untouched: the admission webhook keeps running with
	// the last configuration known to work.
	tlsConfig, err := newWebhookTLSConfig(rm.tlsProfile)
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("failed to render the admission webhook TLS configuration: %w", err)
	}

	existing := &corev1.ConfigMap{}
	err = rm.k8sClient.Get(ctx, types.NamespacedName{Name: AdmissionWebhookEnvVarsConfigMapName, Namespace: rm.namespace}, existing)
	if err != nil && !apierrors.IsNotFound(err) {
		return ctrl.Result{}, fmt.Errorf("failed to get the %s configmap: %w", AdmissionWebhookEnvVarsConfigMapName, err)
	}

	desired := desiredConfigMap(existing, rm.namespace, tlsConfig, rm.now().UTC().Truncate(time.Second))
	if desired == nil {
		// The admission webhook configuration is up to date. The rollout
		// which followed the last change may still be in progress though.
		return rm.rolloutAdmissionWebhook(ctx, logger, existing)
	}

	logger.Info("updating the admission webhook configuration",
		TLSMinVersionKey, desired.Data[TLSMinVersionKey],
		TLSCipherSuitesKey, desired.Data[TLSCipherSuitesKey],
	)

	err = reconciler.NewOwnerlessUpdater(desired).Reconcile(ctx, rm.k8sClient, rm.scheme)
	// Handle create / update errors that can happen due to a stale cache by
	// retrying after some time.
	if apierrors.IsAlreadyExists(err) || apierrors.IsConflict(err) {
		logger.V(3).Info("skipping reconcile error", "err", err)
		return ctrl.Result{RequeueAfter: 2 * time.Second}, nil
	}
	if err != nil {
		return ctrl.Result{}, err
	}

	// The adjustments made to the cluster TLS profile are recorded as warning
	// events rather than logged: an administrator who set an unsupported
	// value needs to see that it isn't honored. Only the reconciliations
	// which change the data emit them, so a blocked rollout doesn't repeat
	// the same events every few seconds.
	for _, w := range tlsConfig.warnings {
		rm.recorder.Eventf(desired, nil, corev1.EventTypeWarning, TLSProfileAdjustedReason, "Configure",
			"The cluster TLS profile has been adjusted for the admission webhook: %s", w)
	}

	return rm.rolloutAdmissionWebhook(ctx, logger, desired)
}

// desiredConfigMap returns the ConfigMap to apply for the given TLS
// configuration, or nil when the existing one is already up to date and
// nothing needs to be written.
//
// The existing ConfigMap is up to date when it holds the desired values and
// records a trustworthy time at which they were last updated, that is a time
// which can be parsed and doesn't lie in the future. A time in the future
// (clock jump, manual edit) would mark every replacement pod as outdated and
// the admission webhook pods would be evicted in a loop until the wall clock
// catches up; rewriting the annotation with the current time instead rolls
// the pods out once, which is bounded.
//
// existing may be empty, in which case a ConfigMap is always returned.
func desiredConfigMap(existing *corev1.ConfigMap, namespace string, cfg webhookTLSConfig, now time.Time) *corev1.ConfigMap {
	desired := newEnvVarsConfigMap(namespace, cfg, now.Format(time.RFC3339))

	if existing.Annotations[ConfigHashAnnotation] != desired.Annotations[ConfigHashAnnotation] {
		return desired
	}

	// Don't trust the hash annotation alone, the data could have been edited.
	// Only the keys managed by the operator are compared: server-side apply
	// preserves keys added by other field managers and they don't affect the
	// admission webhook arguments.
	managed := make(map[string]string, len(desired.Data))
	for k := range desired.Data {
		if v, found := existing.Data[k]; found {
			managed[k] = v
		}
	}
	if hashData(managed) != desired.Annotations[ConfigHashAnnotation] {
		return desired
	}

	t, err := time.Parse(time.RFC3339, existing.Annotations[ConfigUpdatedAtAnnotation])
	if err != nil || t.After(now) {
		return desired
	}

	return nil
}

// rolloutAdmissionWebhook evicts, one at a time, the admission webhook pods
// whose container started before the update time recorded in the ConfigMap.
func (rm resourceManager) rolloutAdmissionWebhook(ctx context.Context, logger logr.Logger, cm *corev1.ConfigMap) (ctrl.Result, error) {
	updatedAt, err := time.Parse(time.RFC3339, cm.Annotations[ConfigUpdatedAtAnnotation])
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("failed to parse the %s annotation of the %s configmap: %w", ConfigUpdatedAtAnnotation, cm.Name, err)
	}

	pods := &corev1.PodList{}
	if err := rm.apiReader.List(ctx, pods,
		client.InNamespace(rm.namespace),
		client.MatchingLabels{"app.kubernetes.io/name": AdmissionWebhookName},
	); err != nil {
		return ctrl.Result{}, fmt.Errorf("failed to list the admission webhook pods: %w", err)
	}

	stale, inProgress := classifyPods(pods.Items, updatedAt)
	if len(stale) == 0 {
		return ctrl.Result{}, nil
	}

	if inProgress != "" {
		// Keep a single disruption in flight: wait until the previously
		// evicted pod is gone and its replacement is ready.
		logger.V(1).Info("waiting for the admission webhook rollout to progress", "pod", inProgress, "outdated", len(stale))
		return ctrl.Result{RequeueAfter: rolloutRequeueDelay}, nil
	}

	pod := stale[0]
	eviction := &policyv1.Eviction{
		ObjectMeta: metav1.ObjectMeta{Name: pod.Name, Namespace: pod.Namespace},
	}
	err = rm.k8sClient.SubResource("eviction").Create(ctx, pod, eviction)
	switch {
	case err == nil:
		logger.Info("evicted admission webhook pod running with an outdated configuration", "pod", pod.Name)
		rm.recorder.Eventf(cm, pod, corev1.EventTypeNormal, PodEvictedReason, "Evict",
			"Evicted pod %s which runs with an outdated TLS configuration", pod.Name)
		return ctrl.Result{RequeueAfter: rolloutRequeueDelay}, nil

	case apierrors.IsNotFound(err):
		return ctrl.Result{RequeueAfter: time.Second}, nil

	case apierrors.IsTooManyRequests(err):
		// The eviction would violate the pod disruption budget (e.g. on a
		// single-node cluster where only one replica can run).
		logger.V(1).Info("eviction of admission webhook pod refused", "pod", pod.Name, "err", err)
		rm.recorder.Eventf(cm, pod, corev1.EventTypeWarning, RolloutBlockedReason, "Evict",
			"Can't evict pod %s which runs with an outdated TLS configuration: %s", pod.Name, err.Error())
		return ctrl.Result{RequeueAfter: blockedRequeueDelay}, nil

	default:
		return ctrl.Result{}, fmt.Errorf("failed to evict the admission webhook pod %s: %w", pod.Name, err)
	}
}

// classifyPods returns the pods whose webhook container started at or before
// updatedAt (oldest first) and the name of a pod whose state indicates that
// a rollout step is in progress (empty if none).
//
// A pod is in progress when it's terminating or when it was created after
// updatedAt and isn't ready yet. Pods created before updatedAt which aren't
// running (e.g. pending because of the anti-affinity rules) don't block the
// rollout: the pod disruption budget decides whether an eviction is allowed.
//
// The comparison relies on the clocks of the operator, the API server and the
// kubelet being reasonably synchronized. A pod started during the same second
// as updatedAt is considered outdated, at worst it's evicted once more.
func classifyPods(pods []corev1.Pod, updatedAt time.Time) ([]*corev1.Pod, string) {
	var (
		stale      []*corev1.Pod
		startTimes = map[string]time.Time{}
		inProgress string
	)

	for i := range pods {
		pod := &pods[i]
		if pod.DeletionTimestamp != nil {
			inProgress = pod.Name
			continue
		}

		startedAt, running := webhookContainerStartTime(pod)
		if running && !startedAt.After(updatedAt) {
			stale = append(stale, pod)
			startTimes[pod.Name] = startedAt
			continue
		}

		if !isPodReady(pod) && pod.CreationTimestamp.After(updatedAt) {
			inProgress = pod.Name
		}
	}

	slices.SortStableFunc(stale, func(a, b *corev1.Pod) int {
		return startTimes[a.Name].Compare(startTimes[b.Name])
	})

	return stale, inProgress
}

func webhookContainerStartTime(pod *corev1.Pod) (time.Time, bool) {
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.Name != AdmissionWebhookName {
			continue
		}
		if cs.State.Running == nil {
			return time.Time{}, false
		}
		return cs.State.Running.StartedAt.Time, true
	}

	return time.Time{}, false
}

func isPodReady(pod *corev1.Pod) bool {
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady {
			return c.Status == corev1.ConditionTrue
		}
	}

	return false
}
