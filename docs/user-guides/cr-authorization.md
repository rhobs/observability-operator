# Granting write access to COO custom resources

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

In the virtual group, grant `create` for new objects, `update` for changes
(including patches) and `delete` for deletions. Server-side apply uses
`create` or `update` depending on whether the object exists. Reads and
status updates only need normal Kubernetes permissions. Authorization errors
deny the write.

## Admission policy and webhook fallback

The bundle enables `--authorize-cr-writes` on the main operator, including
on OLM v1 and when role aggregation is disabled.

On Kubernetes 1.30 and later, COO installs a `ValidatingAdmissionPolicy` and
a `ValidatingAdmissionPolicyBinding` with the `Deny` action, both
named `authorize-cr-writes.observability.openshift.io`. The API server uses its
CEL authorizer directly, so enforcement continues while COO is unavailable.
If COO cannot determine the server version or verify policy enforcement, it
reports a startup error rather than installing a webhook.

On older OpenShift clusters, the OpenShift bundle enables `--openshift.enabled`
and COO uses a validating webhook that issues a SubjectAccessReview.
The `observability-operator-authorization` Service routes port 443 to the
operator's HTTPS listener on 9443. Protected writes fail while the webhook
is unavailable. Plain Kubernetes requires 1.30 or later.

During an OpenShift upgrade, COO keeps the webhook until `ClusterVersion`
reports a completed release of 4.17 or later and **COO's policy** consistently
denies server-side dry runs of a MonitoringStack. COO then removes the webhook and
Service and restarts. Existing writer grants work with either mechanism.

The probe also runs at policy startup, by default in the installation
namespace. It does not persist a stack. Do not grant the operator service
account `create` on virtual `monitoringstacks` in the probe namespace;
verification depends on that denial.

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

1. Follow the [Red Hat Knowledgebase diagnostic steps](https://access.redhat.com/kb/7151109)
   to review existing instances, service accounts and ClusterRoleBindings.
   Upgrading does not reauthorize existing objects or remove their RBAC.
2. Keep placement and ServiceMonitor `bearerTokenFile` restrictions in place.
   Restrict workload creation and service account token requests to trusted
   identities. If your workload policy uses `Deny`, allow the OLM installer
   to update the COO Deployments.
3. Set `spec.createClusterRoleBindings: NoClusterRoleBindings` on MonitoringStacks.
   If you use `namespaceSelector`, first create the required RoleBindings in
   each target namespace.
4. Grant trusted users, groups and automation both sets of permissions in
   each approved namespace. [Verify admission](#verify-admission) after upgrading.

If placement policies exclude MonitoringStacks from the installation namespace,
set the probe to an existing, approved namespace before upgrading. Add this
entry to `spec.config.env` in the COO Subscription:

```yaml
- name: COO_ADMISSION_PROBE_NAMESPACE
  value: observability
```

### Restore write access for Perses editors

After upgrading, users and automation that rely only on the following bundled
ClusterRoles **can no longer create, update, patch or delete** the corresponding
resources, including through server-side apply:

| Bundled ClusterRole | Resource requiring an additional grant |
| --- | --- |
| `persesdashboard-editor-role` | `persesdashboards` |
| `persesdatasource-editor-role` | `persesdatasources` |

This applies to both RoleBindings and ClusterRoleBindings. Editors retain read
access. Viewer roles and `persesglobaldatasource-editor-role` are unaffected.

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
  verbs: [create, update, delete]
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
Omit the first rule only if another explicit grant provides those permissions
independently of OLM role aggregation.

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: monitoringstack-writer
  namespace: observability
rules:
- apiGroups: [monitoring.rhobs]
  resources: [monitoringstacks]
  verbs: [get, list, watch, create, update, patch, delete]
- apiGroups: [authorization.observability.openshift.io]
  resources: [monitoringstacks]
  verbs: [create, update, delete]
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

Omit `delete` from both rules to delegate creation and editing only. To revoke
this grant, remove the RoleBinding and check for other bindings covering the
same permissions.

## Verify admission

On OLM Classic, wait for the COO ClusterServiceVersion to reach `Succeeded`.
`oc auth can-i` checks normal RBAC and can report `yes` when admission denies
the request. Run a server-side dry run as each identity in an approved
namespace using an unused name:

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

Replace `my-stack` with an existing stack to verify update and delete access
without changing it:

```sh
oc label --dry-run=server -n observability monitoringstacks.monitoring.rhobs/my-stack coo-check=true
oc delete --dry-run=server -n observability monitoringstacks.monitoring.rhobs/my-stack
```
