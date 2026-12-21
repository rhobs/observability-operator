# Granting access to COO custom resources

**Upgrading an existing installation?** [Stage grants before approving the upgrade](#before-upgrading).

To let a team run a local monitoring stack and configure the services it
scrapes, bind these Cluster Observability Operator (COO) roles in its namespace:

```sh
oc create rolebinding stack-editors -n team-a \
  --clusterrole=coo-monitoringstack-editor --group=team-a-monitoring
oc create rolebinding servicemonitor-editors -n team-a \
  --clusterrole=coo-servicemonitor-editor --group=team-a-monitoring
```

The team can create and update MonitoringStacks and ServiceMonitors in
`team-a`. COO manages the generated Prometheus and Alertmanager resources
under its own identity. Delegate workload management only to identities
trusted with the namespace's ServiceAccounts and data.

## Choose a role

COO ships these ClusterRoles without bindings or aggregation labels. Viewers
grant `get`, `list` and `watch`. Editors add `create`, `update` and `patch`.
Only the dashboard and datasource editors below also grant `delete`.

| Namespaced resource | Viewer | Local editor |
| --- | --- | --- |
| `monitoringstacks.monitoring.rhobs` | `coo-monitoringstack-viewer` | `coo-monitoringstack-editor` |
| `servicemonitors.monitoring.rhobs` | `coo-servicemonitor-viewer` | `coo-servicemonitor-editor` |
| `observabilityinstallers.observability.openshift.io` | `coo-observabilityinstaller-viewer` | `coo-observabilityinstaller-editor` |
| `persesdashboards.perses.dev` | `persesdashboard-viewer-role` | `persesdashboard-editor-role` |
| `persesdatasources.perses.dev` | `persesdatasource-viewer-role` | `persesdatasource-editor-role` |

Reserve ObservabilityInstaller and Perses instance management for platform
teams. Editing dashboards requires no access to the Perses instance.
The [PersesGlobalDatasource roles](perses-dashboards.md#rbac-permissions)
cover a cluster-scoped API outside COO admission.

### How permissions work

For all served versions of the resources above and the [internal APIs](#direct-operand-access),
Kubernetes checks native RBAC first. COO then checks the caller's permission
on the same plural resource in the virtual group
`authorization.observability.openshift.io` in the CR's namespace. This group
needs no CRDs. The bundled editors supply both grants. COO admission excludes
`monitoring.coreos.com`.

| Operation | Native verbs | Virtual verb on the resource and required scopes |
| --- | --- | --- |
| Read a CR or update its status | As needed | None |
| Create | `create` | `create` |
| Replace | `update` | `update` |
| Patch or server-side apply to an existing CR | `patch` | `update` |
| Server-side apply to a missing CR | `patch`, `create` | `create` |
| [Delete](#delegate-deletion) | `delete` | `delete` |

Some clients also need `get`. `cluster-admin` and some wildcard grants
satisfy both checks, including file access. [Site policies](#optional-site-policies)
still apply.

## Choose a monitoring scope

Check the proposed configuration on create, the stored configuration on
delete and **both** on update. Even a metadata patch or removing a selector
requires the stored scope. Each higher-scope editor includes the lower scopes.

| MonitoringStack configuration | Minimum editor |
| --- | --- |
| `namespaceSelector` absent or null | `coo-monitoringstack-editor` |
| Selector set and `createClusterRoleBindings: NoClusterRoleBindings` | `coo-monitoringstack-cross-namespace-editor` |
| Selector set and `createClusterRoleBindings` omitted or `CreateClusterRoleBindings` | `coo-monitoringstack-clusterwide-editor` |

`resourceSelector: {}` alone stays local. `namespaceSelector: {}` selects all
namespaces. Even a narrow namespace selector defaults to automatic workload
ClusterRoleBindings. Reserve the cluster-wide editor for teams authorized to
request them. It grants no direct access to Kubernetes RBAC.

For ServiceMonitors, use `coo-servicemonitor-cross-namespace-editor` when
`namespaceSelector.any: true` or `namespaceSelector.matchNames` includes a
different namespace. [File access](#servicemonitor-credentials) is separate.

In a custom Role, add `monitoringstacks/crossnamespace` or
`servicemonitors/crossnamespace` to the virtual rule for the corresponding
resource. Automatic bindings also require `monitoringstacks/clusterrolebindings`.

### Scope target discovery

A stack's namespace selector determines where COO looks for monitors. Each
monitor's selector determines where Prometheus looks for targets. Before
switching to `NoClusterRoleBindings`, grant the Prometheus ServiceAccount
discovery access in each approved target namespace. For example, for the
`metrics` stack in `observability`:

```sh
oc create role monitoring-discovery -n team-a --verb=get,list,watch \
  --resource=services,endpoints,pods,endpointslices.discovery.k8s.io,ingresses.networking.k8s.io
oc create rolebinding metrics-discovery -n team-a --role=monitoring-discovery \
  --serviceaccount=observability:metrics-prometheus
```

ServiceMonitors and PodMonitors with `namespaceSelector.any: true` request
cluster-wide discovery unless Prometheus sets `ignoreNamespaceSelectors`.
Namespaced RoleBindings cannot authorize a cluster-wide list/watch. Replace
`any` with explicit `matchNames`, omit the selector for local targets, or
arrange approved cluster-wide access. Compare `/api/v1/targets` and fresh
`up` samples before and after the change.

## Direct operand access

The bundle marks these APIs as internal and supplies no user roles for them.
Prometheus and Alertmanager are marked `Experimental-SSA`. Prefer MonitoringStack
for new stacks. Existing direct deployments can keep their CRs and use
administrator-managed Roles without a MonitoringStack.

For example, grant local Prometheus access with this [writer Role](cr-authorization/prometheus-writer.yaml):

```sh
oc apply -n team-a -f docs/user-guides/cr-authorization/prometheus-writer.yaml
oc create rolebinding direct-prometheus-writers -n team-a \
  --role=prometheus-writer --group=team-a-monitoring
```

For another kind, copy the Role under a distinct name. Set the native group
in the first rule and the plural in both rules. For the configurations below,
add `<plural>/crossnamespace` **only to the virtual rule**, for example
`resources: [prometheuses, prometheuses/crossnamespace]`. Non-null selectors
include `{}`.

| Kind | Native group | Plural | When to add `/crossnamespace` |
| --- | --- | --- | --- |
| PrometheusAgent | `monitoring.rhobs` | `prometheusagents` | Non-null `serviceMonitorNamespaceSelector`, `podMonitorNamespaceSelector`, `probeNamespaceSelector` or `scrapeConfigNamespaceSelector` |
| Prometheus | `monitoring.rhobs` | `prometheuses` | Any PrometheusAgent selector above, non-null `ruleNamespaceSelector` or an `alerting.alertmanagers` endpoint in another namespace |
| Alertmanager | `monitoring.rhobs` | `alertmanagers` | Non-null `alertmanagerConfigNamespaceSelector` |
| ThanosRuler | `monitoring.rhobs` | `thanosrulers` | Non-null `ruleNamespaceSelector` |
| Perses | `perses.dev` | `perses` | Never |

For read-only access, keep only native `get`, `list` and `watch`. The writer
Role also covers generated CRs. Use a [named grant](server-side-apply.md#customize-prometheus)
to customize one instance. The bundled Prometheus operator selects standalone
instances labeled `app.kubernetes.io/managed-by: observability-operator`.
Provision runtime ServiceAccounts and [discovery RBAC](#scope-target-discovery) separately.

## Delegate deletion

For deletion, including GitOps pruning, grant `delete` in both groups.
The virtual grant must include the stored selector scopes. A `coo-*` editor
with inherited native `delete` still lacks virtual `delete`.

For example, bind a Role with these rules in `observability` to retire only
the cross-namespace `metrics` stack with `NoClusterRoleBindings`:

```yaml
rules:
- apiGroups: [monitoring.rhobs]
  resources: [monitoringstacks]
  resourceNames: [metrics]
  verbs: [get, delete]
- apiGroups: [authorization.observability.openshift.io]
  resources: [monitoringstacks, monitoringstacks/crossnamespace]
  resourceNames: [metrics]
  verbs: [delete]
```

For local stacks omit `monitoringstacks/crossnamespace`. For automatic bindings
also add `monitoringstacks/clusterrolebindings`. COO and Kubernetes handle the children.
Collection deletes require native `deletecollection` and virtual `delete`
without `resourceNames`. Ordinary creates cannot be restricted by name.

## ServiceMonitor credentials

Prefer `authorization.credentials` referencing a rotated Secret in the
monitor's namespace, as in the [federation example](federation.md#use-a-managed-secret).
Creating or retaining a nonempty `spec.endpoints[].bearerTokenFile`, even
on a metadata patch, requires `servicemonitors/bearertokenfile`. No bundled
role grants this. Writers can clear all file references in one update and
authorized deleters can delete the monitor without this grant.

If trusted automation must retain files during migration, bind this
[supplemental Role](cr-authorization/servicemonitor-token-files.yaml) alongside
the appropriate editor in the monitor's namespace. It grants only virtual
`create` and `update`, but lets the writer choose a file readable by Prometheus
and the target receiving its contents.

```sh
oc apply -n observability -f docs/user-guides/cr-authorization/servicemonitor-token-files.yaml
oc create rolebinding servicemonitor-token-files -n observability \
  --role=servicemonitor-token-files --serviceaccount=automation:monitoring-deployer
```

For a single existing monitor, use `verbs: [update]` with `resourceNames`.
Remove the binding and unused Role after migration, including from GitOps.

## Before upgrading

**Stage grants before approving the upgrade.** Admission can change before
the ClusterServiceVersion (CSV) reaches `Succeeded`. Existing CRs are not
reauthorized. Follow the [Red Hat diagnostic steps](https://access.redhat.com/kb/7151109)
and inventory writers, deleters, workloads and bindings across all projects:

```sh
oc get rolebindings.rbac.authorization.k8s.io -A -o wide
oc get clusterrolebindings.rbac.authorization.k8s.io -o wide
oc get servicemonitors.monitoring.rhobs -A -o json | jq -r '
  .items[] | select(any(.spec.endpoints[]?; (.bearerTokenFile // "") != ""))
  | "\(.metadata.namespace)/\(.metadata.name)"'
oc get servicemonitors.monitoring.rhobs,podmonitors.monitoring.rhobs -A -o json | jq -r '
  .items[] | select(.spec.namespaceSelector.any == true)
  | "\(.kind) \(.metadata.namespace)/\(.metadata.name)"'
```

1. Review live selectors and GitOps sources. Plan [discovery](#scope-target-discovery)
   and [file migration](#servicemonitor-credentials) before changing stack bindings.
2. Have an authorized administrator grant both [sets of permissions](#how-permissions-work)
   in each CR namespace. If a ClusterRole is not installed yet, copy its
   [rules](../../deploy/olm/user-roles.yaml) into a separately named Role and
   bind it. Preserve narrower grants and delegate deletion separately.
3. Keep existing Perses dashboard and datasource editor bindings. The upgrade
   adds virtual `create`, `update` and `delete` in place. Update custom copies
   separately, granting `delete` only to approved deleters.
4. On OLM v1, refresh the installer RBAC for `ClusterExtension.spec.serviceAccount.name`
   against the new bundle, including permission to provision its ClusterRoles.
   Keep this separate from COO's runtime [probe permissions](#admission-policy-and-webhook-fallback).

### Moving from OLM role aggregation

OLM Classic can add native rights to `admin`, `edit` and `view`. COO checks
virtual grants with either aggregation setting. Before disabling aggregation,
replace inherited access, **including reads**, for all affected operator APIs,
including resources outside COO admission such as PodMonitor.

Check `oc explain olmconfig.spec.features.roleAggregation` and
`oc get olmconfig cluster -o yaml`. Setting `spec.features.roleAggregation.disable`
to `true` affects every API except group/kind pairs in `enableAPIs`. Verify
access before the change and after the built-in roles converge. Review grants
again before rolling back to a COO version with different admission checks.

## Verify admission

`oc auth can-i` checks native RBAC only. After the upgrade, test as each
identity. Use an unused name for creation and replace `metrics` with an
existing local stack for updates and deletion:

```sh
oc create --dry-run=server -n team-a -f - <<'EOF'
apiVersion: monitoring.rhobs/v1alpha1
kind: MonitoringStack
metadata:
  name: check-write-access
spec:
  resourceSelector: {}
  createClusterRoleBindings: NoClusterRoleBindings
EOF
oc label monitoringstacks.monitoring.rhobs metrics -n team-a --dry-run=server coo-check=true
oc delete monitoringstacks.monitoring.rhobs metrics -n team-a --dry-run=server --wait=false
```

Expect the local editor to create and label local stacks. Only a designated
deleter should delete one. Kubernetes denies missing native permissions
before admission. A COO denial names the missing virtual resource or scope.

## Admission policy and webhook fallback

Both bundles enable `--authorize-cr-writes`. Plain Kubernetes requires 1.30+.
On these clusters and OpenShift 4.17+, the API server enforces COO's
`ValidatingAdmissionPolicy` during operator outages. Older OpenShift releases
use a service-ca webhook; protected writes fail while it is unavailable.
During an upgrade COO keeps the webhook until OpenShift reports a completed
4.17+ release and the policy consistently denies the probe.

COO verifies the policy at startup with a server-side dry-run MonitoringStack
create. Do not grant COO virtual `create` on `monitoringstacks` in the probe
namespace. If placement excludes the installation namespace, set
`COO_ADMISSION_PROBE_NAMESPACE` to an existing approved namespace before
upgrading (on Classic, use `spec.config.env` in the Subscription).

## Optional site policies

Administrators can apply these [mitigation examples](https://access.redhat.com/kb/7151109)
on Kubernetes 1.30+ with policy admission enabled. COO does not install them
or implement them in its fallback webhook. Keep existing site restrictions
in place. In `Deny` mode:

* [Workload ServiceAccounts](coo-admission-policies/workload-service-accounts.yaml)
  limits workload writes to listed controllers in dedicated namespaces.
  It covers all ServiceAccounts, including `default`. Only nodes can request
  Pod-bound tokens and only the listed pull-secrets controller can request
  Secret-bound tokens. Check controller identities, including the OLM installer,
  and verify token rotation before enforcing.
* [Approved namespaces](coo-admission-policies/approved-namespaces.yaml) restricts
  create, update and delete for nine CR types, excluding ServiceMonitor.
  Include the probe and generated children. Migrate other CRs first: the policy
  can also block finalization and namespace removal.
* [No automatic ClusterRoleBindings](coo-admission-policies/no-cluster-role-bindings.yaml)
  requires explicit `NoClusterRoleBindings` on every stack create and update,
  even for local stacks. [Check discovery](#scope-target-discovery), update
  existing stacks and verify obsolete bindings are gone.

Customize one file at a time. Each binding starts in `Audit`, recording
violations without blocking requests. For example:

```sh
oc apply --dry-run=server -f workload-service-accounts.yaml
oc apply -f workload-service-accounts.yaml
oc get validatingadmissionpolicy coo-workload-service-accounts -o yaml
```

Check type warnings and audit records for `validation.policy.admission.k8s.io/validation_failure`.
Test expected writes, reconciliation and cleanup. To enforce, set
`spec.validationActions: [Deny, Audit]` on the binding in your copy, reapply
and repeat the checks. Restore `[Audit]` to stop enforcement.

## Uninstall

OLM Classic can leave standalone ClusterRoles behind. Administrators also
own their Roles, bindings, discovery grants and optional policies across
uninstalls. Access can persist or return on reinstall because bindings refer
to roles by name. Before uninstalling, record the roles and remove unwanted
bindings from the cluster and GitOps:

```sh
oc get clusterroles -l observability.openshift.io/bundled-user-role=true \
  -o custom-columns=NAME:.metadata.name,UID:.metadata.uid,VERSION:.metadata.resourceVersion
```

After uninstall, check again. The label identifies candidates, not ownership.
Verify each leftover against the installed bundle and recorded UID, and
confirm no other installation or binding needs it before deleting it.
Never perform this cleanup during an upgrade.
