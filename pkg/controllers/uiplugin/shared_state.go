package uiplugin

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	uiv1alpha1 "github.com/rhobs/observability-operator/pkg/apis/uiplugin/v1alpha1"
)

// Fixed names of the shared frontend. The controller reuses them when it takes over
// the shared resources and cleans up the per-CR ones, so they are runtime contract.
const (
	sharedPluginName         = "monitoring"
	sharedServiceAccountName = sharedPluginName + serviceAccountSuffix
	sharedConfigMapName      = sharedPluginName + "-config"
	sharedBackendAlias       = "backend"
	sharedLoggingAlias       = "loki"
	sharedPluginConfigFlag   = "-plugin-config-path="
	sharedPluginConfigArg    = sharedPluginConfigFlag + "/etc/plugin/config/config.yaml"
)

// Monitoring uses dynamic flags and proxies, not a fixed feature or YAML section.
var sharedSignals = map[uiv1alpha1.UIPluginType]struct{ feature, section string }{
	uiv1alpha1.TypeMonitoring:           {},
	uiv1alpha1.TypeLogging:              {feature: "logging", section: "logging"},
	uiv1alpha1.TypeDistributedTracing:   {feature: "tracing", section: "distributedTracing"},
	uiv1alpha1.TypeTroubleshootingPanel: {feature: "troubleshooting", section: "troubleshootingPanel"},
}

// Cluster discovery and compatibility gating are resolved before a signal reaches the
// renderer, which keeps aggregation free of clients and image lookups.
type sharedSignal struct {
	Plugin *uiv1alpha1.UIPlugin
	Info   *UIPluginInfo
	// Support is empty when the compatibility lookup failed; plan.Errors
	// reports that failure.
	Support SupportLevel
}

type sharedState struct {
	Info      UIPluginInfo
	Placement *uiv1alpha1.DeploymentConfig
	RBAC      []client.Object
}

// renderSharedState renders the shared frontend from the contributing CRs. Per-signal
// backends (korrel8r, Perses, the health analyzer) and logging tenant permissions
// remain the caller's responsibility.
//
// The result is one of:
//   - (nil, nil): there are no effective contributors, so nothing shared is desired.
//   - (state, nil): apply the state.
//   - (state, placement conflicts): retain the live Deployment.
//   - (nil, errors): retain all last-known-good resources; this is not withdrawal.
func renderSharedState(signals []sharedSignal, namespace, image string) (*sharedState, []error) {
	contributors, err := validateSharedSignals(signals)
	if err != nil {
		return nil, []error{err}
	}
	if len(contributors) == 0 {
		return nil, nil
	}
	info, err := renderSharedInfo(contributors, namespace, image)
	if err != nil {
		return nil, []error{err}
	}
	rbac, err := mergeSharedRBAC(contributors, namespace)
	if err != nil {
		return nil, []error{err}
	}

	placement, conflicts := mergeSharedPlacement(contributorPlugins(contributors))
	state := &sharedState{Info: *info, Placement: placement, RBAC: rbac}
	var errs []error
	for _, conflict := range conflicts {
		errs = append(errs, conflict)
	}
	return state, errs
}

// renderSharedInfo builds the shared frontend: base flags plus the merged contributor
// arguments, the merged config.yaml, and the merged proxies.
func renderSharedInfo(contributors []sharedSignal, namespace, image string) (*UIPluginInfo, error) {
	info := getBasePluginInfo(namespace, sharedPluginName, image)
	info.TLSMinVersion = contributors[0].Info.TLSMinVersion
	info.TLSCiphers = slices.Clone(contributors[0].Info.TLSCiphers)
	info.ExtraArgs = append(info.ExtraArgs, sharedPluginConfigArg)

	features := map[string]bool{}
	for _, signal := range contributors {
		if err := appendSharedArgs(info, features, signal); err != nil {
			return nil, err
		}
	}
	if flags := slices.Sorted(maps.Keys(features)); len(flags) > 0 {
		addFeatureFlags(info, flags)
	}

	var err error
	info.ConfigMap, err = sharedPluginConfigMap(contributors, namespace)
	if err != nil {
		return nil, err
	}

	// getBasePluginInfo contributes exactly one proxy: the shared backend.
	info.Proxies, err = mergeSharedProxies(info.Proxies[0], contributors, namespace)
	return info, err
}

func sharedPluginConfigMap(signals []sharedSignal, namespace string) (*corev1.ConfigMap, error) {
	config := map[string]any{}
	for _, signal := range signals {
		section := sharedSignals[signal.Plugin.Spec.Type].section
		if section == "" {
			continue
		}
		values := map[string]any{}
		if cm := signal.Info.ConfigMap; cm != nil {
			if err := yaml.Unmarshal([]byte(cm.Data["config.yaml"]), &values); err != nil {
				return nil, fmt.Errorf("UIPlugin %s configuration: %w", signal.Plugin.Name, err)
			}
		}
		// An unconfigured signal gets no section: the merged plugin parses this
		// file strictly, and images without per-signal timeouts reject the
		// distributedTracing and troubleshootingPanel keys even when empty.
		if len(values) == 0 {
			continue
		}
		config[section] = values
	}
	data, err := yaml.Marshal(config)
	if err != nil {
		return nil, fmt.Errorf("serialize shared plugin configuration: %w", err)
	}
	return &corev1.ConfigMap{
		TypeMeta:   metav1.TypeMeta{APIVersion: corev1.SchemeGroupVersion.String(), Kind: "ConfigMap"},
		ObjectMeta: metav1.ObjectMeta{Name: sharedConfigMapName, Namespace: namespace, Labels: componentLabels(sharedPluginName)},
		Data:       map[string]string{"config.yaml": string(data)},
	}, nil
}

func contributorPlugins(contributors []sharedSignal) []*uiv1alpha1.UIPlugin {
	plugins := make([]*uiv1alpha1.UIPlugin, 0, len(contributors))
	for _, contributor := range contributors {
		plugins = append(plugins, contributor.Plugin)
	}
	return plugins
}

// validateSharedSignals keeps the contributions that have something to contribute,
// sorted by CR name so that every later step is independent of the input order.
func validateSharedSignals(signals []sharedSignal) ([]sharedSignal, error) {
	seen := map[uiv1alpha1.UIPluginType]bool{}
	contributors := make([]sharedSignal, 0, len(signals))
	for _, signal := range signals {
		if signal.Plugin == nil || signal.Info == nil {
			return nil, fmt.Errorf("shared signal requires a UIPlugin and resolved plugin info")
		}
		if seen[signal.Plugin.Spec.Type] {
			return nil, fmt.Errorf("multiple contributors for shared signal %s", signal.Plugin.Spec.Type)
		}
		seen[signal.Plugin.Spec.Type] = true
		if _, ok := sharedSignals[signal.Plugin.Spec.Type]; !ok {
			return nil, fmt.Errorf("unsupported shared signal %s", signal.Plugin.Spec.Type)
		}
		if !signal.Info.AreMonitoringFeatsDisabled {
			contributors = append(contributors, signal)
		}
	}
	slices.SortFunc(contributors, func(a, b sharedSignal) int { return cmp.Compare(a.Plugin.Name, b.Plugin.Name) })
	for i, signal := range contributors {
		if i > 0 && !sameSharedTLS(contributors[0].Info, signal.Info) {
			return nil, fmt.Errorf("UIPlugin %s has inconsistent shared TLS settings", signal.Plugin.Name)
		}
	}
	return contributors, nil
}

// sameSharedTLS compares TLS settings regardless of cipher order.
func sameSharedTLS(a, b *UIPluginInfo) bool {
	if a.TLSMinVersion != b.TLSMinVersion {
		return false
	}
	if slices.Equal(a.TLSCiphers, b.TLSCiphers) {
		return true
	}
	aCiphers, bCiphers := slices.Clone(a.TLSCiphers), slices.Clone(b.TLSCiphers)
	slices.Sort(aCiphers)
	slices.Sort(bCiphers)
	return slices.Equal(aCiphers, bCiphers)
}

func appendSharedArgs(info *UIPluginInfo, features map[string]bool, signal sharedSignal) error {
	if feature := sharedSignals[signal.Plugin.Spec.Type].feature; feature != "" {
		features[feature] = true
	}
	for _, arg := range signal.Info.ExtraArgs {
		switch {
		case strings.HasPrefix(arg, "-features="):
			for feature := range strings.SplitSeq(strings.TrimPrefix(arg, "-features="), ",") {
				if feature != "" {
					features[feature] = true
				}
			}
		case strings.HasPrefix(arg, "-alertmanager="), strings.HasPrefix(arg, "-thanos-querier="):
			info.ExtraArgs = append(info.ExtraArgs, arg)
		case strings.HasPrefix(arg, "-config-path="), strings.HasPrefix(arg, "-static-path="), strings.HasPrefix(arg, sharedPluginConfigFlag):
			// Shared path flags are set once by the caller.
		default:
			return fmt.Errorf("UIPlugin %s has unsupported shared argument %q", signal.Plugin.Name, arg)
		}
	}
	return nil
}

// mergeSharedProxies keeps every alias on one service; the shared frontend always
// serves the backend alias.
func mergeSharedProxies(backend PluginProxy, signals []sharedSignal, namespace string) ([]PluginProxy, error) {
	proxies := map[string]PluginProxy{backend.Alias: backend}
	for _, signal := range signals {
		for _, proxy := range signal.Info.Proxies {
			// The merged frontend calls Korrel8r only for the troubleshooting
			// feature, so only TroubleshootingPanel contributes that proxy.
			if proxy.Alias == korrel8rName && signal.Plugin.Spec.Type != uiv1alpha1.TypeTroubleshootingPanel {
				continue
			}
			proxy = retargetSharedProxy(proxy, signal, namespace, backend)
			if existing, ok := proxies[proxy.Alias]; ok && existing != proxy {
				return nil, fmt.Errorf("UIPlugin %s has conflicting proxy alias %q", signal.Plugin.Name, proxy.Alias)
			}
			proxies[proxy.Alias] = proxy
		}
	}
	merged := make([]PluginProxy, 0, len(proxies))
	for _, alias := range slices.Sorted(maps.Keys(proxies)) {
		merged = append(merged, proxies[alias])
	}
	return merged, nil
}

// retargetSharedProxy points the proxies a contributor serves itself at the shared
// deployment. Logging's backend is its Loki gateway, so it keeps its target under the
// Loki alias; other proxies keep theirs unless they point at the CR's own service.
func retargetSharedProxy(proxy PluginProxy, signal sharedSignal, namespace string, backend PluginProxy) PluginProxy {
	switch proxy.Alias {
	case sharedBackendAlias:
		if signal.Plugin.Spec.Type == uiv1alpha1.TypeLogging {
			proxy.Alias = sharedLoggingAlias
			return proxy
		}
		return backend
	case alertmanagerProxyAlias, thanosProxyAlias:
		if proxy.ServiceNamespace == namespace && proxy.ServiceName == signal.Info.Name {
			proxy.ServiceName = backend.ServiceName
		}
	}
	return proxy
}

// objectIdentity names a desired or live object by Go type and key. Cluster-scoped
// RBAC templates carry a namespace that the API server drops from stored objects,
// so the identity omits it.
type objectIdentity struct {
	kind      string
	namespace string
	name      string
}

func identityOf(object client.Object) objectIdentity {
	identity := objectIdentity{
		kind:      reflect.Indirect(reflect.ValueOf(object)).Type().Name(),
		namespace: object.GetNamespace(),
		name:      object.GetName(),
	}
	if clusterScopedRBAC(object) {
		identity.namespace = ""
	}
	return identity
}

func (k objectIdentity) compare(other objectIdentity) int {
	return cmp.Or(
		cmp.Compare(k.kind, other.kind),
		cmp.Compare(k.namespace, other.namespace),
		cmp.Compare(k.name, other.name),
	)
}

func clusterScopedRBAC(object client.Object) bool {
	switch object.(type) {
	case *rbacv1.ClusterRole, *rbacv1.ClusterRoleBinding:
		return true
	}
	return false
}

// identitySet holds the identities of objects that a cleanup must not touch.
type identitySet map[objectIdentity]bool

func (s identitySet) add(objects ...client.Object) {
	for _, object := range objects {
		s[identityOf(object)] = true
	}
}

// exclude returns the objects whose identity is not in the set, each identity once.
func (s identitySet) exclude(objects []client.Object) []client.Object {
	seen := identitySet{}
	var kept []client.Object
	for _, object := range objects {
		identity := identityOf(object)
		if s[identity] || seen[identity] {
			continue
		}
		seen[identity] = true
		kept = append(kept, object)
	}
	return kept
}

// mergeSharedRBAC treats disagreeing desired objects as a conflict rather than a silent
// winner, and rebinds every subject to the shared frontend service account.
func mergeSharedRBAC(signals []sharedSignal, namespace string) ([]client.Object, error) {
	objects := map[objectIdentity]client.Object{}
	for _, signal := range signals {
		for _, object := range contributorRBACObjects(signal) {
			key, desired, err := rebindSharedRBAC(object, signal, namespace)
			if err != nil {
				return nil, err
			}
			if existing, ok := objects[key]; ok && !equality.Semantic.DeepEqual(existing, desired) {
				return nil, fmt.Errorf("conflicting shared RBAC object %s %s/%s", key.kind, key.namespace, key.name)
			}
			objects[key] = desired
		}
	}
	merged := make([]client.Object, 0, len(objects))
	for _, key := range slices.SortedFunc(maps.Keys(objects), objectIdentity.compare) {
		merged = append(merged, objects[key])
	}
	return merged, nil
}

func contributorRBACObjects(signal sharedSignal) []client.Object {
	info := signal.Info
	objects := make([]client.Object, 0, 2+len(info.ClusterRoles)+len(info.ClusterRoleBindings))
	if info.Role != nil {
		objects = append(objects, info.Role)
	}
	if info.RoleBinding != nil {
		objects = append(objects, info.RoleBinding)
	}
	for _, role := range info.ClusterRoles {
		// Tenant roles are independent of the shared frontend service account.
		if role != nil && signal.Plugin.Spec.Type != uiv1alpha1.TypeLogging {
			objects = append(objects, role)
		}
	}
	for _, binding := range info.ClusterRoleBindings {
		if binding != nil {
			objects = append(objects, binding)
		}
	}
	return objects
}

// rebindSharedRBAC deep copies one contributor's RBAC object and binds its service
// account subjects to the shared frontend.
func rebindSharedRBAC(object client.Object, signal sharedSignal, namespace string) (objectIdentity, client.Object, error) {
	desired := object.DeepCopyObject().(client.Object)
	subjects, ok := rbacSubjects(desired)
	if !ok {
		return objectIdentity{}, nil, fmt.Errorf("UIPlugin %s contributes unsupported shared RBAC object %T", signal.Plugin.Name, desired)
	}
	if clusterScopedRBAC(desired) {
		desired.SetNamespace("")
	}
	for i := range subjects {
		if subjects[i].Kind == "ServiceAccount" &&
			subjects[i].Namespace == namespace &&
			subjects[i].Name == signal.Info.Name+serviceAccountSuffix {
			subjects[i].Name = sharedServiceAccountName
		}
	}
	return identityOf(desired), desired, nil
}

// rbacSubjects returns the subjects of a supported RBAC object, which may be bound to
// the contributor's service account.
func rbacSubjects(object client.Object) ([]rbacv1.Subject, bool) {
	switch typed := object.(type) {
	case *rbacv1.ClusterRole, *rbacv1.Role:
		return nil, true
	case *rbacv1.ClusterRoleBinding:
		return typed.Subjects, true
	case *rbacv1.RoleBinding:
		return typed.Subjects, true
	}
	return nil, false
}
