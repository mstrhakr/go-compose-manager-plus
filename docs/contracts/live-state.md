+++
title = 'Dashboard And Live State'
weight = 8
+++
# LIVE: Dashboard And Live State

**Status:** Draft / bounded dashboard, container-history, resource-drawer and
Settings design and centralized configuration placement decisions recorded;
detailed collection, storage and recovery policies remain
partially unresolved. Approval is not implementation verification.

**Baseline:** 2026-11-19, product `68ab9d2`, documentation-only planning. Plugin
runtime-plan passages and metrics-publisher boundaries were inspected, not
adopted wholesale or reproduced on an Unraid host.

## Purpose And Scope

Provide a dashboard home with live project/container/operation status and resource
visibility within an agreed measurement budget. UniFi is the owner's design and
interaction inspiration, not a request to copy assets or architecture. The owner
has selected per-container metrics history as the next product direction; its
detailed retention and resource policies still require decisions.

## Ownership

LIVE owns accepted presentation/read-model freshness and browser delivery, not
identity, action permission, execution results or Docker truth. Keep runtime
observations, operation progress/outcomes and metric samples distinct. A metrics
tick is not operation completion. These are proposed portable principles from the
plugin runtime plan, not already-verified standalone mechanisms.

## Requirements

### LIVE-001: Live Status Dashboard For The Local Prototype

The prototype has an operational dashboard home and timely live updates across
status and operation views. SSE is the owner's preferred browser transport;
heartbeat, reconnect, fallback-polling and visibility policies remain to refine,
not fixed by that preference.

**Approval:** Owner-requested prototype scope and transport preference,
2026-11-19. No specific interval, metrics set, protocol or freshness SLA approved.

**Source provenance:** Source UI-RUNTIME/UI-METRICS candidates and
`docs/ui-runtime-plan.md` distinguish runtime reconciliation, metrics transport
and operation receipts. The plugin uses Nchan WebSocket transport; SSE is a
standalone preference, not unchanged source behavior.

**Enforcement:** The original scaffold did not implement this requirement.
Later bounded history collection and read-only views have separate evidence
under LIVE-003. The live-history delivery subset below is approved; execution
and verification must be recorded separately and do not establish live operation
views or a general SSE implementation.

#### Approved Live History Delivery (2026-12-02)

The owner requested that Overview and selected-container Observability update
without manual page reloads, at useful display resolution rather than the
numeric collector's sampling frequency. After clarification of the initial
loading implications, the owner explicitly selected the proposed connected
implementation target:

- Render available stored history without waiting for a Docker inventory
  request. Obtain fresh container names and filter metadata asynchronously
  when opening, filtering or selecting in Observability. Loading, failed and
  successfully observed metadata are distinguishable; this does not approve
  silently substituting stale cached inventory.
- Do not broaden an explicit container/filter scope, reset the selected
  container when metadata arrives, or treat pending metadata as a successful
  empty Docker result. Retained IDs remain valid historical identity fallback,
  not invented current names, associations or state.
- Open both pages following the latest displayed history, refreshing in place
  without resetting the selected dashboard metric, series visibility, record
  type, zoom or other active controls. Preserve basic desktop/compact,
  keyboard/touch and no-JavaScript usability; no-JavaScript may use explicit
  manual refresh instead of automatic delivery.
- Base display-refresh work on the actual displayed chart resolution, not on
  collector sampling speed. Current thirty-second chart buckets make roughly
  fifteen-second display refreshes an approved starting target. Finer displayed
  buckets may update faster and coarser buckets slower within measured bounds.
  Timeline-only zoom does not imply that chart resolution has changed.
- Selecting or panning into history pauses following so that the time window
  does not move underneath the viewer. An explicit Live control resumes
  following current data. Pausing the viewer does not stop shared collection.
- Hidden tabs pause display-refresh work and catch up when visible if they were
  following. Late responses must not overwrite a newer selection or a paused
  historical view. Display errors remain visible; retained data is not evidence
  of a successful refresh.
- Multiple viewers consume the existing shared collection owner rather than
  creating a complete Docker collector per tab. Chart refresh and fresh
  inventory delivery are separate work; rendering a new chart must not itself
  require another full Docker collection cycle.

This amends the earlier synchronous Observability opening and static
end-of-displayed-hour presentation, not LIVE-002's separate inventory pages.
Collection enablement, source scopes, retention, storage durability, complete
aggregate-gap semantics, action effects and project discovery do not change.
SSE remains the owner's transport preference, not approval of a particular
endpoint, heartbeat or fallback protocol. Concrete adaptive limits and
implementation mechanisms require executed evidence, not an assumed freshness
SLA or a claim that the collector achieves its nominal target interval.

#### Observability Initial Loading Amendment (2026-12-03)

The owner replaced the history-first *presentation* above for the initial
Observability view: return the page shell promptly, display an accessible
loading indicator, and load names, filters and stored history asynchronously.
Do not flash an interim ID-only container list while the fresh view is loading.
Once the initial load succeeds, present the completed view and retain existing
live-following behavior and explicit selection/filter scope.

If fresh Docker names cannot be obtained, automatically show available stored
history by retained identity instead of blocking the user. Prominently warn
that names and filter metadata are unavailable and offer a retry. A failed
history read must likewise be visible rather than an indefinite spinner or a
success-shaped empty result. Disabled sources and genuinely empty results are
valid ready states. The initial approval did not change Overview, collection, retention or
aggregate semantics.

The owner subsequently clarified on 2026-12-03 that the shell-first loading
pattern should apply across all signed-in pages, with loading indicators until
their content is ready. Login and initial password setup remain immediate.
This extends the presentation change to Overview, projects, containers and
settings; it does not change their underlying operations or data semantics.
The owner further chose to require JavaScript for signed-in pages rather than
maintain a no-JavaScript navigation fallback. Clearly communicate the
requirement when JavaScript is disabled. Login and initial password setup
remain immediate. This supersedes the earlier manual-load fallback for
Observability.

#### Granular Loading Amendment (2026-12-04)

The owner requested independent loading of Observability's filters, container
list and selected history, superseding the whole-workspace loading boundary for
this view. Keep navigation, filter controls, headings and chart labels visible.
Show local loading/error/retry states for pending content. A container selection
changes only the selected history; it must not reload the filter/list inventory
or require another Docker snapshot. Filter changes may refresh their dependent
inventory without replacing the surrounding page. Preserve explicit scope and
reject stale responses after a newer selection.

This is bounded implementation authorization for Observability, not a change to
collection, retention, authentication, other pages or source enablement.
The local implementation has focused browser evidence; broader validation
limits are recorded in [verification](../verification.md#granular-observability-loading-live-001-2026-12-04).

#### Loading Presentation Direction (2026-12-15)

The owner requested placeholder skeletons with a shimmer as the loading
treatment throughout the signed-in interface. Loading, failure and retry
remain distinguishable, and reduced-motion preferences must be respected.
The shared initial workspace shell, Observability's granular inventory/history,
drawer requests, initial Update status/output, Activity selections, foreground
htmx requests and configuration-comparison initialization now use skeletons.
Automatic refreshes retain existing data rather than replacing it with
placeholders, and queued/running actions retain their actual status and
progress. Skeleton presentation alone does not establish LIVE-014's persistent
cross-page shell or resolve uncertain image-pull outcomes. The shared navigation
frame is tracked separately under LIVE-014.

### LIVE-002: On-Demand Read-Only Runtime Snapshot

On explicit request, show the current Docker container states for each discovered
project whose Compose inputs can be resolved. Associate containers by the
resolved native Compose project name and the `com.docker.compose.project` label.
This association also applies when multiple project folders resolve to the same
name: it is a view of that Docker project, not proof that a folder created or
owns its resources. Discovery activation is not needed to inspect status.

Show an empty result as no matching containers, not as proof that a project was
never deployed. A disconnected daemon, failed request or unresolved project
identity is unavailable or unknown, not an empty or stopped result. The
snapshot changes no containers or project files and does not authorize actions.
Continuous updates, metrics, identity adoption and lifecycle targeting remain
separate decisions.

Opening the distinct containers page requests a read-only snapshot of all
containers returned by the daemon, including stopped containers and those
without a Compose project label. Opening the distinct projects page requests
the same kind of snapshot and shows discovered folders with expandable
project details. Both show snapshot freshness and distinguish a failed or
unconfigured daemon from an empty result. The overview retains its explicit
refresh behavior; these pages introduce no background collection or operations.
The inventory sidebar offers search, name ordering and facets based on the
displayed discovery or snapshot attributes. Applying or clearing filters
requests a fresh snapshot; facet counts are calculated before filtering.
The owner approved an initial navigation shell with separate Overview, Projects
and Containers entries and disabled future Resources, Activity and Settings
entries. Contextual subview navigation is present even with one available view;
future subviews are disabled and do not authorize their capabilities.

**Approval:** Owner approved the bounded read-only status slice and clarified
on 2026-11-22 that same-name copies should use the Compose runtime name without
special adoption handling for this view. Activation remains a separate
management permission, not evidence of filesystem ownership.
The owner subsequently requested distinct all-container and expandable project
views as a reusable UI foundation; this does not approve lifecycle actions.

**Source provenance:** Compose Specification `02-model.md` at `3a4a699`
defines project-name resource grouping and its label. Source STK-ID distinguishes
runtime names and evidence, but its saved-pin and migration policies are not
adopted. See [RES-001](project-resolution.md#res-001-accepted-runtime-identity-is-not-a-display-name).

**Enforcement:** The opt-in snapshot is implemented with explicit refresh;
verification and environment limits are recorded separately.

### LIVE-003: Opt-In Container Metrics And Historical Views

The owner wants per-container Docker statistics and historical context in the
Containers observability view and real metric data in the overview dashboard.
The dashboard should summarize rather than repeat the complete detailed project
list, which belongs on the Projects page. Metrics collection is opt-in: a Docker
socket configuration alone must not enable background metrics collection. The
owner wants a Settings page that lets the user choose whether to collect for
all running containers or only containers associated with activated stacks.
Collection scope is separate from view filters and has disk-use consequences.
When a container leaves collection scope because of deactivation or a settings
change, stop collecting new samples for it but retain existing samples until
normal expiry or storage pressure removes them. For activated-stack collection, associate
containers by resolved Compose project name and Docker project label, as in
LIVE-002. If multiple discovered folders resolve to the same project name,
collect that Docker project's containers when at least one matching folder is
activated. Make the shared identity clear; this association is not evidence that
an activated folder owns the containers.

The owner wants an opt-in setup wizard with Low, Medium, High and Custom
profiles, with the underlying collection and retention options available in
Settings. Each preset configures the whole metrics feature, including its
storage limit; the setup wizard shows an adjustable limit, with suggested
defaults informed by measurement. Individual changes select Custom. Preset
values and sizing measurements are not yet established. These are
performance-oriented modes, not a claim that every mode is lightweight.
Low and Medium select containers associated with activated stacks;
High selects all running containers. For the initial single-resolution history,
Low targets one sample every 15 seconds, Medium every 5 seconds and High every
1 second, with a one-hour history window for each. These are targets, not a
guarantee that Docker supplies samples on schedule. Actual resource costs are
not yet measured. In this initial
single-resolution version, samples older than one hour may expire without being
downsampled; the UI must clearly describe the one-hour history limit. This
exception does not approve discarding raw data before scheduled downsampling
once longer-term tiers are implemented. Automatic tuning, preset defaults,
confirmation and data-retention effects when changing settings remain open.

On 2026-11-25 the owner selected SQLite for a two-resolution metrics history:
retain detailed samples for up to one hour and use one-minute summaries for
older history, with up to 24 hours total. Recent dashboard and container views
can use detailed samples at the selected collection cadence. Collection remains
opt-in, and a storage target may shorten history before 24 hours. For each
available metric, the owner selected retaining the average and highest observed
value in each one-minute summary. Missing observations are not zeroes, and a
peak represents the highest sampled value, not unseen spikes between samples.
The owner subsequently superseded that SQLite direction: retain numeric metrics
in SQLite for up to one hour, without building a 24-hour downsampling tier
there. The owner prefers considering TimescaleDB for longer metrics history and
downsampling instead. Its availability, aggregation, retention and integration
remain future decisions and are not implemented or verified. The historical
SQLite summary choice does not by itself approve a TimescaleDB schema or
aggregation policy. The separate 24-hour container-log and state/event
directions remain unchanged.

For the first collection slice, the owner selected per-container CPU utilization,
memory usage and limit, network receive/transmit byte rates, and block read/write
byte rates. Show running and health-check state, including no health check and
unknown states. Capture observed start, stop, exit, restart, OOM and health
changes as timeline events, and report collector freshness, missing samples,
errors and shortened history. Label the memory usage definition; derive rates
from valid counter deltas. Missing values, counter resets and disconnected
periods are gaps, not zeroes. Docker event replay is limited, so event history
cannot be assumed complete after a disconnect. Metric availability, details of
recovery and per-platform support require verification.

The owner subsequently clarified that a known container state, such as stopped,
can justify zero rather than a missing value. Which metrics qualify and how
observation and disconnection boundaries constrain that inference remain to be
specified; a missing observation alone is not proof of a stopped state.

On 2026-11-23 the owner requested container state tracking presented as a
tab/section alongside logs in Observability, with timeline indications inspired
by offline periods in the supplied UI references. Track meaningful changes
rather than writing identical status events every second. This adds a bounded
state-history presentation/storage direction, not an approved complete state
taxonomy or permission to infer uninterrupted state between observations.
Existing lifecycle/health events and repeated discrete state snapshots are
implementation evidence; they do not already fulfill transition-only history.
Lifecycle, health and observation availability must not be conflated: running
does not establish healthy, and a failed observation does not establish stopped.
At that stage, state vocabulary, transition reconciliation, baseline retention
and uncertain-span presentation were open; later decisions below settle the
vocabulary, bounded baseline and grey-gap precedence, not all reconciliation.

The owner subsequently approved separate lifecycle and health dimensions:
lifecycle Created, Running, Paused, Restarting, Exited, Removing, Dead and
Unknown; health Starting, Healthy, Unhealthy, No health check and Unknown.
They may be combined in labels but need not share the same presentation across
views. Activity records actual lifecycle/health observations; sparse state
history records changes in either dimension plus retained starting context.
The owner requested unhealthy periods be conspicuous as red striped/highlighted
timeline areas, distinct from grey Docker-observation gaps. The purpose is
at-a-glance understanding of what happened over time, not merely a textual list.
Use accessible descriptions beyond color alone. Exact styling remains open;
the later decision below settles observation-gap precedence.
Do not imply continuous knowledge where observation is unavailable.

The owner selected unknown-gap precedence: grey unavailable-observation spans
override red unhealthy spans while Docker observation is lost. Preserve the
last known health as context without extending an asserted unhealthy interval
through the gap. If reconnect inspection finds Healthy, record "Observed
healthy on reconnect" at observation time, not a fabricated exact recovery time
inside the gap. Exact visual styling remains to be aligned separately.

The owner further reframed the Settings category as Observability rather than
Metrics: metrics are one part of the category, alongside logs and state/events.
Observability settings should logically separate collection types according to
the Docker API/backend work they require, enabling the necessary tracking for
the selected level. The earlier category-wide preset and reusable-setting
decisions continue to apply under the revised category name; this is not
approval of exact new source cards, mappings or default enablement.
Shared backend dependencies must be traced before implementation: existing
stats sampling uses inspections and event continuity as well as stats requests.
Detailed separation of history enablement from supporting safety observations,
and how shared API work is deduplicated, remain to be refined.

The owner approved three separately configurable container-history groups:
Container stats, Container state & events, and Container logs. Enabling
state/events and logs while stats is Off must not require numeric sampling.
Disabling state/event history persistence must not remove inspect/event
observations needed for correct enabled stats; share required backend work
instead of duplicating collectors. Supporting system continuity records are
owned once, as already approved. Overall presets may configure all three;
concrete new state/event mappings, defaults and detailed dependency lifecycle
still require refinement.

The owner requested a container-specific Settings identity and proposed
Observability > Containers, a flat Container Observability category, or
Containers > Observability. Sidebar sections, top tabs or another sidebar
layer were offered as possible navigation structures, with a UI reference
available. These were navigation alternatives, superseded by the resource-first
design direction in the current Settings design summary below.

The owner further distinguished overall action/activity history from selected
container history on 2026-11-23. Up, Down, Stop, Restart and Update are distinct
manager actions to record on the overall timeline and in an activity record,
not interchangeable container states. A container's Observability records should
show its actual observed lifecycle/health events, such as Created, Started and
a health change where they occur. Do not fabricate a fixed Created/Started/
Healthy sequence for every Up request or equate operation completion with health.
Exact action effects remain outside LIVE and unimplemented; this presentation
direction does not authorize a mutation executor or settle operation-history
retention, durability, actor fields or result semantics.

Manager operation status is owned by [OPS](operation-coordination.md), not
deduced from Docker events. The owner clarified that this slice's selected-
container records focus on container-specific events, not associated stack
operations. A stack-level Observability page is a later direction, not part
of this slice or authorization to implement stack aggregation.
Temporal proximity alone does not establish causation.
Created-event ingestion is not implemented by the existing event collector.

Shared system events such as manager startup and Docker connection lost/restored
may be projected onto a container's timeline, but must be recorded once at the
shared system-history owner, not copied into each container's history. The
container view combines relevant shared records/gaps with that container's
events at read/presentation time. Do not invent container-specific disconnect
events or make storage grow by duplicating one system event per container.
This settles record ownership and projection, not a complete system-event
catalog, persistence schema, retention or connection-state detection policy.

The owner selected retaining one latest pre-window state baseline per container
for sparse state history on 2026-11-23, in addition to in-window changes. This
establishes starting context for unchanged containers without fabricating a
new change event at the window boundary. Shared observation gaps still interrupt
continuity; an old baseline is not proof of uninterrupted health. This is a
bounded exception for state context, not longer retention of raw metrics/logs
or all older transitions. Container removal, baseline cleanup and restart/
reconciliation behavior remain to be refined before implementation.
The owner reiterated future TimescaleDB support and possible Grafana output/
integration are deferred; no exporter, endpoint or additional backend is
authorized by this baseline decision.

The owner further specified a distinct grey timeline area for Docker
disconnections, following the supplied reference presentation. This area
represents unavailable Docker observation, not proof that the container was
offline/stopped. Use a readable label or equivalent accessible description in
addition to grey styling. Exact reference geometry and synchronization with
other charts remain to be aligned; this particular answer did not approve
baseline retention (selected separately above) or the full reconciliation algorithm.

The owner raised possible other change-based container information, such as
update status, without approving an update checker or additional history source.
Image changes, exit details and update-availability history remain candidates,
not approved integrations. A sparse history must not manufacture change times
for changes first discovered during reconciliation.

The initial observability view defaults to the last hour, with a timeline whose
selected time is reflected across the charts, inspired by the owner's reference
view. The owner wants event markers on the timeline and an event list for
context. The owner also wants historical logs alongside relevant usage and other
context at the selected time, so an incident can be investigated in one view.
On 2026-11-23 the owner requested implementing container-log collection using
the same local observability SQLite database with one-hour retention; optional
TimescaleDB support is deferred for longer log and metric history. The owner
also requested an aggregated dashboard log view over that history. This is
approval of the bounded feature/backend/retention direction, not evidence that
logs are already collected. Later decisions settle the initial Docker source
and explicit preset-based enablement. Source compatibility, defaults/migration,
access details, synchronization, shared-budget pressure behavior and unavailable
states still require refinement or verification.

On 2026-11-25 the owner reconsidered one hour as a default for most data, while
retaining it as sensible for raw metrics, and requested revisiting the other
retention choices. The owner then selected up to 24 hours for container logs,
subject to the existing log-storage budget and earlier pressure eviction,
superseding the previous one-hour log window. Retained logs should be
retrievable across that window; the default chart view can remain the last hour.
The owner also selected up to 24 hours for container state-change and event
history, superseding their previous one-hour window. Preserve the separately
selected latest pre-window state baseline; it is context, not proof of
uninterrupted state. Raw metrics remain at one hour. Shared system-event
retention and the presentation of longer ranges remain separate decisions.

The current implementation still expires state/event history after one hour,
limits individual state-history queries to one hour, and enforces one-hour
log limits. These amended retention directions are not implemented or verified;
their approval alone does not authorize runtime changes.

On 2026-11-24 the owner amended the earlier same-history-database direction
by selecting three SQLite databases: `app.db` for durable application state,
authentication, sessions, settings and project metadata; `metrics.db` for stats
and observed state/event history; and `logs.db` for container logs, with its own
storage target and maintenance. A separate settings/system database was not
selected. This separates the two history files, not their host disk or the
application process. At that decision, one-hour history, single-copy event
ownership and explicit log enablement remained unchanged; the log and
container state/event windows were later amended above. At that point the log
foundation still resided in `metrics.db`; the selected layout is not implemented
or migration-verified.
Layout approval alone does not settle default amounts, per-database file/index/WAL
accounting, cross-store expiry/recovery, migration or eviction policy.

On 2026-11-25 the owner amended that layout: metric samples and container
state/event history should use separate SQLite databases with independently
configurable targets. Logs and durable application state remain separate.
The targets isolate accounting, not the physical disk; disk-full can affect
multiple stores. Existing-settings mapping, filenames and cross-store recovery
remain undecided.
The owner permits dropping existing prototype observability history during
the transition rather than requiring history migration; this does not approve
discarding accounts, settings or other durable application state. The split
and transition are not implemented or verified, and this decision alone does
not authorize runtime changes.

Earlier, the owner approved read-only Docker container stdout/stderr as the initial
source and authorized beginning implementation. Preserve the original message
alongside Docker timestamp, receipt timestamp, immutable container ID and stream;
decode transport framing rather than storing raw Docker wire frames. Structured
application fields may later be parsed without replacing the original message;
non-JSON output and parse failures must not be discarded, and stderr alone must
not be interpreted as error severity. Oversized records need explicit limits
and truncation reporting. Do not read arbitrary host/container log files or
change logging drivers. Driver/cache availability, rotation and disconnects
prevent a guarantee of complete history.

Application output can contain sensitive data. The earlier recommendation for
an additional default-off "Collect container logs" checkbox was not approved.
On 2026-11-23 the owner instead requested log settings inside the Metrics
category (subsequently refined to Containers > Observability), with separate
Docker stats and Container logs controls using five
discrete positions: Off, Low, Medium, High and Custom. Off represents disabled
collection for that source, not merely hiding its view. Each source's selector
and expanded settings must remain contained together in its own card/panel;
exact card styling, dimensions and disclosure behavior are not yet selected.
This approves the category, per-source profile-control direction and containment,
not concrete log preset values at that stage, default/migration behavior or
production capture. Later decisions below select log scope and delivery.
The existing Docker stats sampling targets remain unchanged by this presentation
decision.

On 2026-11-23 the owner selected option A for the overarching
Off/Low/Medium/High/Custom Metrics selector: it is a category-wide preset,
not an independent effective-profile gate. Selecting Low, Medium or High sets
both Docker stats and Container logs to that preset, including a previously
Off source. In the reviewed scenario, Docker stats High plus Container logs Off
becomes Low for both when overall Low is saved, enabling log capture. Overall
Off sets both sources Off. Individual source changes afterward make the overall
selection Custom. Preset effects, particularly enabling logs, must be clearly
visible before Save; selecting a control does not itself apply collection changes.
This approval replaces the tentative overall-selector proposal and permits
explicit category-wide log enablement on Save, not automatic enablement through
migration or merely because existing numeric metrics were enabled.
At that stage, new log defaults and the effects of Off on retained history and
other observed state/event collection remained separate lifecycle decisions.

On 2026-11-23 the owner approved the new-install/upgrade policy under LIVE-003:
new installations start with Container stats, Container state & events and
Container logs all Off until explicitly configured. Upgrades preserve existing
stats settings, existing state/event capture enablement and the storage budget;
logs remain Off until explicitly enabled and saved. Existing state/event capture
currently follows the legacy metrics enablement, so splitting controls must
preserve that effective enablement rather than silently adding or removing it.
Mixed source settings are represented as overall Custom, not coerced into a
preset that enables logs. An explicit overall non-Off preset saved later can
still enable logs as approved above. This settles the default/migration policy,
not child preference seed values, state/event preset mappings, Custom delivery,
storage pressure or disable/history-retention effects. Migration and runtime
enforcement are not yet implemented or verified.

The owner further refined the Settings interaction on 2026-11-23: reuse the
same discrete slider/selector presentation for individual settings, with
setting-specific labels and only meaningful choices. Off and Medium may be
omitted where inappropriate; scope uses named choices such as Activated stacks
and All containers rather than misleading intensity labels. Parent enablement
controls dependent-setting visibility. The owner selected preserving child
preferences when a parent is Off: disabling stops that source without erasing
its saved settings, and returning to Custom restores them. Selecting an explicit
Low/Medium/High preset applies its values instead. This settings decision does
not approve deletion of retained history.

Storage uses the same selector pattern with sensible preset amounts and Custom;
Custom reveals the existing exact amount/unit input, extracted as a reusable
component. Concrete preset byte amounts still need measurement/selection and
do not become approved defaults through this UI decision. Preserve existing
decimal-unit validation and exact-byte persistence. The selector and size-input
patterns should be reusable across suitable future settings, but not forced onto
every setting. This is approval of a consistent interaction pattern, not
authorization for new future features, exact widgets or speculative components.
Each selector must display what its chosen preset actually configures, including
concrete values or scope, rather than only an intensity label. The owner selected
the visible-values presentation: enabled value settings keep their value control
visible and noneditable under presets, making that same control editable under
Custom. Prefer read-only controls where supported so values remain focusable and
copyable; controls without read-only support use a readable summary. Named scope
choices use an explanation rather than a redundant value field. Off collapses
dependent controls and shows "Not collecting" for a disabled collection source.
Expanding a card alone does not change saved settings. The owner selected
"unlock-current" when moving from an explicit preset to Custom: Custom starts
from the values currently displayed by that preset, not a separately remembered
earlier custom configuration. Explicit preset selection replaces earlier custom
values; Off alone still preserves preferences as approved above. Upward
Custom propagation through source/category presets is now approved:
changing one leaf setting marks its source and category Custom
without changing sibling values; selecting an explicit category preset reapplies
that preset to the collection sources, including the subsequently approved
state/events source; its concrete mappings remain open.

The owner clarified that parent presets need not select an identically named
position in every child: some children have only Low/High or lack Off. Each
parent preset therefore needs an explicit setting-specific value/choice mapping,
not a generic label copy or an invented Medium/Off position. Exact mappings
remain to be selected. Overall Off disables collection while preserving the
last child settings, including settings with no Off position. Moving directly
from overall Off to Custom restores those settings; it does not replace them
with defaults or fabricate disabled values in leaf controls. This extends the
approved Off-preservation rule to the category level, not the separate
explicit-preset-to-Custom behavior.

The owner approved the log scope mapping on 2026-11-23: Low and Medium select
containers associated with activated stacks; High selects all containers.
Custom offers Activated stacks and All containers as explicit scope choices.
Within either scope, include stopped containers when Docker still exposes
readable log backlog. This differs intentionally from running-container stats
sampling and does not imply complete or available historical logs. Off disables
the source while retaining its scope choice; scope itself has no Off position.
The existing resolved-project-name/activation association boundary applies,
without claiming filesystem ownership or authorizing Compose operations.
The owner selected live streaming for High logs rather than one-second polling:
use the read-only Docker logs endpoint with follow enabled to retrieve available
backlog and then stream stdout/stderr. Do not use interactive attach or expose
stdin. High retains its all-container scope, including finite available backlog
for stopped containers; a completed stopped-container read is not a continuously
connected live source. Streams require cancellation, bounded buffering/writes
and explicit disconnect/reconnect reporting, without promising complete replay.
The owner prefers streaming over polling for High where applicable; this does
not silently change the existing stats collector or approve other streaming
integrations. The owner selected periodic backlog fetching for Low every
60 seconds and Medium every 30 seconds. These intervals are scheduling targets,
not log timestamp resolution or a guarantee of timely/complete ingestion.
Original Docker timestamps are preserved; reads between rotation or removal
can miss output. Collection must not silently sample log messages merely
because it fetches less frequently. Custom transport choices and other preset
budgets/lifecycle policies remain undecided.

The existing storage-pressure owner evicts
metric samples only, so production capture requires an explicit shared-budget policy
rather than pretending that sample eviction already bounds log storage.

On 2026-11-24 the owner selected separate budgets for metric samples and logs
(option C), adding that sensible default sizes were uncertain. This approves
the source-budget separation direction, not default amounts or a complete
pressure implementation. Existing event/state retention and pause/retry
safeguards remain unchanged within this decision's boundary. Storage-preset mappings,
per-database/index/WAL accounting, source-specific eviction and shared physical
pressure behavior still require refinement and runtime verification.

The earlier proposal was bounded eviction of the oldest sample/log records
together by observation time, with separate shortened-history reporting. It
was not approved and was not selected in this decision; logs-first eviction
was not selected either. No early log eviction, new budgets or changed
sample-eviction ordering is implemented by recording the answer.

The owner subsequently selected starting targets of **128 MB for `metrics.db`
and 256 MB for `logs.db`**, using decimal units: **128,000,000 bytes and
256,000,000 bytes**. These are independent initial storage preferences, not
reserved disk space or amounts automatically changed by collection
Low/Medium/High. New installations still start all sources Off, and existing
configured amounts are not overwritten on upgrade. The answer does not assign
named storage presets or settle accounting, eviction, migration or the other
source preference seeds. No one-hour guarantee is implied: the sample-only
benchmark and variable log-volume limitations were explained before selection.
The later state/event database split does not yet select how the existing
metrics/state target maps to the two new targets.

The owner next selected **rolling history within each history database** under
pressure. Remove oldest eligible records in bounded batches before their
normal expiry when needed: samples in `metrics.db`, logs in `logs.db`. At
the time both used one-hour windows; the log window was later amended above.
That decision did not authorize early pressure eviction of state/event history,
cross-database eviction or budget borrowing. Report shortened sample and log
history separately. Logs reaching their own budget must not pause otherwise
healthy metrics; shared host disk-full errors can still affect multiple stores.

On 2026-11-25 the owner amended the state/event pressure rule for the separate
store: remove oldest state changes and events early when necessary, and warn
that history was shortened. Preserve the separate pre-window state-baseline
rule without presenting missing history as continuous observation. If space
cannot be recovered, pause the affected history writes and report the problem;
other stores remain independent except for shared failures such as disk-full.
The owner wants storage defaults sized to make early eviction uncommon in
normal use. Representative workloads and sizing measurements remain open;
the 24-hour window is not a guaranteed minimum. The owner selected a
provisional **64 MB (64,000,000 bytes)** state/event target for new
installations, alongside the existing 128 MB metrics and 256 MB log starting
targets. These are configurable targets, not reserved space or hard quotas.
The new target requires realistic workload validation; no automatic change to
existing configured settings is approved. This amended behavior and the
separate target are not implemented or verified.

Reuse existing SQLite safeguards independently: account for each database's
DB/WAL/SHM footprint and reusable pages, and pause affected history writes when
maintenance cannot verify room. Do not automatically shrink database files.
Retention, checkpoints and retry maintenance can recover usable space, but
recovery is not guaranteed and may require an operator to increase the target.
This approves rolling eviction and source-local safeguards, not a hard disk
quota, complete replay, Custom delivery/flush or detailed migration/recovery.

The owner selected **hide retained history while its source is Off, without
erasing it**. This applies to a source Off selection and to sources disabled
by overall Off. Stop the corresponding collection and hide its history;
reenabling can show whatever remains eligible under normal retention.
Off is not a clear-history action and does not override the preserved-preference
rule, source-specific age eligibility or the separate state-baseline exception.
This keeps the existing disabled-stats presentation rather than selecting the
offered visible-history alternative. Background cleanup while all sources are
Off, state-baseline cleanup lifetime and in-flight buffer handling were not
settled by this visibility decision.

A possible dedicated logs navigation view with stack, container and network
filters is a follow-up idea, not an approved complete feature set. Network
filtering needs evidence and time-bound association rules; current inventory
does not establish historical network membership.
Chart rendering may reduce displayed points independently of retained raw
resolution. Longer ranges and custom timeframes are future advanced options;
their retention, zoom resolution and display behavior remain to be designed.
Use a reusable preset-selection and customization UI structure suitable for
other feature settings, rather than duplicating an observability-specific
pattern. Future features' actual options and behavior require their own decisions.

The owner selected SQLite for the initial one-hour metrics implementation,
separate from application state, after the tstorage failure probe. The later
two-resolution 24-hour SQLite direction was superseded above. A future optional
TimescaleDB backend is a possibility, not an implemented feature or an approval
of its retention limits. The owner suggested up to a year as a possible future
goal; its scope, sizing and backend differences remain undecided. Netdata-style
historical retention and a UniFi-inspired display are design goals, not
approval of additional retention, aggregation, disk limits or visual
implementation. The owner wants the storage budget managed toward approximately
90% usage, reserving roughly
10% as working headroom. For later tiered retention, downsampling should happen
before eligible raw data is removed; configurations known to prevent that
should be rejected. This is a
target rather than a guarantee against storage exhaustion. For the initial
single-resolution version, if the metrics store reaches its limit before normal
expiry, remove the oldest metrics early and clearly warn that history was
shortened. If space cannot be recovered, pause metric writes, clearly report the
problem and retry when space is available; the rest of the app remains usable.
Exact accounting and compatibility validation remain open.
A reusable column
customizer is also requested for inventory views. These directions do not
authorize Compose mutations or imply that unavailable metrics are zero.

**Approval:** Owner selected the opt-in collection boundary, initial preset
sampling targets, first collection scope and the above product and storage
directions on 2026-11-22, then superseded the 24-hour SQLite tier direction
on 2026-11-25. Other metrics, collection edge cases, remaining preset behavior,
downsampling details, resource budgets,
recovery and other presentation details remain unresolved outside the bounded
Settings/chart refinement below. The storage dependency's fitness and
operational characteristics still need evaluation.

On 2026-11-23 the owner approved a bounded Settings and dashboard presentation
refinement: settings-category navigation is distinct from the main application
navigation; Low, Medium and High hide Custom-only scope and interval controls,
while Custom reveals them; and the storage target remains available with B, KB,
MB and GB input units. These units use decimal multiples (1 KB = 1,000 bytes)
and persist as an exact whole-byte limit. The unit selector is embedded at the
right end of the storage input and defaults to MB for initial setup. For charts
with many series, retain all series and keep the chart layout bounded, with
individually switchable series. These presentation and input-format decisions
do not change collection, retention or storage-pressure behavior.

**Enforcement:** The reusable column customizer is implemented for the Projects
and Containers inventory views; preferences are browser-local and the
identifying column remains visible. An authenticated Settings page persists
Low, Medium, High and Custom preferences, an explicit storage target and a
default-off collection opt-in. Settings presents category navigation separately
from the content panel; scope and interval controls are visible only for Custom,
while the editable storage target accepts exact decimal B/KB/MB/GB values.
The dashboard's series selector is collapsed and bounded, preserves access to
all lines, and allows individual lines to be hidden without changing chart
geometry. The application collector opens the separate
SQLite store and contacts Docker only while opted in. It samples selected
containers read-only, persists discrete state and metric records, and captures
observed lifecycle/health events. Activated scope uses resolved Compose project
names and Docker project labels; leaving scope drops baselines and keeps history.
The single-process event stream reconnects after disconnects, event fingerprints
make identical replays idempotent and expire with their one-hour event records,
and rate fields remain unavailable unless event-stream continuity and container
identity are stable. Missing observations are not inferred as zero; the approved
inference from a specific known state (such as stopped) remains unimplemented
pending its metric and time-boundary rules.

The collector is connected to app startup/shutdown and reports its enabled,
cycle, event-stream and failure status on the authenticated Settings page.
Maintenance expires the one-hour window and retries storage recovery while the
rest of the app remains available. Cumulative early sample evictions are shown
as a shortened-history warning with timestamp bounds that are explicitly not a
continuous-gap claim. Durable pending-write markers are reconciled from their
atomic committed bit without replaying the interrupted batch. While collection
is disabled, the default-off collector does not reopen the metrics database;
after a process restart, stored eviction history is therefore not rediscovered
until collection is enabled again.
Collection targets are not schedule guarantees. The initial overview dashboard
read the opted-in SQLite history and plotted per-container CPU, raw memory usage,
and network receive/transmit rates, selecting the latest recorded sample in each
30-second bucket. On 2026-11-23 the owner requested an overview focused on
aggregate and system metrics rather than per-container lines; detailed
per-container charts remain in Observability. This changes presentation only:
collection, stored samples and the one-hour range remain unchanged.

For this bounded UI slice, aggregate charts sum values from the collected
container series for each display bucket, and show a gap if any returned
container series lacks a value for that metric in the bucket. They do not infer
zeroes or alter retained samples. CPU totals may exceed 100%; raw memory sums
describe Docker container usage, not host RAM. The chart selects the latest
recorded sample per container in each 30-second bucket, so a displayed total is
not a simultaneous host measurement. True host CPU, memory, storage and network
measurements require a separate host data source and remain unimplemented; do
not present container aggregates as host metrics or assume additional mounts or
privileges. These charts cover the last hour and report when collection is
disabled, starting, paused or has no observations.
The authenticated Containers observability view presents one selected container's
one-hour metric charts with a vertical timeline slider, observed lifecycle
markers and a newest-first list bounded to 200 events for that container.
The filter sidebar remains separate from a slimmer container-name sidebar.
The name list combines an on-demand read-only Docker snapshot with retained
event/state/sample identities and defaults to its first filtered entry in name
order. Historical-only identities use IDs and unknown association/state rather
than inventing current metadata. An explicit unknown or filtered-out identity
is unavailable, never a fallback to all containers.
Slider, marker, list, chart-click and
chart-keyboard selection share the `observability:timechange` event and keep
the timeline and chart cursors synchronized. Opening, filtering or selecting
in this view requests one read-only snapshot for names and filter values; chart
and event data still come from stored history, without enabling collection.
The owner's 2026-12-02 [live-history delivery decision](#approved-live-history-delivery-2026-12-02)
amends the synchronous loading dependency: fresh metadata is delivered
asynchronously while available stored history need not wait for Docker.
It also adds explicit live following and historical-view pause/resume; earlier
static-view enforcement descriptions remain historical implementation evidence,
not verification of that new subset.
Event history may be incomplete; the view labels
observed events rather than asserting a complete lifecycle record. A bounded
event list is explicitly marked when older events are omitted. No persisted
per-container gap ledger, hard filesystem quota or measured preset
sizing/throughput is implemented. Historical logs and TimescaleDB remain
unimplemented in the collector and web views. A bounded Docker API reader and
SQLite log-persistence foundation are implemented separately: original message
bytes and timestamp/stream/truncation metadata survive reopening; selected and
aggregate queries are newest-first, limited and explicitly signal omitted rows;
log-only identities join the existing history inventory. Shared maintenance
expires logs atomically with samples/events/states using the same cutoff.
The foundation does not enable log capture, add a background collector, choose
replay deduplication, extend managed pressure eviction or provide log tabs.
Source decoding preserves individual non-TTY Docker frame records, including
multiline and non-newline-terminated output. TTY output is a merged, line-oriented
stream; individual source-record boundaries and stdout/stderr separation cannot
be reconstructed reliably for non-newline-terminated TTY output.
The implementation bounds stored messages to 64 KiB, Docker frames to 1 MiB,
insert batches to 128 records and query results to 1,000 records plus a 1 MiB
message-byte budget over at most an hour. These are implementation resource
guards, not measured owner-approved throughput targets. Truncation is metadata,
oversized/malformed frames are
explicit source errors, and following EOF reports lost continuity. Plain store
writes require managed-store integration before production collection, including
durable pending-write handling and the still-unresolved shared pressure policy.
Platform behavior,
live-Docker recovery and physical disk-full behavior remain unverified. A
test-only Docker/tstorage feasibility spike is recorded in
[verification](../verification.md#docker-metrics-storage-proof-of-concept); it
does not implement these behaviors.

### LIVE-004: Shared Resource Details Drawer

Provide a right-hand details drawer for a selected stack or container as the
resource-specific home for details, settings and approved actions. On desktop
it overlays the current screen content rather than resizing or displacing that
content. Follow the supplied UniFi references approximately for placement,
proportions and design vocabulary; their device/network fields and capabilities
are not standalone feature requirements or assets to ship.

**Approval:** Owner-requested presentation direction on 2026-11-24, followed by
explicit authorization to implement the reusable base and relevant read-only
stack/container information, refining as implementation proceeds. A final visual
alignment pass may follow. Overview and read-only Configuration, an interactive
desktop background and a full-width narrow-screen dialog are implementation
defaults for this bounded slice, not separately approved permanent policies.
Action placement, editable settings and unsaved-edit handling remain to refine.
**Owner decision, 2026-11-24:** Future manual quick actions must open a
confirmation popup/modal before execution. The owner's suggestion that all
actions should require confirmation is tentative, not an adopted universal
policy; other entry points, action types and unattended CI remain to refine.
This decision does not authorize implementing actions or changing the existing
permission-only Activate control.
**Owner decision, 2026-11-24:** Make applicable stack and container actions
accessible from both their inventory tables and their details drawers, including
keyboard and touch access. The same action uses the same permissions,
confirmation and job regardless of entry point. Exact action availability,
buttons versus menus, and dashboard access remain undecided.
**Owner decision, 2026-11-25:** The container drawer should show its associated
stack and allow opening that stack's details drawer from the association.
Only link to a stack when the association can be resolved; a Compose label
alone is not proof of a unique managed stack. Exact ambiguous or unavailable
association presentation remains to refine.
**Owner decision, 2026-11-25:** Show a prominent warning on an activated stack
when another known managed folder resolves to the same Compose project name on
the same engine, even if the other folder is inactive. Explain that actions
may affect the shared project. Inactive entries do not require this action
warning; unknown external projects are not guaranteed to be detected.
During implementation the owner explicitly requested removing stack-row
expansion: stacks and containers use the same list component, and the drawer
is the single resource-details surface. The existing permission-only Activate
control moves into stack details with its eligibility and POST/CSRF checks
unchanged; it is not a new lifecycle action.
This does not authorize management
operations, arbitrary configuration editing or new telemetry. Tags/groups are
requested future organization capability, explicitly deferrable from this slice.

**Source provenance:** Seven owner-provided reference images, preserved unchanged
and privately; see the [source register](../planning/sources.md).

**Enforcement:** The bounded base/read-only information slice is implemented on
`feat/resource-details-drawer`, based on `969437b`; the unrelated owner workspace
edit is excluded. Authenticated inventory selection matches a saved project path
or an exact current container ID before filtering; an arbitrary path is never
resolved as a new project. Go owns the escaped model/partial; a small JS module
owns tabs, responsive dialog mode, request replacement/abort and focus restoration.
Stack/container tables share the list component. The existing permission-only
activation POST retains its backend rules.

**Verification:** Linux web/runtime race suites, targeted desktop Chromium,
WebKit and mobile/touch browser cases, Firefox cases with the disclosed local
90-second startup budget, and the authenticated no-JS/desktop/mobile activation
flow passed. Full-gate results and remaining platform qualifications are recorded
in the [verification record](../verification.md#resource-details-drawer-live-004).
This is not whole-LIVE approval or fulfillment.

### LIVE-005: On-Demand Container Logs With Collection Off

When background container-log collection is Off, opening a container's Logs
section may start a read-only, on-demand live log view while that section is
open. It must not enable background collection or save the viewed messages to
history. Closing the view ends its stream, not the container. This is separate
from operation output such as Up progress.

The logs view presents the original application log messages in a readable
box, rather than mixing operational activity into the log text. Report
meaningful stream disconnects and unavailability rather than implying stale
output is live; their activity presentation is described in LIVE-006.

**Approval:** On 2026-11-24 the owner selected on-demand viewing independent
of background collection, and requested a clean log view. Exact layout,
backlog, filtering and retention when collection is On remain separate
decisions. LIVE-007 subsequently records the stack aggregation direction.

**Enforcement:** Not implemented or verified for the resource drawer.

### LIVE-006: Separate Operational Activity

Provide a separate activity section for operational events, including
meaningful log-stream disconnections and manager operations such as Up, rather
than inserting them as application log lines. Operation state must reflect the
job's actual status; a viewer disconnect is not proof of operation completion.

**Approval:** On 2026-11-24 the owner requested a separate activity section
for disconnects and operations, while keeping logs a raw log view. Exact
placement, scope, retention, event linking, deduplication and outcome details
remain open. This direction does not authorize an executor or imply durable
activity history.

**Enforcement:** The separate activity section is not implemented or verified.

### LIVE-007: Stack Logs Follow Compose Logs

The stack's live Logs section must follow native Compose logs behavior for the
selected project, including Compose's service/container attribution, rather
than inventing a different stack aggregation. Follow the output while viewing;
LIVE-005's on-demand versus background-history distinction applies. Project
selection must use the accepted project context, not treat a project name as a
service argument.

**Approval:** On 2026-11-24 the owner selected native `docker compose logs`
behavior for stack-level logs. Exact backlog, filtering controls, display
styling, unavailable states and supported Compose implementations remain to
be reviewed; no exact command invocation or backend mechanism is mandated.

**Enforcement:** Not implemented or verified. Compare the selected project's
actual output and follow behavior with native Compose before claiming parity.

### LIVE-008: Future Cross-Stack Live Logs Page

The owner wants a later logs page providing live logs across stacks with easy
filtering and search. This is future product direction, not authorization for
the current slice or a decision about history, indexing, collection defaults,
access, resource bounds or exact layout.

**Approval:** Owner-requested future capability on 2026-11-24.

**Enforcement:** Not implemented or verified.

### LIVE-009: Last Command Output In Resource Details

Provide a way to find and open retained output for the latest applicable
manager command from the selected stack or container details drawer. Opening
the output observes the existing command's retained output rather than
dispatching it again; do not automatically reopen the viewer after an
application restart. OPS-005 owns
the output's retention, bounds and completed-job restart behavior, including
identification when the completed-job history cap removes its job record.

Do not show stack-wide command output in the container drawer. Instead, use
LIVE-004's associated-stack navigation to open the stack drawer and view that
command's output there.

**Approval:** On 2026-11-25 the owner requested on-demand access to the last
command's output from stack and container details, including after app restart
within the retention window, then selected stack-drawer navigation rather
than displaying stack-wide output in the container drawer. On 2026-12-08 the
owner approved an authorization boundary that follows current signed-in access
to registered projects, behind one replaceable project-access check. Defer a
general RBAC system until its permissions model is separately designed; the
current application has no per-project access distinctions. The owner also
selected the exact manager-visible registered folder path as the stack-to-job
association; Docker host bind-source paths are not used for this lookup. From
a container drawer, resolve its Compose project association to exactly one
registered stack and link to that stack's details. If the association is
ambiguous, do not link or combine output from same-name folders. Expired and
unavailable output remain explicit states; exact layout and broader history
navigation remain to refine.

**Enforcement:** The stack's Updates tab loads the latest retained output from
the authenticated endpoint after confirming that the exact project path is
still registered. It shows current job state when retained job metadata exists
and latest per-resource progress while capture is running or finalizing. The
container drawer does not display stack-wide output and links only when its
Compose project resolves to one registered stack. Production scheduler/output
startup is wired when Docker is configured; public action submission controls
remain absent.

**Verification:** See the [production action output viewer record](../verification.md#production-action-output-viewer-2026-12-08).

### LIVE-010: Read-Only Resolved Configuration Diff On Reconfirmation

When OPS-017 detects a resolved configuration change during action
confirmation, explain that the configuration changed and show a read-only
comparison of the snapshot being confirmed with the newly resolved snapshot.
Offer Confirm updated configuration or Cancel. If configuration changes again,
repeat the comparison and confirmation flow; viewing the diff does not admit
or execute the action.

Compare resolved configuration rather than source-file text so effective
interpolation and override changes are visible without comment-only noise. The
signed-in administrator may see sensitive values in the comparison. Do not log
configuration values, and send the comparison with a no-store cache policy.

Bring read-only diff viewing into the initial action slice, not a full editor.
Ace/ace-diff is the selected presentation direction, subject to dependency
review. This does not authorize editing resolved output, adding a source editor
or implementing the proposed Apply configuration workflow. Exact layout,
desktop/mobile interaction, accessibility and safe diff generation remain to
verify.

**Approval:** On 2026-11-26 the owner approved read-only resolved-configuration
diff viewing during repeated confirmation, with server-side sensitive-value
redaction and the full editor kept separate. Ace/ace-diff was recommended
subject to dependency review. On 2026-12-08 the owner superseded the diff's
server-side redaction requirement: show full values to the signed-in
administrator, while avoiding configuration logging and response caching. This
does not change action-output policy, snapshot retention or editor scope.
On 2026-12-09 the owner requested a larger comparison modal for the current PR,
with notifications deferred. Closing the comparison does not approve the action;
the stack drawer offers a way to reopen it while the preparation remains valid.

**Source provenance:** Direct standalone owner approval of the bounded
presentation recommendation; no source-plugin editor implementation is adopted.

**Enforcement:** The work-in-progress manual Update reconfirmation flow renders
a read-only diff in a modal and notifies the production scheduler after admission. The web
handler applies no-store to responses and request logging records route metadata
rather than configuration values. Synthetic Chromium coverage exercises diff
initialization under the production CSP; authenticated end-to-end, other
browsers, accessibility and live Docker remain unverified.
This does not implement a full editor or general Up/Down UI.

### LIVE-011: Numeric History Across Proven Container Replacements

**Approval:** Owner-requested on 2026-12-04; implementation authorized after
scheduler PR #32 merged. Verification remains separate.

Persist observed Docker engine identity and native Compose project, service and
replica metadata alongside numeric samples. A selected container may show the
retained numeric histories of replacements in the same engine/project/service/
replica slot. Keep immutable physical IDs and separate series at replacement
boundaries; preserve gaps and never derive counter deltas across physical IDs.
The aggregate all-container view continues to count physical observations.

Do not automatically link by name alone, across engines or replicas, or for
one-off/non-Compose containers. Missing identity evidence and overlapping or
ambiguous instances must remain separate. Existing ID-only history cannot be
retroactively linked without evidence. Metadata is subject to the existing
numeric-history storage and retention budget, not an unlimited identity archive.
Identity lookup failures must be explicit without preventing otherwise valid
numeric observations.

This authorizes database-backed numeric-history continuity, not label mutation,
container recreation, Compose-file rewrites, lifecycle execution or linking
state/event/log histories. Compose's project/service labels are normative;
replica and one-off labels are Docker Compose implementation evidence, not
additional Compose Specification guarantees.

**Enforcement:** The bounded numeric slice is implemented with focused race,
reopen, isolation, ambiguity, cleanup and identity-failure evidence. A bounded
live Docker collector-cycle check also exercised replacement; this does not
establish whole-contract fulfillment or production event-stream behavior. See
[verification](../verification.md#replacement-numeric-history-live-011-2026-12-04).

### LIVE-012: Categorized Settings Own Discovery Configuration And Scan

Use categorized Settings pages as the home for application configuration rather
than adding settings forms to unrelated dashboards. Move the existing discovery
root form and Scan for projects action together into Settings > Projects,
removing their dashboard copies. Preserve existing Containers/Observability
settings and shared Settings navigation rather than introducing a competing
configuration surface.

The dashboard may retain discovery/runtime summaries and navigation links; the
move does not relocate unrelated runtime actions or change their meaning.
Discovery links from the inventories should lead to the new Settings location.
Root saving and scanning retain their existing authentication, validation,
storage and permission-only behavior under PROJ. Opening Settings or saving a
root does not implicitly scan, activate projects or change containers.

UPD-020 owns the initial regular-check interval and its Settings home; new
feature configuration should extend this categorized surface. Exact further
category layouts and controls remain to design and verify across desktop,
compact, keyboard and touch interactions.

Automatic project discovery and Docker-environment project-root configuration
are requested future features but explicitly deferred from this move.
Environment variable naming, saved-root precedence and automatic-discovery
triggers remain undecided; current requested discovery under PROJ-006 is unchanged.

**Approval:** On 2026-12-04 the owner requested expanding Settings and moving
dashboard settings there. In the focused discovery-placement choice, the owner
selected Settings > Projects for Scan for projects as well as the discovery-root
form, rather than retaining Scan on the main Projects page, and explicitly
deferred automatic discovery and Docker-environment root support.

**Source provenance:** Direct standalone owner decision. No plugin Settings,
environment precedence or automatic-scanning implementation is adopted.

**Enforcement:** Implemented for this move: Settings > Projects hosts both
controls, dashboard and inventory links point there, and existing
Containers/Observability settings remain available. Focused authenticated Go
and browser tests cover saving, scanning, failure preservation, navigation and
responsive interaction; see [verification](../verification.md) for checks and
limits. This does not implement automatic discovery or update-check scheduling.

### LIVE-013: Activity Navigation Includes A Queue Tab

Make the sidebar Activity section available and provide a Queue tab as the
second tab of that page so users can view the shared queue across action types,
not just updates. Show waiting, running and recently completed jobs, with
filtering by action type such as Up, Down and Update, as well as status and
stack. Completed history remains
subject to OPS-012's retention and explicit availability limits. Show actual
job states rather than inferring completion from queue acceptance.

The owner subsequently selected Activity's main view as the notification log:
events that belong there should generate notifications. Dismissing a
notification clears it without removing its Activity history entry. Event
taxonomy remains to be refined. UPD-034 separately owns the approved
persistent Update-completion notification.

Keep Activity entries after notification dismissal for up to 30 days by
default, with an application-wide configurable retention duration and a limit
of 10,000 entries. The duration's bounds, whether the entry limit is
configurable, any additional byte limit, and behavior under pressure remain to
be refined. This does not shorten UPD-034's until-dismissed notification
protection or extend the separate job/result retention window.

While using the app, present a brief popup for a new notification and an unread
badge on Activity. Provide a small top-right unread-notification button
available throughout the authenticated app; it lets users view unread
notifications and open them from anywhere. Opening an unread notification
marks it read, while retaining its Activity history entry. Exact visual design
and other read/dismissal interactions remain to refine.

For future routine background image checks, add Activity entries and
notifications for meaningful changes or failures, such as a newly available
update or a failed check, rather than every unchanged successful check. This
does not enable scheduled checks or settle repeat-notification frequency,
deduplication or other event categories.

This does not implement or authorize execution of action types that are not
otherwise supported. Permit users to cancel a waiting job from Queue without
stopping running work or undoing completed effects, after a confirmation.
Recheck that the job is still waiting when cancellation is applied; if it has
started, report that it was not canceled instead of implying it stopped.
Expose Pause and Resume controls for the shared queue under OPS-007: pausing
prevents new starts but lets running actions finish; resuming permits eligible
waiting work to start. Offer Move to top for waiting jobs under OPS-009,
without bypassing queue pause, the worker limit or earlier work on the same
stack. Expose Force stop for a running job under OPS-010, with confirmation,
a warning that partial changes may remain, and truthful stopping/uncertain
status. Defer Force start from the first Queue version; this does not remove
OPS-009's separately approved future direction. Other queue controls, further
filtering and the relationship with the rest of Activity remain to be refined.

**Approval:** On 2026-12-11 the owner requested a viewable queue and selected
Activity in the sidebar, with Queue as the page's second tab. The owner then
confirmed that the queue is shared across actions and requested the full queue
with action-type filtering, in response to a proposal to include waiting,
running and recently completed jobs.
The owner then described Activity's main view as the notification log and
requested notifications for events belonging there, and selected retaining
the history entry when its notification is dismissed. For routine background
checks the owner chose meaningful changes or failures over every completion.
The owner selected a brief popup and Activity unread badge, and requested a
top-right button for viewing and opening unread notifications from anywhere.
The owner selected marking an unread notification read when it is opened.
The owner selected a 30-day starting Activity-history window with a storage
limit and requested that the duration be configurable application-wide.
On 2026-12-14 the owner selected a 10,000-entry limit.
The owner also selected cancellation of waiting jobs from Queue with
confirmation, Pause and Resume controls for the shared queue, and Move to top
for waiting jobs. The owner selected the already-approved warned Force stop
direction for running jobs in the Queue view, and deferred Force start from
the first version. On 2026-12-14 the owner selected status and stack filters
in addition to action-type filtering.

**Source provenance:** Direct standalone owner decision; no plugin queue
implementation or history policy is adopted.

**Enforcement:** The authenticated Activity Queue view lists matching active
jobs and up to 100 recent outcomes, links to individual job details and exposes
action, status and stack-path filters in a secondary sidebar. Applying or
clearing filters and opening a job dynamically updates the main content without
replacing that sidebar. Queue Update progress is available when supported by
the retained job data. Notifications and Queue controls remain unimplemented.
Storage-backed and live-Docker verification remain outstanding.

### LIVE-014: Dynamic Signed-In Interactions And Navigation

Signed-in application actions and navigation must update the relevant content
dynamically without a full document reload. Preserve accurate state and provide
visible failure and recovery feedback rather than implying success. Browser
reloads explicitly requested by the user and navigation to login when a
session expires remain permitted. This requirement does not change action
permissions, effects, or confirmation policies. Back/Forward transitions that
change only the URL fragment within the same path and query preserve the current
workspace view and do not request the workspace again.

**Approval:** On 2026-12-14 the owner selected this app-wide scope, including
navigation, after reporting the full-page reload on stack activation. The owner
approved the browser-reload and expired-session login exceptions. LIVE-001's
JavaScript requirement for signed-in pages remains applicable.

**Persistent sidebar amendment (2026-12-15):** The owner requested that the
secondary navigation/filter sidebar remain visible across page navigation,
update its content dynamically with skeleton loading, and use one consistent
desktop width instead of a wider Overview panel. The owner permitted widening
the other panels or meeting between the existing sizes. The implementation uses
a shared 240px desktop width, including Settings, with stacked, scrollable panels
on compact screens. Observability retains its separate container-selection pane.
This does not change action effects, data refresh scope or backend collection.

**Enforcement:** Stack activation has a bounded dynamic response; its
SQLite-backed integration checks passed hosted CI run `49396985424` on
`5300980`. Activity's Queue filters and job selection also update dynamically.
The signed-in shell now retains its header, main rail and secondary sidebar
frame when navigating among Overview, Projects, Containers, Observability,
Activity and Settings. Incoming sidebar content uses skeletons; old main content
remains until the next shell arrives, followed by its independently loaded
content. Settings saves and requested discovery scans use dynamic responses
without changing their permission or scan policies. Navigation failure retains
the previous view with retry feedback; superseded requests cannot commit a
different page. Activity history retains main-only restoration and filter values.
Fragment-only history transitions update the committed URL without a workspace
fetch. Full-workspace responses also refresh the global read-only safety
warning; preserving the shell must not leave the pre-save warning displayed.
Browser evidence and remaining limits are recorded in
[verification](../verification.md#persistent-sidebar-navigation).
This bounded implementation does not prove all signed-in interactions compliant
or establish successful live Update downloads.

## Dependencies

- Depends on [AUTH-001 through AUTH-006](authentication.md) for user-bound local-session
  authentication through the shared app access boundary.
  SSE/session expiry and denied access remain unresolved, not separate auth
  policy owned by a metrics or transport handler.
  AUTH-005's required password-change gate also applies to protected streams.
- Depends on [RES](project-resolution.md) for accepted identity/inputs and
  [PROJ](project-membership.md) for membership/active state.
- Depends on [OPS-001/002/005/006/012](operation-coordination.md) for queued/executing
  coordination, manual-job viewer independence, bounded retained output and
  the reviewed unknown-outcome restart and historical-job directions. Broader
  outcome/unknown semantics still need adoption.
- Depends on [OPS-017](operation-coordination.md#ops-017-confirmed-resolved-configuration-snapshots)
  for LIVE-010's compared snapshots, repeated confirmation and accepted job
  configuration. LIVE owns diff presentation, not execution admission.
- Consumes [UPD-001](image-updates.md) for update-check evidence and UPD-020 for
  interval configuration in Settings; a check or prepared image is not an
  applied container update.
- Consumes [UPD-034](image-updates.md#upd-034-clear-manual-check-and-update-entry-points)
  for clear manual Update entry points and truthful status and outcome tracking.
- Consumes [ACT](stack-actions.md) for stack-action effects; presentation
  does not alter action scope or execution policy.
- Consumed by the [prototype plan](../planning/README.md#local-prototype-contract-triage).
  Desktop/mobile presentation does not grant authority to execute actions.

## Acceptance Cases

### Dynamic Signed-In Interactions (LIVE-014)

- Activating an eligible discovered stack updates its details and the relevant
  project inventory without a document navigation; activation remains
  permission-only under PROJ-003.
- Signed-in navigation and actions update their relevant content without a
  document reload, including keyboard and touch use. Failed or uncertain
  requests remain visible and do not claim success.
- Explicit browser reload and expired-session navigation to login remain possible.
- Navigation across the implemented signed-in pages preserves the document,
  main rail and secondary sidebar frame. Expanded desktop panels share a width;
  compact panels stack without horizontal overflow or overlapping the main view.
- Pending navigation shows sidebar skeletons with reduced-motion support.
  Failures clear loading and permit retry; back/forward and a newer destination
  cannot publish an older page or silently substitute another container.

### Centralized Settings (LIVE-012)

- Settings > Projects exposes both discovery-root editing and requested scans;
  the dashboard no longer contains either control, and inventory discovery
  links reach the Settings page.
- Existing saved roots, scan/activation rules and Containers/Observability
  preferences remain intact. Navigation or root saving does not trigger scans.
- The move does not introduce automatic discovery or Docker-environment root
  configuration; desktop/compact and keyboard/touch navigation remain usable.

### Resource Details Drawer (LIVE-004)

- Opening stack/container details on desktop overlays a right-hand drawer while
  the underlying content keeps its layout; it does not open a new layout column.
- Stack rows do not expand into a second details surface. Both resource
  inventories use the shared list component; keyboard-accessible name links
  open details, with whole-row selection as a pointer enhancement.
- When a future manual quick action is offered, choosing it opens a confirmation
  popup/modal; the action is not executed without confirmation. Quick actions
  are not implemented or verified in the current slice.
- Applicable stack/container actions are accessible from the corresponding
  inventory table and details drawer, including by touch and keyboard. Either
  entry point invokes the same action policy and job.
- A container with a resolvable managed-stack association provides a link
  from its details to that stack's details drawer. An ambiguous association
  does not link to an unverified stack.
- An activated stack warns when another known managed folder, including an
  inactive one, resolves to the same Compose project name on the same engine;
  the warning explains that actions may affect the shared project.
- Resource settings/actions must retain their owning permission and execution
  policies. Reference-only controls and deferred tags/groups are not presented
  as working capabilities merely to fill the drawer.

### On-Demand Logs And Activity (LIVE-005/006)

- With background log collection Off, opening a container Logs section can
  follow its live output without enabling collection or persisting that view.
  Closing it ends the stream without changing the container.
- Operational events such as a meaningful stream disconnect or Up operation
  appear as activity, not fabricated application log messages.
- A selected stack's live logs follow the corresponding native Compose project
  logs behavior, including service/container attribution (LIVE-007).
- A user can find and open the latest applicable command's retained output
  from stack or container details without rerunning it; the viewer does not
  automatically reopen after an app restart (LIVE-009).
- Stack-wide command output is accessed through stack details, not shown
  in the container drawer. The container's associated-stack link opens
  those stack details (LIVE-004/009).
- Container logs remain eligible for up to 24 hours and can be retrieved
  across that window, subject to the existing log-storage budget and earlier
  pressure eviction. This does not extend raw metric retention.
- Container state changes and events remain eligible for up to 24 hours,
  retaining the separate latest pre-window state baseline for context. Raw
  metrics retain their one-hour window. Under state/event storage pressure,
  remove oldest history when necessary, report shortening and avoid inventing
  continuity; pause and report affected writes if space cannot be recovered.
- SQLite numeric metrics history retains detailed samples for up to one hour,
  without a longer-term SQLite downsampling tier. Storage pressure may shorten
  history; longer metrics retention through TimescaleDB remains future work.
- Metrics and container state/events use separate SQLite databases and
  configurable storage targets. Their history may be reset in the prototype
  transition without resetting durable application state.

### Resolved Configuration Reconfirmation (LIVE-010)

- A changed resolved image reference is shown as an old/new difference before
  renewed confirmation; Cancel admits no job.
- A second change requires a fresh comparison and another confirmation rather
  than accepting the snapshot from the previous diff.
- A changed sensitive value remains hidden from browser responses but is
  indicated as changed and still requires renewed confirmation.
- The diff is read-only; it cannot edit resolved output or source files.

### Current Settings Design Summary

**Owner-guided final design pass, 2026-11-23:** the owner accepted the
resource-first organization direction after reviewing broader potential
settings, then supplied deeper references for a final contract pass.
The following consolidates settled decisions; screenshot-inspired proposals
and unresolved behavior are explicitly separate. It does not approve the whole
LIVE contract or authorize implementation of future settings.

#### Settled Navigation And Ownership Direction

- Use Settings > Containers > Observability for container collection settings.
  Resource categories can contain subpages; shared data/backend/retention
  configuration has one owner rather than duplicate editable copies per resource.
  Future stack/host observability may consume that owner without adding another
  container collector. Actual future categories/features remain candidates in
  the [product plan](../planning/README.md#settings-organization-candidates).
- Settings-category navigation is distinct from application navigation.
  Where useful, a category-specific panel provides subpage navigation separately
  from the selected page's controls. Do not populate unused future pages or
  force another panel onto every single-page category.
- Global settings configure manager defaults/collection policies; selected
  resources retain their own configuration/overrides where approved. This
  does not authorize replacing Compose-native configuration with manager rules.
- Container stats, Container state & events, and Container logs are independent
  history controls. Shared required inspect/event work remains enabled for
  correct stats even when state-history persistence is Off.
- On 2026-11-24 the owner selected state/event source choices Off,
  Activated stacks and All containers rather than artificial sampling-speed
  presets. Overall Low and Medium map this source to Activated stacks; High
  maps to All containers. Include stopped-container state context in either
  enabled scope, while numeric stats still sample running containers only.
  New installations keep this source Off with Activated stacks as its preserved
  starting scope. These are change-based records; reconnect/reconciliation and
  baseline cleanup remain separate decisions.

#### Settled Control Behavior

- An overall collection preset applies to the container-observability sources,
  not unrelated Containers settings. Explicit presets map actual child values;
  children need not have matching labels or all Off/Low/Medium/High choices.
- Source controls and their expanded leaf settings stay in contained cards.
  Reuse a discrete selector style with meaningful setting-specific labels,
  named scope choices, and a reusable exact amount/unit input for Custom storage.
- Enabled preset values remain visible and noneditable; Custom unlocks the
  currently displayed values. Named choices use explanatory text instead of
  redundant fields. Card disclosure alone never changes configuration.
- Off stops the corresponding collection, hides dependent controls and
  preserves their preferences; Off directly to Custom restores them. An
  explicit non-Off preset replaces previous custom values with its mapping.
- A leaf override marks its source and overall collection profile Custom,
  leaving siblings unchanged. Changes are staged until Save, with actual
  effects, especially newly enabled logs, visible before saving.
- New installations start all history sources Off. Upgrades preserve existing
  stats settings, state/event capture enablement and storage budget; logs stay
  Off until explicitly enabled and saved. Mixed sources show overall Custom,
  without automatically applying a preset during migration.
- Low logs uses activated-stack scope with 60-second backlog reads; Medium
  uses that scope with 30-second reads; High uses all-container scope and live
  following. Include readable stopped-container backlog. Original Docker
  timestamps are preserved; frequency is freshness, not message sampling.
- Existing stats targets remain Low 15s, Medium 5s, High 1s, with existing
  activated/all-running scope mappings. High streaming preference does not
  silently change the stats transport.

#### Settled Container History Presentation

- Selected-container Observability stays single-container: separate filters
  and name navigation, vertical timeline, stacked charts and bottom records.
- Container-specific lifecycle/health observations remain distinct from
  overall manager action/activity history. System records are stored once
  and projected into container timelines, not duplicated per container.
- Grey spans represent unavailable Docker observation; red striped/highlighted
  spans emphasize unhealthy periods. Grey uncertainty overrides red state
  assertions across a disconnect. Labels/descriptions supplement color.
- Track state changes rather than repeated identical events. Retain one latest
  pre-window state baseline for context; do not invent transition times across
  gaps or extend raw metric/log retention through that exception.
- Desktop alignment comes first. Preserve existing basic compact access;
  final mobile feature availability and layout remain deferred.

#### Approved Basic Layout And Optional Reference Patterns

The references show compact label/control rows, section headings and explanatory
text, collapsible table-summary cards, a distinct table selection/manage mode,
and persistent subpage cards containing titles/descriptions. Some subpages use
setup guidance or diagrams instead of a settings form.

On 2026-11-23 the owner approved the generic basic layout for most settings:
compact aligned label/control rows inside contained source cards, restrained
borders, bounded content widths and a contextual title/description subpage panel
where useful. The owner clarified that every screenshot is a tool to use when
appropriate, not something the product must force itself to use. Additional
tables, summary/manage modes, setup guidance and diagrams are optional reference
patterns for suitable future content, not required widgets or approved features.
This does not authorize pictured actions, copied assets or automatic saving.

The visual direction includes clear selected/focus states, bounded
content widths with deliberate unused space, and compact aligned value rows
inside source cards. Exact dimensions, disclosure defaults, the use of summary
cards, and table manage-mode behavior remain to be specified when applicable;
browser verification is still required. A cropped screenshot is not a
full-display size or scroll test.

#### Implementation Evidence: Current Presentation Only

On 2026-11-24, the explicitly requested alignment implemented and verified a
bounded presentation subset: Settings > Containers identifies the Observability
page; existing stats preferences stay in one card; preset scopes remain readable
and the interval control becomes editable in place under Custom. Go supplies
the displayed preset mappings and applies them before a storage override marks
the profile Custom. The selected-container timeline has a contained local-time
selection badge, readable ticks, a neutral rail, an end-of-window shortcut and
denser chart/record alignment. See the
[executed verification](../verification.md#observability-presentation-alignment).

This is not fulfillment of the full Settings/history design. The existing
metrics enable checkbox and preference editing while disabled remain unchanged;
three independent source controls, overall/storage presets, migration and
sparse state/gap spans are not implemented by this subset. Production logs
remain unconnected. No pending pressure, replay, flush or Off/history proposal
was adopted to bypass the gates below.

#### Remaining Implementation Gates

The 2026-11-24 [source/capture integration](../verification.md#independent-observability-sources-and-production-capture)
now implements the approved preset-only production transports, independent
source controls, transactional consent-preserving migration, Off/Custom
restoration, source-local managed `logs.db`, sparse state baselines and truthful
observation-gap overlays. This supersedes the earlier subset's implementation
limits, not the unresolved requirements below. Local full application,
documentation and security checks passed; simulated Docker streams do not
establish real driver continuity or physical disk-full recovery.

- Remaining advanced log/source child preferences.
- Custom log delivery design: the owner proposed an Off/Low/Medium/Live/Custom
  delivery selector, with Custom poll interval 0 meaning Live and a save interval
  shown only for Live. Terminology, save cadence, periodic flush behavior and
  validity limits remain proposals, not settled runtime policy.
- Named storage-preset mappings for the selected separate sample/log
  budgets. Selected DB/WAL/SHM accounting, source-local rolling eviction,
  pause/retry and shortened-history reporting have local regression evidence;
  physical disk-full and native-platform verification remain separate.
- Exactly-once replay, detailed in-flight stop/flush guarantees, destructive
  cross-store legacy-log migration and identity/baseline cleanup lifetime.
- Save/navigation handling of dirty forms, in-flight stop/flush behavior,
  dormant-store cleanup and final reference alignment.

### Approved Presentation Cases

- On 2026-11-23 the owner requested fixed navigation and side panels with
  independent content scrolling and internal sidebar scrolling. This alignment
  uses a viewport-height desktop shell above 900 CSS pixels; compact layouts
  retain natural page scrolling and existing disclosure controls. The breakpoint
  is an implementation choice, not an owner-approved exact widget dimension.
- Settings navigation is separate from the selected category's content and
  remains usable on desktop, narrow screens, keyboard and touch.
- The earlier hide-Custom-fields presentation is superseded for enabled value
  settings by visible noneditable preset values, editable under Custom.
  Editing one setting propagates Custom without resetting siblings.
- On 2026-11-23 the owner requested Docker stats and Container logs profile
  controls together (now Containers > Observability), each with
  Off/Low/Medium/High/Custom source positions.
  Expanded source settings stay contained with their own selector in a
  card/panel rather than spilling into another source's controls. The overall
  selector applies the owner-approved category-wide preset described above;
  concrete log scope/delivery values were selected separately. Defaults,
  migration, shared-budget and executed collection behavior are not established
  merely by approving this presentation.
- Storage targets accept B, KB, MB and GB, convert using decimal units to exact
  whole bytes, default to MB for initial setup, and reject invalid or
  overflowing amounts without saving. The unit selector appears within the
  right end of the input.
- Large chart legends stay bounded; every series remains discoverable and can
  be toggled individually without changing the plot's layout.
- The overview shows aggregate collected-container metrics rather than
  per-container metric lines; per-container charts remain in Observability.
  On 2026-11-23 the owner requested one main Overview chart with switchable
  CPU, memory and network views, following the supplied dashboard recording.
  Network keeps receive and transmit together. Switching changes presentation
  only, not collection, samples, selected-time synchronization or the hour range.
  Missing observations remain gaps, and container totals are not presented as
  host-level measurements. The wide dashboard is designed for the owner's
  1440p reference screenshots and remains usable without overflow at smaller
  desktop and mobile widths.
- The initial observability view shows the last hour; chart, slider, marker and
  event-list selections stay synchronized. Only recorded events appear, and the
  view does not imply Docker event history is complete.
- On 2026-11-23 the owner requested a UniFi-inspired single-container
  Observability workspace: selecting a container in the secondary sidebar opens
  only its detail/history view, the first available container is selected by
  default, the timeline is vertical, metric charts are stacked, and records sit
  underneath. There is no multi-container overlay or aggregate option on this
  page. This supersedes the earlier all-container Observability presentation,
  not aggregate Overview. The owner clarified that filters belong in the main
  sidebar and container
  names in a separate slimmer sidebar, and supplied an additional unscaled
  1080p desktop reference with Chrome occupying part of the screen. The
  implementation uses an on-demand read-only snapshot for names and filters,
  with retained-ID fallback for history absent from the snapshot. CPU, memory
  and network charts are stacked; RX/TX are two metrics of the same container,
  not an overlapping-container or aggregate view.
  The bottom section exposes observed lifecycle events and an explicitly
  unavailable container-log view. That presentation request did not authorize
  a new log collector; the subsequent one-hour SQLite collection direction is
  recorded above, with explicit enablement selected separately and remaining
  default/migration/collection policies still unresolved.
- The owner subsequently confirmed desktop-first delivery and deferred mobile
  alignment. Full desktop/mobile parity and 100% mobile feature coverage are
  not required. Basic controls and basic statistics should remain usable when
  implemented; advanced views may later be simplified, truncated or disabled.
  Exact mobile feature availability remains a later decision. This direction
  does not authorize implementing Up/Down effects or disabling existing views.
- On 2026-11-24 the owner clarified the supplied timeline references: the blue
  selected-time marker stays fixed while time ticks, observed events and state
  spans scroll beneath it. Nearby event badges group to avoid overlap and
  separate dynamically as zoom increases. Hover detail includes the recorded
  unavailable-observation interval, not an invented container-offline event.
  Wheel, pointer/touch and keyboard access must preserve chart synchronization.
  At that time, the reference's 24-hour label did not expand the approved
  one-hour retention, authorize network-management features or imply a new
  live-refresh transport. Later retention decisions are recorded above.
  Private image provenance is recorded in the [source register](../planning/sources.md).

### Proposed Cases Requiring Review And Eventual Execution-Based Checks

- External lifecycle changes reconcile dashboard status independently of metrics.
- Missing metrics do not mean stopped containers or completed operations.
- A quiet healthy connection is not failed merely because no state event occurred.
- Bootstrap/reconnect obtain an authoritative snapshot rather than assuming no
  events were missed. Reject stale/out-of-order updates across views.
- Multiple tabs do not cause duplicate complete collector sets; connection
  recovery, hidden views and subscription cleanup respect measured resource bounds.
- Desktop/mobile and keyboard/touch retain readable status, usable actions and
  recoverable connection feedback. No exact widget/layout is approved for the
  remaining live-state actions yet.
- The exact reduced mobile feature set remains undecided under the owner's
  desktop-first direction. Current bounded reflow preserves access until mobile
  alignment is authorized; no particular advanced view has been selected for
  removal.

## Decisions

- Owner prefers SSE and raised polling fallback, Docker stats/status streams and
  later UniFi-like historical tracing. Detailed implementation was explicitly
  uncertain; the alternatives below remain proposed.
- Proposed: shared Docker events for debounced invalidation plus authoritative
  list/inspect reconciliation, distinct from metrics sampling. Engine stats API
  streams are per container, not one all-container stats endpoint. A browser SSE
  feed can multiplex data without duplicating Docker work per viewer; collection
  limits and cadence still need measurement/approval.
- Proposed: fallback or low-rate reconciliation based on connection health and
  freshness, not absence of lifecycle events alone. Runtime status refresh is
  not project discovery; PROJ-006's on-demand discovery remains unchanged.
- History: distinguish operation records, runtime transitions and metric
  samples, with identities/timestamps/outcomes and redaction boundaries. Retention,
  downsampling, incident thresholds and idle collection remain unapproved. No
  operation-history backend or event-sourced core is mandated merely to preserve
  future options. LIVE-003 selects an opt-in metrics storage direction, not
  automatic collection for every configured Docker socket.

## Verification

The final Settings design pass on 2026-11-23 was documentation-only, based on
`a28b6f7` with the refinement uncommitted during validation. Contract structure,
public/opt-in documentation builds and local links, and whitespace checks passed.
Nine new private references were copied and byte-compared against originals.
No runtime/UI code changed; app/browser, live Docker, container, workflow and
security checks were not run for this pass. References and document checks do
not verify visual fulfillment or settle the remaining implementation gates.

The approved Settings/chart presentation refinement and the bounded
authenticated timeline implementation were exercised on Linux on 2026-11-23.
`make check QUIET=1`, `make docs && make check-docs`, and `make check-security`
passed. Browser checks cover chart selection, profile transitions, unit
conversion, keyboard/touch use, the no-JavaScript form fallback and
synchronization of the last-hour timeline, event markers/list and charts.
See the [verification record](../verification.md#metrics-settings-and-large-chart-usability)
and [timeline verification](../verification.md#authenticated-one-hour-observability-timeline)
for exact scope and remaining limits.

These checks do not establish the whole LIVE-003 contract. Live Docker
collection, physical disk-full recovery, platform-specific behavior, measured
resource costs, and historical logs remain unverified or unimplemented. See
the [source register](../planning/sources.md).

The 2026-12-01 reliability follow-up allows history queries between the managed
writer's SQLite transactions rather than waiting for its entire maintenance
and write-finalization sequence. Writes, pending markers, exclusive database
ownership, durability settings and pressure safeguards are unchanged.
Multi-query state history uses a read transaction to preserve a consistent
baseline/state/gap snapshot. This does not promise reads during an active
SQLite transaction or alter complete-bucket aggregate semantics. See the
[verification record](../verification.md#history-read-contention-correction).

The owner requested a multifaceted slow-disk correction after representative
disk testing showed that read interleaving alone still timed out. The follow-up
reduces chart payloads in SQLite to the latest observation per container/bucket,
removes the redundant checkpoint before expiry while retaining the checkpoint
needed for accounting, and batches followed log output by bounded count/bytes
with a one-second timer. Durability, exclusive ownership, cursor acknowledgement
after commit, pressure safeguards and complete-bucket aggregate gaps remain
unchanged. The timer is an implementation detail of the approved bounded live
stream, not a new Custom cadence setting or approval of unresolved stop/flush
guarantees. See the [slow-disk follow-up evidence](../verification.md#slow-disk-history-and-log-write-amplification).

The 2026-12-02 read-only-container follow-up addresses SQLite query workspace,
not another deadline: historical identity queries could require a nonexistent
temporary-file directory even while charts loaded. History connections now
keep SQL scratch work in memory and identity ordering sorts only distinct IDs.
Durable observations, WAL ownership, source gating and missing-value policies
are unchanged. See the [reproduced container failure and correction](../verification.md#read-only-container-history-query-workspace).

The aggregate Overview presentation slice was exercised on Linux on
2026-11-23. `make check QUIET=1` and `make docs && make check-docs` passed.
Regressions verify complete-bucket sums, gaps for incomplete aggregate buckets,
and per-container chart retention in Observability. Browser checks verify
aggregate-only Overview labels, explicit unavailability of host-level resource
metrics, and no horizontal overflow at 2560×1440 and desktop widths from 1440
through 620 pixels; the full browser suite includes mobile Chromium. These
checks do not add or verify a host telemetry source, live Docker collection,
physical disk-full recovery, platform-specific behavior or measured resource
costs.

The single-container Observability refinement is recorded separately in
[workspace verification](../verification.md#single-container-observability-workspace).
It replaces the all-container presentation with selected-container charts and
events, plus on-demand snapshot names and filtering. Historical logs and final
mobile feature scope remain unresolved; no whole-contract fulfillment is claimed.

The subsequent [Docker log API and SQLite foundation](../verification.md#docker-log-api-and-sqlite-foundation)
was exercised separately with mock HTTP/Unix-socket data, reopen/migration,
bounded-query and exact maintenance-cutoff checks. Application, documentation
and dependency security checks passed; final finite/follow input refinements
were rechecked with focused runtime/integration race tests. This does not
verify production log collection, consent, pressure/replay policy, log UI,
live Docker driver behavior or secure erasure of expired data.

The desktop shell's independent main/sidebar scrolling was exercised on Linux
on 2026-11-23. `make check QUIET=1`, `make docs && make check-docs`, and
`make check-security` passed with a persistent `/config` toolchain supplied
through `PATH`. The authenticated Chromium flow checks main and sidebar
scrolling, keyboard and wheel interaction, Settings navigation, and
collapse/reopen controls; compact-layout touch behavior is covered in that
flow. This does not verify native mobile browsers or approve future actions.
