# Design

## Context

See `proposal.md` for motivation. Current state and constraints that shape the
approach:

- `pkg/controllers/uiplugin` reconciles one `UIPlugin` CR at a time. The
  compatibility matrix selects an image per signal; Monitoring already uses the
  merged `ui-monitoring` image but still gets a CR-named frontend.
- The merged monitoring plugin (OU-1597) serves Monitoring, Logging,
  DistributedTracing and TroubleshootingPanel from one process and one image.
  Its runtime contract is strict: unrecognized `config.yaml` fields are rejected,
  so COO must emit only supported sections and flags.
- Per-CR backends are not interchangeable: Perses, the health analyzer and Logging
  tenant roles carry their own service accounts, CRDs, admission and user
  bindings. Only the frontend converges.
- The `observability.openshift.io/v1alpha1` `UIPlugin` API must not change. Fixed
  frontend names are therefore part of the operator's runtime contract, not the
  API.
- All OpenShift-specific behavior stays behind `--openshift.enabled`; the UIPlugin
  controller is registered only when that gate is on.
- Tracked as OU-1598 (epic OU-1545); depends on the merged monitoring-plugin image
  and runtime contract from OU-1597. The monitoring-plugin per-signal timeout
  implementation lives on branch `OU-1598-per-signal-query-timeouts` (commit
  `9e8db10f` when this design was written); COO must select an image containing it
  before enabling the timeout fields. Increment history remains in commit messages.

## Goals / Non-Goals

**Goals:**

- One shared frontend for every effective contributor, with deterministic merging
  of features, config, proxies, placement and RBAC.
- Per-signal migration controlled by one explicit matrix flag, so a signal can
  stay on the legacy path without affecting shared contributors.
- Safe cutover: no console window without a plugin, no deletion of backend or
  desired shared identities, no ownership adoption based on names or labels.
- Shared status on every contributor that explains both successful convergence and
  degraded partial application.
- A lifecycle that is safe across operator restarts, interrupted reconciles and
  contributor churn.

**Non-Goals:**

- Changing the `UIPlugin` API, CRD schema or admission validation.
- Removing the legacy per-CR path in this change.
- Automating rollback to an older COO version.
- Replacing per-CR backends with shared ones, except Korrel8r, which is one
  workload by nature.
- Retroactively sweeping unmarked historical RBAC or objects without exact owner
  identity.

## Decisions

### Pure aggregation split from cluster discovery

`renderSharedState` receives already resolved `sharedSignal` values (CR plus
resolved `UIPluginInfo`) and performs no API calls. Planning (listing CRs,
compatibility lookup, image resolution, deletion exclusion) stays in the
controller.

- Rationale: the 16 presence combinations, conflict rules and proxy/RBAC merges
  become table-testable without a fake cluster, and cluster failures cannot be
  mistaken for empty contributor sets.
- Alternatives: reconcile the shared state inside a single controller loop with
  client calls; rejected because error attribution and last-known-good semantics
  become untestable.

Render outcomes are part of the contract:

| Outcome | Meaning |
|---|---|
| `(nil, nil)` | No effective contributor; teardown rules apply. |
| `(state, nil)` | Apply the state. |
| `(state, placement conflicts)` | Apply everything except the Deployment, which keeps its live spec. Publication and obsolete-frontend retirement wait, because the retained Deployment may not serve the current contributor set. |
| `(nil, errors)` | Cannot merge; keep the last known good shared runtime. |

### Derive the plan from all CRs on every event

When the cluster version has a shared-enabled matrix entry, each reconcile lists
all `UIPlugin` CRs through the uncached reader, even for a deleted request. The
requested CR's legacy path runs independently; errors are joined after both paths.

- Rationale: a deleted CR must still trigger ownership recomputation and teardown,
  and a shared failure must not starve legacy signals.
- Alternative: per-contributor watches with incremental state; rejected because
  the source of truth would be split across caches and restarts.

### Ownership by explicit non-controller owner references

Shared objects carry a non-controller owner reference for every effective
contributor, recomputed each reconcile. Legacy controller references are accepted
only when they identify exactly the authorized owner; controller and
block-deletion flags are cleared for shared guards. Desired owner lists are
replaced with UID and resource-version preconditions before applying desired
fields.

- Rationale: Kubernetes garbage collection then removes the shared objects only
  after the last CR is gone, without inventing a finalizer protocol for the shared
  set.
- Alternatives: controller ownership by one "primary" CR (loses objects when that
  CR is deleted) or a synthetic owner (never collected). Both rejected.
- Consequence: `Owns(...)` watches match every owner, not just the controller
  owner; resource-version watches cover owner-list changes.

### Guarded shared updater and deleter

All shared frontend resources go through a shared updater that reads uncached,
reserves missing names atomically, validates live ownership, replaces references
exactly, then applies desired fields. Deletion requires an uncached reread, an
exact owner identity set, and UID plus resource-version preconditions; labels
never authorize either operation.

- Rationale: server-side apply alone retains removed owners and is not an
  authorization mechanism. Metadata-only owner replacement is required before
  workload writes, and a concurrent edit must cause a retry rather than a silent
  overwrite.
- Alternatives: plain SSA with `ForceOwnership`; rejected after a regression
  showed a removed co-owner surviving and a deleted-resource race allowing
  resurrection or unauthorized deletion.

### Availability gates publication and retirement, not application

Runtime objects are applied first. ConsolePlugin creation/registration and
obsolete-frontend retirement wait for the shared Deployment to be current and
Available. Marked RBAC retirement additionally waits for the rollout to finish (no
old replicas), because `Available` can describe old serving pods.

- Rationale: registering before rollout creates a broken console window; revoking
  RBAC while old pods serve revokes permissions they need.
- Alternatives: register optimistically and let the console retry; rejected
  because a missing plugin is user-visible and not self-healing.

### Cutover performs registration migration before deletion

For every migrated signal, the per-type console name is deregistered before its
obsolete Deployment, Service, ServiceAccount, ConfigMap, policy, RBAC or
ConsolePlugin is deleted. Backend identities are excluded per contributor,
including when a CR is named like a backend workload (`korrel8r`).

- Rationale: deletion order determines whether users see a missing plugin; name
  overlap must not turn a backend into a frontend candidate.
- Alternatives: delete first and register after; rejected.

### Teardown re-lists uncached and is blocked by live ownership

A valid empty plan triggers teardown only after a fresh uncached plan confirms no
effective contributor. Every candidate is read and ownership-checked before any
console deregistration. A legacy-routed Monitoring CR blocks teardown because it
may own the shared registration or workload names. Invalid renders never trigger
teardown.

- Rationale: a cached empty list can race a re-created CR; a stale empty plan must
  not destroy a resource a live contributor now owns.
- Alternatives: trust the triggering event's cache and delete immediately;
  rejected.

### Shared frontend RBAC is inventoried by marker

Copied frontend RBAC carries
`observability.openshift.io/shared-frontend-rbac: <namespace>`. The marker selects
candidates only; exact ownership and live contributor snapshots still authorize
retirement. Unmarked backend, tenant and historical RBAC is never swept.

- Rationale: broad name or label matching risks deleting user- or
  backend-owned permissions during upgrades.
- Alternative: infer frontend RBAC from the legacy naming convention; rejected
  because names collide with backend and tenant resources.

### One Korrel8r owned by the TroubleshootingPanel

The merged frontend calls Korrel8r only for the `troubleshooting` feature; its
logging feature (like the legacy `logging-view-plugin`) never does. The shared path
therefore renders Korrel8r once, owned and configured by the shared
TroubleshootingPanel contributor alone, running as `monitoring-sa`. Logging's
legacy `korrel8r` proxy is not carried into the shared frontend. Without that
contributor, the operator deletes Korrel8r objects owned only by UIPlugins as
shared owners, under the exact live owner set, instead of waiting for garbage
collection. A legacy-routed TroubleshootingPanel keeps its per-CR controller
ownership and the shared path stays out.

- Rationale: `monitoring-sa` carries the rebound Korrel8r view, cluster-monitoring
  and Alertmanager permissions only while the TroubleshootingPanel contributes
  them. Keeping Korrel8r alive for Logging would leave it running after those
  permissions are retired, for a consumer that never calls it.
- Alternatives: keep Korrel8r per-CR (rejected: the shared frontend proxies to one
  endpoint); keep it alive for Logging with Logging-contributed RBAC (rejected:
  grants the frontend service account broad read access for no consumer).

### Status is derived once and fanned out

A pure status calculation produces `Available`, `Reconciled` and `Degraded` from
the shared observation; a status writer preserves unrelated conditions and skips
unchanged writes. Availability requires an Available Deployment condition,
available replicas, a matching observed generation and no deletion timestamp.

- Rationale: all contributors observe the same shared runtime, so their status
  must agree without duplicating logic.
- Alternative: compute status independently per CR; rejected because divergent
  observations are the failure mode being fixed.

### Explicit matrix opt-in

`CompatibilityEntry.SharedDeployment` is explicit rather than inferred from the
image key. All four GA signals are enabled; the entries keep their per-CR image
keys for the legacy path, while shared signals always run the `ui-monitoring`
image.
If no entry for the cluster version enables sharing, the controller runs only the
legacy path. An all-off matrix is not an empty contributor set: it must not
deregister the plugin or tear down shared resources. It is not a rollback procedure.

- Rationale: Monitoring used the merged image before shared support existed, and
  image-name inference would migrate signals accidentally.
- Alternative: infer from image; rejected.

### Runtime configuration follows the merged plugin contract

The shared path emits only the merged plugin's supported flags and YAML:

```yaml
# Optional shared HTTP-server limit, NOT a per-signal query timeout.
timeout: 120s
logging:
  timeout: 30s
  logsLimit: 1000
  schema: select
  showTimezoneSelector: true
distributedTracing:
  timeout: 60s
troubleshootingPanel:
  timeout: 45s
```

- No `monitoring` section: Monitoring settings remain dynamic flags, proxies and
  backends.
- Signal flags are `logging`, `tracing` and `troubleshooting`; `agent-navigation`
  is optional; Monitoring feature flags remain dynamic.
- Proxy aliases: `backend` targets the shared `monitoring` Service; Logging's own
  backend becomes `loki`; `korrel8r`, `perses` and ACM aliases keep their targets.
- The plugin parses this file strictly. Do not add unsupported config fields.
- Durations are YAML strings; the frontend receives seconds.
- An omitted tracing or troubleshooting `timeout` keeps existing behavior;
  explicit `0s` means no signal query deadline.
- A signal without configuration gets no section. Images without the per-signal
  timeout schema reject the `distributedTracing` and `troubleshootingPanel` keys,
  even when empty.
- COO omits the top-level `timeout`. Omitting it disables the shared server
  timeout; a missing config file instead defaults to 30 seconds. A top-level value
  can cap longer per-signal timeouts.
- The long-lived console event stream is deliberately not bounded by a signal
  timeout; Korrel8r queries are bounded during response decoding.

## Risks / Trade-offs

- **Cross-resource operations are not atomic** → Every step is idempotent and
  guarded; retries converge. Status may briefly describe a partially applied
  state.
- **Cached reads can race contributor changes** → Teardown and retirement re-list
  uncached and compare UID/resource-version snapshots; changed inputs force a
  retry.
- **Fake clients do not model admission, SSA validation or garbage collection** →
  Isolated API-server tests (`COO_ENVTEST=1`) cover SSA and native validation;
  real-cluster validation still owns GC, admission, rollout and console behavior.
- **Perses types are not fully SSA-testable with fake clients** → API-server tests
  use permissive external fixtures; real Perses schema/admission remains a
  cluster-validation item.
- **Removing a contributor changes the Deployment spec** → Publication and cleanup
  wait for the next rollout instead of treating `Available` as sufficient. This
  adds latency but prevents mixing old and new contributor sets.
- **Fixed names are a runtime contract** → A legacy CR named `monitoring` is
  converted in place with its immutable selector retained; renamed CRs rely on
  guarded cleanup. Do not rename shared objects without a migration.
- **Renamed CRs cannot exist today** → The API's CEL rules pin each type to its
  fixed CR name, so the renamed-CR cutover and its guarded-cleanup tests cover a
  state admission forbids. They are kept as defense for a future relaxation of
  that rule; they cannot be validated in a cluster as written.
- **Top-level HTTP timeout is omitted from the rendered config** → The merged
  plugin then disables the shared server timeout, while per-signal timeouts still
  apply. Decide before shipping a config that depends on a global limit.
- **Explicit empty `nodeSelector: {}` is indistinguishable from an omitted one**
  → The default `kubernetes.io/os=linux` selector is re-applied. Accept for now;
  changing it requires carrying presence separately.
- **Two CRs of the same signal type render-fail every contributor** → They all
  report `Degraded`. Rejecting earlier needs CEL/admission, which is an API change
  and out of scope.
- **One image serves every signal** → The configured `ui-monitoring` image must
  ship the logging, tracing and troubleshooting features; a configured tracing or
  troubleshooting timeout additionally needs the per-signal timeout schema. No
  official release serves all four signals yet, so the operator defaults and the
  ART bundle temporarily pin a digest of the consolidated build used for cluster
  validation, which lacks the timeout schema. Replace it with an official release
  that has the schema before shipping.
- **Runtime mismatches surface only on a cluster** → A flag the merged plugin does
  not know (COO once emitted `mcp-overview` instead of `overview`) silently
  disables a feature without any error. Repeat the runbook's cluster session for
  every `ui-monitoring` image bump.
- **Fresh installs log transient apply conflicts** → The first one or two
  reconciles of a clean install, and of contributors added together, can log
  `updater failed to apply` (`the object has been modified`) or `shared RBAC
  retirement requires the current contributor snapshot` while names are reserved
  or contributor versions move; the next reconcile converges. Not user-visible.
- **Operator restarts briefly deregister the shared plugin** → The
  shutdown-cleanup runnable in `pkg/operator/operator.go` (from #1084, not part of
  this change) removes every UIPlugin console name from the Console on any
  operator stop, so a restart or upgrade drops `monitoring-console-plugin` for the
  few seconds until the new pod re-registers it. That contradicts "deregistered
  only when the last effective contributor is gone"; the legacy path has the same
  behavior for every per-type plugin. On a real OLM uninstall it does not even
  work: OLM removes the operator's RBAC with the CSV, the cleanup's list is
  forbidden, and the registration outlives the plugin. Changing it means deciding
  how operator uninstall cleans up the Console instead.
- **The cluster monitoring plugin and COO's plugin share frontend state** → On
  OpenShift 5.x, CMO runs the same merged plugin as `monitoring-plugin`
  (`openshift-monitoring`) with `alerting,legacy-dashboards,targets,metrics`;
  COO runs it as `monitoring-console-plugin` with the UIPlugin features. Both stay
  installed and are not going to be merged. They are separate ConsolePlugins with
  disjoint features, routes and navigation IDs, but both register the
  `console.redux-reducer` scope `mp`, and the console keeps only one reducer per
  scope (`pluginReducers[scope] = reducer`). The two plugins then share one
  `plugins.mp` state, which holds only while their images agree on its shape;
  CMO's plugin follows the payload, COO's follows `ui-monitoring`. Both also
  declare the `observe-virt-perspective` navigation section, which the console
  does not deduplicate, so the virtualization perspective may show it twice
  (not observed: needs a cluster with OpenShift Virtualization). With all four
  signals shared, a cluster with only a Logging, tracing or troubleshooting
  `UIPlugin` now loads this code too.
- **Overlapping ownership helpers** → `pkg/reconciler` keeps the label-guarded
  `NewSharedUpdater` (shared logging capability resources) next to the
  owner-identity `NewSharedOwnedUpdater` (shared console frontend), and three
  owner-identity validators (`owned_deleter.go`, `shared_ownership.go`,
  `shared_teardown.go`). They guard different invariants; consolidating them is
  a follow-up refactor.

## Migration Plan

1. Ship with all four GA signals shared-enabled and a `ui-monitoring` image that
   serves them (temporarily the pinned consolidated build).
2. On a throwaway OpenShift cluster, run
   `docs/design/single-monitoring-plugin-validation-runbook.md`: fresh install,
   renamed/in-place cutover, pending rollout, disabled/last-contributor teardown,
   interrupted cutover, Perses admission, marked RBAC retirement and rollback.
3. Validate the merged plugin runtime contract (flags, config sections, proxy
   aliases) and the per-signal timeout schema with an image containing the
   monitoring-plugin change.
4. Run the shared-frontend E2E scenarios (`test/e2e/uiplugin_shared_test.go`) on
   an OpenShift cluster.
5. Rollback is manual: delete all `UIPlugin` CRs so teardown runs, remove COO, and
   reinstall the previous version, which recreates per-type resources from CRs.
   Any leftover shared or marked object indicates a teardown defect.

## Open Questions

- Should explicit `nodeSelector: {}` keep suppressing the default selector per CR?
- Should `NewSharedUpdater` and `NewSharedOwnedUpdater` be consolidated behind one
  documented API?
- Should the renamed-CR cutover stay in the spec while CEL forbids renamed CRs, or
  should the CEL rule be relaxed?
- Should same-type duplicate CRs be rejected by admission (CEL) instead of
  degrading every contributor at render time?
- Should the merged plugin give COO's deployment its own Redux scope (or match the
  CMO plugin version) so the two plugins stop sharing `plugins.mp` state?
- Which COO release and image first carries the per-signal timeout schema? This is
  a release decision, not a design one.
