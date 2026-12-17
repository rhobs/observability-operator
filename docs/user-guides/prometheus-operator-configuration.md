# Configuring the Prometheus operator

The Cluster Observability Operator (COO) bundles its own instance of the
Prometheus operator. By default, that instance watches resources in every
namespace of the cluster. On large clusters, this is expensive: the Prometheus
operator opens informers covering all namespaces.

Cluster admins can narrow that scope with a ConfigMap.

## How it works

The Prometheus operator deployment is owned by OLM, which reverts any direct
edit of its manifest. Instead, its arguments reference environment variables:

```yaml
args:
  - --namespaces=$(RESOURCE_NAMESPACES)
  - --alertmanager-instance-namespaces=$(WORKLOAD_RESOURCE_NAMESPACES)
  - --prometheus-instance-namespaces=$(WORKLOAD_RESOURCE_NAMESPACES)
  - --thanos-ruler-instance-namespaces=$(WORKLOAD_RESOURCE_NAMESPACES)
envFrom:
  - configMapRef:
      name: prometheus-operator-envvars
```

COO maintains the `prometheus-operator-envvars` ConfigMap in its own namespace
and renders it from an optional, admin-owned ConfigMap named
`cluster-observability-operator` in the same namespace. Every supported key is
always present in `prometheus-operator-envvars`, even when it is empty, so the
`$(VAR)` references always resolve.

Do not edit `prometheus-operator-envvars` directly: COO reverts any change.

## Supported keys

| Key                            | Prometheus operator flags                                                                                               |
| ------------------------------ | ----------------------------------------------------------------------------------------------------------------------- |
| `RESOURCE_NAMESPACES`          | `--namespaces`                                                                                                            |
| `WORKLOAD_RESOURCE_NAMESPACES` | `--prometheus-instance-namespaces`, `--alertmanager-instance-namespaces`, `--thanos-ruler-instance-namespaces`            |

Each value is a comma-separated list of namespace names. An **empty or missing
value means "all namespaces"**, which is the default behaviour.

`RESOURCE_NAMESPACES` scopes which namespaces the Prometheus operator interacts
with at large, including the namespaces it reads `AlertmanagerConfig` resources
from. `WORKLOAD_RESOURCE_NAMESPACES` scopes only the namespaces in which it
looks for `Prometheus`, `PrometheusAgent`, `Alertmanager` and `ThanosRuler`
resources.

The two keys are independent: `WORKLOAD_RESOURCE_NAMESPACES` takes precedence
over `RESOURCE_NAMESPACES` and **does not inherit from it**. Setting only
`RESOURCE_NAMESPACES` therefore leaves the `Prometheus`, `Alertmanager` and
`ThanosRuler` resources watched in every namespace. To scope everything, set
both keys.

Note that `--watch-referenced-objects-in-all-namespaces=true` stays enabled, so
secrets and ConfigMaps referenced from a `Prometheus` resource are still read
from any namespace.

## Validation

COO validates both values before propagating them. A value is valid when it is
either empty or a comma-separated list in which every item is a valid namespace
name, that is a DNS label: lowercase alphanumeric characters or `-`, starting
and ending with an alphanumeric character, at most 63 characters.

Whitespace around the list and around each item is ignored, so
`ns-a, ns-b` is accepted and stored as `ns-a,ns-b`. Empty items are rejected:
a trailing comma such as `ns-a,` would otherwise make the Prometheus operator
watch **all** namespaces instead of just `ns-a`.

When any value is invalid, COO rejects the whole ConfigMap and leaves
`prometheus-operator-envvars` unchanged, so the Prometheus operator keeps its
current scope. It records a `Warning` event explaining what is wrong:

```sh
kubectl -n openshift-cluster-observability-operator describe configmap cluster-observability-operator
```

```
Events:
  Type     Reason                From                        Message
  ----     ------                ----                        -------
  Warning  InvalidConfiguration  prometheus-operator-config  invalid RESOURCE_NAMESPACES value: "NS_a" isn't a valid namespace name: ...
```

COO reconciles again as soon as the ConfigMap is fixed. Only when
`prometheus-operator-envvars` doesn't exist yet is it created with empty
values, so that the Prometheus operator can start.

## Example

Restrict the operator to the `team-a` and `team-b` namespaces, and only accept
monitoring workloads in `team-a`:

```yaml
apiVersion: v1
kind: ConfigMap
metadata:
  name: cluster-observability-operator
  namespace: openshift-cluster-observability-operator
data:
  RESOURCE_NAMESPACES: team-a,team-b
  WORKLOAD_RESOURCE_NAMESPACES: team-a
```

Apply it, then verify that COO picked up the values:

```sh
kubectl -n openshift-cluster-observability-operator get configmap prometheus-operator-envvars -o yaml
```

## Applying the changes

Environment variables are only read when a container starts, so the Prometheus
operator keeps running with its previous scope until it is restarted:

```sh
kubectl -n openshift-cluster-observability-operator rollout restart deployment obo-prometheus-operator
```

> **Warning**
> Narrowing the scope stops the Prometheus operator from reconciling the
> resources it previously managed in the excluded namespaces. The workloads
> already deployed there are left running but are no longer updated, and
> deleting the corresponding `MonitoringStack` no longer cleans them up.
