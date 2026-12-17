# OU-1598 cluster validation runbook

Operational checklist for validating the single shared monitoring-plugin deployment
(behavior specified in `openspec/changes/single-monitoring-plugin-deployment/`) on a
**throwaway OpenShift cluster**. Everything here is manual. The shared-frontend E2E
scenarios (`test/e2e/uiplugin_shared_test.go`) cover fresh install, cutover
registrations, deletion orders and teardown, but they are skipped on non-OpenShift
clusters, so a kind cluster cannot validate them either.

## Do not use a shared or in-use cluster

Every step below writes cluster-scoped state. In particular:

- `consoles.operator.openshift.io/cluster` `spec.plugins` is global: registering or
  deregistering a plugin changes what every user's console loads.
- A Monitoring `UIPlugin` CR with `clusterHealthAnalyzer.enabled` or
  `incidents.enabled`, and a TroubleshootingPanel CR, add RoleBindings
  (`alertmanager-view-rolebinding`, `monitoring-alertmanager-view-rolebinding`)
  **inside `openshift-monitoring`** to CMO's Role `monitoring-alertmanager-view`,
  plus cluster-scoped bindings (`cluster-monitoring-view`,
  `system:auth-delegator`) for the frontend service account. COO never writes the
  Role itself.
- Installing COO adds the `observability.openshift.io` and `monitoring.rhobs` CRDs
  and an operator Deployment in its own namespace.

Use a spare cluster (another sandbox, `cluster-bot`, or a dedicated OCP
installation). If a cluster is needed for unrelated work, use it first.

### Names that are already taken on OCP 5.x

CMO ships the merged plugin as `monitoring-plugin` in `openshift-monitoring`. COO
registers `monitoring-console-plugin` (see `getBasePluginInfo` and
`pluginTypeToConsoleName`). They are different ConsolePlugins, so COO never
deregisters or retargets CMO's, and the two coexist by design. Expect **two**
monitoring-related entries in `console.spec.plugins` while any COO UIPlugin
exists. The two share the console Redux scope `mp`; see the coexistence risk in
`design.md`.

## 0. Pre-flight snapshot

Run before installing anything and keep the output out of the repo.

```sh
NS=${COO_NAMESPACE:-operators}   # default of the Makefile variable
SNAP=$HOME/ou1598-snapshots/$(date +%Y%m%d-%H%M%S); mkdir -p "$SNAP"

oc get clusterversion version -o yaml            >"$SNAP/clusterversion.yaml"
oc get console.operator.openshift.io cluster -o yaml >"$SNAP/console.yaml"
oc get consoleplugins -o yaml                    >"$SNAP/consoleplugins.yaml"
oc get deploy -n openshift-monitoring            >"$SNAP/monitoring-deployments.txt"
oc get crd | grep -E 'uiplugin|monitoring\.rhobs|observability\.openshift\.io' >"$SNAP/crds.txt"
oc get csv -A                                    >"$SNAP/csv.txt"
oc get uiplugins.observability.openshift.io -A   2>/dev/null >"$SNAP/uiplugins.txt"
oc get pods -A | grep -i observability-operator   >"$SNAP/operator-pods.txt" || true
echo "$SNAP"
```

Record, at minimum:

- `console.spec.plugins` list (expected on a fresh 5.x cluster:
  `["networking-console-plugin","monitoring-plugin"]`).
- Whether the COO CRDs already exist (they must not).

## 1. Install the branch build

```sh
make operator          # build
make deploy            # image + bundle + operator-sdk run bundle into $COO_NAMESPACE
```

`make deploy` pushes images; point `IMG`/`BUNDLE_IMG` at a registry the cluster can
pull from. Running the operator outside the cluster is not supported for this
validation: the shared path needs the CRDs and the `--openshift.enabled` flag, which
the bundle sets.

After install:

```sh
oc get csv -n "$NS"
oc get deploy -n "$NS"
oc get consoleplugins | grep -c monitoring-console-plugin   # expect 0 until a CR exists
```

**Expected:** no `Deployment`, `Service`, `ServiceAccount`, `ConfigMap`,
`ConsolePlugin` or console registration appears, and `console.spec.plugins` is
unchanged. The shared controllers do nothing without a `UIPlugin` CR: reconcile is
event-driven, so an empty cluster produces no writes at all.

If this step already changes `console.spec.plugins`, stop and investigate before
continuing.

## 2. Scenario matrix

Run these in order, checking the "expect" column against the cluster. Each entry
lists the state that must be true afterwards, not the mechanism.

### 2.1 Fresh install, canonical name

```sh
oc apply -f - <<'EOF'
apiVersion: observability.openshift.io/v1alpha1
kind: UIPlugin
metadata:
  name: monitoring
  annotations:
    observability.openshift.io/api-support: GeneralAvailability
spec:
  type: Monitoring
  monitoring:
    perses:
      enabled: true
EOF
```

Expect, in `$NS`:

- Deployment/Service `monitoring`, ServiceAccount `monitoring-sa`,
  ConfigMap `monitoring-config`, ConsolePlugin `monitoring-console-plugin`,
  frontend NetworkPolicy allowing 9443/9444/9445.
- The Deployment is **not** `Available` at first: publication and console
  registration wait for the rollout. `monitoring-console-plugin` must not appear in
  `console.spec.plugins` while the Deployment is pending.
- After the rollout: ConsolePlugin exists, has a non-controller owner whose UID is
  the `monitoring` UIPlugin, points at Service `monitoring`, and
  `console.spec.plugins` contains `monitoring-console-plugin`.
- `oc get uiplugin monitoring -o jsonpath='{range .status.conditions[*]}{.type}={.status} {end}'`
  shows `Available=True`, `Reconciled=True`.
- Perses objects (`perses` Deployment/SA, dashboards, global datasource) exist and
  are owned by the CR.

### 2.2 Renamed CR (cutover from a legacy-named frontend)

Repeat 2.1 with `metadata.name: custom-monitoring` after deleting the `monitoring`
CR, or start from a cluster where COO previously ran the per-CR path.

Expect: the shared `monitoring` Deployment/Service/SA/ConfigMap are created; the
renamed CR's legacy objects (`custom-monitoring`, `custom-monitoring-sa`, ...) are
deleted only **after** the shared Deployment is available and the shared plugin is
registered; no console window where neither plugin is registered. Backend objects
(Perses, health analyzer) survive.

### 2.3 Disabled and last-contributor teardown

```sh
oc patch uiplugin monitoring --type=merge -p '{"spec":{"monitoring":{}}}'
```

Expect: `monitoring-console-plugin` leaves `console.spec.plugins` **before** the
shared frontend objects disappear; the UIPlugin reports `Available=False`; other
console registrations are untouched. Re-applying the previous spec restores
everything (including a fresh rollout).

Then delete the CR entirely and confirm the shared objects are gone and
`console.spec.plugins` is back to the pre-flight value.

### 2.4 Placement conflict must not pick a winner

With two shared signals (for example Monitoring and DistributedTracing):

```sh
# CR A: spec.deployment.nodeSelector: {node: a}
# CR B: spec.deployment.nodeSelector: {node: b}
```

Expect: the live Deployment is retained unchanged (no silent winner), and **both**
CRs report `Degraded=True` naming the disputed key.

### 2.5 Interrupted cutover

While the shared Deployment is pending, delete the legacy frontend objects by hand
(`oc delete deploy <cr-name> -n $NS`) and re-run: the reconciler must not delete
desired shared objects or backend objects, and must not deregister a plugin it did
not register.

### 2.6 Perses against the real backend

Perses objects are validated against the real Perses operator/CRD only on a
cluster. Verify: Perses Deployment ready, `PersesDatasource` (global and
namespaced) accepted by admission, dashboards apply without conflict, and disabling
`perses` removes the global datasource but leaves a same-named namespaced
datasource alone (a regression seen when the global datasource was rendered as a
namespaced `PersesDatasource`).

### 2.7 Marked RBAC retirement

Create `monitoring` + `distributed-tracing` CRs, let the rollout finish, then delete
the tracing CR.

Expect: tracing's ClusterRole/ClusterRoleBinding are rebound to `monitoring-sa`,
marked `observability.openshift.io/shared-frontend-rbac: <ns>`, and are deleted only
after the Deployment is fully rolled out (updated + ready, no old replicas). While
the rollout is pending they stay, because old pods may still be serving with them.

### 2.8 Rollback

Rollback is manual and not automated:

```sh
oc delete uiplugins.observability.openshift.io --all     # let teardown run
make undeploy
oc delete crd uiplugins.observability.openshift.io monitoringstacks.monitoring.rhobs ...
```

Expect after rollback: `console.spec.plugins` equals the pre-flight snapshot, no
`monitoring`/`monitoring-sa`/`monitoring-config`/`monitoring-console-plugin`
objects, and a previous COO version can re-create per-type CRs as before. Any
leftover marked RBAC or shared objects indicate a teardown bug — record them.

## 3. Post-run diff

```sh
SNAP2=$HOME/ou1598-snapshots/after; mkdir -p "$SNAP2"
oc get console.operator.openshift.io cluster -o yaml >"$SNAP2/console.yaml"
diff -u "$SNAP/console.yaml" "$SNAP2/console.yaml"
```

The only acceptable difference after a full teardown is `resourceVersion` /
`metadata.generation` drift on the Console object. Any leftover plugin name is a
defect.

## 4. Image and consolidation status (checked 2026-12-14)

COO's default Monitoring image (`cmd/operator/main.go`) is temporarily the
consolidated build from the 2026-12-14 session (§7),
`quay.io/rh-ee-dchromik/monitoring-console-plugin:OU-1598-single-monitoring-plugin@sha256:2a268ffb521c82e216d536589417c2574e23e7d8ace5c98d35c1e341d21af26b`:
all four signals, no per-signal timeout schema. The newest official release,
`quay.io/openshift-observability-ui/monitoring-console-plugin:v1.1.0`
(digest `sha256:1ee413a519f27724ed9d059db06e8199becd88c6026af0143530a6d0c046f0a0`),
is described below.

Stock v1.1.0 (`release-coo-ocp-4.22`, head `d8a049b3`) is a **partial** consolidation:

- Contains merged **Monitoring + Logging** (`9db4eebe`, PR #1360 and follow-ups).
- Exposed modules include `LogsPage`/`LogsDetailPage`/`LogsAlertMetrics`.
- Backend has `Logging Feature = "logging"` and `PluginConfig{ Logging, Timeout }`.
- Does **not** contain TroubleshootingPanel (`fa3e63f5`) or DistributedTracing
  (`646fa62c`) merges, and does **not** contain per-signal query timeouts
  (`9e8db10f`). Those commits are on `main` / `OU-1598-per-signal-query-timeouts`
  respectively, not on the v1.1.0 branch.
- `openshift-release` has no payload manifest or digest pin for
  `monitoring-console-plugin`; only CI build/test configs. COO's image comes from
  `cmd/operator/main.go`, not from the OCP payload.

Consequences for validation:

- Baseline install and Monitoring cutover can be validated with stock v1.1.0.
- All four signals are matrix-enabled. Logging can be validated with a v1.1.0-line
  image; Tracing and TroubleshootingPanel need an image that ships those features.
  Configure tracing or troubleshooting timeouts only with an image that has the
  per-signal timeout schema; unconfigured signals emit no `config.yaml` section.
- Task 4.7 (per-signal query timeouts) is blocked until an image contains
  `9e8db10f` (or equivalent merged behavior) and COO is told to use it via
  `--images=ui-monitoring=...`.
- A valid empty `monitoring-config` (`{}` or missing file) disables the plugin's
  shared HTTP server timeout on this plugin line; that is expected behavior, not a
  COO defect. A missing config file yields a 30s default; a present config with no
  top-level `timeout` disables the server timeout.

Confirm the image the shared frontend runs:

```sh
oc get deploy monitoring -n "$NS" -o jsonpath='{.spec.template.spec.containers[0].image}'
```

## 5. What this runbook does not cover

- Image/runtime contract with the merged plugin (OU-1597) and the per-signal query
  timeouts from `monitoring-plugin` `9e8db10f`; those need an image containing that
  commit.
- Logging tenant-role lifetime. Tenant roles stay per-CR by design. Korrel8r
  follows the TroubleshootingPanel alone (the merged logging feature never calls
  it): validate that it is owned only by that CR and removed when it is deleted,
  while a Logging CR keeps the shared frontend.
- Garbage collection timing: the tests use fake clients and envtest, neither of
  which runs a GC controller. Verify owner-less shared objects actually disappear.
- Console rendering with both monitoring plugins loaded, in particular the
  virtualization perspective, where both declare `observe-virt-perspective`.
  Needs a browser and a cluster with OpenShift Virtualization.

## 6. Reconciliation checklist (throwaway cluster)

Run this in order. Each item is "observe X; expected Y". If a check fails, stop
and capture the CR, operator logs and the affected object before changing
anything else.

### 6.0 Snapshot (done before install)

- [ ] Snapshot dir recorded (`$SNAP`); baseline `console.spec.plugins` noted.
- [ ] No COO CRDs (`uiplugins.observability.openshift.io`) and no COO operator pods.
- [ ] `console.spec.plugins` on a fresh 5.0.x cluster: `["networking-console-plugin","monitoring-plugin"]`.
- [ ] No shared frontend objects: `monitoring` Deployment/Service/SA/ConfigMap,
      `monitoring-console-plugin` ConsolePlugin.
- [ ] CMO's `monitoring-plugin` ConsolePlugin exists in `openshift-monitoring` and
      is CMO-managed; it must never be modified by COO.

### 6.1 Install, before any UIPlugin CR

- [ ] Install this branch's COO via the supported throwaway flow (OLM bundle or
      `make deploy` with a cluster-reachable registry; do not use `kubectl create
      -k deploy/` for OpenShift validation).
- [ ] Operator CSV/containers are ready.
- [ ] CRDs for `uiplugins.observability.openshift.io` (and rhobs/perses deps) exist.
- [ ] **No** `monitoring`/`monitoring-sa`/`monitoring-config` objects.
- [ ] **No** `monitoring-console-plugin` ConsolePlugin.
- [ ] `console.spec.plugins` is byte-identical to the pre-install snapshot
      (resourceVersion drift aside).
- [ ] No events/reconcile errors about missing CRs; empty cluster means no writes.

### 6.2 Monitoring fresh install

The CRD CEL validation pins each signal type to its fixed CR name (`monitoring`,
`logging`, `troubleshooting-panel`, `distributed-tracing`, see
`pkg/apis/uiplugin/v1alpha1/types.go`); there is no renamed-CR path for a valid
CR. Apply one Monitoring CR named `monitoring` with `perses.enabled: true`.

- [ ] Objects appear in `$NS`: Deployment/Service `monitoring`, SA `monitoring-sa`,
      ConfigMap `monitoring-config`, ConsolePlugin `monitoring-console-plugin`.
- [ ] While the Deployment is pending (observedGeneration < generation or
      unavailable replicas), `monitoring-console-plugin` is **not** in
      `console.spec.plugins`.
- [ ] After rollout: ConsolePlugin exists, points at Service `monitoring` in
      `$NS`, port 9443; `console.spec.plugins` contains `monitoring-console-plugin`.
- [ ] No frontend Deployment/Service/SA/ConfigMap named `monitoring*` other than the
      shared names above (i.e., no `monitoring-monitoring*` or duplicate frontends).
- [ ] UIPlugin conditions: `Available=True`, `Reconciled=True`
      (`oc get uiplugin monitoring -o jsonpath='{range .status.conditions[*]}...'`).
- [ ] Console has exactly one entry for COO; CMO's `monitoring-plugin` is untouched.
- [ ] Shared objects carry UIPlugin owner references, not a controller owner;
      every desired contributor is an owner.
- [ ] Perses backend: Deployment ready, `PersesDatasource` (global and namespaced)
      accepted; objects owned by the CR.

### 6.3 Runtime config and logs

- [ ] `monitoring-config` contains only supported sections/flags for the tested
      image; `config.yaml` parses in the plugin logs (no unmarshal errors).
- [ ] With stock v1.1.0/Logging-only build: `logging` section (if configured) and
      no unknown fields; with consolidated OU-1597 image: all configured sections
      appear (`logging`, `distributedTracing`, `troubleshootingPanel`), and there
      is no `monitoring` YAML section.
- [ ] `-features=` args reflect enabled features; no unrelated feature is forced on.
- [ ] Proxy aliases: shared `backend` points at Service `monitoring`; `loki` retargeting
      correct for Logging; external proxies (Korrel8r, Perses, Alertmanager) unchanged.
- [ ] If testing a timeout-capable image: explicit `0s` is emitted as `0s`; omitted
      `timeout` leaves the signal default; missing top-level `timeout` disables the
      shared HTTP server timeout. Otherwise mark 4.7 blocked.

### 6.4 Status/condition behavior

- [ ] During rollout: `Available=False`, reason progressing; `Reconciled=True` if apply succeeded.
- [ ] On render/placement/ownership failure: `Degraded=True` with precise message;
      previously working shared objects are **retained**, not deleted.
- [ ] Repeated reconciles do not flap conditions or rewrite `status` every second.
- [ ] Reconciliation triggered by a deleted CR still recomputes the full shared plan
      and tears down / updates remaining contributors correctly.

### 6.5 Teardown and re-enable

```sh
# CR `monitoring` cannot be named otherwise (CEL), so disable all Monitoring
# features by clearing the sections; an empty section is a valid inactive
# contributor.
oc patch uiplugin monitoring --type=json -p='[{"op":"remove","path":"/spec/monitoring/perses"}]'
```

- [ ] `monitoring-console-plugin` is removed from `console.spec.plugins` **before**
      shared frontend objects disappear.
- [ ] UIPlugin `Available=False` (disabled, no shared features).
- [ ] CMO `monitoring-plugin` remains registered.
- [ ] Re-applying the previous spec recreates a full rollout and re-registers the plugin.
- [ ] `oc delete uiplugin monitoring` removes shared objects (via operator/GC)
      and returns `console.spec.plugins` to baseline.
- [ ] No stuck finalizer, no orphaned `monitoring*` objects, no leaked marked RBAC.

### 6.6 Placement conflict retention

Requires two shared contributors. With stock v1.1.0 use **Monitoring + Logging**.

- [ ] Contributors set conflicting `spec.deployment.nodeSelector` values for one key.
- [ ] Live shared Deployment is unchanged (no silent winner).
- [ ] All contributors to the disputed key report `Degraded=True` naming the key.
- [ ] Resolving the conflict converges again without manual cleanup.

### 6.7 Marked RBAC retirement / interrupted rollout (advanced)

- [ ] Shared frontend RBAC bound to `monitoring-sa` is marked with
      `observability.openshift.io/shared-frontend-rbac`.
- [ ] Marked RBAC is not deleted while the rollout is pending or old pods still serve.
- [ ] After full rollout and contributor deletion/disable, obsolete marked RBAC is removed.
- [ ] If Contributor A and B share RBAC, removing one does not remove RBAC still
      desired by the other.

### 6.8 Interrupted cutover

- [ ] While shared Deployment is pending, manually delete a legacy frontend object;
      operator does not delete desired shared objects/backends, does not deregister
      a plugin it did not register.
- [ ] Restarting the operator mid-cutover converges to the same end state.

### 6.9 Rollback and post-run diff

- [ ] `oc delete uiplugins.observability.openshift.io --all`; wait for teardown.
- [ ] Remove COO via documented undeploy/CRD deletion path.
- [ ] `console.spec.plugins` matches pre-flight snapshot.
- [ ] No `monitoring*` objects and no leftover `monitoring-console-plugin`.
- [ ] Any leftover marked RBAC or shared objects are recorded as teardown bugs.

## 7. Validation session 2026-12-14 (OCP 5.0.5, throwaway cluster)

Cluster had OCP 5.0.5, CMO `monitoring-plugin` and `networking-console-plugin`
pre-installed, no COO CRDs. Images used:

- `quay.io/rh-ee-dchromik/monitoring-console-plugin:OU-1598-single-monitoring-plugin`
  digest `sha256:2a268ffb521c82e216d536589417c2574e23e7d8ace5c98d35c1e341d21af26b`
  (manifest name `monitoring-console-plugin`, consolidated Logging + Tracing +
  TroubleshootingPanel + Monitoring, `pkg/tracing`, no per-signal timeout
  support — `9e8db10f` not included).
- Branch operator built from `OU-1598-single-monitoring-plugin` as
  `quay.io/rh-ee-dchromik/observability-operator:OU-1598-single-monitoring-plugin`.
- OLM install via a throwaway test bundle derived from `bundle-art` with
  `RELATED_IMAGE_CONSOLE_MONITORING_PLUGIN` pinned to the consolidated image;
  `operators` namespace created on demand. After validation, the test bundle
  was discarded and `operator-sdk cleanup cluster-observability-operator
  --namespace operators` removed all COO CRDs/CSVs/OLM objects and the
  `operators` namespace (plus a leftover Perses PVC/SA) was deleted manually.

### 7.1 Verified working

- Pre-CR: no shared objects, no `monitoring-console-plugin`, console plugins
  unchanged from snapshot.
- Fresh Monitoring CR: shared `monitoring` Deployment/Service/SA/ConfigMap
  created; `monitoring-console-plugin` registered only after Deployment became
  Available; ownerReferences on shared objects reference the UIPlugin.
- UIPlugin conditions `Reconciled=True`, `Available=True` after rollout.
- Plugin logs show `-features=overview,perses-dashboards` honored (COO emitted
  `mcp-overview`, not honored by the plugin; fixed after this session, see 7.2);
  `/config` returned `{}`; CMO `monitoring-plugin` untouched; COO entry
  added/removed with rollout.
- Disable-then-reenable: `spec.monitoring.perses` removed → console
  deregistered and frontend deleted; re-add → fresh rollout, plugin re-registered.
- Delete CR → full teardown, console back to baseline.
- Placement conflict (temporary matrix flip of DistributedTracing to
  `SharedDeployment: true` on a test build, reverted after test): both CRs
  reported `Degraded=True` with message naming the disputed key; live
  Deployment retained with its pre-conflict `nodeSelector`; resolving the
  conflict reconverged without manual intervention.
- Marked RBAC (same temporary second shared signal):
  `observability.openshift.io/shared-frontend-rbac=operators` present on
  tracing's ClusterRole/ClusterRoleBinding; after deleting the tracing CR they
  were removed while Monitoring RBAC remained.
- Interrupted cutover: manual `oc delete deploy monitoring` → one transient
  `FailedToReconcile`, health recovered on next reconcile, deployment
  recreated, `Available=True`.
- Post-run diff: `console.yaml` differs only in `resourceVersion` /
  `generation` / `observedGeneration`; `consoleplugins.yaml` identical; no
  CRDs/namespaces/objects left.

### 7.2 Defects found

- (fixed) `mcp-overview` feature flag was emitted by COO
  (`pkg/controllers/uiplugin/monitoring.go`), but the consolidated plugin's
  feature list does not contain it (`overview` is the expected value). The
  plugin does not reject unknown flags, so this silently left the overview
  feature off. Fixed to emit `overview`; the consolidation track ships the same
  value.
- Fresh-install event storm on first reconcile: `updater failed to apply`
  for `monitoring-sa` and `monitoring` (SSA conflict) on the first two
  reconciles, self-recovered on the third. Not user-visible, but worth
  silencing or retrying in the updater.
- OLM install of a locally-built bundle via `operator-sdk run bundle` requires
  `oc create namespace operators` first and does not survive re-run against an
  already-installed catalogsource; documented for future runs.

### 7.3 Not validated (blocked)

- Task 4.7 per-signal query timeouts (`9e8db10f`) — image does not include
  `pkg/server/query_config.go`.
- Logging signal shared deployment — not matrix-enabled at the time of this
  session (all four signals are enabled since 2026-12-17); Logging slot in
  v1.1.0-line images is present but `release-coo-ocp-4.22` ships Monitoring +
  Logging only; Tracing and TroubleshootingPanel required an image built from
  a post-`main` tree (the consolidated image used here contains them).
- OpenShift 5.x CMO coexistence was resolved on 2026-12-17 (§8): both plugins
  stay installed. (The Logging Korrel8r/Loki permission question was resolved by
  design the same day.)

## 8. Validation session 2026-12-17 (OCP 5.0.6, throwaway cluster)

Cluster had OCP 5.0.6 with CMO `monitoring-plugin` and
`networking-console-plugin`. A previous branch install (`1.6.0-ou1598.2`) was
removed first (UIPlugins deleted, `operator-sdk cleanup`, namespace deleted), and
the pre-flight snapshot was taken on the clean cluster. Images:

- Operator and bundle from this branch as `1.7.0-ou1598.3`
  (`quay.io/rh-ee-dchromik/observability-operator[-bundle]`), installed with
  `operator-sdk run bundle` into `operators`; the community bundle lacks
  `--openshift.enabled=true`, so the CSV was patched as in `test/run-e2e-ocp.sh`.
- For the upgrade, COO 1.6.0 built from `upstream/release-1.6` (`157fd241`); no
  1.6 bundle is published upstream. Both bundles were rebuilt with
  `--openshift.enabled=true` in the CSV, as the ART bundle has it, so the upgrade
  never ran an operator without the UIPlugin controller.
- `ui-monitoring` = the pinned consolidated build (§4).

### 8.1 Verified working

- **Install (6.1):** CSV Succeeded; no shared object, no
  `monitoring-console-plugin`, Console `spec` identical to the snapshot.
- **Fresh install (2.1):** shared Deployment/Service/SA/ConfigMap and
  `monitoring-network-policy` (9443/9444/9445) created with non-controller owner
  references; the Deployment was Available at 14:15:01 and the ConsolePlugin was
  created at 14:15:03, then registered. Conditions `Available=True`,
  `Reconciled=True`; Perses CR, dashboards and namespaced and global datasources
  owned by the CR and accepted by the Perses operator.
- **All four signals:** adding Logging, Tracing and TroubleshootingPanel kept the
  Deployment UID, selector, Service ClusterIP and ConsolePlugin UID; every shared
  object carried exactly the four CRs as owners; no per-type Deployment or
  ConsolePlugin appeared; registration stayed throughout. `-features` listed all
  five features, `/config` returned only the configured `logging` section,
  Korrel8r was owned by the TroubleshootingPanel alone and ran as `monitoring-sa`,
  and the rebound RBAC was bound to `monitoring-sa` and marked.
- **Placement conflict (2.4):** conflicting `kubernetes.io/os` selectors left the
  Deployment at its generation; both disputing CRs reported `Degraded=True`
  naming the key, the other two stayed healthy; removing the conflict
  reconverged.
- **Interrupted rollout (2.5):** deleting the shared Deployment by hand kept the
  registration and recreated it; deleting the operator pod mid-rollout converged
  to the same end state.
- **Marked RBAC (2.7):** after deleting the tracing CR, its ClusterRole and
  binding stayed while the old ReplicaSet pod remained and were removed once the
  rollout had no old replicas.
- **Perses (2.6):** disabling Perses removed the global datasource, the Perses CR
  and its dashboards, and left same-named namespaced `PersesDatasource` objects in
  `operators` and another namespace alone; re-enabling restored them.
- **Disable and teardown (2.3):** clearing `spec.monitoring` while other signals
  remained withdrew only Monitoring (owners, `overview`/`perses-dashboards`,
  Perses, health analyzer and its RoleBinding) with `Available=False`
  (`UIPluginDisabled`); deleting Logging and TroubleshootingPanel removed Korrel8r
  and every per-signal binding; disabling the last contributor deregistered the
  plugin (Console updated 14:33:40) and removed the frontend; re-enabling
  restored a full rollout; deleting the CR left no frontend or backend object.
- **Rollback (2.8, 3):** after `operator-sdk cleanup` and namespace deletion, the
  Console differed from the snapshot only in `generation`, `resourceVersion`,
  `lastGeneration` and `observedGeneration`; ConsolePlugins, cluster RBAC and
  `openshift-monitoring` RBAC matched the snapshot; no COO CRD remained.
- **Upgrade from 1.6 (2.2):** with per-CR frontends for all four signals running
  on 1.6.0, `operator-sdk run bundle-upgrade` to the branch bundle kept the
  `monitoring` Deployment, Service, `monitoring-sa`, `monitoring-console-plugin`
  and Korrel8r UIDs (now shared, no controller owner); the per-type
  registrations left the Console only after the shared Deployment served the new
  image, `monitoring-console-plugin` stayed registered throughout, and the
  per-type Deployments, Services, ConfigMaps and service accounts were deleted;
  the Logging `timeout: 30s` and Perses settings carried over.
- **Legacy finalizer:** a `uiplugin.observability.openshift.io/finalizer` added to
  a shared CR was removed, and deleting the CR completed within seconds.
- **Coexistence:** CMO's `monitoring-plugin` stayed registered and unmodified in
  every step (same `resourceVersion` as the snapshot); the two live manifests
  share no route, navigation item ID or console name.
- **E2E:** `go test ./test/e2e/ -run '^TestUIPlugin$' -args
  -operatorInstallNS=operators` passed (cluster health analyzer, troubleshooting
  panel, both shared-frontend deletion orders), as did
  `TestUIPluginUninstallCleanup`. The operator namespace needs
  `openshift.io/cluster-monitoring=true`, as `test/run-e2e-ocp.sh` sets it, or
  the health-analyzer incident metric is never scraped.

### 8.2 Findings

- Every operator stop deregisters the shared plugin for a few seconds
  (shutdown-cleanup runnable from #1084); see `design.md` risks.
- The same runnable fails on a real OLM uninstall: OLM removes the operator's
  RBAC together with the CSV, so the cleanup logs `failed to list UIPlugins
  during shutdown cleanup` (forbidden) and `monitoring-console-plugin` stays in
  `console.spec.plugins` after the CR and its ConsolePlugin are gone.
  `TestUIPluginUninstallCleanup` passes because it checks only the cascade
  deletion. Not specific to this change; see `design.md` risks.
- Transient `Reconciler error` logs when contributors change together, converging
  on the next reconcile; see `design.md` risks.
- CMO's and COO's plugin share the Redux scope `mp`; see `design.md` risks.
