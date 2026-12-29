package operatorconfig

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr"
	configv1 "github.com/openshift/api/config/v1"
	"gotest.tools/v3/assert"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/events"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const testNamespace = "coo"

var (
	t0 = time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	// t1 is the time of the reconciliation.
	t1 = t0.Add(time.Hour)
)

type testEnv struct {
	rm        *resourceManager
	client    client.Client
	recorder  *events.FakeRecorder
	evictions []string
	// applies counts the writes to the ConfigMap.
	applies int
}

// newTestEnv returns a resource manager backed by a fake client. evictErr is
// returned by the eviction subresource.
func newTestEnv(t *testing.T, profile configv1.TLSProfileSpec, evictErr error, objs ...client.Object) *testEnv {
	t.Helper()

	scheme := runtime.NewScheme()
	assert.NilError(t, clientgoscheme.AddToScheme(scheme))

	env := &testEnv{recorder: events.NewFakeRecorder(10)}
	env.client = fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(objs...).
		WithInterceptorFuncs(interceptor.Funcs{
			Apply: func(ctx context.Context, c client.WithWatch, obj runtime.ApplyConfiguration, opts ...client.ApplyOption) error {
				env.applies++
				// The fake client can't decode the response into the generic
				// wrapper used by the reconciler. Use an equivalent generated
				// configuration instead.
				raw, err := json.Marshal(obj)
				if err != nil {
					return err
				}
				config := &corev1ac.ConfigMapApplyConfiguration{}
				if err := json.Unmarshal(raw, config); err != nil {
					return err
				}
				return c.Apply(ctx, config, opts...)
			},
			SubResourceCreate: func(ctx context.Context, c client.Client, subResourceName string, obj client.Object, subResource client.Object, opts ...client.SubResourceCreateOption) error {
				if subResourceName != "eviction" {
					return c.SubResource(subResourceName).Create(ctx, obj, subResource, opts...)
				}
				ev, ok := subResource.(*policyv1.Eviction)
				assert.Assert(t, ok)
				env.evictions = append(env.evictions, ev.Name)
				return evictErr
			},
		}).
		Build()

	env.rm = &resourceManager{
		k8sClient:  env.client,
		apiReader:  env.client,
		scheme:     scheme,
		logger:     logr.Discard(),
		recorder:   env.recorder,
		namespace:  testNamespace,
		tlsProfile: profile,
		now:        func() time.Time { return t1 },
	}

	return env
}

func (env *testEnv) reconcile(t *testing.T) ctrl.Result {
	t.Helper()
	res, err := env.rm.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: AdmissionWebhookEnvVarsConfigMapName},
	})
	assert.NilError(t, err)
	return res
}

func (env *testEnv) configMap(t *testing.T) *corev1.ConfigMap {
	t.Helper()
	cm := &corev1.ConfigMap{}
	assert.NilError(t, env.client.Get(context.Background(), types.NamespacedName{Namespace: testNamespace, Name: AdmissionWebhookEnvVarsConfigMapName}, cm))
	return cm
}

func (env *testEnv) events() []string {
	var evts []string
	for {
		select {
		case e := <-env.recorder.Events:
			evts = append(evts, e)
		default:
			return evts
		}
	}
}

// existingConfigMap returns the ConfigMap rendered for the given profile and
// last updated at t0.
func existingConfigMap(t *testing.T, profile configv1.TLSProfileSpec) *corev1.ConfigMap {
	t.Helper()
	cfg, err := newWebhookTLSConfig(profile)
	assert.NilError(t, err)
	cm := newEnvVarsConfigMap(testNamespace, cfg, t0.Format(time.RFC3339))
	cm.Labels = map[string]string{"app.kubernetes.io/managed-by": "observability-operator"}
	return cm
}

type podOpt func(*corev1.Pod)

func startedAt(ts time.Time) podOpt {
	return func(p *corev1.Pod) {
		p.Status.ContainerStatuses = []corev1.ContainerStatus{{
			Name:  AdmissionWebhookName,
			State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: metav1.NewTime(ts)}},
		}}
		p.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}
	}
}

func createdAt(ts time.Time) podOpt {
	return func(p *corev1.Pod) { p.CreationTimestamp = metav1.NewTime(ts) }
}

func terminating() podOpt {
	return func(p *corev1.Pod) {
		now := metav1.NewTime(t1)
		p.DeletionTimestamp = &now
		p.Finalizers = []string{"test"}
	}
}

func webhookPod(name string, opts ...podOpt) *corev1.Pod {
	p := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: testNamespace,
			Labels:    map[string]string{"app.kubernetes.io/name": AdmissionWebhookName},
		},
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

var (
	intermediate = configv1.TLSProfileSpec{}
	modern       = *configv1.TLSProfiles[configv1.TLSProfileModernType]
)

func TestReconcileConfigMap(t *testing.T) {
	t.Run("creates the configmap", func(t *testing.T) {
		env := newTestEnv(t, intermediate, nil)
		res := env.reconcile(t)
		assert.Equal(t, res, ctrl.Result{})

		cm := env.configMap(t)
		assert.Equal(t, cm.Data[TLSMinVersionKey], "VersionTLS12")
		assert.Equal(t, cm.Data[TLSCipherSuitesKey], strings.Join(intermediateCiphers, ","))
		assert.Equal(t, cm.Annotations[ConfigUpdatedAtAnnotation], t1.Format(time.RFC3339))
		assert.Equal(t, cm.Annotations[ConfigHashAnnotation], hashData(cm.Data))
		assert.Equal(t, cm.Labels["app.kubernetes.io/managed-by"], "observability-operator")
		assert.Equal(t, len(cm.OwnerReferences), 0)
		assert.Equal(t, env.applies, 1)
	})

	t.Run("keeps the update time when the data is unchanged", func(t *testing.T) {
		env := newTestEnv(t, intermediate, nil, existingConfigMap(t, intermediate))
		env.reconcile(t)

		assert.Equal(t, env.configMap(t).Annotations[ConfigUpdatedAtAnnotation], t0.Format(time.RFC3339))
		// Nothing is written when the ConfigMap is already up to date.
		assert.Equal(t, env.applies, 0)
	})

	t.Run("bumps the update time when the profile changes", func(t *testing.T) {
		env := newTestEnv(t, modern, nil, existingConfigMap(t, intermediate))
		env.reconcile(t)

		cm := env.configMap(t)
		assert.Equal(t, cm.Data[TLSMinVersionKey], "VersionTLS13")
		assert.Equal(t, cm.Annotations[ConfigUpdatedAtAnnotation], t1.Format(time.RFC3339))
	})

	t.Run("corrects drift of the data", func(t *testing.T) {
		existing := existingConfigMap(t, intermediate)
		existing.Data[TLSMinVersionKey] = "VersionTLS13"
		env := newTestEnv(t, intermediate, nil, existing)
		env.reconcile(t)

		cm := env.configMap(t)
		assert.Equal(t, cm.Data[TLSMinVersionKey], "VersionTLS12")
		assert.Equal(t, cm.Annotations[ConfigUpdatedAtAnnotation], t1.Format(time.RFC3339))
	})

	t.Run("ignores keys not managed by the operator", func(t *testing.T) {
		existing := existingConfigMap(t, intermediate)
		existing.Data["EXTRA"] = "value"
		env := newTestEnv(t, intermediate, nil, existing)
		env.reconcile(t)

		assert.Equal(t, env.configMap(t).Annotations[ConfigUpdatedAtAnnotation], t0.Format(time.RFC3339))
	})

	t.Run("bumps the update time when a key is missing", func(t *testing.T) {
		existing := existingConfigMap(t, intermediate)
		delete(existing.Data, TLSCipherSuitesKey)
		env := newTestEnv(t, intermediate, nil, existing)
		env.reconcile(t)

		cm := env.configMap(t)
		assert.Equal(t, cm.Data[TLSCipherSuitesKey], strings.Join(intermediateCiphers, ","))
		assert.Equal(t, cm.Annotations[ConfigUpdatedAtAnnotation], t1.Format(time.RFC3339))
	})

	t.Run("bumps the update time when the annotation is invalid", func(t *testing.T) {
		existing := existingConfigMap(t, intermediate)
		existing.Annotations[ConfigUpdatedAtAnnotation] = "garbage"
		env := newTestEnv(t, intermediate, nil, existing)
		env.reconcile(t)

		assert.Equal(t, env.configMap(t).Annotations[ConfigUpdatedAtAnnotation], t1.Format(time.RFC3339))
	})

	t.Run("resets an update time in the future", func(t *testing.T) {
		// Without the reset, every pod would start before the update time and
		// the controller would evict the webhook pods forever.
		existing := existingConfigMap(t, intermediate)
		existing.Annotations[ConfigUpdatedAtAnnotation] = t1.Add(time.Hour).Format(time.RFC3339)
		env := newTestEnv(t, intermediate, nil, existing,
			webhookPod("a", createdAt(t0), startedAt(t1.Add(time.Second))),
		)
		env.reconcile(t)

		assert.Equal(t, env.configMap(t).Annotations[ConfigUpdatedAtAnnotation], t1.Format(time.RFC3339))
		// The pod started after the reset update time, so it isn't evicted.
		assert.Equal(t, len(env.evictions), 0)
	})

	t.Run("records the adjustments of the cluster TLS profile", func(t *testing.T) {
		profile := configv1.TLSProfileSpec{
			MinTLSVersion: configv1.VersionTLS12,
			Ciphers:       []string{"ECDHE-RSA-AES128-GCM-SHA256", "FOO-BAR"},
		}
		env := newTestEnv(t, profile, nil, existingConfigMap(t, intermediate))
		env.reconcile(t)

		assert.Equal(t, env.configMap(t).Data[TLSCipherSuitesKey], "TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256")
		evts := env.events()
		assert.Equal(t, len(evts), 1, "events: %v", evts)
		assert.Assert(t, strings.HasPrefix(evts[0], "Warning "+TLSProfileAdjustedReason), "event: %s", evts[0])
		assert.Assert(t, strings.Contains(evts[0], `cipher suite "FOO-BAR" isn't supported`), "event: %s", evts[0])

		// The data doesn't change anymore, the events aren't repeated.
		env.reconcile(t)
		assert.Equal(t, len(env.events()), 0)
	})
}

func TestReconcileUnusableTLSProfile(t *testing.T) {
	env := newTestEnv(t,
		configv1.TLSProfileSpec{MinTLSVersion: configv1.VersionTLS12, Ciphers: []string{"FOO-BAR"}},
		nil,
		existingConfigMap(t, intermediate),
		webhookPod("a", createdAt(t0), startedAt(t0)),
	)

	_, err := env.rm.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: AdmissionWebhookEnvVarsConfigMapName},
	})
	assert.ErrorContains(t, err, "no cipher suite supported by the admission webhook")

	// The last known good configuration is left untouched and no pod is
	// evicted.
	cm := env.configMap(t)
	assert.Equal(t, cm.Data[TLSCipherSuitesKey], strings.Join(intermediateCiphers, ","))
	assert.Equal(t, cm.Annotations[ConfigUpdatedAtAnnotation], t0.Format(time.RFC3339))
	assert.Equal(t, len(env.evictions), 0)
}

func TestRolloutAdmissionWebhook(t *testing.T) {
	tooManyRequests := apierrors.NewTooManyRequests("Cannot evict pod as it would violate the pod's disruption budget.", 10)

	for _, tc := range []struct {
		name         string
		profile      configv1.TLSProfileSpec
		pods         []client.Object
		evictErr     error
		expResult    ctrl.Result
		expEvictions []string
		expEvent     string
	}{
		{
			name:      "no pods",
			profile:   modern,
			expResult: ctrl.Result{},
		},
		{
			name:    "pods started after the update",
			profile: intermediate,
			pods: []client.Object{
				webhookPod("a", createdAt(t0), startedAt(t0.Add(time.Second))),
				webhookPod("b", createdAt(t0), startedAt(t0.Add(time.Minute))),
			},
			expResult: ctrl.Result{},
		},
		{
			name:    "evicts the oldest outdated pod only",
			profile: modern,
			pods: []client.Object{
				webhookPod("a", createdAt(t0), startedAt(t0.Add(time.Minute))),
				webhookPod("b", createdAt(t0), startedAt(t0)),
			},
			expResult:    ctrl.Result{RequeueAfter: rolloutRequeueDelay},
			expEvictions: []string{"b"},
			expEvent:     "Normal " + PodEvictedReason,
		},
		{
			name:    "pod started in the same second as the update is outdated",
			profile: modern,
			pods: []client.Object{
				webhookPod("a", createdAt(t0), startedAt(t1)),
			},
			expResult:    ctrl.Result{RequeueAfter: rolloutRequeueDelay},
			expEvictions: []string{"a"},
			expEvent:     "Normal " + PodEvictedReason,
		},
		{
			name:    "waits for terminating pods",
			profile: modern,
			pods: []client.Object{
				webhookPod("a", createdAt(t0), startedAt(t0), terminating()),
				webhookPod("b", createdAt(t0), startedAt(t0)),
			},
			expResult: ctrl.Result{RequeueAfter: rolloutRequeueDelay},
		},
		{
			name:    "waits for the replacement pod to be ready",
			profile: modern,
			pods: []client.Object{
				webhookPod("a", createdAt(t1.Add(time.Second))),
				webhookPod("b", createdAt(t0), startedAt(t0)),
			},
			expResult: ctrl.Result{RequeueAfter: rolloutRequeueDelay},
		},
		{
			name:    "pending pod created before the update doesn't block the rollout",
			profile: modern,
			pods: []client.Object{
				webhookPod("a", createdAt(t0)),
				webhookPod("b", createdAt(t0), startedAt(t0)),
			},
			expResult:    ctrl.Result{RequeueAfter: rolloutRequeueDelay},
			expEvictions: []string{"b"},
			expEvent:     "Normal " + PodEvictedReason,
		},
		{
			name:    "eviction refused by the pod disruption budget",
			profile: modern,
			pods: []client.Object{
				webhookPod("a", createdAt(t0)),
				webhookPod("b", createdAt(t0), startedAt(t0)),
			},
			evictErr:     tooManyRequests,
			expResult:    ctrl.Result{RequeueAfter: blockedRequeueDelay},
			expEvictions: []string{"b"},
			expEvent:     "Warning " + RolloutBlockedReason,
		},
		{
			name:    "pod already gone",
			profile: modern,
			pods: []client.Object{
				webhookPod("a", createdAt(t0), startedAt(t0)),
			},
			evictErr:     apierrors.NewNotFound(schema.GroupResource{Resource: "pods"}, "a"),
			expResult:    ctrl.Result{RequeueAfter: time.Second},
			expEvictions: []string{"a"},
		},
		{
			name:    "ignores other pods",
			profile: modern,
			pods: []client.Object{
				&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "other", Namespace: testNamespace}},
				webhookPod("elsewhere", createdAt(t0), startedAt(t0), func(p *corev1.Pod) { p.Namespace = "other" }),
			},
			expResult: ctrl.Result{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			objs := append([]client.Object{existingConfigMap(t, intermediate)}, tc.pods...)
			env := newTestEnv(t, tc.profile, tc.evictErr, objs...)

			res := env.reconcile(t)
			assert.Equal(t, res, tc.expResult)
			assert.DeepEqual(t, env.evictions, tc.expEvictions)

			evts := env.events()
			if tc.expEvent == "" {
				assert.Equal(t, len(evts), 0, "events: %v", evts)
				return
			}
			assert.Equal(t, len(evts), 1, "events: %v", evts)
			assert.Assert(t, strings.HasPrefix(evts[0], tc.expEvent), "event: %s", evts[0])
		})
	}
}

func TestRolloutAdmissionWebhookError(t *testing.T) {
	env := newTestEnv(t, modern, apierrors.NewInternalError(errors.New("boom")),
		existingConfigMap(t, intermediate),
		webhookPod("a", createdAt(t0), startedAt(t0)),
	)

	_, err := env.rm.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Namespace: testNamespace, Name: AdmissionWebhookEnvVarsConfigMapName},
	})
	assert.ErrorContains(t, err, "failed to evict")
}
