# Federate Monitoring Stack and Openshift In-Cluster Prometheus

## Architecture / Topology

![Architecture](federation/assets/cmo-obo-federation.png)

This example deploys a MonitoringStack in the `federate-cmo` namespace and ingests
only a selected set of metrics from the in-cluster Prometheus stack.

Use a [dedicated namespace](cr-authorization.md#optional-site-policies) and
restrict workload and scrape configuration writes to trusted identities.

## Steps

With the Observability Operator installed, a cluster administrator creates
the namespace, stack and bindings. The configuration writer (here, the existing
`automation:monitoring-deployer` ServiceAccount) applies the ServiceMonitor.

The [manifests directory](federation/manifests) contains the stack and
the ServiceMonitor that references a managed Secret.

### Create a Project to deploy MonitoringStack

```yaml
apiVersion: v1
kind: Namespace
metadata:
  name: federate-cmo
```

Or run

```sh
kubectl apply -f docs/user-guides/federation/manifests/00-ns.yaml
```

### Deploy Monitoring Stack

Apply the following MonitoringStack

```yaml
apiVersion: monitoring.rhobs/v1alpha1
kind: MonitoringStack
metadata:
  name: federate-cmo-ms
  namespace: federate-cmo
spec:
  # 👇 Used to select the ServiceMonitor in the federate-cmo namespace
  #    NOTE: there isn't a need for namespaceSelector
  resourceSelector:
    matchLabels:
      monitoring.rhobs/stack: federate-cmo-ms

  logLevel: info # 👈 use debug for verbose logs
  retention: 3h

  prometheusConfig:
    replicas: 2  # 👈 ensures that at least one prometheus is running during upgrade

  alertmanagerConfig:
    disabled: true

  resources: # 👈 ensure that you provide sufficient amount of resources
    requests:
      cpu: 500m
      memory: 1Gi
```

Or run

```sh
kubectl apply -f docs/user-guides/federation/manifests/10-ms.yaml
```

### Grant Permission to Federate In-Cluster Prometheus

Grant `cluster-monitoring-view` to the **reader** whose token the managed
Secret contains. The example below uses the stack's runtime ServiceAccount.

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: federate-cmo-ms-view
  labels:
    kubernetes.io/part-of: federate-cmo-ms
    monitoring.rhobs/stack: federate-cmo-ms

roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: cluster-monitoring-view
subjects:
- kind: ServiceAccount
  # 👇 ServiceAccount used in the prometheus deployed by ObO.
  #    SA name follows <monitoring stack name>-prometheus nomenclature
  name: federate-cmo-ms-prometheus
  namespace: federate-cmo
```

Apply the following file as-is only if `federate-cmo-ms-prometheus` is the
reader. Otherwise apply your edited copy instead.

```sh
kubectl apply -f docs/user-guides/federation/manifests/11-crb.yaml
```

Grant the **configuration writer** the local ServiceMonitor editor. The
monitor selects a local Service and rewrites the scrape address.

```sh
kubectl create rolebinding federation-editor -n federate-cmo \
  --clusterrole=coo-servicemonitor-editor --serviceaccount=automation:monitoring-deployer
```

### Use a managed Secret

Have the platform provision and rotate the reader's token in Secret
`federate-cmo/federation-reader`, key `token`. The binding does not create
this Secret. If migrating from `bearerTokenFile`, see
[ServiceMonitor credentials](cr-authorization.md#servicemonitor-credentials).

```yaml
apiVersion: monitoring.rhobs/v1
kind: ServiceMonitor
metadata:
  name: federate-cmo-smon
  namespace: federate-cmo
  labels:
    kubernetes.io/part-of: federate-cmo-ms
    monitoring.rhobs/stack: federate-cmo-ms

spec:
  selector: # 👈 use the prometheus service to create a "dummy" target.
    matchLabels:
      app.kubernetes.io/managed-by: observability-operator
      app.kubernetes.io/name: federate-cmo-ms-prometheus

  endpoints:
  - params:
      'match[]': # 👈 scrape only required metrics from in-cluster prometheus
        - '{__name__=~"container_cpu_.*", namespace="federate-cmo"}'
        - '{__name__="container_memory_working_set_bytes", namespace="federate-cmo"}'

    relabelings:
    # 👇 relabel example
    - targetLabel: source
      replacement: my-openshift-cluster

    # 👇 override the target's address by the prometheus-k8s service name.
    - action: replace
      targetLabel: __address__
      replacement: prometheus-k8s.openshift-monitoring.svc:9091

    # 👇 remove the default target labels as they aren't relevant in case of federation.
    - action: labeldrop
      regex: pod|namespace|service|endpoint|container

    # 👇 30s interval creates 4 scrapes per minute
    #    prometheus-k8s.svc x 2 ms-prometheus x (60s/ 30s) = 4
    interval: 30s

    # 👇 ensure that the scraped labels are preferred over target's labels.
    honorLabels: true

    port: web
    scheme: https
    path: "/federate"

    authorization:
      credentials:
        name: federation-reader
        key: token

    tlsConfig:
      serverName: prometheus-k8s.openshift-monitoring.svc
      ca:
        configMap: # 👈 automatically created by serving-ca operator
          key: service-ca.crt
          name: openshift-service-ca.crt
```

As the configuration writer, apply the shipped manifest:

```sh
kubectl apply -f docs/user-guides/federation/manifests/20-smon-cmo.yaml
```

## Validation

As the administrator, wait for the stack and forward the Prometheus port to loopback:

```sh
kubectl wait -n federate-cmo --for=condition=Available --timeout=5m monitoringstacks.monitoring.rhobs/federate-cmo-ms
kubectl port-forward -n federate-cmo --address 127.0.0.1 svc/federate-cmo-ms-prometheus 9090:9090
```

The Service forwards to one replica. To check each replica, forward to
`pod/prometheus-federate-cmo-ms-0` and `pod/prometheus-federate-cmo-ms-1`
in turn. After a few 30-second scrape intervals, run this in another terminal:

```sh
curl -fsS 'http://127.0.0.1:9090/api/v1/targets?state=active' |
  jq -e '
    if .status != "success" then error("Target query failed") else
      [.data.activeTargets[]
       | select(.scrapePool == "serviceMonitor/federate-cmo/federate-cmo-smon/0")
       | {health, lastError, lastScrape}]
      | if length == 0 then error("No active federation targets")
        elif all(.[]; .health == "up" and .lastError == "") then .
        else error("Unhealthy federation targets: \(.)") end
    end'
```

If no targets appear, check the stack and Service selectors and the monitor's
events. For a failed scrape, inspect `lastError` for authentication or TLS errors.
Confirm that the following query in [Prometheus](http://127.0.0.1:9090/)
returns a positive count, including after credential rotation:

```promql
count(container_memory_working_set_bytes{namespace="federate-cmo",source="my-openshift-cluster"})
```
