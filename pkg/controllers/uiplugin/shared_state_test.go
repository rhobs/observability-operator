package uiplugin

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
	"gotest.tools/v3/assert"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

// sharedTestSignals returns one contributor per signal type. The slice order is
// deliberately not the order of the CR names, so tests exercise the sort.
func sharedTestSignals(t *testing.T) []sharedSignal {
	t.Helper()
	monitoring := pluginConfigPerses.DeepCopy()
	monitoring.Name = "custom-monitoring"
	monitoring.Spec.Type = uiv1alpha1.TypeMonitoring
	monitoringInfo, err := createMonitoringPluginInfo(monitoring, "operator", monitoring.Name, "image", nil, "health", "perses")
	assert.NilError(t, err)
	tracing := placementPlugin("distributed-tracing", nil)
	tracing.Spec.Type = uiv1alpha1.TypeDistributedTracing
	tracing.Spec.DistributedTracing = &uiv1alpha1.DistributedTracingConfig{Timeout: "60s"}
	tracingInfo, err := createDistributedTracingPluginInfo(tracing, "operator", tracing.Name, "image", nil)
	assert.NilError(t, err)
	troubleshooting := placementPlugin("troubleshooting-panel", nil)
	troubleshooting.Spec.Type = uiv1alpha1.TypeTroubleshootingPanel
	troubleshooting.Spec.TroubleshootingPanel = &uiv1alpha1.TroubleshootingPanelConfig{Timeout: "45s", EnableAgentNavigation: true}
	troubleshootingInfo, err := createTroubleshootingPanelPluginInfo(troubleshooting, "operator", troubleshooting.Name, "image", nil)
	assert.NilError(t, err)
	logging := placementPlugin("logging", nil)
	logging.Spec.Type = uiv1alpha1.TypeLogging
	logging.Spec.Logging = &uiv1alpha1.LoggingConfig{Timeout: "30", LogsLimit: 1000, Schema: "select", ShowTimezoneSelector: true}
	loggingYAML, err := marshalLoggingPluginConfig(logging.Spec.Logging)
	assert.NilError(t, err)
	// Logging cluster discovery is resolved before entering the pure renderer.
	loggingInfo := &UIPluginInfo{
		Name: "logging", ResourceNamespace: "operator",
		ConfigMap: &corev1.ConfigMap{Data: map[string]string{"config.yaml": loggingYAML}},
		Proxies: []PluginProxy{
			{Alias: sharedBackendAlias, ServiceName: "loki-gateway-http", ServiceNamespace: "openshift-logging", ServicePort: 8080, Authorize: true},
			{Alias: korrel8rName, ServiceName: korrel8rName, ServiceNamespace: "operator", ServicePort: port, Authorize: true},
		},
		ClusterRoles: []*rbacv1.ClusterRole{loggingClusterRole("application")},
	}
	return []sharedSignal{{Plugin: monitoring, Info: monitoringInfo}, {Plugin: logging, Info: loggingInfo}, {Plugin: tracing, Info: tracingInfo}, {Plugin: troubleshooting, Info: troubleshootingInfo}}
}

func assertNoErrors(t *testing.T, errs []error) {
	t.Helper()
	assert.Assert(t, len(errs) == 0, "unexpected errors: %v", errs)
}

func sharedFeatureFlags(info *UIPluginInfo) map[string]bool {
	features := map[string]bool{}
	for _, arg := range info.ExtraArgs {
		if !strings.HasPrefix(arg, "-features=") {
			continue
		}
		for _, flag := range strings.Split(strings.TrimPrefix(arg, "-features="), ",") {
			features[flag] = true
		}
	}
	return features
}

func sharedConfigYAML(t *testing.T, state *sharedState) map[string]any {
	t.Helper()
	config := map[string]any{}
	assert.NilError(t, yaml.Unmarshal([]byte(state.Info.ConfigMap.Data["config.yaml"]), &config))
	return config
}

func sharedProxiesByAlias(t *testing.T, state *sharedState) map[string]PluginProxy {
	t.Helper()
	proxies := map[string]PluginProxy{}
	for _, proxy := range state.Info.Proxies {
		_, duplicate := proxies[proxy.Alias]
		assert.Assert(t, !duplicate, "duplicate proxy alias %q", proxy.Alias)
		proxies[proxy.Alias] = proxy
	}
	return proxies
}

func TestRenderSharedStatePresenceCombinations(t *testing.T) {
	for mask := 0; mask < 16; mask++ {
		t.Run(fmt.Sprintf("presence-%04b", mask), func(t *testing.T) {
			all := sharedTestSignals(t)
			state, errs := renderSharedState(selectedSignals(all, mask), "operator", "merged-image")
			assertNoErrors(t, errs)
			if mask == 0 {
				assert.Assert(t, state == nil)
				return
			}
			assertSharedInfo(t, state)
			assertSignalPresence(t, state, mask)
			assertSharedProxies(t, state, mask)
			if mask&1 != 0 || mask&4 != 0 {
				assert.Assert(t, state.Placement != nil)
			}
			assertOrderIndependent(t, all, mask, state)
		})
	}
}

// selectedSignals keeps the signals selected by the presence bitmask.
func selectedSignals(all []sharedSignal, mask int) []sharedSignal {
	var signals []sharedSignal
	for i, signal := range all {
		if mask&(1<<i) != 0 {
			signals = append(signals, signal)
		}
	}
	return signals
}

func assertSharedInfo(t *testing.T, state *sharedState) {
	t.Helper()
	assert.Equal(t, state.Info.Name, sharedPluginName)
	assert.Equal(t, state.Info.ConsoleName, "monitoring-console-plugin")
	assert.Equal(t, state.Info.Image, "merged-image")
	assert.Equal(t, state.Info.ConfigMap.Name, sharedConfigMapName)
}

// assertSignalPresence checks that the selected signals appear as feature flags and
// config sections, and that monitoring contributes a flag but no section.
func assertSignalPresence(t *testing.T, state *sharedState, mask int) {
	t.Helper()
	config := sharedConfigYAML(t, state)
	features := sharedFeatureFlags(&state.Info)
	for i, check := range []struct{ feature, section string }{
		{"perses-dashboards", ""},
		{"logging", "logging"},
		{"tracing", "distributedTracing"},
		{"troubleshooting", "troubleshootingPanel"},
	} {
		assert.Equal(t, features[check.feature], mask&(1<<i) != 0)
		if check.section != "" {
			_, present := config[check.section]
			assert.Equal(t, present, mask&(1<<i) != 0)
		}
	}
	assert.Equal(t, features["agent-navigation"], mask&8 != 0)
	_, unsupported := config["monitoring"]
	assert.Assert(t, !unsupported)
}

func assertSharedProxies(t *testing.T, state *sharedState, mask int) {
	t.Helper()
	proxies := sharedProxiesByAlias(t, state)
	assert.DeepEqual(t, proxies[sharedBackendAlias], PluginProxy{
		Alias: sharedBackendAlias, ServiceName: sharedPluginName, ServiceNamespace: "operator", ServicePort: port, Authorize: true,
	})
	if mask&1 != 0 {
		assert.Equal(t, proxies[persesServiceName].ServiceName, persesServiceName)
	}
	if mask&2 != 0 {
		// Logging's own backend becomes the Loki proxy, and does not replace the
		// shared backend.
		assert.DeepEqual(t, proxies[sharedLoggingAlias], PluginProxy{
			Alias: sharedLoggingAlias, ServiceName: "loki-gateway-http", ServiceNamespace: "openshift-logging", ServicePort: 8080, Authorize: true,
		})
	}
	// Only the troubleshooting feature calls Korrel8r; Logging's legacy link
	// to it is not carried into the shared frontend.
	_, korrel8r := proxies[korrel8rName]
	assert.Equal(t, korrel8r, mask&8 != 0)
	if korrel8r {
		assert.Equal(t, proxies[korrel8rName].ServiceName, korrel8rName)
	}
}

// Images without per-signal timeouts parse config.yaml strictly and reject the
// distributedTracing and troubleshootingPanel keys, even with an empty value.
func TestRenderSharedStateOmitsUnconfiguredSections(t *testing.T) {
	signals := sharedTestSignals(t)
	for _, signal := range signals[2:] {
		signal.Info.ConfigMap.Data["config.yaml"] = ""
	}
	state, errs := renderSharedState(signals, "operator", "image")
	assertNoErrors(t, errs)
	config := sharedConfigYAML(t, state)
	assert.DeepEqual(t, slices.Sorted(maps.Keys(config)), []string{"logging"})
	features := sharedFeatureFlags(&state.Info)
	assert.Assert(t, features["tracing"] && features["troubleshooting"], "unconfigured signals keep their features")
}

// assertOrderIndependent re-renders the reversed input and expects the same state, and
// checks the render did not mutate the CRs.
func assertOrderIndependent(t *testing.T, all []sharedSignal, mask int, state *sharedState) {
	t.Helper()
	signals := selectedSignals(all, mask)
	for i, j := 0, len(signals)-1; i < j; i, j = i+1, j-1 {
		signals[i], signals[j] = signals[j], signals[i]
	}
	again, errs := renderSharedState(signals, "operator", "merged-image")
	assertNoErrors(t, errs)
	assert.DeepEqual(t, again, state)
	assert.DeepEqual(t, all, sharedTestSignals(t))
}

func TestRenderSharedStateConfigurationAndRBAC(t *testing.T) {
	signals := sharedTestSignals(t)
	state, errs := renderSharedState(signals, "operator", "image")
	assertNoErrors(t, errs)

	var config struct {
		Logging struct {
			Timeout   string `yaml:"timeout"`
			LogsLimit int    `yaml:"logsLimit"`
		} `yaml:"logging"`
		Tracing struct {
			Timeout string `yaml:"timeout"`
		} `yaml:"distributedTracing"`
		Troubleshooting struct {
			Timeout string `yaml:"timeout"`
		} `yaml:"troubleshootingPanel"`
	}
	assert.NilError(t, yaml.Unmarshal([]byte(state.Info.ConfigMap.Data["config.yaml"]), &config))
	assert.Equal(t, config.Logging.Timeout, "30s")
	assert.Equal(t, config.Logging.LogsLimit, 1000)
	assert.Equal(t, config.Tracing.Timeout, "60s")
	assert.Equal(t, config.Troubleshooting.Timeout, "45s")

	assert.Equal(t, len(state.RBAC), 6)
	for _, object := range state.RBAC {
		// Logging tenant roles are bound to tenant users, not to the frontend SA.
		assert.Assert(t, !strings.HasPrefix(object.GetName(), "cluster-logging-"),
			"logging tenant roles stay with the per-CR path, got %s", object.GetName())
		switch typed := object.(type) {
		case *rbacv1.RoleBinding:
			assert.Equal(t, typed.Subjects[0].Name, sharedServiceAccountName)
			assert.Equal(t, typed.Namespace, "openshift-monitoring")
		case *rbacv1.ClusterRoleBinding:
			assert.Equal(t, typed.Subjects[0].Name, sharedServiceAccountName)
			assert.Equal(t, typed.Namespace, "")
		case *rbacv1.ClusterRole:
			assert.Equal(t, typed.Namespace, "")
		default:
			t.Fatalf("unexpected shared RBAC object %T", object)
		}
	}

	// Returned API objects must not alias the prepared input objects.
	for _, object := range state.RBAC {
		object.SetLabels(map[string]string{"changed": "true"})
	}
	state.Info.TLSCiphers = append(state.Info.TLSCiphers, "changed")
	assert.DeepEqual(t, signals, sharedTestSignals(t))
}

// TestRenderSharedStateDeploymentWiring checks the rendered state against the
// builders that turn it into API objects. The renderer picks the fixed shared names,
// so the Deployment must mount the rendered ConfigMap rather than a same-named one.
func TestRenderSharedStateDeploymentWiring(t *testing.T) {
	state, errs := renderSharedState(sharedTestSignals(t), "operator", "merged-image")
	assertNoErrors(t, errs)

	deployment := newDeployment(state.Info, "operator", state.Placement)
	assert.Equal(t, deployment.Name, sharedPluginName)
	assert.Equal(t, deployment.Spec.Template.Spec.ServiceAccountName, sharedServiceAccountName)

	var configVolume, servingCertSecret string
	var configMountPath string
	for _, volume := range deployment.Spec.Template.Spec.Volumes {
		if volume.ConfigMap != nil {
			configVolume = volume.ConfigMap.Name
		}
		if volume.Secret != nil {
			servingCertSecret = volume.Secret.SecretName
		}
	}
	for _, mount := range deployment.Spec.Template.Spec.Containers[0].VolumeMounts {
		if mount.Name == "plugin-config" {
			configMountPath = mount.MountPath
		}
	}
	assert.Equal(t, configVolume, state.Info.ConfigMap.Name)
	assert.Equal(t, configVolume, sharedConfigMapName)
	assert.Equal(t, configMountPath, strings.TrimSuffix(strings.TrimPrefix(sharedPluginConfigArg, sharedPluginConfigFlag), "/config.yaml"))

	service := newService(state.Info, "operator")
	assert.Equal(t, service.Name, sharedPluginName)
	assert.Equal(t, servingCertSecret, service.Annotations["service.beta.openshift.io/serving-cert-secret-name"])
	ports := map[string]int32{}
	for _, servicePort := range service.Spec.Ports {
		ports[servicePort.Name] = servicePort.Port
	}
	for _, proxy := range state.Info.Proxies {
		if proxy.ServiceName != sharedPluginName {
			continue
		}
		assert.Equal(t, ports[proxy.Alias], proxy.ServicePort)
	}
}

func TestRenderSharedStateConfigurationAndRBACPlacement(t *testing.T) {
	signals := sharedTestSignals(t)
	signals[0].Plugin.Spec.Deployment = &uiv1alpha1.DeploymentConfig{
		NodeSelector: map[string]string{"pool": "common"},
	}
	signals[1].Plugin.Spec.Deployment = &uiv1alpha1.DeploymentConfig{
		NodeSelector: map[string]string{"zone": "east"},
		Tolerations: []corev1.Toleration{{
			Key: "dedicated", Operator: corev1.TolerationOpEqual, Value: "observability", Effect: corev1.TaintEffectNoSchedule,
		}},
	}
	state, errs := renderSharedState(signals, "operator", "image")
	assertNoErrors(t, errs)
	assert.DeepEqual(t, state.Placement, &uiv1alpha1.DeploymentConfig{
		NodeSelector: map[string]string{"pool": "common", "zone": "east"},
		Tolerations: []corev1.Toleration{{
			Key: "dedicated", Operator: corev1.TolerationOpEqual, Value: "observability", Effect: corev1.TaintEffectNoSchedule,
		}},
	})
}

// TestRenderSharedStateProxyRewrites pins the retargeting of the proxies a CR serves
// itself, including CRs named after a sibling service.
func TestRenderSharedStateProxyRewrites(t *testing.T) {
	acmMonitoring := pluginConfigAll.DeepCopy()
	acmMonitoring.Name = "perses"
	acmMonitoring.Spec.Type = uiv1alpha1.TypeMonitoring
	acmInfo, err := createMonitoringPluginInfo(acmMonitoring, "operator", acmMonitoring.Name, "image", nil, "health", "perses")
	assert.NilError(t, err)

	namedKorrel8r := placementPlugin(korrel8rName, nil)
	namedKorrel8r.Spec.Type = uiv1alpha1.TypeTroubleshootingPanel
	namedKorrel8r.Spec.TroubleshootingPanel = &uiv1alpha1.TroubleshootingPanelConfig{Timeout: "45s"}
	namedKorrel8rInfo, err := createTroubleshootingPanelPluginInfo(namedKorrel8r, "operator", namedKorrel8r.Name, "image", nil)
	assert.NilError(t, err)

	state, errs := renderSharedState([]sharedSignal{{Plugin: acmMonitoring, Info: acmInfo}, {Plugin: namedKorrel8r, Info: namedKorrel8rInfo}}, "operator", "image")
	assertNoErrors(t, errs)
	proxies := sharedProxiesByAlias(t, state)

	// The CR's own ACM proxies move to the shared deployment.
	assert.Equal(t, proxies[alertmanagerProxyAlias].ServiceName, sharedPluginName)
	assert.Equal(t, proxies[thanosProxyAlias].ServiceName, sharedPluginName)
	// Proxies to other backends keep their target even though the CR is named after them.
	assert.Equal(t, proxies[persesServiceName].ServiceName, persesServiceName)
	assert.Equal(t, proxies[korrel8rName].ServiceName, korrel8rName)
	assert.Equal(t, proxies[sharedBackendAlias].ServiceName, sharedPluginName)
}

// TestRenderSharedStateDisabledMonitoring covers the CR that contributes nothing
// because all its own features are disabled.
func TestRenderSharedStateDisabledMonitoring(t *testing.T) {
	disabled := pluginConfigPerses.DeepCopy()
	disabled.Name = "disabled-monitoring"
	disabled.Spec.Type = uiv1alpha1.TypeMonitoring
	disabled.Spec.Monitoring = &uiv1alpha1.MonitoringConfig{}
	disabledInfo, err := createMonitoringPluginInfo(disabled, "operator", disabled.Name, "image", nil, "health", "perses")
	assert.Assert(t, err != nil)
	assert.Assert(t, disabledInfo.AreMonitoringFeatsDisabled)

	state, errs := renderSharedState([]sharedSignal{{Plugin: disabled, Info: disabledInfo}}, "operator", "image")
	assertNoErrors(t, errs)
	assert.Assert(t, state == nil, "a CR with all features disabled wants nothing shared")

	// Alongside other contributors it adds nothing of its own.
	signals := append([]sharedSignal{{Plugin: disabled, Info: disabledInfo}}, sharedTestSignals(t)[1:]...)
	state, errs = renderSharedState(signals, "operator", "image")
	assertNoErrors(t, errs)
	features := sharedFeatureFlags(&state.Info)
	assert.Equal(t, features["perses-dashboards"], false, "a disabled CR must not contribute features")
	assert.Equal(t, features["logging"], true)
	_, persesProxy := sharedProxiesByAlias(t, state)[persesServiceName]
	assert.Assert(t, !persesProxy, "a disabled CR must not contribute proxies")
}

func TestRenderSharedStateTLS(t *testing.T) {
	signals := sharedTestSignals(t)
	for i := range signals {
		signals[i].Info.TLSMinVersion = "VersionTLS12"
		signals[i].Info.TLSCiphers = []string{"ECDHE-RSA-AES128-GCM-SHA256", "ECDHE-RSA-AES256-GCM-SHA384"}
	}
	// Cipher order is not part of the setting, so a reordered list is not a conflict.
	signals[3].Info.TLSCiphers = []string{"ECDHE-RSA-AES256-GCM-SHA384", "ECDHE-RSA-AES128-GCM-SHA256"}
	state, errs := renderSharedState(signals, "operator", "image")
	assertNoErrors(t, errs)
	assert.Equal(t, state.Info.TLSMinVersion, "VersionTLS12")
	assert.DeepEqual(t, state.Info.TLSCiphers, []string{"ECDHE-RSA-AES128-GCM-SHA256", "ECDHE-RSA-AES256-GCM-SHA384"})
}

func TestRenderSharedStatePlacementConflict(t *testing.T) {
	signals := sharedTestSignals(t)[:2]
	signals[0].Plugin.Spec.Deployment = &uiv1alpha1.DeploymentConfig{NodeSelector: map[string]string{"zone": "east"}}
	signals[1].Plugin.Spec.Deployment.NodeSelector = map[string]string{"zone": "west"}
	state, errs := renderSharedState(signals, "operator", "image")
	assert.Equal(t, len(errs), 1)
	assert.Assert(t, state != nil, "a conflict keeps the rest of the state")
	assert.Assert(t, state.Placement == nil, "a conflict leaves the live placement alone")
	assert.Assert(t, state.Info.ConfigMap != nil)

	var conflict placementConflict
	assert.Assert(t, errors.As(errs[0], &conflict), "expected a placementConflict, got %T", errs[0])
	assert.DeepEqual(t, conflict.Contributors, []placementContributor{
		{Name: "custom-monitoring", Value: "east"}, {Name: "logging", Value: "west"},
	})
}

func TestRenderSharedStateRejectsInvalidContributions(t *testing.T) {
	for _, tc := range []struct {
		name    string
		mutate  func(signals []sharedSignal) []sharedSignal
		message string
	}{
		{
			name:    "missing plugin",
			mutate:  func(signals []sharedSignal) []sharedSignal { signals[0].Plugin = nil; return signals },
			message: "shared signal requires a UIPlugin and resolved plugin info",
		},
		{
			name:    "missing info",
			mutate:  func(signals []sharedSignal) []sharedSignal { signals[0].Info = nil; return signals },
			message: "shared signal requires a UIPlugin and resolved plugin info",
		},
		{
			name:    "duplicate signal",
			mutate:  func(signals []sharedSignal) []sharedSignal { return append(signals, signals[0]) },
			message: "multiple contributors for shared signal",
		},
		{
			name: "unsupported type",
			mutate: func(signals []sharedSignal) []sharedSignal {
				signals[0].Plugin.Spec.Type = "Unsupported"
				return signals
			},
			message: "unsupported shared signal",
		},
		{
			name: "invalid YAML",
			mutate: func(signals []sharedSignal) []sharedSignal {
				signals[1].Info.ConfigMap.Data["config.yaml"] = "["
				return signals
			},
			message: "UIPlugin logging configuration",
		},
		{
			name: "proxy conflict",
			mutate: func(signals []sharedSignal) []sharedSignal {
				signals[2].Info.Proxies = append(signals[2].Info.Proxies, PluginProxy{Alias: sharedLoggingAlias, ServiceName: "other-loki", ServiceNamespace: "operator", ServicePort: 8080})
				return signals
			},
			message: `conflicting proxy alias "loki"`,
		},
		{
			name: "unknown argument",
			mutate: func(signals []sharedSignal) []sharedSignal {
				signals[0].Info.ExtraArgs = append(signals[0].Info.ExtraArgs, "-unknown=value")
				return signals
			},
			message: `unsupported shared argument "-unknown=value"`,
		},
		{
			name: "RBAC conflict",
			mutate: func(signals []sharedSignal) []sharedSignal {
				signals[2].Info.RoleBinding = signals[3].Info.RoleBinding.DeepCopy()
				signals[2].Info.RoleBinding.RoleRef.Name = "other-role"
				return signals
			},
			message: "conflicting shared RBAC object RoleBinding openshift-monitoring/monitoring-alertmanager-view-rolebinding",
		},
		{
			name: "TLS conflict",
			mutate: func(signals []sharedSignal) []sharedSignal {
				signals[0].Info.TLSMinVersion = "VersionTLS13"
				return signals
			},
			message: "inconsistent shared TLS settings",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state, errs := renderSharedState(tc.mutate(sharedTestSignals(t)), "operator", "image")
			assert.Assert(t, state == nil, "invalid contributions render no state")
			assert.Equal(t, len(errs), 1)
			assert.ErrorContains(t, errs[0], tc.message)
		})
	}
}

func TestRenderSharedStateMonitoringAndDeduplication(t *testing.T) {
	signals := sharedTestSignals(t)
	monitoring := pluginConfigAll.DeepCopy()
	monitoring.Name = "custom-monitoring"
	monitoring.Spec.Type = uiv1alpha1.TypeMonitoring
	info, err := createMonitoringPluginInfo(monitoring, "operator", monitoring.Name, "image", []string{"perses-dashboards"}, "health", "perses")
	assert.NilError(t, err)
	signals[0] = sharedSignal{Plugin: monitoring, Info: info}
	// Identical desired objects contributed more than once are emitted once.
	role := signals[2].Info.ClusterRoles[0].DeepCopy()
	signals[3].Info.ClusterRoles = append(signals[3].Info.ClusterRoles, role)
	state, errs := renderSharedState(signals, "operator", "image")
	assertNoErrors(t, errs)
	assert.Equal(t, len(state.RBAC), 6)
	featureArgs := 0
	for _, arg := range state.Info.ExtraArgs {
		if strings.HasPrefix(arg, "-features=") {
			featureArgs++
			assert.Equal(t, strings.Count(arg, "perses-dashboards"), 1)
			assert.Assert(t, strings.Contains(arg, "cluster-health-analyzer"))
			assert.Assert(t, strings.Contains(arg, "acm-alerting"))
		}
	}
	assert.Equal(t, featureArgs, 1)
	for _, proxy := range state.Info.Proxies {
		if proxy.Alias == alertmanagerProxyAlias || proxy.Alias == thanosProxyAlias {
			assert.Equal(t, proxy.ServiceName, sharedPluginName)
		}
		if proxy.Alias == sharedLoggingAlias {
			assert.Equal(t, proxy.ServiceName, "loki-gateway-http")
			assert.Equal(t, proxy.ServiceNamespace, "openshift-logging")
		}
	}
	assert.Assert(t, strings.Contains(strings.Join(state.Info.ExtraArgs, " "), "-alertmanager="+monitoring.Spec.Monitoring.ACM.Alertmanager.Url))
}
