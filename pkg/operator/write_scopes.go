package operator

// Both backends append these hints to the exact missing permission. An
// update can require a scope solely because of the stored configuration.
var permissionHints = map[string]map[string]string{
	"crossnamespace": {
		"create": ". Omit namespace selectors and keep targets local, or request cross-namespace access.",
		"update": ". You need access to both the stored and proposed scopes, even when removing a namespace selector or endpoint.",
		"delete": ". The stored resource has cross-namespace scope. Request delete access for that scope.",
	},
	"clusterrolebindings": {
		"create": ". With spec.namespaceSelector, spec.createClusterRoleBindings defaults to CreateClusterRoleBindings. Set NoClusterRoleBindings or request this grant.",
		"update": ". With spec.namespaceSelector, automatic bindings are the default. If the stored stack uses them, even switching to NoClusterRoleBindings requires this grant.",
		"delete": ". The stored stack uses automatic cluster-wide bindings. Request delete access for that scope.",
	},
	"bearertokenfile": {
		"create": ". Use authorization.credentials instead of spec.endpoints[].bearerTokenFile. An administrator can grant this permission to trusted writers with a Role in the ServiceMonitor's namespace.",
		"update": ". Even unchanged spec.endpoints[].bearerTokenFile entries require this grant. Remove all file references or replace them with authorization.credentials Secret references.",
	},
}

// These predicates run both in the API server's ValidatingAdmissionPolicy and
// in the fallback webhook. Check selectors on both objects so a local editor
// cannot modify or delete a cross-namespace resource, even by removing its
// selector. dyn keeps type checking independent of the different schemas.
var additionalWriteScopes = []struct {
	subresource string
	condition   string
}{
	{
		subresource: "crossnamespace",
		condition: `request.resource.group == 'monitoring.rhobs' &&
			[dyn(object), dyn(oldObject)].exists(o, o != null && has(o.spec) && o.spec != null && (
				(request.resource.resource == 'monitoringstacks' &&
					has(o.spec.namespaceSelector) && o.spec.namespaceSelector != null) ||
				(request.resource.resource == 'servicemonitors' &&
					has(o.spec.namespaceSelector) && o.spec.namespaceSelector != null && (
						(has(o.spec.namespaceSelector.any) && o.spec.namespaceSelector.any == true) ||
						(has(o.spec.namespaceSelector.matchNames) && o.spec.namespaceSelector.matchNames != null &&
							o.spec.namespaceSelector.matchNames.exists(ns, ns != request.namespace)))) ||
				(request.resource.resource in ['prometheuses', 'prometheusagents'] && (
					(has(o.spec.serviceMonitorNamespaceSelector) && o.spec.serviceMonitorNamespaceSelector != null) ||
					(has(o.spec.podMonitorNamespaceSelector) && o.spec.podMonitorNamespaceSelector != null) ||
					(has(o.spec.probeNamespaceSelector) && o.spec.probeNamespaceSelector != null) ||
					(has(o.spec.scrapeConfigNamespaceSelector) && o.spec.scrapeConfigNamespaceSelector != null))) ||
				(request.resource.resource in ['prometheuses', 'thanosrulers'] &&
					has(o.spec.ruleNamespaceSelector) && o.spec.ruleNamespaceSelector != null) ||
				(request.resource.resource == 'prometheuses' &&
					has(o.spec.alerting) && o.spec.alerting != null &&
					has(o.spec.alerting.alertmanagers) && o.spec.alerting.alertmanagers != null &&
					o.spec.alerting.alertmanagers.exists(a, has(a.namespace) && a.namespace != null && a.namespace != request.namespace)) ||
				(request.resource.resource == 'alertmanagers' &&
					has(o.spec.alertmanagerConfigNamespaceSelector) && o.spec.alertmanagerConfigNamespaceSelector != null)
			))`,
	},
	{
		// A selector, even a narrow one, defaults to cluster-wide workload
		// bindings unless the writer explicitly requests NoClusterRoleBindings.
		subresource: "clusterrolebindings",
		condition: `request.resource.group == 'monitoring.rhobs' && request.resource.resource == 'monitoringstacks' &&
			[dyn(object), dyn(oldObject)].exists(o, o != null && has(o.spec) && o.spec != null &&
				has(o.spec.namespaceSelector) && o.spec.namespaceSelector != null &&
				(!has(o.spec.createClusterRoleBindings) || o.spec.createClusterRoleBindings != 'NoClusterRoleBindings'))`,
	},
	{
		// Only the proposed endpoints need this grant. An authorized writer
		// can remove all file references, and DELETE has no proposed object.
		subresource: "bearertokenfile",
		condition: `request.resource.group == 'monitoring.rhobs' && request.resource.resource == 'servicemonitors' &&
			object != null && has(dyn(object).spec) && dyn(object).spec != null &&
			has(dyn(object).spec.endpoints) && dyn(object).spec.endpoints != null &&
			dyn(object).spec.endpoints.exists(e, has(e.bearerTokenFile) && e.bearerTokenFile != null && e.bearerTokenFile != '')`,
	},
}
