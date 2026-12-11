# Product Plan

**Status:** Proposed architecture and delivery sequence, not implementation
authorization. Updated 2026-11-21. This repository contains the end product.

## Owner Decisions

- Start from the published main branch of `mstrhakr/go-template`.
- Initialize and push `mstrhakr/go-compose-manager-plus` as the product repository.
  The owner approved public visibility on 2026-11-19 so the full GitHub
  protection baseline can be configured without a private-repository plan upgrade.
- Keep the MIT license. The repository name is selected; public product branding
  remains open.
- Build toward a lightweight standalone counterpart of the Unraid Compose Manager
  Plus plugin for constrained Ubuntu Docker hosts. The plugin is the functional
  baseline, not merely a case study: reuse useful workflows and portable approved
  business rules, adapting host integration and explicit standalone differences.
- Use a modern standalone UI, with UniFi as the design/interaction inspiration,
  rather than reproducing the plugin's Unraid-native presentation. This product
  direction does not require the entire plugin feature set in the first prototype
  or approve unresolved source behavior and legacy compatibility machinery.
- Keep UI names display-only. Runtime names use native Compose configuration and
  defaults, including top-level `name`; no separate manager project-name override
  is required or offered in the prototype. See [RES-001](../contracts/project-resolution.md).
  Existing custom external-name adoption and later native-name changes still need
  safe handling, without importing plugin naming/migration machinery.
- Use native Compose input selection for the prototype, without a manager UI for
  explicit ordered-file selection. Native input mechanisms are not disabled by
  deferring those controls; unsupported arrangements must be reported, not guessed.
  See [RES-006](../contracts/project-resolution.md). Env/profile details and SDK
  equivalence remain separate review/verification work.
- Include app login/auth among the first prototype foundations, even behind the
  owner's local reverse proxy/WAF. Separate method-specific authentication from
  shared access checks so future methods such as OIDC reuse that boundary.
  [AUTH-001 through AUTH-006](../contracts/authentication.md) select local
  username/password form login with server-managed sessions first, not HTTP Basic.
  Start with one admin, but stable user identities, per-device sessions and shared
  access checks must support later multiple accounts without a singleton redesign.
  Initial credentials come from deployment env; the first-login setup wizard
  requires a password change before normal use. Bootstrap is one-time: saved
  credentials/setup state stay authoritative on restart, without env-driven
  reset. Recovery is separate. OIDC/multi-account UI are deferred; interrupted
  persistence/recovery, session and proxy/security details remain open.
  No user-ID format, database or auth-provider framework is selected.
- Include network, image and volume management areas in product planning. The
  owner considers them important later goals but defers them from the initial
  basic-actions slice. Their exact feature set, safety policy and delivery order
  are not yet approved.
- Include first-class Git stacks: repository acquisition/pulls, private-repository
  credentials and CI-triggered deployment through webhooks or deployment APIs.
  [GIT-001](../contracts/git-stacks.md) approves capability scope only; security,
  sequencing and delivery order still need refinement. New Git-stack creation
  starts active under PROJ-008; that does not itself request deployment.
- Offer on-demand discovery, optionally during setup, of recognized Compose
  projects in direct child directories of the selected root. Requested scans
  automatically list matches, initially inactive; there is no continuous
  background discovery. Also allow selecting stack folders one at a time through
  a folder browser without scanning first. Discovery-added stacks require
  explicit activation before manual or automatic project changes; manual additions
  and cloned new Git stacks start active. There is no deactivate option.
  Activation grants permission only: no Compose execution,
  project-file rewriting or schedule enablement. See
  [PROJ-001 through PROJ-009](../contracts/project-membership.md). Exact input
  recognition validity, picker path policy and other discovery details remain
  unresolved; these decisions alone do not authorize the entire feature set.
- Initially recognize direct-child folders by the standard Compose filenames;
  discovery based solely on `.env` `COMPOSE_FILE` is deferred. This does not
  change native input resolution for selected projects.
- Approval is slice-specific, not authorization for a plugin rewrite,
  shared-backend migration or the entire source roadmap.
- Prioritize maintainability and clear ownership boundaries within the standalone
  app. Possible future reuse is a by-product, not a cross-product requirement;
  no plugin rebuild or shared-backend delivery is planned. See the
  [architecture direction](#maintainability-and-ownership-direction).
- The VM manager script is unavailable on this machine. The owner can upload a
  redacted copy to `scratch/`; inspecting it remains pending, not completed.

The handoff's explicit-registration-only suggestion is replaced by requested
discovery plus individual folder selection under PROJ-001/006/007. Suggested
single-host scope, embedded UI, low background
activity and bounded concurrency remain proposals below. Neither
the scaffold nor source-plugin approval silently approves standalone behavior.

## Current Stage

The local-auth foundation and fixture-only Compose resolution proof of concept
have been merged. The development image is published for auth testing; release
and documentation publishing remain disabled. On 2026-11-21, the owner
subsequently authorized a bounded read-only discovery slice: one saved root,
requested direct-child scans, persistent listings, resolution errors and
permission-only activation. This does not authorize Docker socket access,
Compose operations or project-file writes. The model loader is not an
orchestration integration; no project action or job runner is included.
On 2026-11-22 the owner separately approved an on-demand read-only Docker
status snapshot under LIVE-002. This does not authorize Compose operations.
The owner subsequently requested distinct, read-only container and expandable
project pages as a maintainable UI foundation. Opening these inventory views
requests a snapshot; it does not authorize management operations.
On 2026-11-23 the owner requested that the overview emphasize aggregate and
system metrics rather than per-container lines, keeping detailed per-container
charts in Observability. The first UI slice uses the existing opt-in container
samples only; host-level telemetry remains a separate integration and is not
inferred from Docker container stats. The provided dashboard references target
1440p desktop layouts; browser checks cover 2560×1440, narrower desktop
breakpoints and mobile overflow/responsiveness. See the
[verification record](../verification.md#aggregate-overview-dashboard-presentation).

On 2026-11-23 the owner prioritized desktop alignment, with mobile basics and
reduced advanced views to be designed later rather than requiring desktop
parity. The next requested observability slice is container-log collection in
its own SQLite `logs.db` with one-hour retention, followed by an aggregated
dashboard log view. Stats/state/event history remains in `metrics.db`, and
durable application state/settings in `app.db`. TimescaleDB is deferred for
longer metric/log history. Separate sample/log budgets were selected on
2026-11-24. The owner subsequently selected independent starting targets of
128 MB for metrics history and 256 MB for logs, without changing collection
profiles or overwriting existing configured amounts. Rolling eviction and
DB/WAL/SHM/reusable-page safeguards were selected independently per history
database, without cross-store eviction, budget borrowing or early state/event
pressure eviction at that stage. Named storage presets remain undecided; managed-store
enforcement has local regression coverage.
On 2026-11-25 the owner selected up to 24 hours of container-log retention
and access subject to the existing log budget, superseding the one-hour log
target. The current implementation still enforces one-hour log limits;
alignment is not yet implemented or verified. Raw metrics remain one hour,
while container state-change and event history is also selected for up to
24 hours, retaining the existing pre-window state-baseline exception. The
current state/event implementation still expires history after one hour;
the owner subsequently selected early state/event eviction when needed, with
shortened-history reporting and a write pause if space cannot be recovered.
Defaults should make eviction uncommon in normal use. A provisional 64 MB
state/event target for new installations was selected alongside the existing
128 MB metrics and 256 MB log targets; representative workload validation and
longer-range presentation remain open.
The owner selected hiding retained history while a source is Off without
erasing it; normal age eligibility and preserved preferences remain. Dormant
cleanup and in-flight stop/flush are separate pending decisions.
The owner selected the three-database layout on 2026-11-24, amending the
earlier same-history-file request. On 2026-11-25 the owner amended it again:
metrics and container state/events are to use separate SQLite databases with
independently configurable targets. Existing prototype observability history
may be dropped during that transition; accounts, settings and other durable
application state are outside that permission. Existing-setting mapping
remains open; the split and amended pressure behavior are not
implemented. Production capture currently uses managed
`logs.db`, preserving legacy rows in `metrics.db` without destructive migration.
On 2026-11-25 the owner selected a separate SQLite database shared by all job
outputs, adding another database to the future action design. It is not yet
implemented; job-status storage and recovery remain separate decisions.
Independent source controls, preset transports, budget enforcement and the
approved defaults/migration policy have local implementation evidence under
[LIVE-003](../contracts/live-state.md#live-003-opt-in-container-metrics-and-historical-views);
a dedicated log view and network-aware filters remain follow-up ideas.
The owner subsequently approved beginning the Docker API implementation that
preserves original messages and metadata. The first bounded API/SQLite
foundation does not enable production collection or resolve the remaining
default/migration/pressure gates.
The owner next requested separate five-position Docker stats and Container logs
controls under Metrics, with each source's expanded settings contained in its
own card/panel. The owner then selected a category-wide overall preset:
Low/Medium/High sets the collection sources, including enabling logs when saved;
Off disables their collection and individual source changes make the overall
value Custom. Effects must be visible before Save. Log scope/delivery mappings
were subsequently selected. The owner approved all sources Off on new installs;
upgrades preserve existing stats settings, state/event capture enablement and
storage budget while leaving logs Off until explicitly enabled and saved.
Mixed sources show overall Custom without applying a preset during migration.
Advanced log child preferences still require refinement; migration/runtime
enforcement is covered by local regression tests. State/event choices are Off, Activated stacks
and All containers: overall Low/Medium select Activated stacks, High selects
All containers, and initial scope is Activated stacks while Off. State scopes
include stopped-container context without changing running-only numeric stats.
Off hides retained source history without making it a clear-history action.
Individual settings reuse the selector style with meaningful setting-specific
choices (including named scopes), optional positions and parent-dependent
visibility. Storage presets reveal a reusable exact amount/unit input under
Custom; starting targets are selected but named storage-preset mappings remain
undecided. Off preserves saved child
preferences for restoration under Custom. Every preset must show its concrete
effects through visible noneditable value controls, editable under Custom;
named choices use explanatory text. Off collapses dependent controls.
Custom unlocks currently displayed preset values rather than restoring a
separately remembered custom configuration; Off alone preserves preferences.
Leaf edits mark source/category Custom without changing siblings. Parent
presets use explicit per-setting mappings, not necessarily matching labels;
overall Off preserves children for direct restoration under Custom, including
children without an Off position. Concrete mappings remain to be selected.
Log scope is approved: Low/Medium activated stacks, High all containers,
including readable stopped-container backlog; Custom exposes named scope
choices. High logs uses read-only live following rather than polling.
Low logs fetches backlog every 60 seconds and Medium every 30 seconds;
Custom transport and other budget/lifecycle mappings remain undecided.
Existing stats collection is not changed by the streaming preference.
Not every future setting must conform to this pattern.

The owner also requested change-based container state history under LIVE-003
alongside the log slice. State history should appear beside logs without
repeating unchanged status events. Separate lifecycle/health vocabulary, one
pre-window baseline, grey observation gaps and red unhealthy areas with grey
precedence are approved; detailed reconciliation remains open. Update-status
history remains a candidate, not an authorized new checker.
After considering the wider settings inventory, the owner accepted resource-first
Settings > Containers > Observability. Stats, state/events and logs are separate
history controls, sharing required API work without disabling stats safety
observations when state-history persistence is Off. The
[current design summary](../contracts/live-state.md#current-settings-design-summary)
separates settled interactions, reference-inspired proposals and remaining gates.

The 2026-11-24 presentation slice aligns the existing stats Settings card and
single-container timeline without enabling production logs. Preset values are
visible and Custom unlocks the current interval in place; timeline selection
has a contained time label and an end-of-window shortcut. The
[verification record](../verification.md#observability-presentation-alignment)
is scoped to those outcomes. Full source controls, sparse state spans and
production collection remain subject to the gates above.

### Resource Details Drawer Direction

On 2026-11-24 the owner requested a shared right-hand stack/container details
drawer as a prerequisite to the manual-action workflow. It overlays screen
content without displacing it and is the resource-specific home for details,
settings and approved actions. Seven private UniFi references guide approximate
placement and design, not adoption of the pictured networking features.
[LIVE-004](../contracts/live-state.md#live-004-shared-resource-details-drawer)
records the bounded direction and remaining interaction/content decisions.
Tags/groups are a requested later organization feature, not required for this
drawer slice. Global application/collection settings retain their existing owner.
No new mutation or action/job policy is approved by selecting this UI surface.
The owner subsequently authorized implementing the reusable base and relevant
read-only resource information, refining as work proceeds. Stack expansion is
explicitly removed: both inventories use the shared table, and details
consolidate in the drawer. The existing permission-only Activate form moves
with stack details; its backend/CSRF/eligibility rules remain unchanged.
Overview/Configuration, interactive desktop background and a full-width
narrow-screen dialog are bounded implementation defaults. Lifecycle actions,
editable settings, tags/groups and final action entry points remain later work.

### Settings Organization Candidates

**2026-11-23:** owner accepted the resource-first organization direction, not
every future capability below. Sidebar group headings are organization, not
extra navigation layers. Category-specific title/description subpage panels
are useful where several pages exist; only actual available pages should appear.
The candidate inventory is deliberately broader than the next implementation.

| Sidebar group | Potential category | Candidate subpages/settings, not feature approval |
| --- | --- | --- |
| Workloads | Stacks | Discovery/registration, Compose defaults, Git/deployment, future stack observability |
| Workloads | Containers | Observability (stats, state/events, logs), inspection/inventory options |
| Workloads | Images & registries | Registry connections, update checks, pull/build defaults, verification/cleanup safeguards |
| Workloads | Networks | Inventory refresh, creation/attachment defaults, resource protection, topology history |
| Workloads | Volumes | Inventory/creation defaults, protection, supported usage and backup integration |
| Operations | Automation | Schedules, maintenance windows, queue/concurrency, timeouts/retries, activity history |
| Operations | Notifications & alerts | Destinations, rules, grouping/cooldowns, quiet hours |
| Operations | Integrations | Git/CI/webhooks, authorized deployment triggers, future external monitoring/Grafana/log forwarding |
| Administration | Users & access | Accounts/roles, authentication, sessions, possible future MFA/tokens/resource permissions |
| Administration | Docker hosts | Connections, diagnostics/reconciliation, future host observability and remote hosts |
| Administration | Data & retention | Shared backend/budgets, retention/downsampling, indexing/redaction, collector health |
| Administration | Application & recovery | Manager configuration/diagnostics, backup/restore/migrations, update/self-management safeguards |
| Personal | Interface & preferences | Theme/density, timezone, dashboard/table defaults, accessibility and compact presentation |

Global Settings owns defaults and collection policies, not every selected
resource's configuration. Shared data/retention has one owner; container/stack/
host pages can display and link to it without independent editable copies.
Future stack observability reuses relevant history instead of duplicating
container collectors. Compose-native configuration remains authoritative.
No empty future navigation, extension framework, generic remote execution,
new runtime integration or all-feature implementation is authorized by this map.

Read [contract reuse](contract-reuse.md), [source evidence](sources.md), and
[verification](../verification.md) alongside this plan. The template's development,
architecture and deployment pages describe the scaffold, not proven management
capabilities.

## Proposed Architecture

One Go service, embedded escaped HTML, self-hosted htmx and small local JS modules.
Keep the inherited frontend rather than add a competing client framework.
Propose one local Docker host per installation; multiple VM installations need
not imply a centralized controller. Persistence and deployment choices remain open.

```text
Web UI / application API
          |
Registration + resolved project description
          |
Operation policy + owned jobs + coordination + state publication
          |
Compose SDK adapter                 Docker Engine client adapter
(project orchestration)             (network/volume inspection and approved actions)
          |                                      |
          +------------- local Docker Engine ----+
```

These are responsibility boundaries, not instructions to create a package,
interface or service for each box. Start with concrete use cases and add only
the structure they need. SDK adoption does not own registration, permissions,
credential handling, locks, job identity, recovery or truthful UI state.

Compose-go loads and validates project models; it is not the orchestration
engine. Engine API does not provide a Compose-project REST service. The Compose
SDK embeds orchestration in this process; any application HTTP API is ours.
Prefer native Compose semantics over reimplementing orchestration or silently
changing input selection, profiles, pull/build policy or resource ownership.

### Maintainability And Ownership Direction

**Owner-approved planning direction, 2026-11-19:** clean boundaries now,
extraction only when justified by real needs. Keep project policy and operations
independent of HTTP/HTML and platform-specific integration, with one authoritative
owner for each shared responsibility. Consumers use that owner rather than
duplicating policy or adding a facade over competing implementations.

Prefer one application and concrete implementations. Add interfaces, packages or
services only when actual complexity or callers justify them, not to prepare a
hypothetical second product. No separate shared-library repository, versioned
plugin protocol, extension framework or compatibility promise is approved.

The owner does not currently intend to rebuild the Unraid plugin. Shared-service
packaging and plugin migration are not product goals or prerequisites for the
standalone application; any future proposal requires separate evidence and
approval. This direction authorizes planning, not implementation.

## Delivery Gates

No schedule or effort estimate is committed. Contract adoption/refinement is the
current work; management implementation still requires bounded authorization.

| Stage | Bounded deliverable | Exit evidence / approval gate |
| --- | --- | --- |
| 0: Foundation | Independent product repo, runnable template, source provenance, decisions and proposed backlog | Scaffold checks and public GitHub protection readback; no management behavior |
| 1: Definition | Inspect the uploaded script; choose representative Ubuntu VM, workflows, resource budgets and security/exposure boundary | Owner approves the next slice and individual standalone requirements |
| 2: Read-only spike | Resolve an existing project's exact identity, ordered inputs, interpolation env and profiles; optionally inspect its runtime state | SDK dependency/build/tooling evidence; no file changes, pulls, builds or Docker mutations; compare results with native Compose fixtures |
| 3: First vertical slice | Discover and list an existing project, inspect it, explicitly activate it before deliberate Up or Stop | Consume PROJ-001/002/003; separately approve discovery details, activation validation/persistence, action options, auth, job ownership, contention and restart semantics; deterministic tests plus disposable-host evidence |
| 4: Resource inspection | Network/volume list and details, attachments and Compose ownership/external-use evidence | Clear unavailable/unknown states; no sensitive options leaked; bounded daemon requests and refresh activity |
| 5: Deliberate resource actions | Selected network/volume create/remove and any approved attachment workflow | Separate destructive-action contracts, coordination, fresh identity/use checks, confirmations, partial-failure tests and recovery evidence |
| 6: Deployment | Native Ubuntu service and container evaluation | Path parity, permissions, credentials, data lifecycle, self-management/recovery and measured manager overhead on the target VM |

The original stage table is a dependency overview, not the current prototype
scope or an instruction to complete every workstream before local use. The
near-term triage below takes priority. Fixture and discovery work use the Compose
model loader; they do not implement the full read-only runtime-state spike.

## Local Prototype Contract Triage

**Owner direction, 2026-11-19:** do enough foundational contract work to start a
locally usable dashboard/action loop, then refine using implementation and host
feedback. Reuse portable source business rules, preserve approval/supersession
qualifications, and ask about consequential adaptations or uncertain behavior.
This does not authorize runtime implementation or sibling-plugin changes.

The standalone product should remain recognizably Compose Manager Plus in its
useful workflows, without preserving implementation defects or Unraid-specific
constraints merely for resemblance. Functional reuse and a redesigned UI do not
imply a shared backend, plugin rewrite or drop-in plugin migration compatibility.
Already approved standalone deviations remain authoritative.

Prototype target: status dashboard home, manual addition/on-demand discovery,
established activation rules, Up/Down/Restart/Stop/Start, manual Update and an
explicitly selected small set of combined actions. Exact combinations and action details
still need the lifecycle/update adoption batch. Git Deploy/acquisition/private
credentials/webhooks, network/volume management and history are later delivery
slices, not removed product goals.

On 2026-11-24 the owner refocused the initial actions on Up, Down, Restart and
Update, then agreed to add Stop and Start. Stack Delete is deferred: do not
expose or implement a Delete option in this prototype slice.
The previously discussed deletion scenarios are retained for later refinement,
not a prerequisite for implementing the selected basic actions. This priority
direction does not by itself approve a complete action matrix or implementation.

| Order | Small batch | Ready-to-implement outcome |
| --- | --- | --- |
| 0 | App login/access, [AUTH](../contracts/authentication.md) | Local form/session login, one-admin multi-user-ready identity and env bootstrap with forced first-login password change selected; settle restart/recovery, session and proxy/origin policy. OIDC and multiple-account delivery are deferred, not architectural dead ends. |
| 1 | Identity/inputs, [RES](../contracts/project-resolution.md) | Native naming/selection and safe source/env outcomes settled; close required adoption/env/profile gaps and verify SDK loading. |
| 2 | Lifecycle/manual Update | Reuse approved action meanings, preparation barriers and stopped/never-deployed safety; decide exact prototype combinations and remaining proposals. |
| 3 | Jobs/[OPS](../contracts/operation-coordination.md) | Adopt browser-independent outcomes; settle minimum queue order/capacity/full and interruption behavior before mutations, not every future CI variant. |
| 4 | Dashboard/[LIVE](../contracts/live-state.md) | Agree visible runtime/operation states and bounded live/fallback behavior; measure collection cost. |
| 5 | Host scope/persistence | Establish Docker/path scope and saved membership/identity recovery; AUTH handles app authentication/exposure from the start. |

Build from the fixture and approved discovery checkpoints toward separately
approved runtime-state and action slices on a disposable Docker target. Local
installation alone is not a secure exposure boundary.
Implementation needs approval of its bounded slice. Inspect the VM script if
supplied, without blocking unrelated fixture work or inventing script behavior.

### Implementation Readiness Checkpoint

**2026-11-21:** six product drafts (PROJ, RES, AUTH, OPS, LIVE, GIT) plus the
inherited REPO/example documents. Requirements include behavioral decisions,
portable source adoptions and capability/transport directions; document or entry
counts are not a measured completion percentage. Bounded read-only discovery
and permission-only activation are being implemented and tested; management
actions remain unimplemented.

| Area | Settled enough to guide a slice | Remaining gate for that slice |
| --- | --- | --- |
| AUTH | Local form/server sessions, one-time bootstrap and forced password change implemented | Further exposure/security, recovery and multi-account scope remain separate work. |
| PROJ / RES | Entry-path active membership, native naming/selection, portable source/env safety; RES-010 path containment has focused local evidence | Actual daemon-mount identity inspection, global mutation gating/read-only warning, broader path/env/profile scope, existing-project ambiguity/collisions and SDK verification. |
| Lifecycle/manual Update | Initial manual Update scope and same-path path-gating policy approved | Preserve Update scope, stopped/never-deployed safety and partial effects; verify actual mount inspection, view-only behavior, hosted CI and remaining SDK behavior. |
| OPS | Shared bounded same-stack queueing, serialized execution, production scheduler wiring and manual Update admission | Integrate RES-010 mutation gate, Force start, broader action controls, browser verification and external-client guarantees. |
| LIVE | Dashboard scope, SSE preference, separate runtime/operation/metrics responsibilities | Concrete reconciliation/fallback/freshness rules and measured collection cost before real live-state claims. |
| GIT / history / resource management | Product direction and selected Git decisions recorded | Later slices; not blockers for initial local auth/dashboard work. |

The [first auth/persistence implementation brief](auth-implementation.md)
records the foundation delivered in the local-auth slice. The owner separately
approved persistent read-only discovery and activation after the fixture work;
the later LIVE-002 approval is limited to on-demand status. Management actions
require further bounded decisions.
This work does not require completing Git, metrics history or every queue variant.

On 2026-11-26 the owner authorized beginning implementation of Up, Down and
Update as the first prototype actions. The first foundation exposes the existing
guarded Compose resolver as a full model and adds a resolved-configuration
fingerprint, initially for the OPS-015/016 coordinator. The owner subsequently
replaced those configuration-change guards for initial confirmed manual jobs
with [OPS-017](../contracts/operation-coordination.md#ops-017-confirmed-resolved-configuration-snapshots):
compare resolved snapshots on each confirmation, then persist and run the
confirmed snapshot even if source files change while queued. The next internal
foundation implements confirmation comparison, protected snapshot persistence
and atomic pending-job admission. It does not enable public actions or implement
execution or queue pause/resume. The current discovery input limitations remain
explicit. Internal normal-job reservation and interruption-recovery primitives
now have focused evidence. Internal scheduler orchestration with a controlled
executor is implemented; production scheduler/executor integration and action UI
remain unfinished.
The owner also approved
[LIVE-010](../contracts/live-state.md#live-010-read-only-resolved-configuration-diff-on-reconfirmation):
read-only resolved snapshot diffs on reconfirmation, with server-side sensitive
value redaction and Ace/ace-diff subject to dependency review. Full editing is
deferred; ACT-008's separately approved Apply configuration workflow is not
permission to add a source editor in this diff-viewing slice.

On 2026-11-26 the owner approved the remaining initial policy package:
OPS-018 shared folder/runtime execution domains, OPS-019 failure/durability,
OPS-020 protected bounded snapshots, Medium / 2 initial workers with Custom
1-16, and bounded Force start retaining cancellation/uncertain-overlap consent.
UPD-018 guards running-copy-only application and prevents dependency scope
expansion. RES-009 retains potentially unreclaimed deployment configurations;
ACT-008 adds explicit Down-old/Up-new Apply configuration with truthful failure,
not automatic rollback. Snapshot rollback and full editing are deferred.
These are approved requirements, not implemented outcomes or measured safety
limits. Persistent jobs/admission now have focused regression evidence before
public mutations. The reservation primitive serializes the approved single-job
folder/runtime domains and records unknown interruptions. Failure/uncertainty
pauses now persist independently of historical jobs, with an internal
acknowledgement-gated resume primitive. A single-use internal scheduler now provides transient global pause/resume,
event-driven dispatch and latched coordination/storage failure handling while
draining reserved work. At that planning checkpoint, it was not wired into the
app and had no Docker executor; the app did not yet enforce exclusive startup or
provide a public warned resume. The next steps at that time were production
scheduler/executor integration, bounded output/history, actual Up/Down
integration, manual Update and action UI. The owner deferred an app-enforced
duplicate-process guard and restart recovery until executor integration;
shared-volume replicas are not in current scope.

On 2026-12-04, after Observability fixes merged in PR #33, the owner prioritized
usable on-demand Check for updates followed by safe manual Update ahead of
general Up/Down controls. The approved first slice covers published-image
Compose stacks: checks do not pull images or change containers; manual Update
prepares eligible images and applies only to eligible running copies, preserving
stopped and missing containers under UPD-007/008/011/014 through UPD-018.
Unverifiable targets and unsupported build-only cases must be reported explicitly.
Automatic updates and build-base checking are deferred from this slice.
The owner selected public registries for the first checker, with private-registry
and authentication failures reported explicitly. A credential manager remains
a planned deferred feature, not an excluded capability; no access to host Docker
login files or credential-storage mechanism is approved by this choice.
Accurate Docker pull-target selection still requires bounded support decisions.
This changes delivery priority, not
the existing update safety requirements or proof of implemented behavior.

On 2026-12-08, production startup was wired to the guarded Update executor and
the stack Updates tab gained authenticated manual Update preparation,
confirmation/cancellation, reconfirmation diffs and accepted-job progress.
This work remains in progress. General Up/Down controls, automatic regular-check
scheduling and live Docker verification remain incomplete. See the [verification record](../verification.md)
for executed checks and explicit skips.

On 2026-11-22 the owner selected opt-in per-container metrics and historical
views as the next direction, including real dashboard charts, a summary-focused
dashboard and a reusable inventory column customizer. The owner initially selected
tstorage for metric history, then selected a separate SQLite metrics database
after a write-failure probe, with
low-power-friendly presets and a custom setup wizard as a goal. Collection scope
is configurable in Settings between all running containers and containers
associated with activated stacks: Low and Medium select activated stacks and
High all running containers. Each preset configures the full metrics feature,
including an adjustable storage limit; editing an individual setting selects
Custom. Suggested limits need measurement. Use a reusable preset/custom settings
UI structure suitable for other features.
The initial single-resolution window is one hour, with target sample intervals
of 15 seconds for Low, 5 seconds for Medium and 1 second for High. On 2026-11-25
the owner selected, then superseded, a longer-term SQLite direction of up to
one hour detailed and one-minute summaries for older history. Numeric metrics
remain up to one hour in SQLite, potentially shortened under storage pressure,
without building the proposed 24-hour SQLite downsampling tier. Longer metrics
retention and downsampling through optional TimescaleDB remain future work.
Samples older than one hour may expire without downsampling, with the limit
made clear in the UI. The
initial observability view defaults to the last hour and uses a
timeline synchronized with the charts. Longer ranges and custom timeframes are
future advanced options; display aggregation does not determine stored
resolution. The owner also wants historical logs and relevant usage together at
the selected time; log sources and retention remain undecided. Presets are performance-oriented, but their actual costs are
unmeasured. Scope edge cases, retention, resource limits and other presentation
details remain to be decided and verified; the bounded Settings/chart
presentation refinement is recorded under
[LIVE-003](../contracts/live-state.md#live-003-opt-in-container-metrics-and-historical-views).

#### Observability Inventory: Proposed Long-Term Candidates

This is a planning inventory, not an implementation claim or approval of every
candidate. The owner's Gemini mockup and timeline screenshots are private local
references in ignored `scratch/ui-references/`; their labels are inspiration,
not evidence that the pictured data is available. The owner selected the first
collection slice in [LIVE-003](../contracts/live-state.md#live-003-opt-in-container-metrics-and-historical-views);
later priorities and source support still need verification.

| Area | Candidate observations and incident context | Likely source / qualification |
| --- | --- | --- |
| Container lifecycle and health | Running/stopped/restarting state, health-check state and transitions, start/stop/die/restart events, exit code, OOM indication, restart count and health-check output when available | Docker inspect, list and events. A missing health check is not healthy; polling or events alone may miss transitions. Docker event history is not a durable incident log. |
| CPU | Usage percentage, CPU time, quota/limit and throttling | Docker stats and inspect; counter deltas require valid consecutive samples. CPU percentages can exceed 100% across cores; cgroup support varies. |
| Memory | Raw and cache-adjusted usage, limit and percentage, cache, swap, memory pressure/faults and OOM events where supported | Docker stats, inspect and events; definitions and cgroup versions vary. Show which usage definition is used and do not infer an OOM from memory usage alone. |
| Network | Receive/transmit byte and packet rates, errors and drops, plus interface identity where available | Docker stats counters; rates require valid deltas and elapsed time. Interface changes and resets create gaps, not negative rates. |
| Block I/O | Read/write throughput and operation rates, with device breakdown or throttling where supported | Docker stats and platform-specific counters; availability differs across cgroup versions. Block I/O is not filesystem capacity or physical disk health. |
| Processes | Container process count, resource limits and process trends | Docker stats and inspect where supported; process-level details need separate investigation and can be sensitive. |
| Logs and events | Timestamped container logs, lifecycle and health markers, collection gaps, and correlation with the selected timeline time | Docker logs and events or later integrations. Driver support, rotation, retention, authorization, redaction and missing history need decisions. Never assume a complete historical log. |
| Stack context | Compose project/service association, aggregate running and health states, resource totals and container changes | Docker labels, discovery and container observations. Shared Compose names are not ownership proof; aggregates need explicit missing-data semantics. |
| Host and storage | Host CPU, memory, load and filesystem capacity; disk capacity, latency, errors, SMART and storage-pool health | Separate host or storage integration; not implied by container stats. Mounts and privileges need security review; platform and hardware support vary. |
| Topology and configuration | Container-to-project, network, image and mount relationships; deployment and configuration changes | Docker inventory, inspect and future operation records. Historical topology needs its own retention; avoid exposing environment variables, secrets or private paths by default. |
| Network flows and service health | Connections, endpoints, latency, loss, DNS, HTTP status or application health | Not supplied by basic Docker stats. Requires explicit instrumentation, probes or integrations, with separate privacy, cost and security decisions. |
| Collector health | Collection failures, freshness, gaps, storage pressure, shortened history and paused/recovered writes | Manager-owned state. Distinguish missing observations from zero, and distinguish collector failures from container failures. |

Collection must remain opt-in. The agreed first raw window is one hour at the
selected performance profile's target cadence; recording additional series,
events or logs changes resource and retention requirements. Track identity
across container recreation without merging unrelated instances, preserve
timestamps and gaps, and prevent counter resets from becoming false rates.
Metric display aggregation is distinct from stored resolution. Validate sources,
platform differences, cardinality, privacy, permissions, storage accounting
and recovery before enabling any candidate. Current tests cover a limited stats
spike only; they do not establish production collection or history.

Docker reference material: [runtime metrics](https://docs.docker.com/engine/containers/runmetrics/),
[Engine stats API](https://docs.docker.com/reference/api/engine/version/v1.57/operations/ContainerStats/)
and [logging-driver cache limitations](https://docs.docker.com/engine/logging/dual-logging/).
The application currently uses Engine API v1.40 for inventory; the newer stats
reference is background evidence, not proof of v1.40 or platform support.

Before exposing admin operations, close the relevant action, identity/input,
request-security and execution/job gates above. Complete the current refinement
branch through its normal PR/check/merge process before starting unrelated work.
No source draft or status assessment grants runtime scope or bypasses delivery
protections.

### Live State And Future History

UniFi is the owner's visual/interaction reference: an operational dashboard,
coherent live views and later correlation of operations with resource incidents.
Do not make a marketing home page or import branding/assets. Go/htmx rendering
remains the foundation.

SSE is preferred for browser updates; LIVE keeps fallback/reconnect details
proposed. Docker events plus authoritative reconciliation serve runtime state;
metrics and operation outcomes are distinct inputs. No events may mean nothing
changed, not a dead connection. The Engine stats API is per container; shared SSE
delivery does not remove collection cost. Missing metrics do not prove stopped
containers. Do not duplicate complete collectors per tab; viewer-aware collection,
limits and any safety polling require measurement/review, not constant discovery.

For history, distinguish identity/lifetime, operation intent/outcome and
timestamps from disposable current projections and metric samples. These are
proposed boundaries, not a mandate for an event store, time-series service,
retention policy or automatic collection merely from a configured socket.
The owner selected opt-in metrics history under LIVE-003; operation history
and incident detection remain separate and must be approved and measured.

## Git Stacks And CI Deployment

Git-backed stacks are owner-requested product scope, not a blanket-deferred
capability. Their delivery order relative to the first Compose slice and resource
management is open. Do not equate adding this workstream with implementing it now.

The [GIT draft](../contracts/git-stacks.md) separates repository acquisition,
private authentication, source update/validation and deliberate deployment.
Manual and CI/webhook callers must consume shared project/action policy,
coordination and jobs rather than become competing deployment owners.

**Owner-approved CI behavior:** once CI deployment is explicitly enabled for an
active stack, an authenticated, authorized trigger submits deployment without
another per-run UI approval ([GIT-002](../contracts/git-stacks.md)). Active status
alone does not enable CI. Other action/security checks remain required;
acceptance is not completion. OPS-001 selects bounded same-stack queueing;
detailed queue behavior is still unresolved.

CI deployment targets the immutable source commit selected by CI, not a newer
branch head when execution starts ([GIT-003](../contracts/git-stacks.md)). Use
existing provider/event metadata where applicable. The initial CI integration
targets GitHub ([GIT-004](../contracts/git-stacks.md)); GitLab/other providers
are potential later extensions, not part of that initial slice. This is not a
GitHub-only repository-hosting rule. Exact GitHub event/API mapping,
repository/ref authorization and event-success rules still need definition.
This pins Git source only, not mutable image tags or all build dependencies.

CI explicitly requests deployment when it decides to promote its selected commit
([GIT-005](../contracts/git-stacks.md)). Workflow success alone does not trigger
deployment. This selects intent, not the exact GitHub event/API or a custom
payload format; authentication and deployment eligibility remain separate gates.

Before implementation, refine repository/ref/subdirectory and input selection,
clone ownership and local changes, private credential types/storage/redaction,
host trust, trigger authentication/authorization, provider revision mapping,
replay/idempotency, job contention and partial failure/recovery. Credential storage
and network/command/path safety require explicit treatment; a Docker-capable
deployment trigger is an administrative interface, not a generic shell hook.
These are decision gates, not silently approved mechanisms or defaults.

Activation remains permission-only for discovery-added stacks; new Git stacks
start active through explicit cloning, as do manual additions. There is no
deactivate action. Partial creation/adoption policies still need refinement.
Active status alone is not automation opt-in. Repository
credentials are not webhook or image-registry authorization. No scheduled polling,
blanket deploy-on-push default for all stacks, provider-specific OAuth flow or
general-purpose credential vault is approved by the broad capability request.
GIT-002 separately settles unattended behavior for explicitly enabled CI delivery.

## Network And Volume Workstreams

| Area | Candidate initial scope | Decisions before mutation |
| --- | --- | --- |
| Networks | Inspect driver, scope, IPAM, labels, attached containers, system/Compose/external classification | Which drivers/options; duplicate names and immutable IDs; protected resources; attachment persistence versus temporary runtime drift; create/remove ownership and connected-resource refusal |
| Volumes | Inspect driver, labels, mount references, running and stopped container consumers, Compose/external classification | Named/anonymous/plugin-backed scope; fresh in-use checks; irreversible deletion warning; no default force removal; driver option secrets; backup expectations |
| Shared resources | Show cross-project/external references without claiming exclusive ownership | Coordinate manager participants across projects and resource actions; recheck under ownership; external Docker/Compose users remain outside manager locks |

Propose inspection before create/remove. No blanket prune, forced disconnect,
volume-content browser, backup engine, implicit volume removal with project Down,
or automatic changes to Compose-authored resources are in the initial slice.
Bind-mount data is host filesystem data, not a named-volume deletion target.
Absence of containers or Compose labels does not prove a resource is safe to delete.
Container filesystem paths are not portable host paths or permission to expose data.

The network plugin is useful evidence for protected networks, attachment outcomes,
pending versus effective state and actionable errors. Its Unraid XML templates,
version checks, Post Arguments handling and `/boot` paths are not standalone
requirements. Volume-management behavior needs fresh definition: that repository
does not provide an equivalent volume manager.

## Safety And Ownership Before Execution

**Owner-approved contention policy:** competing same-stack manual and CI
mutations use bounded, visible queueing rather than immediate busy refusal when
waiting capacity is available. Only one mutation executes for that stack at a
time. [OPS-001](../contracts/operation-coordination.md) owns this shared policy;
queue size, ordering, cancellation, failure, full-capacity and restart behavior
remain open. No external broker or persistence technology is selected.

Proposed invariant: accepted work is bound to the selected registration lifetime,
exact runtime project and input description; only its current owner may publish
its outcome. Viewer closure is not cancellation or successful completion. A failed
or interrupted operation reports known partial effects instead of inventing rollback.

Before building jobs or persisted runtime state, enumerate every participant:
HTTP submitter, server executor, status/output readers, refresh publisher,
registration/input editor, removal/recreation, shutdown/startup recovery and
acknowledgement/retention. Future CLI, schedulers and other tabs must consume the
same authoritative policy, not become competing owners. External editors and
Docker clients do not participate in our locks. Restart policy and retention are
open; do not silently promise durable resumption.

Docker socket access is effectively host-administrative. Decide authentication,
authorization, CSRF/origin protection, exposure/TLS and secret handling before
adding reachable mutating routes. Local authentication now protects the
dashboard, but remote administration is not certified; use loopback during
staging and configure proxy trust and TLS carefully. Reverse proxy TLS alone is
not authentication. Never commit scripts, env contents, Docker credentials or
resolved secret-bearing configuration as test evidence.

Container deployment must distinguish daemon-host bind sources from paths inside
the manager, including local build contexts, env files and credential helpers.
Evaluate least-privilege socket access deliberately; do not blindly add root or a
socket mount to the starter Compose file. Self-container recreation and native
service interruption both require recovery decisions before claiming support.

## Measurement Plan

Agree numerical pass/fail targets before describing the product as lightweight.
Record VM vCPU/RAM, Ubuntu/kernel, Engine/API versions, project/service/resource
counts, packaging, toolchain, warm/cold state and measurement duration.

Measure idle RSS/CPU, binary/image size, startup latency/peak memory, daemon
requests with no viewers, refresh requests and latency with one/multiple viewers,
and operation-time manager RSS/CPU. Include missing-daemon, slow-daemon and
operation-contention behavior. Compare against the same host/workload without
the manager. Separate manager overhead from daemon/build/pull/extraction costs.

Propose on-demand or viewer-aware refresh, batched Docker reads, bounded output
retention, request deadlines and bounded operation concurrency. Values, cadence,
storage and detailed queue policy are undecided; bounded same-stack queueing is
approved under OPS-001. SDK import/build success alone is not
resource verification.

## Deferred Unless Separately Approved

Centralized multi-host control, Kubernetes, clustering, marketplace, automatic
image updates/pulls/builds, a general-purpose credential vault, editor/history/restore,
bulk operations, terminal emulation, plugin replacement, migration compatibility
and shared-plugin Go backend are not part of the proposed first slice. Keep them
as source context rather than importing a platform-sized roadmap. Git acquisition,
private credentials and CI deployment are separately requested workstreams above;
their defaults and exact policies still require approval.

## Next Owner Review

1. Inspect the redacted script when uploaded; identify the few workflows worth
   preserving without assuming its format or credentials are appropriate.
2. Select a representative VM and measurable resource targets.
3. Agree whether the read-only spike includes runtime and network/volume inspection
   or only configuration resolution; approve standalone acceptance cases.
4. Decide security/exposure, persistence and packaging only as needed for that
   slice. Auth and destructive-resource questions must precede mutation delivery.