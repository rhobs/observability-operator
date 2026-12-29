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
oc get clusterroles,clusterrolebindings -o name | sort >"$SNAP/cluster-rbac.txt"
oc get roles,rolebindings -n openshift-monitoring -o name | sort >"$SNAP/monitoring-rbac.txt"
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
- No COO CRDs, operator pods or shared frontend objects. CMO's `monitoring-plugin`
  exists; it must remain untouched throughout.

## 1. Install the branch build

```sh
make operator          # build
make deploy            # image + bundle + operator-sdk run bundle into $COO_NAMESPACE
```

Use a registry the cluster can pull from. Verify the installed CSV enables
`--openshift.enabled=true`; community test bundles may need the patch in
`test/run-e2e-ocp.sh` (§8). Wait for the CSV to succeed and the operator to be ready.

After install:

```sh
oc get csv -n "$NS"
oc get deploy -n "$NS"
oc get consoleplugins | grep -c monitoring-console-plugin   # expect 0 until a CR exists
```

**Expected:** COO CRDs are installed, but no **shared frontend** Deployment,
Service, ServiceAccount, ConfigMap, ConsolePlugin or registration appears.
`console.spec.plugins` is unchanged; no reconcile error reports a missing CR.

If this step already changes `console.spec.plugins`, stop and investigate before
continuing.

## 2. Scenario matrix

Use a clean branch install for §2.1 and a separate COO 1.6 install for §2.2.
If a check fails, capture the CR, affected objects and operator logs before
proceeding. Sections 7 and 8 record what was observed on previous runs.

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
  shows `Available=False`, `Reconciled=True` while progressing, then
  `Available=True`, `Reconciled=True`. Repeated reconciles do not flap conditions.
- Perses objects (`perses` Deployment/SA, dashboards, global datasource) exist and
  are owned by the CR. Check admission and removal in §2.6.
- Add the other three signals: all four CRs own the same frontend objects as
  non-controller owners. There are no duplicate frontends or console entries.
  Check the actual image (§4), `-features`, `monitoring-config` and plugin logs:
  only configured, supported sections are emitted, no `monitoring` section, no
  unknown-field errors. Check `backend` targets `monitoring`, Logging's target is
  exposed as `loki`, and external proxies retain their targets.

### 2.2 In-place upgrade from COO 1.6

Start with the four per-type frontends running on COO 1.6.0. Record the
Deployment selectors and UIDs, Service IPs, Console registrations, owners and
signal settings. Upgrade to the branch bundle with `operator-sdk run
bundle-upgrade`; §8 records the source revision and OLM flags used.

- The canonical `monitoring` Deployment retains its UID and selector, the
  Service its IP, and the ConsolePlugin its registration.
- Until the shared rollout is current and Available, the active per-type
  registrations still serve. After publication, they are removed before their
  obsolete frontend objects. Backends, tenant roles and signal settings survive.
- On a separate upgrade, delete the Logging CR while rollout is pending. Its
  obsolete registration must disappear without disturbing any other signal or
  CMO. This withdrawal case is not part of the recorded §8 cluster run.

### 2.3 Disabled and last-contributor teardown

```sh
# Leave only Monitoring active, with the configuration from §2.1.
oc patch uiplugin monitoring --type=json -p='[{"op":"remove","path":"/spec/monitoring"}]'
```

Expect: `monitoring-console-plugin` leaves `console.spec.plugins` **before** the
shared frontend objects disappear; the UIPlugin reports `Available=False`; other
console registrations are untouched. Re-applying the previous spec restores
everything (including a fresh rollout).

Then delete the CR entirely and confirm the shared objects are gone and
`console.spec.plugins` is back to the pre-flight value, with no stuck finalizer
or orphaned frontend objects.

### 2.4 Placement conflict must not pick a winner

With two shared signals (for example Monitoring and DistributedTracing):

```sh
# CR A: spec.deployment.nodeSelector: {node: a}
# CR B: spec.deployment.nodeSelector: {node: b}
```

Expect: the live Deployment is retained unchanged. Both disputing CRs report
`Degraded=True` naming the key; other contributors are unaffected. Removing the
conflict reconverges without manual cleanup.

### 2.5 Interrupted cutover

While the shared Deployment is pending, delete the legacy frontend objects by hand
(`oc delete deploy <cr-name> -n $NS`) and re-run: the reconciler must not delete
desired shared objects or backend objects, and must not deregister a plugin it did
not register. Watch `console.spec.plugins` across an operator restart mid-rollout:
an already registered `monitoring-console-plugin` must stay registered, not
merely reappear after the new operator starts.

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
RBAC still required by a remaining contributor is never removed.

### 2.8 Rollback

Back up all UIPlugins **before deletion**. Use a new backup file; keep it outside
the repo. Check that the saved list contains every expected name and full spec.
Do not proceed if export or verification fails.

```sh
oc get uiplugins.observability.openshift.io -o json >"$SNAP/pre-rollback.json" &&
  jq '{apiVersion:"v1", kind:"List", items:[.items[] |
    {apiVersion, kind, metadata:(.metadata | {name, labels, annotations} |
      with_entries(select(.value != null))), spec}]}' \
    "$SNAP/pre-rollback.json" >"$SNAP/uiplugins-to-restore.json"
jq '.items[] | {name:.metadata.name, spec}' "$SNAP/uiplugins-to-restore.json"
```

```sh
oc delete -f "$SNAP/uiplugins-to-restore.json"
# Wait for deregistration and frontend teardown before removing the operator.
make undeploy COO_NAMESPACE="$NS"   # for the `make deploy` install in §1
```

For the §8 OLM bundle, use `operator-sdk cleanup cluster-observability-operator
--namespace "$NS"` instead. Compare remaining CRDs with `$SNAP/crds.txt`; never
delete CRDs that belonged to another operator before the test.

Before restoring, run the §3 diff and check that no shared frontend or marked
RBAC remains. Install the previous COO version, wait for its CSV to succeed, and run
`oc apply -f "$SNAP/uiplugins-to-restore.json"`. Verify that it recreates the
per-type frontends and registrations with the saved signal settings.

## 3. Post-run diff

```sh
SNAP2=$HOME/ou1598-snapshots/after; mkdir -p "$SNAP2"
oc get console.operator.openshift.io cluster -o yaml >"$SNAP2/console.yaml"
diff -u "$SNAP/console.yaml" "$SNAP2/console.yaml"
oc get consoleplugins -o yaml >"$SNAP2/consoleplugins.yaml"
diff -u "$SNAP/consoleplugins.yaml" "$SNAP2/consoleplugins.yaml"
oc get clusterroles,clusterrolebindings -o name | sort | diff -u "$SNAP/cluster-rbac.txt" -
oc get roles,rolebindings -n openshift-monitoring -o name | sort | diff -u "$SNAP/monitoring-rbac.txt" -
```

Ignore Console resource-version and generation counters. Registrations,
ConsolePlugins, cluster RBAC and `openshift-monitoring` RBAC must match the
snapshot. Record any leftover marked RBAC or shared object as a teardown defect.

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
- For task 8.8, use an image with `9e8db10f` or equivalent. Verify each signal's
  configured timeout: explicit `0s` means no deadline; omission retains the signal
  default. A present config without a top-level `timeout` disables the shared
  HTTP server timeout; a missing file instead yields the 30s default.

Confirm the image the shared frontend runs:

```sh
oc get deploy monitoring -n "$NS" -o jsonpath='{.spec.template.spec.containers[0].image}'
```

### 4.1 Request a build for task 8.8

`ui-monitoring` is the COO image key. Request **`monitoring-console-plugin`**,
not the CMO payload image `monitoring-plugin`. The [Prow config](https://github.com/openshift/release/blob/main/ci-operator/config/openshift/monitoring-plugin/openshift-monitoring-plugin-main.yaml)
builds both; a passing CI image job does not publish a COO release.

- **Upstream Quay image for the operator default:** Ask the Observability UI Team
  (`team-observability-ui@redhat.com`) in
  [`#forum-cluster-observability-operator`](https://github.com/openshift/monitoring-plugin/blob/main/CONTRIBUTING.md#getting-help)
  for a versioned `quay.io/openshift-observability-ui/monitoring-console-plugin`
  pullspec, its manifest digest, and its source commit. The team's
  [Release Process wiki](https://github.com/observability-ui/development-tools/wiki/Release-Process)
  links the internal COO release procedure.
- **Red Hat product build:** Confirm the intended COO release stream before requesting
  a build. For example, the [COO 1.6 ART image definition](https://github.com/openshift-eng/ocp-build-data/blob/coo-1.6/images/monitoring-console-plugin.yml)
  selects `release-coo-ocp-4.22` and `Dockerfile.art-coo`, names
  `team-monitoring@redhat.com` as component owner, and delivers
  `registry.redhat.io/cluster-observability-operator/monitoring-console-plugin-rhel9`.
  For routing, [ART-24880](https://redhat.atlassian.net/browse/ART-24880) lists
  `gbernal` and `spasquie` as ART COO tenant maintainers;
  [ART-23375](https://redhat.atlassian.net/browse/ART-23375) lists
  `#wg-coo-art-migration`. ART replaces the upstream reference when building
  the downstream bundle; the two registries need not have the same digest.

Give both teams the required source changes: the
[troubleshooting merge](https://github.com/openshift/monitoring-plugin/pull/1390),
[tracing merge](https://github.com/openshift/monitoring-plugin/pull/1410), and
the per-signal timeout schema (`9e8db10f` or equivalent). Rebuilding unchanged
source does not add missing fields. Validate the resulting digest with §4 before
replacing the pin.

For a **test image only**, run the following from a monitoring-plugin checkout
that contains all three changes. The [Makefile](https://github.com/openshift/monitoring-plugin/blob/main/Makefile)
selects `Dockerfile.mcp`; the [build script](https://github.com/openshift/monitoring-plugin/blob/main/scripts/build-image.sh)
builds `linux/amd64`. Set `PUSH=1` to publish to a Quay namespace you can write.

```sh
REGISTRY_ORG=my-quay-namespace TAG="ou-1598-$(git rev-parse --short HEAD)" \
  INTERACTIVE=0 PUSH=0 make build-mcp-image
```

## 5. Validation limits

- Fake clients and envtest do not run garbage collection. On the cluster, delete
  TroubleshootingPanel while Logging remains: Korrel8r must disappear, but the
  frontend and Logging tenant roles must survive. Check final GC after §2.3.
- The pinned image cannot validate per-signal timeouts (§4). Testing console
  rendering with both plugins, particularly their `observe-virt-perspective`
  navigation sections, requires a browser and a cluster with OpenShift Virtualization.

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

- Per-signal query timeouts (task 8.8, `9e8db10f`) — image does not include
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

- **Install (§1):** CSV Succeeded; no shared object, no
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

- In this build, every operator stop deregistered the shared plugin for a few
  seconds. The shutdown-cleanup runnable has since been removed; use §2.5 to
  validate registration across restarts.
- The same runnable failed on OLM uninstall: OLM removed the operator's
  RBAC together with the CSV, so the cleanup logged `failed to list UIPlugins
  during shutdown cleanup` (forbidden) and `monitoring-console-plugin` stayed in
  `console.spec.plugins` after the CR and its ConsolePlugin are gone.
  `TestUIPluginUninstallCleanup` passes because it checks only the cascade
  deletion. Not specific to this change; see `design.md` risks.
- Transient `Reconciler error` logs when contributors change together, converging
  on the next reconcile; see `design.md` risks.
- CMO's and COO's plugin share the Redux scope `mp`; see `design.md` risks.
