# Proposal

## Why

The merged monitoring plugin can serve Monitoring, Logging, DistributedTracing and
TroubleshootingPanel, but COO still deploys one frontend per `UIPlugin` CR. That
duplicates Deployments, Services, ServiceAccounts, ConfigMaps and console
registrations for signals that share one image, and prevents the shared runtime
contract (one plugin, one console entry, per-signal configuration and timeouts)
from taking effect. This change moves all four signals onto one shared frontend.

Tracked as [OU-1598](https://redhat.atlassian.net/browse/OU-1598) under epic
[OU-1545](https://redhat.atlassian.net/browse/OU-1545); depends on the merged
monitoring-plugin image and runtime contract from
[OU-1597](https://redhat.atlassian.net/browse/OU-1597).

## What Changes

- Aggregate every effective shared `UIPlugin` CR into one frontend Deployment,
  Service, ServiceAccount, ConfigMap, ConsolePlugin, frontend NetworkPolicy and
  merged RBAC, using fixed `monitoring*` names.
- Gate the shared path per signal through a new `SharedDeployment` compatibility
  matrix flag. Monitoring, Logging, DistributedTracing and TroubleshootingPanel
  are all enabled; the flag remains the switch that keeps a signal on the legacy
  per-CR path.
- Reconcile the shared frontend from a full, uncached list of all `UIPlugin` CRs
  on every event, independent of the triggering CR, and fan the shared result out
  to each contributor's `Available`, `Reconciled` and `Degraded` conditions.
- Keep per-CR backends (Perses, health analyzer, Logging tenant roles) and
  reconcile one shared Korrel8r instance owned by the TroubleshootingPanel
  contributor, its only consumer in the merged frontend.
- Wait for the shared Deployment to be current and Available before publishing the
  ConsolePlugin or retiring an active contributor's frontend. Deregister the
  shared plugin only after the last effective contributor is gone.
- Adopt the canonical COO 1.6 Monitoring frontend in place. Retire the other
  per-type frontends with exact-owner deletion, preserving backend workloads.
- Preserve the last known good shared runtime when rendering, placement or
  ownership fails, and report `Degraded` instead of withdrawing resources.
- Treat explicitly disabled optional Monitoring features as valid base-feature
  contributions; only a CR with every optional section absent or invalid is an
  inactive contributor.
- Add fake-client, isolated API-server, E2E and manual cluster validation coverage
  for cutover, teardown, ownership and registration ordering.

No changes to the `observability.openshift.io/v1alpha1` `UIPlugin` API.

## Capabilities

### New Capabilities

- `uiplugin-shared-deployment`: aggregation, ownership, status, console
  publication, cutover, cleanup and teardown of the single shared UIPlugin
  frontend, plus the per-signal gating that lets signals migrate one at a time.

### Modified Capabilities

None.

## Impact

- `pkg/controllers/uiplugin` (routing, planning, rendering, reconciliation,
  status, cleanup, teardown, RBAC, Korrel8r) and `pkg/reconciler` (guarded shared
  updates and deletion).
- `pkg/controllers/uiplugin/compatibility_matrix.go`: new `SharedDeployment` flag
  and per-signal opt-in.
- Runtime contract with the merged monitoring plugin from OU-1597 (feature flags,
  config sections, proxy aliases) and the monitoring-plugin per-signal timeout
  change. The configured `ui-monitoring` image must serve all four signals.
- Cluster state: fixed frontend object names, owner references, NetworkPolicies,
  console plugin registration, and removal of obsolete per-type frontend objects.
- Tests and documentation under `docs/design/` and `test/e2e/`.
- No `UIPlugin` API, CRD or dependency change. The UIPlugin controller's RBAC
  marker now declares the ClusterRole/ClusterRoleBinding write verbs it uses; the
  generated cluster role already granted them through another controller.
