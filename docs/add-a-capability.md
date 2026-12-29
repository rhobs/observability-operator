# Add an ObservabilityInstaller capability

A capability is one part of the `ObservabilityInstaller` resource, such as
tracing or logging. This is an internal pattern for the
`ObservabilityInstaller` controller, not a plugin system.
See [`logging/`](../pkg/controllers/observability/logging/) as a
multi-operand example and
[`tracing/`](../pkg/controllers/observability/tracing/) for Tempo and
OpenTelemetry.

## Review map

| Where | What |
| --- | --- |
| `pkg/apis/observability/v1alpha1/` | Typed API, a separate Go module |
| [`capability/`](../pkg/controllers/observability/capability/) | The `Capability` interface and its contract, OLM and status helpers |
| [`capabilities.go`](../pkg/controllers/observability/capabilities.go) | Registration and cross-installer aggregation (`aggregateShared`) |
| [`reconcilers.go`](../pkg/controllers/observability/reconcilers.go) | Turns capability output into apply and delete reconcilers |
| [`observability_controller.go`](../pkg/controllers/observability/observability_controller.go) | Reconcile loop, watches, status, RBAC markers |

CRDs, deepcopy code, bundle manifests, RBAC and `docs/api.md` are generated;
review their sources and verify with `make generate bundle`.

## The Capability interface

A capability *describes* resources; the controller decides what to apply and
what to delete. Each implementation lives in
`pkg/controllers/observability/<name>/`, keeps its typed operand builders there,
and exposes a constructor returning `capability.Capability`. The parent package
imports capabilities, never the reverse, and has no capability-specific
code.

The full contract is documented on the interface in
[`capability.go`](../pkg/controllers/observability/capability/capability.go).
In summary:

| Method | Scope | May read the API | Purpose |
| --- | --- | --- | --- |
| `Name()` | — | no | Unique name for errors and logs |
| `Inventory(installer)` | per installer | no | Every resource the capability may create for this installer, whatever its spec |
| `Desired(ctx, installer, reader)` | per installer | yes | Resources to apply for the current spec; empty when disabled |
| `SharedInventory()` | cluster | no | Every resource shared between installers, such as a UIPlugin |
| `SharedDesired(installer)` | cluster | no | Shared resources this installer needs |
| `Operators()` | cluster | no | Every OLM operator the capability may install |
| `OperatorsDesired(installer)` | cluster | no | Whether this installer needs the operators |
| `UpdateStatus(ctx, installer, reader)` | per installer | yes (cache) | Set and clear this capability's status fields |
| `WatchTypes()` | — | no | Operand kinds whose changes trigger reconciliation |
| `LegacyInventory(installer)` | per installer | no | Optional: resources created under old names, deleted only if COO labelled them |

Resources come in pairs: an *inventory* of everything that may exist and the
*desired* subset. Inventory entries that are not desired are deleted, matched
by GVK, namespace and name. This single rule covers disabling a capability,
disabling a feature of it, and deleting an installer. The controller rejects a
desired resource that is not in the matching inventory, so everything it
creates can be cleaned up.

### Lifecycle

Reconciling one installer:

1. Shared state is aggregated over all installers that are not being deleted:
   `SharedInventory`, `SharedDesired`, `Operators` and `OperatorsDesired`.
2. Per-installer state is computed for the current installer: `Inventory`, and
   `Desired` unless it is being deleted.
3. Desired operators are subscribed unless an equivalent package is already
   installed. Desired resources are applied with server-side apply. Undesired
   inventory is deleted, as are COO-managed subscriptions and CSVs that no
   installer needs.
4. Watches start for `WatchTypes` whose API group is served.
5. The finalizer is removed if the installer is being deleted.
6. `UpdateStatus` runs for every capability and the status is written.

| Installer state | `Desired` | `Inventory` | Operators | Shared resources |
| --- | --- | --- | --- | --- |
| Enabled | Operands | Deleted if not desired | Requested | Requested |
| Operators only | Empty | Deleted | Requested | Not requested |
| Disabled or absent | Empty | Deleted | Not requested | Not requested |
| Deleting | Not called | Deleted | Not requested | Not requested |

Operators and shared resources remain while **any** installer requests them.

### Errors

An error from `Desired` stops applies and deletes for that capability's
per-installer inventory, but other capabilities continue. The error is reported
in the `Reconciled` condition and retried with backoff. Shared cleanup and
operator removal are deferred until every per-installer plan succeeds, because
they affect other capabilities and installers. An invalid shared plan aborts the
reconcile.

### Shared resources

Most resources belong to one installer: their names include the installer
name, and they are listed by `Inventory` and `Desired`. A *shared* resource is
one that several installers need, but which can exist only once in the cluster.
It usually has a fixed, well-known name. For example, OpenShift Console allows
only one logging UIPlugin, named `logging`, whatever the number of installers
with logging enabled. Shared resources are listed by `SharedInventory` and
`SharedDesired` instead.

**When it exists.** On every reconcile of any installer, the controller calls
`SharedDesired` for every installer that is not being deleted. A shared
resource is applied if at least one installer requests it, and deleted once
none does.

**No installer owns it.** Per-installer resources get an owner reference to
their installer, if they are in its namespace, and the label
`app.kubernetes.io/part-of: <installer name>`. Shared resources get neither:
the controller applies them with `reconciler.NewSharedUpdater` instead of
`reconciler.NewUpdater`. An owner reference would make Kubernetes delete the
resource with its installer while others still need it. Both the owner reference
and the label would also change whenever a different installer reconciles.

**Which configuration wins.** Installers may request different configurations
for the same resource. For example, each installer's logging plugin points to
its own LokiStack. The controller can't merge them, so it uses the request of
the first installer listed by the API server and ignores the others. The API
server lists installers by namespace, then by name. Every reconcile computes
the same result, so all installers apply the same object. They don't
overwrite each other on alternate reconciles. As a result, the logging console
shows the LokiStack of the first installer only.

**Which resources are deleted.** A shared resource name may already be used by
a resource that a user created by hand. COO labels every resource it applies
`app.kubernetes.io/managed-by: observability-operator`. A missing shared
resource is created, but an existing one is updated, or deleted when unused,
only if it has this label. A resource without it is never changed.

As described under [Errors](#errors), shared resources are not deleted while
any per-installer plan fails.

### Names

Name per-installer resources with the helpers in
`pkg/controllers/observability/capability/names.go`. Each name is derived
from the installer, so installers never collide, and is bounded with
`util.ResourceName`, so long installer names stay valid.

| Helper | Pattern | Use for | Example |
|---|---|---|---|
| `OperandName` | `<installer>-<parts>` | Namespaced resources users work with: operand CRs, service accounts | `test-loki` |
| `InternalName` | `coo-<installer>-<parts>` | Namespaced resources COO maintains for itself: copied credentials and TLS material | `coo-test-loki-storage-ca` |
| `ClusterName` | `coo-<len(ns)>-<ns>-<installer>-<parts>` | Cluster-scoped resources that belong to one installer, such as collector RBAC | `coo-2-ns-test-logging` |

Cluster-scoped names include the namespace because installers in different
namespaces can have the same name. The namespace length prefix stops hyphens
from making different namespace/name pairs produce the same string.

Shared resources keep their fixed, well-known names. Tracing's TempoStack and
OpenTelemetryCollector predate these helpers and are named after the installer
only; they are not renamed because renaming an operand replaces it.

## Implement

1. **Extend the typed API** in `pkg/apis/observability/v1alpha1/`. Embed
   `CommonCapabilitiesSpec`, add a pointer field to `CapabilitiesSpec` with a
   nil-safe getter, and define validation and status fields. Object storage
   is capability-specific: tracing uses `TracingObjectStorageSpec` and logging
   uses `LokiObjectStorageSpec`, both built from the shared provider specs
   (`S3Spec`, `AzureSpec`, ...). Add API tests, including tests for
   CEL validation rules, then run `make generate`. Don't hand-edit generated
   files.

2. **Inventory.** Return every per-installer resource, whatever the spec:
   include TypeMeta and the correct namespace and name, since identity is
   GVK + namespace + name. `Inventory` takes no reader, so cleanup never depends
   on referenced credentials that may be missing. Include the operator-owned
   copies of storage credentials and TLS material. Name resources as described
   under [Names](#names).

   When renaming a resource, implement the optional
   `capability.LegacyInventory` interface and return the old identity there,
   not in `Inventory`, so it is deleted after upgrade. Old names may not be
   unique, so legacy resources are deleted only if they carry the
   `app.kubernetes.io/managed-by: observability-operator` label; see
   `tracing.legacyOtelCollectorRBAC`.

3. **Desired.** Return nothing when the capability is disabled. Otherwise build
   the operands; validate unsupported combinations and return an error. For
   object storage, copy the referenced credentials into operator-owned secrets
   using the key names expected by the operand's operator; see
   `tracing.tempoStackSecrets` and `logging/storage.go`.
   The reader reads directly from the API server, so referenced Secrets and
   ConfigMaps need not be cached.

4. **Shared resources and operators.** `SharedInventory`, `SharedDesired`,
   `Operators` and `OperatorsDesired` are called for every installer on every
   reconcile of any installer. They must be cheap, deterministic and must not
   read the API. `SharedInventory` and `Operators` must not depend on any
   installer, so cleanup works when no installer exists. Build operator
   requirements with `capability.NewOperatorRequirement`; `EquivalentPackages`
   list other packages, such as a community build, that satisfy the
   requirement. `OperatorsDesired` is true when the capability is enabled or
   `operators.install` is true.

5. **Status and watches.** Clear the capability's status fields first so that
   disabling cannot leave stale values, then return an empty `StatusResult` if
   disabled. Never modify `Conditions` or another capability's fields. Use
   `capability.StatusReadError` for operand reads: a missing operand or CRD
   requests a short retry without an error; other failures also report an
   error. List the operand types read by `UpdateStatus` in `WatchTypes`.

   Status must reflect what is actually checked: logging's `status.lokistack`
   means the LokiStack exists, not that it is ready; `status.logging` reflects
   the ClusterLogForwarder `Ready` condition.

6. **Wire the capability.** Register the constructor in `capabilities.go`,
   passing only its operator configuration. For new operators, add options to
   `Options`, configure them in `pkg/operator/operator.go`, and add CSV flags
   in `cmd/operator/main.go`. Register operand API types in
   `pkg/operator/scheme.go`, otherwise they cannot be applied or watched. Add
   kubebuilder RBAC markers to `observability_controller.go`. The
   `ObservabilityInstaller` controller stays behind the OpenShift feature gate.
   For a new console plugin or image, update the UIPlugin compatibility matrix.

## Test and regenerate

In the capability package, cover enabled, disabled, absent, operators-only and
deleting installers; that every desired object is in the inventory; that the
inventory reads no credentials; provider mappings and TLS; names across
namespaces; status for missing, not-ready and ready operands; and shared
resources. The parent package tests aggregation across installers, label-guarded
shared cleanup, that watch types are registered in the operator scheme, and
error isolation between capabilities. Add E2E coverage where practical.

```bash
make generate bundle
make test-unit
make lint
(cd pkg/apis && go test ./...)
```

Commit the generated API, CRD, RBAC, bundle and documentation changes. E2E
tests require a cluster; see the [developer documentation](developer.md).
