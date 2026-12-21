# Delegating COO access

OLM Classic can aggregate permissions on operator APIs into `admin`, `edit`
and `view`. Kubernetes RBAC is additive. A narrower Role cannot remove an
inherited grant, so COO admission checks a second permission in the virtual
group `authorization.observability.openshift.io`. No CRDs are needed for it.

## Admission and reconciliation

The [policy](../../pkg/operator/admission_policy.go) and [fallback webhook](../../pkg/operator/authorization.go)
use the same [scope predicates](../../pkg/operator/write_scopes.go). They
check the proposed object on create, both objects on update and the stored
object on delete. The file grant applies only to proposed ServiceMonitor
endpoints so writers can migrate away from files after revocation.

Controllers need their own grants. COO updates stack finalizers, manages
Prometheus and Alertmanager children that inherit stack selectors, and
updates ThanosQuerier monitors with customized namespace selectors. COO
needs virtual `delete` for optional Alertmanager and Perses resources.
The policy probe depends on COO lacking virtual MonitoringStack `create`.

## Bundled roles

Following the [operator maintainer guidance](https://access.redhat.com/kb/7151302),
OLM installs [nine COO roles](../../deploy/olm/user-roles.yaml) and
[six existing Perses roles](../../deploy/perses) without user bindings or
aggregation labels. The dashboard and datasource editors retain deletion.
The [CSV's internal APIs](../../deploy/olm/bases/observability-operator.clusterserviceversion.yaml)
remain subject to admission; administrators [manage their grants](../user-guides/cr-authorization.md#direct-operand-access).

OLM manages the role manifests. COO does not patch their owner references
or reconcile their rules. Classic can leave roles behind; the bundle label
supports [manual cleanup](../user-guides/cr-authorization.md#uninstall).

## Retiring a bundled ClusterRole

Treat published names as an API. Before renaming a role, ship its replacement
and document how to recreate bindings with the new immutable `roleRef`.
Removing a manifest alone does not revoke existing grants on Classic.
If a transition release must narrow old rules, check the upgrade graph in
every channel, including skip ranges. Test upgrades and document cleanup
for installations that retain the role. Reusing a name can reactivate old bindings.
