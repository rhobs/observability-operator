# Spec Delta

## Purpose

Defines how the operator serves multiple `UIPlugin` signals from one shared
monitoring-plugin frontend, including eligibility, merged configuration, ownership,
status, console publication, cutover and teardown.

## ADDED Requirements

### Requirement: Effective contributors share one frontend

While at least one eligible `UIPlugin` contributor is active, the operator SHALL
maintain exactly one shared frontend Deployment, Service, ServiceAccount, ConfigMap,
ConsolePlugin and frontend NetworkPolicy, independent of contributor count. The
objects SHALL use the fixed names `monitoring`, `monitoring-sa`, `monitoring-config`
and `monitoring-console-plugin` in the operator namespace.

#### Scenario: One contributor

- **WHEN** a single eligible `UIPlugin` CR exists
- **THEN** the shared frontend objects are created with the fixed names
- **AND** no CR-named frontend Deployment, Service, ServiceAccount, ConfigMap or ConsolePlugin is created for it

#### Scenario: Several contributors

- **WHEN** two or more eligible `UIPlugin` CRs exist
- **THEN** there is still exactly one shared frontend Deployment, Service, ServiceAccount, ConfigMap, ConsolePlugin and frontend NetworkPolicy
- **AND** the shared objects are not replaced or recreated solely because a contributor was added or removed

#### Scenario: No contributors

- **WHEN** no eligible `UIPlugin` CR exists
- **THEN** the shared frontend is not created
- **AND** its absence is not reported as an error

### Requirement: Contributor inputs are merged deterministically

The operator SHALL merge every effective contributor's features, configuration,
proxies, TLS settings and frontend RBAC into the shared frontend. The merge SHALL be
order-independent, SHALL never mutate the CRs or their rendered inputs, and SHALL
reject contributions that cannot be merged without a silent winner.

#### Scenario: Features and configuration are combined

- **WHEN** Logging, DistributedTracing and TroubleshootingPanel CRs are eligible for the shared path
- **THEN** the shared Deployment enables the `logging`, `tracing` and `troubleshooting` features
- **AND** `monitoring-config` contains one `logging`, `distributedTracing` and `troubleshootingPanel` section taken from the respective CR
- **AND** no `monitoring` YAML section is emitted

#### Scenario: Unconfigured signal

- **WHEN** a DistributedTracing or TroubleshootingPanel CR configures no plugin settings
- **THEN** its feature is still enabled on the shared Deployment
- **AND** `monitoring-config` contains no section for it

#### Scenario: Proxies are retargeted

- **WHEN** a contributor serves the generic `backend` proxy itself
- **THEN** the shared `backend` proxy targets the shared `monitoring` Service
- **AND** a Logging contributor's own backend keeps its target under the `loki` alias
- **AND** proxies to external backends such as Korrel8r, Perses and Alertmanager keep their targets
- **AND** only a TroubleshootingPanel contributor contributes the `korrel8r` proxy

#### Scenario: RBAC is rebound to the shared service account

- **WHEN** contributors carry frontend Roles and ClusterRoles
- **THEN** the shared frontend RBAC binds them to `monitoring-sa`
- **AND** Logging tenant roles, which are bound to tenant users, remain per-CR

#### Scenario: Unmergeable contributions

- **WHEN** contributors disagree on proxy aliases, TLS settings or an otherwise unsupported shared argument
- **THEN** the operator rejects the render
- **AND** it retains the last known good shared frontend instead of choosing one contributor

### Requirement: Placement conflicts never select a winner

The shared frontend SHALL union contributors' `nodeSelector` keys and tolerations.
If the same `nodeSelector` key carries different values, the operator SHALL keep the
live Deployment unchanged and SHALL report the conflict on every contributor to that
key.

#### Scenario: Compatible placement

- **WHEN** contributors specify disjoint `nodeSelector` keys or tolerations
- **THEN** the shared Deployment contains the union
- **AND** identical tolerations appear once, including absent versus explicit-zero `tolerationSeconds`

#### Scenario: Conflicting placement

- **WHEN** two contributors specify different values for the same `nodeSelector` key
- **THEN** the live Deployment is retained unchanged
- **AND** every contributor to that key reports `Degraded=True` naming the disputed key
- **AND** the rest of the shared runtime state is still applied
- **AND** console publication and obsolete-frontend retirement wait until the conflict is resolved, because the retained Deployment may not serve the current contributor set

### Requirement: Shared eligibility is gated per signal

Only signals marked for shared deployment in the compatibility matrix SHALL use the
shared frontend. Every other signal SHALL keep its per-CR frontend, image and console
registration. A signal that is configured for shared deployment SHALL NOT silently
fall back to the legacy path when its compatibility or image lookup fails.

#### Scenario: Every GA signal is shared

- **WHEN** Monitoring, Logging, DistributedTracing and TroubleshootingPanel CRs exist on a supported cluster version
- **THEN** all of them contribute to the shared frontend, which runs the `ui-monitoring` image
- **AND** none of them gets a per-CR frontend

#### Scenario: Signal not marked for shared deployment

- **WHEN** a signal's compatibility entry does not set `SharedDeployment`
- **THEN** its CR keeps its per-CR Deployment, image and console registration
- **AND** the shared contributors are unaffected

#### Scenario: Shared signal cannot be resolved

- **WHEN** a shared-enabled contributor's compatibility or image lookup fails
- **THEN** it is not treated as absent or legacy
- **AND** the shared frontend is preserved and the failure is reported
- **AND** other legacy signals still reconcile

### Requirement: Every active contributor owns the shared frontend

The operator SHALL place a non-controller owner reference for every effective
contributor on each shared frontend object, recomputed when membership changes. A
removed contributor SHALL lose that ownership; the objects SHALL remain until the
last contributor is gone.

#### Scenario: Contributor is added or removed

- **WHEN** a second contributor joins and later leaves
- **THEN** the shared objects' owner list adds and then removes its UID
- **AND** the objects survive while at least one contributor remains

#### Scenario: Stale identity is not authorization

- **WHEN** a resource is owned by a recreated CR's old UID, a foreign owner or no owner
- **THEN** the operator does not adopt, overwrite or delete it on the strength of labels or name alone

### Requirement: Disabled optional features do not make a CR ineffective

A contributor SHALL be treated as inactive only when every optional monitoring
section is absent or invalid. A contributor with a configured-but-disabled optional
feature remains valid with its base features and keeps the shared frontend alive.

#### Scenario: Optional feature explicitly disabled

- **WHEN** a Monitoring CR sets an optional section such as `acm` to `enabled: false`
- **THEN** it is an effective contributor
- **AND** the shared frontend remains deployed

#### Scenario: Every optional section absent

- **WHEN** the only Monitoring CR has all optional sections absent or invalid
- **THEN** it contributes no shared frontend state
- **AND** teardown rules determine whether existing shared resources are removed

### Requirement: Shared status is reported on every contributor

Each effective contributor SHALL report `Available`, `Reconciled` and `Degraded`
conditions derived from the shared result. A signal not yet served during a
pending rollout SHALL report `Available=False` without an error; render, apply, ownership and cleanup failures
SHALL be reported as degraded on the affected contributors. Unrelated conditions and
other contributors' status SHALL be preserved.

#### Scenario: Rollout in progress

- **WHEN** the shared Deployment is not yet current and Available
- **THEN** a signal not yet served reports `Available=False` with a progressing reason
- **AND** Monitoring remains available when the serving replicas still provide its last working frontend
- **AND** reconciliation is retried without reporting a failure

#### Scenario: Shared failure

- **WHEN** rendering, applying, publication or cleanup fails
- **THEN** the affected contributors report `Degraded=True`
- **AND** a status write failure for one contributor does not prevent updating the others

### Requirement: Console publication requires a current available deployment

The shared ConsolePlugin SHALL be registered in the cluster console only after the
shared Deployment is Available and its observed generation matches. Registration
updates SHALL preserve other console plugins. The shared plugin SHALL be deregistered
only when the last effective contributor is gone.

#### Scenario: Deployment not ready

- **WHEN** the shared Deployment is pending, stale or has no available replicas
- **THEN** `monitoring-console-plugin` is not added to the console's plugin list
- **AND** active contributors keep their existing registrations

#### Scenario: Deployment ready

- **WHEN** the shared Deployment is current and Available
- **THEN** the ConsolePlugin exists and points at the shared Service
- **AND** `monitoring-console-plugin` is present in the console's plugin list

#### Scenario: Last contributor leaves

- **WHEN** the last effective contributor is removed or disabled
- **THEN** `monitoring-console-plugin` is removed from the console's plugin list before the shared frontend objects are deleted
- **AND** unrelated console registrations remain

### Requirement: Obsolete per-type frontends are retired after cutover

After the shared frontend is published and registered, the operator SHALL remove the
obsolete per-type frontend Deployment, Service, ServiceAccount, ConfigMap, frontend
RBAC, frontend NetworkPolicy and ConsolePlugin registration for each migrated
contributor. Migration covers the fixed CR names admitted by COO 1.6. It SHALL
preserve backend workloads, tenant RBAC and desired shared identities; deletion
SHALL require exact owner identity with UID and resource-version guards.

#### Scenario: Monitoring upgrades in place

- **WHEN** the COO 1.6 `monitoring` frontend moves to the shared path
- **THEN** the Deployment keeps its UID and immutable selector, and the Service keeps its IP
- **AND** `monitoring-console-plugin` stays registered
- **AND** Perses and health-analyzer resources survive

#### Scenario: Another signal migrates

- **WHEN** a non-Monitoring signal moves to the shared path
- **THEN** its per-type console registration is removed before its obsolete frontend objects are deleted
- **AND** the shared registration exists throughout the cutover

#### Scenario: Contributor deleted before rollout

- **WHEN** a non-Monitoring shared signal is deleted before its COO 1.6 frontend has migrated
- **THEN** its obsolete registration is removed even if its ConsolePlugin was already garbage-collected
- **AND** a foreign ConsolePlugin's registration, the shared registration and other contributors' registrations are preserved

#### Scenario: Interrupted cutover

- **WHEN** publication or a guarded delete fails
- **THEN** desired shared objects and backend objects are not deleted
- **AND** reconciliation retries safely

### Requirement: Teardown is ordered and guarded

A valid empty plan SHALL trigger teardown only after re-reading the contributors from
an uncached source. Teardown SHALL deregister console plugins before deleting shared
and obsolete frontend objects, SHALL preserve resources while any live or
legacy-routed contributor may still own them, and SHALL NOT run when the render
produced errors.

#### Scenario: Last contributor disabled

- **WHEN** the uncached view confirms no effective contributor remains
- **THEN** console registrations are removed before frontend objects are deleted
- **AND** marked shared frontend RBAC is included in the preflight and deletion

#### Scenario: Contributor returns during teardown

- **WHEN** re-listing finds a re-enabled, invalid or live contributor
- **THEN** shared resources are retained
- **AND** no console registration is removed

#### Scenario: Legacy Monitoring still routed per-CR

- **WHEN** an active Monitoring CR remains on the legacy path
- **THEN** shared teardown is blocked because that CR may own the shared registration or workload names

### Requirement: Invalid renders preserve the last known good frontend

A failed render SHALL NOT be interpreted as a request to withdraw shared resources.
The operator SHALL retain the live Deployment, console registration and backend state,
report the failure, and retry after the contributing input changes.

#### Scenario: Invalid merged contribution

- **WHEN** a contributor's configuration or arguments cannot be rendered
- **THEN** the shared frontend and registration remain unchanged
- **AND** the owning contributor reports `Degraded=True`

### Requirement: Reconciliation is list-all and failure-isolated

Every reconcile SHALL derive the shared plan from all `UIPlugin` CRs rather than only
the triggering CR, including events for a missing or deleting request. Shared and
legacy reconciliation SHALL both run, and an error in one SHALL NOT prevent progress
in the other.

#### Scenario: Event names an absent CR

- **WHEN** a reconcile is triggered for a CR that has already been deleted
- **THEN** the shared plan is still recomputed from the remaining CRs
- **AND** teardown or cleanup can proceed

#### Scenario: Shared failure with a healthy legacy signal

- **WHEN** shared reconciliation fails while a legacy Tracing CR is healthy
- **THEN** the legacy signal still reconciles and reports its own status
- **AND** the shared error is returned for retry

### Requirement: Per-CR backends and one shared Korrel8r

Perses, the health analyzer and Logging tenant roles SHALL remain per-CR. Korrel8r
SHALL be reconciled once for the shared TroubleshootingPanel contributor, its only
consumer in the merged frontend, owned by that contributor alone and running with
the shared frontend's service account. Without that contributor, the operator SHALL
remove the shared Korrel8r objects itself rather than rely on garbage collection.

#### Scenario: Korrel8r follows the TroubleshootingPanel

- **WHEN** a TroubleshootingPanel contributor enables Korrel8r
- **THEN** one Korrel8r workload, Service, ConfigMap and NetworkPolicy exist, owned only by that CR as a non-controller owner
- **AND** the workload runs as `monitoring-sa`

#### Scenario: TroubleshootingPanel leaves

- **WHEN** the TroubleshootingPanel contributor is removed while other contributors, such as Logging, remain
- **THEN** the shared Korrel8r objects are deleted, including ones still listing a former co-owner
- **AND** the other contributors keep the shared frontend

#### Scenario: Logging alone does not create Korrel8r

- **WHEN** only a Logging contributor exists
- **THEN** no Korrel8r workload is created

#### Scenario: Legacy-controlled Korrel8r

- **WHEN** a Korrel8r instance is controlled by a legacy per-CR TroubleshootingPanel
- **THEN** the shared path neither adopts nor deletes it
