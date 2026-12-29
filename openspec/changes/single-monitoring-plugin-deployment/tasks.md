# Tasks

Sections follow the order in which the change lands. Checked tasks are implemented
and verified as described; unchecked tasks remain before this change can be
archived.

## 1. Monitoring plugin fixes

- [x] 1.1 Emit the `overview` feature flag the merged plugin knows instead of `mcp-overview`, and verify the Monitoring plugin info test (`monitoring.go`)
- [x] 1.2 Render the global Prometheus datasource as a cluster-scoped `PersesGlobalDatasource` (`prometheus-global-datasource.go`)

## 2. Shared ownership primitives

- [x] 2.1 Apply all shared frontend resources, including NetworkPolicies, with the guarded shared owned updater; use the exact-owner deleter for removal. Verify legacy conversion, exact owner replacement, UID/resource-version guards, spoofed ownership, races and admission changes (`pkg/reconciler`)

## 3. Frontend and backend split

- [x] 3.1 Separate per-CR frontend and backend reconcilers without changing legacy behavior, and verify the existing UIPlugin tests pass unchanged (`components.go`, `backend_components.go`, `network_policy.go`)

## 4. Shared frontend model

- [x] 4.1 Implement deterministic placement merging with conflict attribution and verify table-driven tests cover all 16 presence combinations, toleration deduplication, order independence and no input aliasing (`shared_placement.go`)
- [x] 4.2 Implement the pure shared-state renderer over resolved contributors and verify tests cover the nil-state/errors distinction, duplicate contributors, adding/removing contributors and merged Deployment/Service input (`shared_state.go`)
- [x] 4.3 Merge features, `config.yaml` sections, proxies and frontend RBAC targeting `monitoring-sa`, and verify tests cover flag unions, `backend`/`loki` retargeting, external backend preservation, tenant-role exclusion, the TroubleshootingPanel-only `korrel8r` proxy and conflicting aliases/TLS (`shared_state.go`)
- [x] 4.4 Treat a CR with every optional Monitoring section absent or invalid as inactive, while a configured-but-disabled section stays a valid base-feature contributor, and verify both cases in tests (`shared_state_test.go`, `shared_plan_test.go`)
- [x] 4.5 Omit the `config.yaml` section of an unconfigured signal, so images without the per-signal timeout schema still parse the file, and verify features stay enabled (`TestRenderSharedStateOmitsUnconfiguredSections`)
- [x] 4.6 Add explicit `SharedDeployment` matrix gating with every signal off, and verify an all-off matrix selects no shared action (`compatibility_matrix.go`)
- [x] 4.7 Implement list-all planning and shared status calculation, and verify tests cover deleting/absent/invalid contributors, mixed plans, placement scoping, status idempotence and preserved conditions (`shared_plan.go`, `shared_status.go`)

## 5. Shared reconciliation

- [x] 5.1 Gate ConsolePlugin publication and active contributors' per-type frontend retirement on a current Available Deployment. Cover registration migration, guarded deletion and backend preservation (`shared_reconcile.go`, `shared_cleanup.go`)
- [x] 5.2 Implement disabled/last-contributor teardown with an uncached re-list, preflight ownership checks, deregistration before deletion and a legacy-Monitoring block, and verify tests cover re-enable races, stale empty plans, interrupted deletes and concurrent console edits (`shared_teardown.go`)
- [x] 5.3 Mark copied frontend RBAC and retire it only after a full rollout, and verify tests cover all four RBAC kinds, desired/unmarked/other-namespace preservation, changed contributor snapshots and changed candidate metadata (`shared_rbac.go`)
- [x] 5.4 Reconcile one shared Korrel8r instance owned by the TroubleshootingPanel contributor and removed without it, and verify tests cover its sole ownership, removal after the panel leaves (including a stale co-owner), Logging-only non-creation, legacy-routed and legacy-controlled instances and the shared service account (`shared_korrel8r.go`)
- [x] 5.5 Add isolated API-server tests for native SSA, immutable selector takeover, Service cluster-IP preservation, exact owner replacement, availability-gated registration and Perses enable/disable, and verify they pass with `COO_ENVTEST=1` (`shared_envtest_test.go`)

## 6. Controller routing

- [x] 6.1 Wire shared reconciliation ahead of the requested CR's not-found/deletion returns, run legacy and shared paths independently, declare the ClusterRole/ClusterRoleBinding write verbs, and verify fake-client controller tests for mixed paths, missing requests and failure isolation (`controller.go`, `shared_controller.go`)
- [x] 6.2 Test the COO 1.6 upgrade for each canonical signal and all four together using fixtures from `upstream/release-1.6`. Verify in-place adoption, availability-gated retirement, rebound frontend RBAC, TroubleshootingPanel ownership of Korrel8r and unchanged Logging tenant roles (`TestRelease16UpgradeCutover`).
- [x] 6.3 Cover a deleting or already-absent contributor during the 1.6 upgrade. Remove its obsolete registration even after garbage collection; keep foreign, shared and still-serving registrations (`TestRelease16WithdrawalDuringRollout`).

## 7. Enablement

- [x] 7.1 Enable Monitoring, Logging, DistributedTracing and TroubleshootingPanel in the compatibility matrix, and verify matrix tests pin every GA signal to the shared path and the merged image (`compatibility_matrix_test.go`)
- [x] 7.2 Temporarily pin the consolidated `ui-monitoring` build that serves all four signals, by digest, in the operator defaults and the ART bundle (`cmd/operator/main.go`, `hack/render-art-bundle.py`, `bundle-art/`)
- [x] 7.3 Add E2E coverage for fresh install, cutover registrations, deletion of signals in two orders and last-contributor teardown, and verify it compiles (`test/e2e/uiplugin_shared_test.go`)

## 8. Validation and release

- [x] 8.1 Execute the pre-flight and install steps of `docs/design/single-monitoring-plugin-validation-runbook.md` on a throwaway OpenShift cluster, and verify no shared object or console registration appears before a `UIPlugin` CR exists (runbook §8)
- [x] 8.2 Validate fresh install and in-place cutover of all four signals, including immutable selectors, Service allocation, exact ownership, GC and legacy finalizer removal, and verify runbook scenarios 2.1 and 2.2 (runbook §8)
- [x] 8.3 Validate disabled/last-contributor teardown, placement-conflict retention and interrupted cutover, and verify runbook scenarios 2.3, 2.4 and 2.5 (runbook §8)
- [x] 8.4 Validate Perses against its real CRD/admission/operator and marked RBAC retirement, and verify runbook scenarios 2.6 and 2.7 (runbook §8)
- [x] 8.5 Validate manual rollback and the post-run console diff, and verify runbook scenarios 2.8 and 3 leave only Console metadata drift (runbook §8)
- [x] 8.6 Validate an OLM upgrade from COO 1.6 without configuration loss with runbook scenario 2.2 (runbook §8; 1.6.0 built from `release-1.6`, since no 1.6 bundle is published)
- [x] 8.7 Run the UIPlugin E2E suite on an OpenShift cluster and record the result (runbook §8: `TestUIPlugin` and `TestUIPluginUninstallCleanup` pass on OCP 5.0.6)
- [ ] 8.8 Replace the temporary `ui-monitoring` pin with an official release that serves all four signals and the per-signal timeout schema, and validate each signal's configured timeout, explicit `0s` versus omission, and that omitting the top-level timeout disables the shared server timeout
- [x] 8.9 Resolve the OpenShift 5.x CMO coexistence question and record the answer in `design.md` (both plugins stay installed; shared Redux scope recorded as a risk)

## 9. Remove standalone UIPlugin frontends

- [x] 9.1 Remove `SharedDeployment` and standalone frontend reconciliation. Verify that all four signals use one `ui-monitoring` Deployment and one ConsolePlugin, and that unsupported clusters leave the shared frontend untouched.
- [x] 9.2 Preserve per-signal backends and upgrade cleanup while removing mixed-mode logic. Verify COO 1.6 cutover, obsolete registration and finalizer cleanup, and shared Korrel8r ownership.
- [x] 9.3 Remove the standalone image overrides from the operator defaults and regenerate the ART bundle.
- [x] 9.4 Run the full unit suite, UIPlugin API-server tests, Go lint, and strict OpenSpec validation.

## Workflow follow-up

- Archive the change after it is merged, real-cluster validation is recorded, and the remaining validation tasks are complete or explicitly deferred.
- Verify the archived `uiplugin-shared-deployment` capability spec is present under `openspec/specs/`.
