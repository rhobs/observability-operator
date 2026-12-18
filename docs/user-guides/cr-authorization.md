# Granting access to create and update COO custom resources

COO manages admission checks for custom resource writes. In OLM Classic, the
`admin` and `edit` roles can inherit write permissions on a custom resource
when COO is installed. A writer needs **both**:

1. Normal Kubernetes permission on the actual resource.
2. Permission for the same resource name in the virtual API group
   `authorization.observability.openshift.io` in the target namespace.

The second check authorizes the authenticated caller in the same namespace.
The group exists only for authorization; there are no CRDs to install for it.
`cluster-admin` already covers both checks. Other grants with wildcard API
groups may also cover both. The bundle grants the controllers the permissions
needed to manage their resources and finalizers.

| API group | Protected resources (all served versions) |
| --- | --- |
| `monitoring.rhobs` | `monitoringstacks`, `servicemonitors`, `prometheuses`, `prometheusagents`, `alertmanagers`, `thanosrulers` |
| `observability.openshift.io` | `observabilityinstallers` |
| `perses.dev` | `perses`, `persesdatasources`, `persesdashboards` |

The additional verb is `create` for a new object and `update` for a change
to an existing object, including patches and server-side apply. Reads,
deletes and status subresource writes use normal Kubernetes permissions.
Both admission mechanisms fail closed on authorization errors.

## Admission policy and webhook fallback

The bundle enables `--authorize-cr-writes` on the main operator. COO selects
the admission mechanism based on the Kubernetes API server version.

On Kubernetes 1.30 and later, COO installs a `ValidatingAdmissionPolicy` and
a `ValidatingAdmissionPolicyBinding` with the `Deny` action, both
named `authorize-cr-writes.observability.openshift.io`. The API server uses its
CEL authorizer directly, so enforcement continues while COO is unavailable.
If COO cannot determine the server version or verify policy enforcement, it
reports a startup error rather than installing a webhook.

Only OpenShift clusters running Kubernetes below 1.30 use the validating
webhook. Plain Kubernetes installations require Kubernetes 1.30 or later.
The webhook issues a SubjectAccessReview and has the same name as the policy. The
`observability-operator-authorization` Service routes port 443 to the
operator's HTTPS listener on 9443. Protected writes fail while the webhook
is unavailable.

COO periodically checks the Kubernetes version while running the webhook.
After an upgrade to 1.30 or later, it installs the policy and binding. A
server-side dry run of a MonitoringStack in the installation namespace must
confirm that **COO's policy** denies the request. The check does not persist
a stack. The operator service account only needs `update` on virtual
`monitoringstacks`; granting it `create` there can prevent verification.

COO keeps serving the webhook until it verifies enforcement and removes the
webhook registration. It then removes the Service and restarts with policy
watches enabled. Existing writer grants work with either mechanism.

### Legacy webhook TLS

COO creates the Service and waits for the OpenShift service-ca operator to
issue the serving Secret before registering the webhook. Before starting
the listener, COO verifies the key pair and Service DNS name against the
injected CA bundle. During rotation it keeps serving the previous
certificate until the replacement passes the same checks.

In OpenShift mode, the listener follows the cluster's API server TLS security
profile and COO restarts when the profile changes. Only the metrics listener
requires a client certificate.

## Before upgrading

Inventory existing instances and the users, groups and automation that
maintain them. Pre-create grants for trusted writers so they can keep updating
their resources after the upgrade. Existing objects continue to reconcile;
admission does not reauthorize their original creators or remove RBAC
created by earlier reconciliations.

Choose namespaces where only trusted identities can use the workload service
accounts. The check does not restrict Pod creation, token requests or the
fields an authorized writer may set. Keep any applicable admission policies
for these controls in place. Existing policies still apply to authorized writes.

### Restore write access for Perses editors

After upgrading, users and automation that rely only on the following bundled
ClusterRoles **can no longer create, update, or patch** the corresponding
resources, including through server-side apply:

| Bundled ClusterRole | Resource requiring an additional grant |
| --- | --- |
| `persesdashboard-editor-role` | `persesdashboards` |
| `persesdatasource-editor-role` | `persesdatasources` |

This applies to both RoleBindings and ClusterRoleBindings. The roles still
grant normal RBAC permissions, so `oc auth can-i` can report `yes` even when
COO denies the write at admission. Editors can still read and delete these
resources. Viewer roles and the cluster-scoped `persesglobaldatasource-editor-role`
are unaffected.

Keep the existing editor bindings. Before upgrading, a cluster administrator
can grant trusted editors the additional permissions in each approved namespace.
For example, if `user1` already has both editor roles, this grant restores
editing in `perses-example` only. Remove either resource from the rule if the
user needs to edit only the other one.

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: perses-editor-writes
  namespace: perses-example
rules:
- apiGroups: [authorization.observability.openshift.io]
  resources: [persesdashboards, persesdatasources]
  verbs: [create, update]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: perses-editor-writes
  namespace: perses-example
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: perses-editor-writes
subjects:
- kind: User
  apiGroup: rbac.authorization.k8s.io
  name: user1
```

## Delegate MonitoringStack management in one namespace

This example gives the `platform-monitoring` group access in `observability`.
It includes the normal permissions so it also works when aggregation is
disabled. Omit the first rule if those permissions are already granted.

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: monitoringstack-writer
  namespace: observability
rules:
- apiGroups: [monitoring.rhobs]
  resources: [monitoringstacks]
  verbs: [get, list, watch, create, update, patch]
- apiGroups: [authorization.observability.openshift.io]
  resources: [monitoringstacks]
  verbs: [create, update]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: monitoringstack-writers
  namespace: observability
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: monitoringstack-writer
subjects:
- kind: Group
  apiGroup: rbac.authorization.k8s.io
  name: platform-monitoring
```

To delegate creation alone, use only `create` in the second rule. To revoke
this grant, remove the RoleBinding. Check for other bindings covering the same
permission, as Kubernetes RBAC grants are additive.

## Verify admission

`oc auth can-i create monitoringstacks.monitoring.rhobs` checks normal RBAC
only. Run a server-side dry run as each identity in an approved namespace
using an unused name:

```sh
oc create --dry-run=server -n observability -f - <<'EOF'
apiVersion: monitoring.rhobs/v1alpha1
kind: MonitoringStack
metadata:
  name: check-write-access
spec:
  resourceSelector: {}
  createClusterRoleBindings: NoClusterRoleBindings
EOF
```

Expect success for the delegated writer and a denial mentioning
`monitoringstacks.authorization.observability.openshift.io` for a project
editor with only the normal CR permission. An identity without normal RBAC
is denied before admission. A webhook connection error is not evidence of
correct delegation.
