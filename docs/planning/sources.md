# Planning Sources

**Inspected:** 2026-11-19. This is a bounded local staging/research record, not
an exhaustive inventory, fresh forum audit or source implementation review.

## Fixed Baselines

| Source | Revision / scope | Qualifications |
| --- | --- | --- |
| Product scaffold | `mstrhakr/go-template`, published `main`, `f281859b8c912ab7e251c7b2a6ddcaf6e663393b` | Fetched main; exported tracked files without Git history or ignored outputs. Kept MIT and htmx notices. Current local template branch was not used. |
| Compose Manager | Refreshed local HEAD `10e9179cbb0331fb956a0b60ba671e477a74638e`; original staging baseline `5ba0c341c7e985004c8ef3802f80793ecbfae509` | Refreshed 2026-11-19: worktree has unrelated planning/source-register/development/e2e changes. Read affected unchanged source contracts, runtime-plan passages and metrics-publisher boundaries; no sibling edits/tests or assumption of remote publication. Original clean staging evidence retains its original scope. |
| Docker Networks | Local `/code/docker.networks`, `main`, `d8d392f758250bdbfb181a196b283b14429f8a69` | Worktree clean; local main reported one commit behind origin/main. Used local checkout as supplied, not a claim to latest remote behavior. |
| Compose Specification | Local `/code/compose-spec`, `3a4a6995e4a971f6173dff9130cb3e38e6738651` | Clean worktree at the bounded 2026-11-19 reading of Compose files, include, build Git contexts and deploy purpose. Not a complete spec audit; network/volume chapters remain to inspect for those workstreams. No sibling files changed. |
| VM script | Pending upload to `scratch/` | Not supplied or inspected. No inferred storage format, credential handling, operations or deployment model. |

## Daemon Host Paths

Consulted 2026-12-11 for RES-010. The local Compose Specification checkout was
at `3a4a6995e4a971f6173dff9130cb3e38e6738651`; `container_spec.md`'s bind-mount
section states that relative host paths are resolved from the Compose file's
parent for local deployments. Docker's [bind-mount
documentation](https://docs.docker.com/engine/storage/bind-mounts/) states
that bind mounts target the daemon host, not the client. The
[Engine API v1.40 reference](https://docs.docker.com/reference/api/engine/version/v1.40/)
documents container inspection. Its [v1.40 OpenAPI
schema](https://docs.docker.com/reference/api/engine/version/v1.40.yaml)
defines the inspect response's `Mounts` as `MountPoint` entries with `Type`,
`Source` and `Destination`; bind-mount `Source` is the host path and
`Destination` is the path inside the container. `tmpfs` has no source path.
This daemon-reported active mount map is stronger evidence than parsing
deployment YAML.

Comparative product references, not standalone requirements:

- [Dockge's Compose file](https://raw.githubusercontent.com/louislam/dockge/master/compose.yaml)
  requires a full stack path and identical host/container paths.
- [Komodo's Compose deployment docs](https://komo.do/docs/deploy/compose)
  specify a target server and its Compose run directory.
- [Portainer's relative-path docs](https://docs.portainer.io/portainer-documentation/3.0-sts/advanced/relative-paths)
  describe staging a Git repository under an explicit filesystem base and
  setting Compose's working directory there.

Template source at a published fixed revision:
<https://github.com/mstrhakr/go-template/tree/f281859b8c912ab7e251c7b2a6ddcaf6e663393b>.
The source repositories retain their own ownership; nothing in this product
bootstrap publishes their branches or modifies their worktrees.

## Live History Delivery Decision

On 2026-12-02, product baseline `500a754`, the owner requested live-ish Overview
and Observability updates appropriate to chart scale rather than one-second
screen refreshes. The initial response about asynchronous loading was tentative,
so no approval was inferred from it. After explaining that stored history would
render first and fresh names/filters arrive separately with explicit status,
the owner explicitly selected `approve_proposed_slice`.

The approved connected target is recorded under
[LIVE-001](../contracts/live-state.md#approved-live-history-delivery-2026-12-02):
asynchronous fresh inventory without silently cached metadata or broadened
scope; in-place, resolution-aware live-history following on both pages; pause
when exploring history with explicit Live resume; hidden-tab pause/catch-up;
and shared backend collection rather than per-tab collectors. Roughly fifteen
seconds for the current thirty-second chart buckets was the explained starting
target. The clarification explicitly distinguished timeline zoom from actual
chart resolution. It did not approve retention, collection-rate, aggregate-gap,
Docker mutation or discovery changes.

This records owner intent and bounded implementation authorization, not
completed code, achieved latency, a transport SLA or end-to-end verification.

On 2026-12-03, baseline `ac11fc8`, the owner requested an immediately displayed
Observability shell with a loading indicator, followed by the loaded content
instead of the initially visible ID-only list. When offered failure options,
the owner selected automatically showing available history by ID with a warning
because users should not be blocked. The bounded amendment and its distinction
from the earlier history-first presentation are recorded in
[LIVE-001](../contracts/live-state.md#observability-initial-loading-amendment-2026-12-03).
This decision does not itself verify the implementation.

The owner then clarified that all signed-in pages should use the shell-first
pattern, while login and initial password setup remain immediate. This expands
the presentation scope; it does not change the separate Observability
Docker-name failure choice or establish verification.
The owner subsequently chose to require JavaScript for signed-in pages,
superseding the earlier manual no-JavaScript loading fallback. Login and
initial password setup remain immediate.

## Observability Continuity And Granular Loading

On 2026-12-04, following scheduler merge `b69eff6` (PR #32), the owner authorized
the previously discussed database-backed replacement-history and granular-loading
fixes. The owner requested continuity after container updates and independent
filter/list/history loading, retaining headings and chart labels on selection.
The agreed direction preserves raw physical IDs and uses engine plus native
Compose identity evidence rather than injecting labels into existing containers.
Names alone and unverifiable historical records are insufficient.

The bounded requirements are [LIVE-011](../contracts/live-state.md#live-011-numeric-history-across-proven-container-replacements)
and the [LIVE-001 loading amendment](../contracts/live-state.md#granular-loading-amendment-2026-12-04).
These record authorization, not implemented outcomes or executed verification.

The bounded label reading used local Compose Specification revision
`6b3a2a93e77c30ded1aa8264307e74d1208a6eae`, `container_spec.md` lines
710–738: canonical project/service labels and the reserved Compose prefix.
It does not specify Docker Compose's replica/one-off implementation labels.
The owner's three latest references were copied byte-for-byte into ignored
`scratch/ui-references/observability-{replacement-history,panel-loading,selection-loading}.png`;
SHA-256 hashes matched the original attachments. They remain private.

## Published Image Check Foundation (2026-12-04)

On branch `feat/image-update-checks`, following scope commits `6b9ace9` and
`25b7e75`, the owner explicitly requested implementation of public-registry
checks followed by safe manual Update. Credential management remains planned
but deferred. The first internal checker uses `go-containerregistry` v0.22.1
with explicit anonymous authentication, not its default credential keychain.
Its Docker access is limited to container listing, engine platform and immutable
image inspection; registry access reads manifests and image configuration, not
image layers. This does not implement public controls or manual Update.

Compose Specification revision `6b3a2a93e77c30ded1aa8264307e74d1208a6eae`,
`container_spec.md` lines 1179–1217, was consulted for `platform` and
`pull_policy`. The first checker conservatively supports Linux/amd64 without
variant fallback, returning inconclusive for other or ambiguous selections.
It excludes build-based and non-pullable services rather than overriding
Compose policies. These are bounded support limits, not specification changes
or proof of Docker-selected fallback behavior on every Engine/image store.
SDK v5.8.1 `pkg/compose/pull.go` selects the service platform before the
project's `DOCKER_DEFAULT_PLATFORM`; image checking and preparation use the
same configured precedence, with unsupported platforms remaining inconclusive.

On 2026-12-07 the same revision's `container_spec.md` image, platform and
pull-policy sections were consulted for the internal Docker pull boundary.
The specification distinguishes configured references and platform selection
from policies such as `never`, `build` and timed pulls. The primitive does
not implement those policies or establish Docker/Compose execution parity.

For the internal Compose execution boundary, Docker Compose SDK v5.8.1
`pkg/api/api.go`, `pkg/compose/create.go`, `pkg/compose/pull.go` and
`internal/registry/desktop.go` were inspected. Native Up reconciles its
whole supplied model, and the SDK may consult Docker Desktop authentication
when pulling. The boundary therefore supports only explicit `pull_policy:
never` without image volumes, builds, providers, models, jobs or API-socket
injection. It does not expose a credential source or establish safe Update
targeting. The Compose Specification's `15-profiles.md` was also consulted at
the same revision: profiles and dependencies describe deployment selection,
not the manager's running-copy-only Update rule.

For Compose container identity, SDK v5.8.1 `internal/projectloader/loader.go`
and `pkg/compose/create.go` were inspected: its project loader supplies identity
labels that the direct SDK Up boundary otherwise does not receive. The
standalone boundary derives the applicable labels from its saved project,
without invoking that loader or rereading source files. Explicit CLI
`--env-file` metadata is not captured by the current resolver.

For the source-plugin Update execution comparison, the local
`/code/compose_plugin` checkout was clean at `495e46b5839c962a28cdea4675c400de4616c56f`
on 2026-12-07. `docs/contracts/update-execution.md`,
`StackUpdateService.php`, `ComposeCommandBuilder.php`, `compose.sh`,
`compose_update.sh`, and the Bats/command-builder fixtures were inspected.
Observed execution holds the canonical project lock, enumerates and inspects
project containers, selects eligible existing services, prepares only those
services, then invokes Compose CLI Up for explicit services with `--no-deps`,
preserved service scale and `--pull never`; it adds `--no-build` after an
explicit build or in automatic mode. It refuses orphan removal and cleans up
superseded selected image IDs non-forcibly only after successful Up. The Bats
tests exercise this path through a controlled fake Docker executable; they do
not establish live Engine behavior or actual Compose CLI convergence. This
implementation evidence is not approval of the source contract's unapproved
requirements.

The source implementation skips an entire service when its replicas are a
running/stopped mix by default; its manual include-stopped option can instead
recreate and start all existing replicas. On 2026-12-07 the owner amended
standalone UPD-018 to adopt only the default mixed-service skip rule. The
include-stopped option and other plugin policies remain unadopted. The plugin's
service-scoped Compose Up plan is not evidence that the standalone executor
preserves physical-copy or dependency boundaries.
Docker Compose SDK v5.8.1 `pkg/api/api.go` explicitly states that
`CreateOptions.Services` does not restrict convergence; callers must narrow the
project model. Narrowing a model still selects services, not individual
physical copies.

For the bounded SDK application work, the clean local Compose Specification at
`6b3a2a93e77c30ded1aa8264307e74d1208a6eae` was consulted on 2026-12-07:
`05-services.md` describes services as independently scalable/replaced and
defines the default service `scale`; `06-networks.md` and `07-volumes.md`
describe project resources explicitly referenced by services. These chapters
do not define manager Update eligibility or guarantee selective-copy behavior.
The SDK API contract and v5.8.1 `WithSelectedServices`/`WithoutUnnecessaryResources`
implement the bounded service and resource scope; this remains an implementation
choice, not a Compose Specification guarantee.

The internal Update preparation boundary consults Compose SDK v5.8.1
`pkg/compose/pull.go` and clean Compose Specification revision
`6b3a2a93e77c30ded1aa8264307e74d1208a6eae`, `container_spec.md`
`pull_policy`, image and platform sections. Explicit `never` uses local
evidence; `missing`/`if_not_present` use local evidence or pull when absent,
with the specification's `latest` exception. Platform ambiguity fails rather
than guessing. Omitted policy follows the SDK's explicit-pull path; timed
policies, builds and dependent-image mechanisms remain unsupported. This does
not claim full Compose pull parity.

The follow-up UI slice adds an authenticated, CSRF-protected on-demand check in
the stack drawer. Inactive registered projects can be inspected under PROJ-002;
checks do not activate them. Current-root membership and guarded Compose
resolution are checked server-side, and changed discovery context prevents
publication of successful evidence. The shared queue is not used for these
request-local reads; no background check scheduling or mutation is introduced.
Focused backend/browser and public-metadata evidence is recorded separately in
the [verification register](../verification.md#on-demand-published-image-check-ui-upd-001-2026-12-04).

## Regular Check And Inline Update Direction (2026-12-04)

On 2026-12-07, the owner chose to retain earlier evidence for a removed or
replaced container only as stale history, not as the sole basis for Update
for its replacement. The owner selected up to 24 hours for that copy history.
This standalone decision is recorded as UPD-030; detecting replacement and
storage limits are separate.

On 2026-12-07, the owner chose to fail and visibly report a regular check
whose Compose inputs cannot be resolved even without a waiting Update, with
the next regular attempt at the configured interval or a manual retry. This
standalone scheduling decision is recorded as OPS-029.

On 2026-12-07, the owner chose to retain successful service results in a mixed
regular check and show failed services as stale or inconclusive, recorded as
UPD-029. The owner also chose the same approach for mixed physical-copy results.
This is manager evidence policy, not a Compose specification or source-plugin
requirement.

On 2026-12-07, the owner chose retaining stale prior-positive evidence and
allowing a normally confirmed Update after a configured image target changes,
recorded as UPD-028. The clean local Compose Specification revision
`6b3a2a93e77c30ded1aa8264307e74d1208a6eae` was consulted for the `image`
and `platform` sections of `container_spec.md`; it does not prescribe manager
evidence freshness or prove cross-architecture execution support.

For the 2026-12-05 invalid-check-input decision, local Compose Specification
revision `6b3a2a93e77c30ded1aa8264307e74d1208a6eae` was clean. The bounded
reading covered `03-compose-file.md` and `12-interpolation.md`: Compose defines
file selection, merging and interpolation, not this manager's queue failure
recovery. No additional Compose SDK support claim follows from that reading.

At product revision `7ff2854`, with a clean worktree on
`feat/image-update-checks`, the owner requested regular automatic checks and a
simple inline Update affordance on the main stacks list, using the Unraid plugin
as workflow inspiration. In the focused scope decision, the owner selected
all available registered stacks in the current discovery root, including
inactive stacks, for regular read-only checks. This is recorded as UPD-019,
not a transfer of source-plugin scheduling approvals.

The owner subsequently accepted six hours as a starting configurable interval
and required its configuration in Settings under UPD-020. They also requested
moving dashboard settings into categorized Settings pages so new configuration
does not accumulate in unrelated locations. Exact category/action placement
remains to refine; the existing dashboard currently holds the discovery-root
form plus scan and runtime-refresh actions, while Settings contains only
Containers/Observability. In the subsequent placement decision, the owner
selected moving both root editing and Scan for projects to Settings > Projects,
not retaining Scan on the main Projects page. LIVE-012 records this centralized
Settings direction without changing discovery behavior. Automatic discovery and
Docker-environment root configuration were explicitly deferred; variable naming,
saved-setting precedence and automatic triggers remain undecided.

The owner then selected regular checks On by default for new installations,
once a root and available registered stacks exist, with an Off control in
Settings. UPD-021 records this bounded default; existing-install upgrades and
initial/restart dispatch timing were explicitly left separate.

Upgrade and scheduling lifecycle, evidence retention/freshness, scheduler
coordination and exact list presentation remain undecided. No runtime implementation was
authorized or changed during this refinement. The existing check-only and
manual Update protections remain; automatic checking does not approve automatic
application. No Compose platform, profile or pull-policy semantics changed.

## Initial Action Resolution Implementation

On 2026-12-04, after loading PR #31 merged as `6bca6f2`, the owner selected a
bounded internal scheduler slice: worker orchestration, queue pause/resume and
stop-new-starts behavior on authoritative coordination/storage failure, tested
with controlled executors. Real Docker mutations, public controls and production
startup/recovery wiring remain disabled. This does not supersede the earlier
deferral of exclusive-startup enforcement and recovery until executor integration,
or approve a persisted independent startup queue policy.

2026-11-26, product baseline `211cc7c70fe4d508d75a024118da3d9f93593df8`:
the owner authorized beginning Up, Down and Update implementation. The worktree
contained an unrelated workspace-file edit, left untouched. The first slice
reuses discovery's Compose loader and exposes its full resolved model, adding
a configuration fingerprint, initially for future OPS-015/016 integration
(subsequently superseded for initial manual jobs by OPS-017). It does not
implement an executor or queue.

The Compose Specification checkout was clean at
`6b3a2a93e77c30ded1aa8264307e74d1208a6eae`. The opening interpolation rules in
`12-interpolation.md` and profile activation rules in `15-profiles.md` were
read. Compose-go v2.17.0 serialization and existing resolution fixtures were
inspected locally; no SDK version changed. The fingerprint includes disabled
services without enabling them in the original model. No sibling repository
was modified and no Docker lifecycle operation was executed.

## Action Foundation Review Corrections

2026-12-01, product baseline `19388b2`, PR #28: review found that native
compose-go v2.17.0 resolves service environment/label files only for enabled
services, and that restoring serialized `label_file` declarations could reread
sources. The bounded correction adds action-only inactive-service input
resolution without changing enabled profiles or ordinary discovery, and skips
environment/label file resolution when restoring protected snapshots.

The local Compose Specification at
`6b3a2a93e77c30ded1aa8264307e74d1208a6eae` was clean. The `env_file` and
`label_file` sections of `spec.md` and the activation rules in `15-profiles.md`
were consulted: ordered files contribute container values, explicit environment
and labels take precedence, and retaining an inactive service does not enable
it. Compose-go's pinned environment/label resolvers and loader skip options were
inspected directly. This corrects OPS-017 snapshot fidelity for UPD-015's retained
service targets; it does not enable execution or claim new jobs/platform support.
No sibling repository or dependency was changed.

The same review found that action acceptance/reservations inherited the
application connection's NORMAL synchronous mode. The action store now opens
and owns a FULL-synchronous connection to the existing application WAL, without
making normal authenticated page/session writes synchronous at FULL or changing
the exclusive metrics/log database ownership model. Power-loss behavior remains
dependent on actual host flush guarantees.

On 2026-12-01 the owner selected OPS-021's one-hour confirmation lifetime,
protected retry records and cap rejection, explicitly authorizing that policy's
implementation after reviewing the idempotency/history defect. This is separate
from the three implementation corrections above. No permanent unbounded receipt
ledger or silent eviction of live IDs was approved. Schema 9 records actual
confirmation deadlines; prior-schema jobs default to an expired deadline because
unaccepted in-memory confirmations do not survive a manager restart.

## Confirmed Action Configuration Snapshot Decision

The later internal implementation is recorded under
[persistent action admission](#persistent-action-admission-implementation);
the following decision-only evidence retains its historical scope.

2026-11-26, product revision `a87a441`: documentation-only owner refinement on
`feat/actions`; the unrelated workspace-file edit remains untouched.
[OPS-017](../contracts/operation-coordination.md#ops-017-confirmed-resolved-configuration-snapshots)
records capturing resolved configuration on opening an action confirmation,
comparing it again on every confirmation attempt, and requiring renewed
confirmation after each difference. Once accepted, the job saves and executes
that final confirmed snapshot. The owner explicitly selected running it despite
later queued source edits, replacing OPS-015/016's configuration-change pause
and live-source resolution gate for initial confirmed manual jobs.

The owner did not approve bypassing other guards, freezing build inputs or
Docker state, or changing background/CI policy. Earlier discussion of runtime
eligibility, shared-project execution lanes, Apply configuration and expanded
Force start bypasses remains separate from this bounded snapshot decision.
Executable snapshot persistence, secret handling and executor fidelity remain
unimplemented and unverified.

The local Compose Specification checkout was clean at
`6b3a2a93e77c30ded1aa8264307e74d1208a6eae`; `12-interpolation.md` was read for
the resolution/interpolation-before-merge boundary. It does not prescribe
manager confirmation snapshots or queue policy. No sibling code was imported,
no dependency changed and no Docker lifecycle operation was executed.

## Persistent Action Admission Implementation

2026-11-26, Linux, `feat/actions`, baseline `9ec01d4`: continuing the owner's
authorized initial implementation, the internal action store adds persistent
pending jobs, effective options, protected confirmed snapshots and transactional
admission/replacement. The unrelated workspace-file edit remains untouched.
This is bounded partial enforcement of OPS-001/013/017/018/019/020, not approval
or fulfillment of the complete contracts.

Compose-go v2.17.0 native serialization, model restoration and canonical/default
transforms were inspected locally. Native marshaling omits environment-derived
config content, so both fingerprints and snapshots explicitly retain that
resolved content. Round-trip fixtures preserve resolved environment, config,
secret, extension, profile and implicit-default behavior without reading source
files. Existing YAML v4.0.0 is now a direct dependency; no version changed.
No sibling runtime was imported, Ace dependency added or Docker mutation run.

Application schema v7 preserves existing authentication, sessions, discovery
activation and observability settings in a genuine v6 migration fixture.
Legacy simulated-downgrade tests now remove the new action tables before
replaying old migrations; production migration behavior was not weakened.
Focused race checks and their remaining integration limits are recorded in
[verification](../verification.md#persistent-action-admission-foundation).
No public action routes, scheduler, executor, output/diff UI, deployment
publication or snapshot reclamation are implemented by this slice.

## Internal Action Reservation Foundation

2026-12-01, Linux, `feat/actions`, after `67e7900`: internal primitives reserve
normal pending jobs transactionally, verify their saved models and membership,
record observed outcomes, and mark interrupted running jobs unknown on explicit
recovery. Focused race tests cover shared lanes, folder changes, worker capacity,
concurrent database handles, persistence failures and database reopening. The
recovery primitive requires exclusive manager startup, not yet established by
the app. This is not an integrated scheduler, executor, complete recovery flow
or lifecycle verification; see the
[verification record](../verification.md#internal-action-reservation-foundation).

On 2026-12-01, the owner considered an OS-held per-data-directory lock as a
precondition for restart recovery. After clarifying that shared-volume replicas
are out of scope and not a product need, the owner deferred both an
app-enforced duplicate-process guard and recovery startup wiring until executor
integration. The lock proposal is superseded; no multi-replica guarantee is
approved. The internal recovery primitive remains unwired.

On 2026-12-07 the internal scheduler gained an SQLite ownership transaction
and invokes recovery before dispatch. This is not application startup wiring
or a guarantee against external Docker clients and direct store callers; the
earlier deferral remains applicable to the incomplete production integration.

2026-12-01, `feat/actions`, after `445ac97`: OPS-006/019 internal pause state is
persisted separately from job history. Migration backfills recorded failures
and unknown outcomes; a confirmed internal resume releases a single cause,
requiring explicit acknowledgement for uncertainty. This does not implement a
public warning, startup recovery, scheduler or executor. See
[verification](../verification.md#durable-action-pause-foundation).

## Standalone Owner Refinement

2026-11-26, product revision `18de55b`: the owner explicitly approved the
remaining initial prototype policy package, then identified snapshot rollback
as future work that may be deferred. Recorded standalone requirements:

- OPS-018: normal execution serializes per folder and engine/confirmed project
  name, including shared-lane order and both identities for transitions.
- OPS-008/009 amendments: Medium / 2 workers, Custom 1-16 without Unlimited,
  non-destructive limit reductions, Force start retaining cancellation-first,
  a 30-second default wait configurable 1-300, explicit uncertain-overlap consent
  and at most one extra worker globally. Bypass is bounded to scheduling/user
  pause/normal worker limit, not authentication, snapshots or action meaning.
- OPS-019: durable job/options/snapshot acceptance before starts, new-start
  suspension on authoritative storage failure, running-work continuation,
  honest unavailable/unknown outcomes and failed-lane pause. Non-application
  preparation failures alone do not pause successfully applied work.
- OPS-020: provisional 1 MiB per snapshot and 64 MiB total payload, configurable
  total budget, protected pending/unreclaimed configurations, explicit rejection
  rather than eviction of required data, and secret-bearing protected storage.
  These are not measured filesystem quotas or encryption-at-rest promises.
- UPD-018: running-copy-only Update, preserved stopped/missing services, no
  application expansion through dependencies, explicit refusal where safe
  executor support is absent, and no preparation fallback bypassing policies.
- RES-009/ACT-008: retained potentially deployed configurations, including
  partial/unknown executions, and explicit Down-old/Up-new with downtime/shared
  target confirmation. Down must succeed before Up; failure is reported without
  automatic rollback. Full editing, editor-save hooks and snapshot rollback
  remain deferred.

This closes the bounded overarching initial policy review, not every future
contract mode or technical support question. No SDK, executor, UI or runtime
code changed during this record. Existing interpolation/profile evidence is
unchanged; these queue/migration policies are direct manager decisions, not
Compose Specification mandates or imported plugin implementation.
`make check-contracts`, `make check-docs` and `git diff --check` passed for the
policy record; no app tests or Docker lifecycle operations were run.

2026-11-26, product revision `1a4ffe4`: the owner selected allowing application
of ready running targets despite preparation failure for a non-application
service, with prominent failure and incomplete-preparation reporting.
[UPD-017](../contracts/image-updates.md#upd-017-non-application-preparation-failures-do-not-block-ready-targets)
records the running-web/never-deployed-worker example. Preparation failure for
an application target still blocks all container application under UPD-012.
This is not approval to report the entire job as wholly successful or deploy
the failed service. No runtime code or Docker state was changed.
`make check-contracts`, `make check-docs` and `git diff --check` passed for this
documentation-only decision; no app tests or Docker operations were run.

2026-11-26, product revision `73fbf02`: the owner selected including otherwise
eligible running services defined in the confirmed Update snapshot even when
their profiles are inactive, without deploying other profile members.
[UPD-015](../contracts/image-updates.md#upd-015-include-defined-running-services-from-inactive-profiles)
records this Update-specific targeting rule; Up's profile selection is unchanged.
The owner also requested preparing the latest applicable images for all
potential services, then explicitly selected preparation for the next Up/create
rather than changing native Start into pending-update application.
[UPD-016](../contracts/image-updates.md#upd-016-prepare-eligible-images-across-all-defined-services)
records eligible preparation for all defined services, including inactive and
never-deployed ones, respecting configured references and existing policies.
This is not approval to rewrite image tags/digests or deploy stopped/missing
services. The previously read `15-profiles.md` supports the explicit-target
distinction, not a claim of verified SDK execution. Dependency, mixed-replica,
exact build-only preparation and wider preparation-failure boundaries remain.
No runtime code, dependency or Docker state was changed.
`make check-contracts`, `make check-docs` and `git diff --check` passed for this
documentation-only decision; no app tests or Docker operations were run.

2026-11-26, product revision `d568dac`: the owner selected ordinary manual
Update runtime target selection when execution starts, followed by a
narrowing-only check after preparation and before application. A target
started by an earlier queued Up can be eligible; one stopped during preparation
is left unchanged, and one started only during preparation is not added.
[UPD-014](../contracts/image-updates.md#upd-014-select-runtime-targets-at-start-and-narrow-before-application)
records this timing without changing OPS-017's saved configuration or deciding
profile/dependency and mixed-replica scope.
The local Compose Specification `15-profiles.md` was read at the previously
verified clean revision `6b3a2a93e77c30ded1aa8264307e74d1208a6eae` for subsequent
profile discussion: active profiles filter the model and explicit service
targeting can activate a profile; this does not select a manager Update policy.
No executor, dependency or runtime code was changed.
`make check-contracts`, `make check-docs` and `git diff --check` passed for this
documentation-only timing decision; no app tests or Docker operations were run.

2026-11-26, product revision `4fae4cb`: the owner approved bringing read-only
resolved-configuration diff viewing into the initial action slice without
bringing forward a full editor. The approved recommendation compares the
previous confirmation snapshot with the newly resolved snapshot, explains the
change, offers Confirm updated configuration or Cancel, and repeats if another
change occurs. Sensitive values are redacted server-side while hidden changes
remain indicated and participate in confirmation comparison.
[LIVE-010](../contracts/live-state.md#live-010-read-only-resolved-configuration-diff-on-reconfirmation)
owns presentation and consumes OPS-017. Ace/ace-diff is the presentation
direction subject to dependency review; no package, editor or runtime change
is implemented or verified by this documentation-only approval.
`make check-contracts`, `make check-docs` and `git diff --check` passed for this
record. No app tests or Docker lifecycle checks were run.

2026-12-08: the owner superseded the LIVE-010 redaction decision for manual
Update reconfirmation. The signed-in administrator may see full configuration
values in the comparison; configuration values must not be logged and the
response must not be cached. This is a narrow exception to OPS-020's browser
disclosure restriction, not a change to snapshot storage or action output.
Implementation and verification are tracked separately.

2026-12-09: the owner requested moving the LIVE-010 comparison into a larger
modal in the current PR and deferred notifications. Dismissing the modal does not
confirm or cancel the preparation; the drawer can reopen it. The existing
full-value, no-log, no-store and explicit reconfirmation boundaries remain.

2026-11-22: the owner selected opt-in per-container metrics collection and
history, tstorage for metrics with SQLite retained for other application state,
and a low-power-friendly settings approach to be refined. Docker socket
configuration alone does not opt in. The owner also requested real overview
charts, a summary-focused dashboard, and a reusable column customizer. See
[LIVE-003](../contracts/live-state.md#live-003-opt-in-container-metrics-and-historical-views);
sampling, retention tiers, limits, and tstorage fitness remain unverified.
The owner subsequently requested a Settings page with collection scope selectable
between all running containers and containers associated with activated stacks,
because collection affects disk use; the default and edge cases remain open.
The owner then selected a setup wizard with Low, Medium, High and Custom profiles,
selecting activated stacks for Low and Medium and all running containers for
High; changing an individual setting switches the profile to Custom. Details and
actual resource costs remain open.
The owner selected a roughly 90% metrics-storage usage target with 10%
headroom, intending downsampling to precede removal and incompatible
configurations to be prevented. Exceptional exhaustion behavior remains open;
the target is not a guaranteed disk-space limit.
The owner selected an initial single-resolution one-hour history for each
preset: Low targets 15-second samples, Medium 5-second samples and High
1-second samples. Longer-term tiering and retention remain separate decisions;
the selected intervals are targets, not measured freshness guarantees.
The owner approved expiry without downsampling after one hour for this initial
single-resolution version, provided the UI explains its history limit. This
does not supersede the later tiered-retention downsampling direction.
After considering a 24-hour raw window, the owner confirmed one hour only for
the initial raw layer, with longer retention to be built on top later. Low,
Medium and High are performance-oriented settings, not a claim that High is
lightweight. The initial observability view should default to the last hour and
use a timeline synchronized with the charts; longer ranges and custom
timeframes are future advanced options. Display aggregation is distinct from
the retained sampling resolution.
On 2026-11-25 the owner selected SQLite for up to 24 hours of metrics history:
up to one hour of detailed samples, then one-minute summaries for older
history, subject to storage limits. The owner selected average and highest
observed value for each available metric in the minute summaries; missing
observations are not zeroes. The owner suggested optional TimescaleDB
could eventually support up to a year, but did not settle its retention or
design. The owner subsequently superseded the proposed 24-hour SQLite metrics
tier, keeping numeric metrics at up to one hour in SQLite and preferring
TimescaleDB for longer retention and downsampling rather than building SQLite
downsampling. This does not select a TimescaleDB aggregation or retention
implementation; the separate 24-hour log and state/event decisions remain.
The existing one-hour implementation is unchanged.
The [synthetic SQLite measurement](../verification.md#synthetic-sqlite-one-hour-measurement)
covers one-hour sample-only workloads, not 24-hour summaries or peak usage.
The owner also requested historical logs correlated with usage and relevant
context in the same observability timeline for incident investigation. Log
sources, retention, synchronization and access remain to be refined.
For the initial single-resolution version, the owner chose early removal of
the oldest metrics with a clear warning when the metrics store reaches its
limit before normal expiry, rather than stopping collection as the first
response. How to account for and enforce the limit and what happens if space
cannot be recovered were initially open. The owner subsequently chose to pause
metric writes, clearly report the problem and retry when space is available if
space cannot be recovered, while keeping the rest of the app usable. Limit
accounting and enforcement still need verification.
The owner clarified that Low, Medium and High configure the entire metrics
feature, including a storage limit adjustable in the wizard, and individual
changes select Custom. Suggested limits should be informed by measurement;
their values are not yet selected. The preset/custom settings UI should be
reusable for other large features, without presuming their specific settings.
For activated-stack metrics when multiple discovered folders resolve to the
same Compose project name, the owner chose to collect the corresponding
Docker project's containers if any matching folder is activated, while making
the shared identity clear. The association does not establish ownership.
When a container leaves collection scope through deactivation or a settings
change, the owner chose to stop new collection while retaining existing
samples until normal expiry or storage pressure removes them.
The owner approved an initial collection scope of CPU utilization, memory usage
and limit, network receive/transmit byte rates, block read/write byte rates,
container running and health state, observed start/stop/exit/restart/OOM/health
events, and collector freshness, gaps, errors and shortened-history reporting.
The selected timeline should correlate charts with event markers and an event
list. Missing observations, counter resets and disconnected periods are gaps;
Docker event replay cannot guarantee complete history. Logs and additional
integrations remain later work, not part of this approval.
The owner subsequently clarified that missing values should be zero when a
known state supports it, for example when a container is stopped, and requested
that lifecycle events appear on the timeline and some charts. The exact
metric/state and time-boundary rules remain to be refined; this is not approval
to turn unknown or disconnected periods into zero.
After a reproduced tstorage write-failure issue, the owner selected a separate
SQLite metrics store for the initial one-hour implementation. A possible future
TimescaleDB backend, longer retention, and backend-specific limits or features
are deferred pending evidence. This replaces the earlier tstorage choice for
the initial implementation, not the approved storage-pressure behavior.
The owner asked whether metrics can be stored separately and later migrated to
TimescaleDB on upgrade, with the local metrics database removable afterward.
Migration, cutover and cleanup details are future work and are not implemented.
On 2026-11-23 the owner approved distinct Settings category navigation,
Custom-only scope and interval controls for collection profiles, and storage
target entry in B, KB, MB and GB. The UI uses decimal multiples and persists an
exact whole-byte limit. A new setup defaults the unit selector to MB and places
it inside the input's trailing edge. For crowded charts, retain all series with
bounded, individually switchable series controls; collection and retention
behavior are unchanged. These refinements are recorded under
[LIVE-003](../contracts/live-state.md#live-003-opt-in-container-metrics-and-historical-views).

On 2026-11-23 the owner requested a dashboard presentation change: show
aggregate and system metrics rather than per-container lines on Overview, while
keeping detailed per-container charts in Observability. The owner clarified
that the supplied dashboard references target a 1440p display. The current data
source contains opt-in container metrics, not host-level CPU, memory, storage
or network readings. The bounded overview slice aggregates only those existing
container samples, preserves missing values as gaps, and does not add a host
collector, mount or privilege. Host metrics remain a separate source and
security/collection decision. The overview's responsive presentation is
verified at 2560×1440 and narrower desktop/mobile widths; see the
[verification record](../verification.md#aggregate-overview-dashboard-presentation).

On 2026-11-23 the owner clarified that UniFi keeps navigation and sidebars fixed,
allows internal sidebar scrolling, and scrolls only the main content. This
supplies the next bounded shell-alignment requirement; screenshots alone did
not establish scroll ownership or exact CSS dimensions. Desktop pane scrolling
is implemented independently of compact-layout page scrolling.

The owner also supplied a recording and examples of a right-side details panel
opened from a selected list item, with separate detail, activity and settings
views. A similar project/container panel is a future UI direction; the examples
do not approve Compose action effects or additional management policies.

On 2026-11-23 the owner requested a single Overview chart with switchable metric
display, following the supplied dashboard recording. The bounded presentation
uses CPU, memory and combined network receive/transmit views over unchanged
last-hour aggregate samples; Observability retains separate per-container charts.

On 2026-11-23 the owner requested Observability's single-container layout and
interactions based on the supplied recording: a secondary-sidebar container
selection (defaulting to the top entry), vertical timeline, stacked charts and
bottom logs/records area, with no aggregate or overlapping-container view.
The recording was decoded locally; its Observability segment demonstrates
selected-entity charts, a newest-at-top time rail, synchronized time selection
and records beneath the charts. The bounded implementation uses retained
container identities and observed events. The owner further clarified the
separate filter sidebar and slimmer container-name sidebar, directing attention
to the actual Observability page rather than adjacent UniFi screens. A supplied
1434x768 screenshot is described as an unscaled 1080p desktop with Chrome taking
part of the screen. The implementation adds on-demand read-only snapshot names
and filter values, retaining historical-only IDs with unknown current metadata.
Historical log collection remains unavailable, not fabricated or inferred.

On 2026-11-23 the owner confirmed desktop-first work, with mobile alignment
later and basic controls/statistics rather than full desktop parity. Advanced
mobile views may eventually be simplified, truncated or disabled; the exact
feature set is not decided and existing views have not been disabled.
The owner requested container-log collection in the same local observability
SQLite database with one-hour retention, deferring TimescaleDB for longer log
and metric history. An aggregated dashboard log view is requested; a separate
logs navigation view with stack/container/network filtering remains a tentative
follow-up. At that stage, Docker stdout/stderr and an additional default-off
log-collection option were proposals, not settled source/consent policy. The
log opt-in question had not received an owner answer at that stage. Shared storage-pressure
handling currently evicts samples only and needs a bounded policy for logs
before production capture.

The owner subsequently agreed with the Docker API/original-message-plus-metadata
model and requested beginning implementation, with contract refinement as needed
throughout. This approves the initial stdout/stderr source, SQLite prototype and
optional later TimescaleDB direction, not the earlier unanswered consent choice.
The first bounded slice provides API decoding, SQLite persistence and shared
one-hour expiry without enabling capture or selecting managed pressure/replay
policy. Optional JSON parsing and production collector/web integration remain
pending. Dedicated log infrastructure such as Loki is a later option justified
by actual volume/search needs, not a new prototype dependency.

On 2026-11-23 the owner requested log settings in the Metrics category with
separate Off/Low/Medium/High/Custom source selectors matching Docker stats.
When expanded, each source's selector and controls should stay contained in its
own card/panel. This supplies the next bounded presentation direction and
replaces the earlier unapproved separate-checkbox proposal; it does not settle
log preset values or collection defaults. An overarching selector for Metrics
as a whole was suggested tentatively ("we could also"), not approved as a
particular master/preset mechanism. Its inclusion, whether a preset enables
previously disabled log collection, and whether it overwrites source preferences
need refinement before implementation. Existing code still has one four-choice
metrics profile plus a separate enabled checkbox, no independent log settings,
and no production log collector.

The owner subsequently answered "i choose A" to the reviewed overall-Low
scenario on 2026-11-23. The overall selector is approved as a category-wide
preset: Low/Medium/High sets both sources to the corresponding preset,
including enabling previously Off logs when saved; Off sets both sources Off.
Individual source changes make the overall selection Custom. Effects are
visible before Save, not applied immediately by slider movement. This settles
the earlier overall-selector inclusion/consent question, not log preset
parameters, initial/migration defaults, Off-history effects or shared pressure
policy. No runtime or settings implementation changed during this refinement.

The owner then refined the reusable Settings pattern on 2026-11-23: individual
settings use the same discrete slider/selector styling with their own meaningful
labels/options, not necessarily Off/Low/Medium/High/Custom. Off or Medium may
be omitted. Scope uses named scope choices within that presentation. Storage
uses preset amounts plus Custom, revealing the existing amount/unit input as a
reusable component; exact preset sizes remain unselected/unmeasured. Dependent
controls show/hide with parent enablement. The owner explicitly allows settings
that cannot reasonably conform. Hidden-child preservation/reset, custom-value
restoration and nested preset propagation remain undecided; no runtime/component
implementation is authorized merely by approval of this interaction pattern.

The owner answered "1 for sure" to preserving saved child preferences while a
parent is Off: stop collection, hide dependent controls without erasing values,
and restore them on returning to Custom. Explicit source presets apply their
own values. This does not settle retained-data deletion or preservation across
explicit preset changes. The owner also required visible descriptions of what
each preset selects. Subtext and visible-but-disabled Custom inputs were offered
as possible presentations, not a settled widget choice.

The owner then selected "visible-values": enabled preset settings keep their
actual value controls visible but noneditable, and Custom makes them editable.
Read-only fields are preferred where supported, readable summaries otherwise;
named scope choices use explanatory text without a redundant field. Off still
collapses dependent controls, with a "Not collecting" source summary. This
settles the earlier subtext-versus-value-control presentation proposal.

The owner selected "unlock-current" for returning to Custom after an explicit
preset: unlock the currently displayed preset values rather than restoring a
separate earlier custom configuration. Explicit preset selection replaces prior
custom values; disabling via Off alone continues to preserve preferences.
Nested individual-setting/source/category Custom propagation remains open.

The owner then approved upward Custom propagation without sibling changes:
editing one leaf marks its source and overall category Custom, leaving other
values untouched; selecting a category preset explicitly reapplies both source
presets. The owner clarified parent presets may map to differently named child
choices because some omit Medium or Off. Do not copy labels blindly or invent
missing choices. Overall Off preserves last child settings, and returning
directly to Custom restores them even where a child has no Off position.
Concrete per-setting preset mappings remain undecided.

The owner approved the first log preset mapping: Low/Medium use Activated
stacks, High uses All containers, and Custom exposes the two named scope
choices. Include readable backlog for stopped containers within that scope;
numeric stats continue to sample running containers. Off preserves scope
rather than inventing an Off scope position. Existing activation/resolved
project-name association is reused; no Compose effects, complete-history
guarantee or concrete log interval/budget is approved by this answer.

The owner then requested High use a live stream instead of polling, preferring
streaming for High where supported. High logs uses read-only Docker logs with
follow enabled, not interactive attach/stdin. Original Docker timestamps remain
authoritative. High's all-container scope still includes readable stopped
backlog; stopped EOF must not be presented as ongoing live continuity.
Low/Medium intervals, bounded stream/reconnect policies and any stats transport
change remain unapproved; this is not approval of a generic new streaming layer.

The owner selected "periodic-60-30": Low fetches available backlog every
60 seconds, Medium every 30 seconds, and High follows live logs. Low/Medium
keep the approved activated scope, High the all-container scope. Frequency
controls freshness, not timestamp resolution or intentional message sampling;
Docker retention/rotation still limits recovery. Custom transport options and
resource/recovery policies remain unresolved.

On 2026-11-23 the owner requested state tracking in a tab/section alongside logs
in Observability and on its timeline, inspired by offline-state reference views.
The owner wants sparse changes, not an identical event every second. Existing
code captures lifecycle/health events and saves discrete state snapshots each
sampling cycle; transition-only state history is not implemented. Lifecycle,
health and observation availability are distinct; taxonomy, reconciliation,
retention baselines and uncertainty presentation need refinement. Other
change-based information such as update status is tentative, not approval to
add registry checks or other sources. The owner further requested Docker
disconnects appear as a distinct grey timeline area, referring to the supplied
screenshots and offering another if needed. This identifies an observation-gap
presentation, not a container-down inference or approval of all proposed state
baseline/reconciliation mechanics. Exact visual alignment remains pending.

The owner clarified on 2026-11-23 that Up/Down/Stop/Restart/Update are distinct
overall action/activity records, while container Observability should show
container-level observed events such as Created, Started and health changes.
Do not conflate requested manager actions with observed state or manufacture
that sequence for every Up. Container-operation linking and activity lifetime
remain unresolved; the request does not authorize action execution. Existing
Docker event ingestion lacks Created events and no manager executor exists.

The owner clarified that the current Observability slice is container-specific;
stack-level Observability will come later. Shared system events (examples:
manager started, Docker lost/restored) may appear on container timelines but
must be stored once, never duplicated into every container's event history.
Container timelines project relevant shared records alongside their own events.
This resolves container-activity scope and shared record ownership, not system
catalog/retention or stack-view implementation.

The owner selected retaining one latest pre-window state baseline per container
plus in-window transitions. This supplies context for unchanged containers,
not repeated events or an assertion of uninterrupted state across shared gaps.
At that decision raw logs/metrics retained their one-hour boundary; log
retention was subsequently amended below. Baseline removal/cleanup and
reconciliation remain unresolved. The owner reiterated TimescaleDB and possible
Grafana output/integration are deferred, not part of this slice.

The owner approved separate lifecycle and health dimensions, with different
presentations appropriate to different views. Unhealthy periods should be
conspicuous red striped/highlighted timeline areas, distinct from grey Docker
disconnect areas. The primary goal is quickly understanding container behavior
over time, not a status label alone. Color must not be the only explanation;
uncertainty/overlap precedence and exact reference alignment remain unresolved.

The owner selected "unknown-overrides": grey observation gaps override red
unhealthy areas until observation resumes. Last-known health remains context.
A healthy reconnect observation is labeled as observed on reconnect, never a
claimed exact recovery time within the gap. This resolves overlap precedence,
not exact rendering or all reconnect/retention mechanics.

The owner reframed the category as Observability, not merely Metrics, with all
observability options grouped logically by collection type and required API/
backend tracking. Exact independent source controls remain unresolved. Existing
stats collection depends on inspect requests and shared event continuity;
endpoint overlap must not silently remove required safety observations or
justify duplicate collector work. Prior preset/UI decisions apply to the
renamed category, not newly invented source mappings or defaults.

The owner approved the three-source split: stats, state/events and logs, with
shared required API work underneath and state-history persistence distinct from
stats safety observations. New state/event presets/defaults remain open.
For Settings navigation the owner proposed Observability > Containers, flat
Container Observability, or Containers > Observability; sidebar sections,
tabs or an additional sidebar layer were possible presentations, not selected
layouts. A UI-equivalent reference can be supplied; exact hierarchy is pending.

On 2026-11-23 the owner supplied three additional Settings navigation screenshots
and requested saving them with the existing private references. Byte-identical
copies are retained in ignored `scratch/ui-references/` as
`unifi-settings-threat-management.png`, `unifi-settings-content-filter.png` and
`unifi-settings-traffic-logging.png`; attachment originals were not modified.
Do not commit or publish the reference images.
They show the application rail, a Settings-category sidebar, a separate
category-specific subpage panel with selectable title/description cards, and
the selected page's content to the right. The subpage panel persists across
the three page selections and includes a contextual summary card. These are
visual navigation evidence, not proof of scrolling behavior or approval of
Containers-versus-Observability hierarchy, exact dimensions, summary content or
every displayed feature. At that stage, a container-category/subpage adaptation
remained to be selected with the owner; the subsequent decisions below settle
the organization and basic visual direction.

On 2026-11-24, all 63 supplied PNG attachments were checked by SHA-256 against
byte-identical, descriptively named copies in ignored `scratch/ui-references/`.
This includes older prototype/deployment screenshots as well as UI inspiration;
attachment originals were not edited. The latest timeline references are
`timeline-light-live-overview-grouped-events.png`,
`timeline-light-live-minute-zoom.png`,
`timeline-light-historical-selection.png`,
`timeline-dark-historical-selection.png`,
`timeline-dark-live-overview-grouped-events.png`,
`timeline-dark-clusters-six-and-two.png`,
`timeline-dark-clusters-split-three-and-three.png`, and
`observability-dark-fixed-cursor-disconnection-hover.png`.
The owner clarified that the selection marker stays fixed while timeline
contents scroll underneath it. The last screenshot also supplies the
disconnection-event hover treatment. Zoom-dependent grouping should prevent
overlapping event badges. This authorizes aligning these interactions and
presentation within the existing one-hour history, not the pictured product's
24-hour retention, networking capabilities or an unapproved live-refresh source.
The images remain private research references, not shipped product assets.

The owner subsequently requested more useful application Debug diagnostics and
consistent structured formatting for the differently formatted Docker/Compose
warning. This authorizes operational troubleshooting output and normalization
of the embedded Compose SDK's diagnostics, not parsing/reformatting collected
container message bytes or exposing credentials/resolved configuration.
The owner also requested preserving the screenshot/compare/iterate workflow as
a reusable repository skill; it does not authorize additional product features.

On 2026-11-24, after the observability reliability PR merged, the owner supplied
seven additional resource-details references: inventory/overlay placement, a
switch's overview/activity/settings, and a client's overview/activity/settings.
Byte-identical SHA-256-verified copies are saved privately under
`scratch/ui-references/` as `resource-details-01-inventory-overlay-placement.png`,
`resource-details-02-switch-overview.png`, `resource-details-03-switch-activity.png`,
`resource-details-04-switch-settings.png`, `resource-details-05-client-overview.png`,
`resource-details-06-client-activity.png` and
`resource-details-07-client-settings-groups.png`. Originals were not edited.
The owner requested a shared right-hand stack/container details/settings/action
surface that overlays rather than displaces screen content. Tags/groups are a
requested organization feature that may be deferred. Exact tabs, modal versus
interactive background behavior, dimensions and editing/navigation policy are
not approved merely by the references. LIVE-004 records this bounded direction;
no private images or pictured device data are published or shipped.

The owner subsequently authorized implementation of the reusable component
base and relevant read-only stack/container details, refining as work proceeds.
An Actions tab was tentative, not approved; quicker table/overflow entry points
remain candidates for the later management slice. Interactive desktop background,
full-width narrow-screen dialog and Overview/Configuration tabs are implementation
defaults within the read-only slice, not additional owner decisions.
The owner then explicitly requested removing stack-list expansion and using
the same component as the container list. Details consolidate in the drawer;
the existing permission-only Activate form retains its backend/CSRF/eligibility
rules rather than being dropped or replaced with a lifecycle action.

On 2026-11-24 the owner required a confirmation popup/modal for future quick
actions, and tentatively suggested confirmation might be appropriate for all
actions. The explicit quick-action requirement is recorded in LIVE-004; the
universal policy, sidebar action placement and remaining operation-output details
remain open. This does not authorize runtime action implementation or imply a
confirmation requirement for unattended CI.

On 2026-11-24 the owner selected server-owned manual jobs with immediate
optional output viewing. Leaving or reopening the viewer must not stop or
repeat the action. [OPS-002](../contracts/operation-coordination.md#ops-002-manual-jobs-independent-of-their-viewer)
records the bounded decision; output retention, cancellation, restart recovery
and viewer placement remain open.

The owner also selected access to applicable stack/container actions from both
inventory tables and details drawers, with the same action policy at each
entry point. [LIVE-004](../contracts/live-state.md#live-004-shared-resource-details-drawer)
records this without selecting specific controls, actions or dashboard access.

The owner also reported the first post-merge main CI failure: macOS Intel
`TestChartSeriesLargeHistory` exceeded its 30-second context. Its diagnostic
screenshot is saved unchanged and SHA-256 verified privately as
`scratch/ui-references/main-ci-macos-intel-chart-history-deadline.png`.
Investigating and correcting that regression is explicitly included in this branch;
the screenshot alone does not establish a root cause or authorize timeout inflation.

The owner then requested a broad future-settings inventory before selecting the
hierarchy. The assistant compared existing product/contract scope with
exploratory future candidates; no source-plugin capability was automatically
adopted. The owner responded "i like it" and requested a final design pass.
Record resource-first Settings > Containers > Observability as the accepted
organization direction, with shared Data & retention ownership and category
subpages where useful. The broader category list remains candidate scope, not
approval of every feature or a fixed permanent navigation tree.

Nine additional owner screenshots were saved byte-identically under the same
ignored private reference directory, without editing originals:
`unifi-settings-overview-top.png`, `unifi-settings-overview-lower.png`,
`unifi-settings-table-manage.png`, `unifi-settings-table-normal.png`,
`unifi-settings-network-controls.png`, `unifi-settings-subpage-controls.png`,
`unifi-settings-subpage-setup.png`, `unifi-settings-subpage-diagram.png` and
`unifi-settings-subpage-instructions.png`. Do not commit/publish these images.
They show collapsible summary tables, normal versus checkbox-selection table
presentations, compact label/control rows, dependent fields, and a persistent
title/description subpage panel across form, setup and explanatory-diagram
pages. These are visual evidence/inspiration, not copied product assets,
approval of pictured actions or proof of dynamic saving/scroll ownership.
The final pass consolidates settled design and marks exact dimensions,
disclosure/manage-mode details and new widgets as proposals. Runtime code and
browser verification were not changed by this documentation-only review.

During final visual signoff on 2026-11-23, the owner clarified:
"the generic basic layout is what we are going for for most things, with the
extras as ideas for things we can do if needed, where needed."
This approves the offered compact aligned rows, contained source cards,
restrained borders, bounded widths and contextual subpage panel where useful.
All screenshots remain a toolbox of optional patterns rather than a mandatory
widget inventory. Exact geometry, pictured actions, assets, automatic saving,
new capabilities and implementation fulfillment are not approved by this answer.

On 2026-11-23 the owner answered "yes, i agree" to the bounded default/migration
proposal: all three history sources Off on new installations; upgrades preserve
existing stats settings, state/event capture enablement and storage budget;
logs Off until explicitly enabled and saved. Mixed sources use overall Custom
rather than automatically applying a log-enabling preset. LIVE-003 owns this
standalone approval. Existing state/event persistence follows legacy metrics
enablement; preserve its effective behavior when splitting the controls.
This does not settle child preference seed values, state/event preset mappings,
Custom delivery, shared pressure or disable/history-retention policy, and no
migration/runtime outcome has been verified by recording the answer.

On 2026-11-24 the owner answered "c but also im not sure what sensible defaults
are for these sizes" to the choice between globally oldest-first sample/log
eviction, logs-first eviction and separate source budgets. Option C selects
separate metric-sample and log budgets, while explicitly leaving their amounts
open. The offered boundary preserves existing event/state retention and
pause/retry safeguards. This is not approval of initial amounts, preset
mappings, accounting, source eviction, shared physical pressure or runtime
implementation. The earlier globally oldest-first proposal was not approved
and is not the selected direction. LIVE-003 owns this standalone decision.

The owner then asked whether logs, metrics, system state and settings could
use separate SQLite files and selected
"Three databases — app.db, metrics.db and logs.db (recommended)".
This approves keeping durable application state/authentication/settings/project
metadata together in `app.db`, retaining stats and observed state/event history
in `metrics.db`, and moving container logs into `logs.db` with a separate target
and maintenance. It amends the earlier same-history-database direction, not
one-hour retention or explicit capture consent. The files still share the host
disk and application process. Defaults, file/index/WAL accounting, migration,
cross-store expiry/recovery and eviction are not settled by the layout choice.
No runtime or migration verification is implied by this decision record.

On 2026-11-25 the owner selected separate SQLite databases and configurable
targets for metrics and container state/events, amending the prior combined
`metrics.db` layout. The owner permits dropping existing prototype observability
history rather than migrating it; accounts, settings and other durable
application state are outside that permission. The owner then selected early
oldest-first state/event eviction when necessary, with shortened-history
reporting, the preserved state baseline, and affected-write pause if space
cannot be recovered. Defaults should make early eviction uncommon in normal
use; the owner selected a provisional 64 MB (64,000,000 bytes) state/event
target for new installations, alongside the existing 128 MB metrics and
256 MB log targets. Representative workload validation, existing-setting
mapping and implementation remain open. The separate files still share the
host disk.

Before that amendment, the owner selected
"128 MB metrics / 256 MB logs — recommended" as independent initial targets
using decimal MB (128,000,000 / 256,000,000 bytes). The offered scenario included
the executed 50-container, one-second sample-only measurement (49.73 MB at
ingestion end including WAL/SHM), its state/event/log and peak-usage exclusions,
and variable log-volume limitations. The approved boundary keeps new sources
Off, does not reserve disk space, does not automatically change these amounts
with collection intensity, and does not overwrite existing configured amounts.
Named storage presets, accounting, eviction, migration and remaining source
preference seeds are not approved by this amount selection.

The owner next selected
"A — Rolling history: evict oldest eligible records within that database".
This is the later, per-database option A, not approval of the earlier global
oldest-first sample/log proposal. Samples and logs may be removed oldest-first
in bounded batches within their respective history databases before ordinary
expiry; event/state retention stays unchanged and neither source evicts the
other's records or borrows its budget. Show separate shortened-history warnings.
The later state/event pressure decision above amends that protection.
The offered boundary reuses DB/WAL/SHM accounting, reusable-page awareness and
pause/retry safeguards, with no automatic file shrink. A log-budget problem
does not pause healthy metrics, but host disk-full errors can affect both.
Complete replay, Custom delivery/flush, Off behavior and detailed migration or
recovery are not approved by this pressure choice.

The owner selected
"B — Hide retained history while Off, without erasing it" for an individual
source or overall Off. The offered alternative would have kept history visible
until normal expiry. The selected option retains the disabled-stats
presentation, stops corresponding collection and hides retained history without
making Off a clear-history action. Normal retention eligibility, preserved
preferences and the separately selected state-baseline rule stay intact.
The answer does not approve the alternative's background expiry maintenance
while all sources are Off or settle in-flight buffers and baseline cleanup.

The owner selected
"Use Off / Activated stacks / All containers with the proposed overall mappings"
for the state/events source. Overall Low and Medium select Activated stacks;
High selects All containers. Enabled scopes include stopped-container state
context, but numeric stats remain running-container observations. New installs
keep state history Off with Activated stacks as the preserved starting scope.
Required shared inspect/event work for stats correctness survives state-history
persistence Off. This approves meaningful scope controls for change-based
records, not repeated per-second state persistence or detailed reconnect and
baseline cleanup.

Protocol evidence consulted: Docker's
[logs API](https://docs.docker.com/reference/api/engine/version/v1.57/operations/ContainerLogs/)
and [stream format](https://docs.docker.com/reference/api/engine/version/v1.57/operations/ContainerAttach/),
plus Moby `v28.5.1`
[log-stream writer](https://github.com/moby/moby/blob/v28.5.1/api/server/httputils/write_log_stream.go).
Moby prefixes each non-TTY framed message with its timestamp even for partial
lines, so newline-based frame concatenation would alter messages. TTY streams
have no equivalent frame boundary. The product retains its existing v1.40 API
request version; these references are protocol evidence, not live-driver or
daemon-version compatibility verification.

2026-11-22: for the first read-only runtime snapshot the owner selected
associating discovered projects with Docker containers by their resolved Compose
project name, even for copies resolving to the same name. This is runtime
grouping for display, not proof of filesystem ownership or authorization to
perform actions. See [LIVE-002](../contracts/live-state.md#live-002-on-demand-read-only-runtime-snapshot).
Compose Specification `02-model.md` at `3a4a699` defines the resource project
label and allows an external project-name override; it does not prescribe
manager adoption. Source STK-ID distinguishes accepted name from runtime
evidence; its plugin-specific trust and migration policies remain unadopted.

2026-11-21: owner chose persistent project listing over a scan-only preview for
the next slice. For a previously discovered project absent on a successful scan,
the owner selected retaining its listing and activation state as unavailable;
scan failure is not proof of removal. See
[PROJ-010](../contracts/project-membership.md#proj-010-retain-previously-discovered-projects-that-disappear).
The owner later selected same-path restoration of saved activation state for
the prototype. Full comparison and historical changes for easier rollback are
long-term ideas; snapshots versus Git and detailed policies remain undecided.
For the first read-only discovery slice, the owner selected project-local `.env`
interpolation without inheriting the manager process environment; broader
environment policy remains open.
The owner also selected blocking activation when a project is missing or its
Compose inputs cannot be resolved, with a clear error; previously active state
is retained.
The owner also selected one saved discovery root initially, with existing entries
not removed merely by changing that setting, entered as an application-visible
path in the authenticated UI. Container mounts are configured separately; see
[PROJ-011](../contracts/project-membership.md#proj-011-one-saved-discovery-root-initially).
Removal and other lifecycle details remain open.

2026-11-21: owner selected the four standard Compose filenames for initial
discovery, deferring `.env`-only `COMPOSE_FILE` discovery. This does not change
native resolution of selected projects. The owner also
selected listing a newly discovered folder with malformed or unresolvable inputs
as inactive with a clear resolution error.
For initial root scans the owner chose to skip symlinked child directories and
report the limitation; other symlink cases remain open.
See [PROJ-005](../contracts/project-membership.md#proj-005-discover-compose-projects-rather-than-every-directory).
Compose Specification `03-compose-file.md` at `3a4a6995e4a971f6173dff9130cb3e38e6738651`
names the default and compatibility filenames; it does not prescribe manager
discovery. The selected model loader's `cli.DefaultFileNames` supplies these names
in its own precedence order.

2026-11-20: owner approved [AUTH-006](../contracts/authentication.md#auth-006-bootstrap-env-does-not-reset-persisted-credentials):
bootstrap env seeds initial auth state only; persisted credentials/setup state
remain authoritative across restarts, and recovery/reset is explicit and separate.
No database, recovery tool or interrupted/corrupt-state behavior was selected.

2026-11-19, direct owner conversation, recorded from product baseline `f4d6148`:

- Owner requested app login/auth among the first prototype steps, despite intended
  reverse-proxy/WAF/local-only deployment, with foundations for future methods
  such as OIDC. [AUTH-001/002](../contracts/authentication.md) record that scope
  and ownership direction. "Basic auth" remains ambiguous between HTTP Basic and
  simple form/session login; immediate OIDC was tentative, not approved delivery.
- Owner then selected option A: local username/password form login with
  server-managed sessions first, OIDC later.
  [AUTH-003](../contracts/authentication.md#auth-003-local-form-login-with-server-managed-sessions-first)
  resolves the initial ambiguity without selecting account count, bootstrap,
  recovery, storage/library or session security parameters.
- Owner then chose one administrator for the prototype, explicitly requiring
  correct future multi-account plumbing instead of a singleton implementation
  needing replacement. [AUTH-004](../contracts/authentication.md#auth-004-one-initial-admin-with-multi-user-capable-identity-plumbing)
  records stable internal identity, distinct sessions and one shared access
  boundary, without approving multiple-account UI, RBAC, an identity framework
  or immediate OIDC delivery.
- Owner chose browser setup with an explicit change from the proposed one-time
  setup credential: provision the initial user via Docker/deployment environment
  variables, then require a password update at first login through the setup
  wizard. [AUTH-005](../contracts/authentication.md#auth-005-environment-bootstrap-with-forced-first-login-password-change)
  records the amended flow. Env reapplication/restart and reset/recovery details
  remain unresolved; no real bootstrap secrets or variable names were requested.
- Owner clarified the overall product as a standalone counterpart/clone of the
  Unraid Compose Manager Plus plugin, with a modern interface instead of its
  Unraid-native presentation. This strengthens the plugin's role from case study
  to functional baseline; it does not approve every source draft, legacy naming
  behavior or all-feature first-prototype scope. Existing standalone decisions
  and the bounded local prototype remain in effect. Naming and database details
  are not approved merely by this broader product description.
- Owner subsequently explicitly clarified native naming: UI labels are
  display-only; explicit runtime naming belongs in Compose configuration, not a
  separate manager setting or injected project-name flag. Prototype support for
  an external override is not needed. [RES-001](../contracts/project-resolution.md)
  records this approval, excluding legacy normalization/pinning machinery while
  leaving existing custom-name adoption and native-name changes unresolved.
- Owner then selected native Compose input selection for the prototype over
  implementing ordered-file controls immediately. [RES-006](../contracts/project-resolution.md)
  records that bounded approval; native env/input mechanisms and SDK support
  are not assumed away, and env/profile scope remains separately reviewable.
- Owner preferred selecting a project folder during setup, with possible detected
  location suggestions. Suggestion mechanisms and exact root scope remain open.
- Owner selected automatic listing rather than per-project adoption for listing,
  while requiring activation before management.
- Owner explicitly selected option A in the follow-up manual-Stop scenario:
  activation gates both manual and automatic project changes. These bounded
  approvals are recorded as [PROJ-001/002](../contracts/project-membership.md).
- In the subsequent activation-effects scenario, the owner explicitly selected
  permission-only option A: no Compose run, project-file rewrites or schedule
  enablement. The stated rationale was avoiding unexpected automatic actions.
  [PROJ-003](../contracts/project-membership.md#proj-003-activation-grants-permission-without-applying-changes)
  records this approval without generalizing it into unreviewed automation policy.
- Owner explicitly selected direct-child rather than recursive project-folder
  discovery for now. Interest in nested discovery and UI grouping was not approval
  of either feature. This depth-only decision is recorded as
  [PROJ-004](../contracts/project-membership.md#proj-004-direct-child-project-discovery).
- Owner then selected recognized Compose projects only, not every child directory
  (PROJ-005). The following message added on-demand discovery, optionally during
  setup (PROJ-006), and selecting stack folders one at a time through browsing
  (PROJ-007). These decisions do not determine exact filenames, picker path limits
  or missing/invalid-input behavior. The earlier automatic-inclusion decision
  still applies when a requested scan runs, not to background scanning.
- Owner explicitly added Git-stack capability scope: pulling repository sources,
  private-repository credentials and CI-triggered deployment through webhooks or
  similar integration. [GIT-001](../contracts/git-stacks.md) records scope, not
  detailed authentication, activation, deployment or automation policy approval.
- Owner then clarified that the extra activation gate is only for discovery-added
  stacks. Explicit manual additions and cloning a repository as a new Git stack
  start active; there is no deactivate option. PROJ-002/007 were amended with
  supersession notes and PROJ-008/009 record the explicit entry-path and
  no-deactivation rules. This did not answer the pending per-deployment CI approval
  question or enable CI automation merely through active membership.
- Owner subsequently explicitly selected unattended CI deployment over per-run
  UI approval. [GIT-002](../contracts/git-stacks.md#git-002-enabled-ci-deployment-requires-no-per-run-ui-approval)
  records the scenario: CI deployment already enabled for an active stack, and
  an authenticated, authorized trigger. The stated rationale was that requiring
  per-deployment manual approval defeats CI deployment's purpose. No revision,
  credential protocol or job-concurrency decision was inferred.
- Owner then selected exact-commit CI deployment, asking to use existing provider
  conventions where available rather than invent a universal webhook schema.
  [GIT-003](../contracts/git-stacks.md#git-003-deploy-the-immutable-revision-selected-by-ci)
  records that outcome. Provider/event mapping and authorization remain open;
  research is qualified under [CI revision conventions](#ci-revision-conventions).
- Owner selected GitHub-first CI integration over initial GitHub plus GitLab
  support. [GIT-004](../contracts/git-stacks.md#git-004-github-first-for-ci-deployment-integration)
  records this scope choice, without inferring GitHub-only repository hosting,
  Enterprise support, credential types or a specific GitHub trigger event.
- Owner selected explicit deployment requests from CI over manager deployment
  triggered by configured workflow success alone.
  [GIT-005](../contracts/git-stacks.md#git-005-ci-explicitly-requests-deployment)
  records CI-controlled promotion intent; exact GitHub event/API, authentication
  and delivery semantics were not inferred.
- Owner requested considering the local Compose Specification during contract
  work. The three contract skills now include that evidence step, preserving
  the distinction between normative Compose semantics, implementation support
  and standalone manager/CI policy.
- Owner raised possible backend reuse with the plugin and requested an opinion
  before deciding. The supplied other-agent excerpt is architectural context,
  not fresh implementation evidence, an approved shared-service design or plugin
  migration authorization.
- In follow-up, the owner approved emphasizing maintainability and clear ownership
  rather than building for hypothetical reuse, and said they do not currently
  intend to rebuild the plugin. The bounded
  [planning direction](README.md#maintainability-and-ownership-direction) is clean
  boundaries now, extraction when justified; shared-backend delivery is not a
  product goal. The owner's comment about future native Unraid Compose support
  is context for that preference, not independently verified release evidence.

## Local Compose Contract Reading

Start under `/code/compose_plugin/docs/contracts/`:

- `README.md`: authority, status, ownership and workflow conventions; read.
- `inventory.md`: counts, discovery limitations and approval qualifications;
  opening inventory/progress sections read.
- `sources.md`: current opening source/approval register inspected; not a new
  retrieval of all referenced issues, PRs or forums.
- `project-identity.md`, `stack-registration.md`, `stack-files.md`,
  `stack-lifecycle.md`, `mutation-coordination.md`, `ui-operations.md`: bounded
  purpose, requirements and nearby relevant sections inspected for the reuse map,
  not full independent extraction or enforcement verification.
- `profiles.md`, `state-metadata.md`, `feature-outline.md`,
  `definition-priorities.md`, `compose-manager-plus-forum-research.md`: identified
  follow-up/dependency context; not fully reviewed in this phase.
- Update, automatic-update, retry, build-on-update, editor/history and bulk
  contracts remain outside the first proposed slice.
- Git follow-up: bounded GIT-LIFE/CHECK/DEPLOY/AUTO and CRED-VAULT/GIT sketches
  in `feature-outline.md`, plus Git/storage/credential inventory entries read.
  No Git implementation/caller trace, test execution, historical refresh or
  plugin webhook support verification was performed. These sources identify
  candidate ownership boundaries only; see the
  [Git reuse mapping](contract-reuse.md#git-and-deployment-candidates).

The local collection is not assumed published. The handoff warned that its
previous branch/HEAD was unavailable remotely; availability of the new source
HEAD was not established here. Do not replace these references with fabricated
GitHub blob links. The reuse map provides a self-contained bounded summary, not
a complete source snapshot. Before implementation on another machine, obtain
this pinned checkout or an owner-approved documentation snapshot; recheck
approval and supersession sections there. Do not silently use older origin/dev.

## Foundation Adoption And Live State

2026-11-19, following product checkpoint `68ab9d2`:

- Owner redirected work toward enough foundational contracts for a locally usable
  dashboard, basic Compose actions, manual Update and selected combinations.
  Git Deploy and broader features remain later slices. The owner authorized
  adopting obviously portable source rules and asking about material adaptations.
- [RES-002 through RES-005](../contracts/project-resolution.md) adopt selected
  approved STK-FILES-14/18/13/19 outcomes without plugin tier/path/mechanism scope.
  At that batch's creation RES-001/006 retained proposed identity/default-selection
  choices; subsequent RES-001 naming approval is recorded above. No blanket
  approval of source STK-ID drafts or standalone migration policy is inferred.
- Spec `03-compose-file.md` and `04-version-and-name.md` were read for native
  file/path and top-level project-name semantics. Those chapters do not select a
  standalone registration/pinning workflow or prove SDK invocation equivalence.
- Source `docs/ui-runtime-plan.md`, bounded runtime/transport/recovery passages,
  distinguishes runtime observations, operation results and metrics; it describes
  Nchan WebSocket metrics and proposes shared Docker events with debounced
  invalidations plus authoritative reconciliation. Bootstrap/reconnect refresh
  and rejection of obsolete responses are source design evidence, not a fully
  approved standalone live-state contract.
- Source `nchan/compose_info` producer boundaries were inspected: the CLI stats
  process is given Compose-managed container IDs and publications are coalesced
  instead of broadcasting the whole map per incoming stats line. This mechanism
  is observed evidence, not Go code to import or a selected sampling policy.
- [Official Engine API source](https://github.com/moby/moby/blob/master/api/swagger.yaml)
  was retrieved on 2026-11-19 from a moving upstream branch. The stats endpoint
  `/containers/{id}/stats` streams one container's resource statistics; `/events`
  streams lifecycle events, including container state and health events. No one
  all-container stats endpoint, event-replay guarantee or SDK support matrix was
  inferred. The plugin's one CLI stats process is not equivalent to one Engine
  API stats stream for every container.
- Owner prefers SSE, tentatively described fallback polling and wants later
  UniFi-inspired historical tracing of operations/resource incidents. [LIVE](../contracts/live-state.md)
  records scope/preferences while keeping heartbeat/fallback, collection budgets,
  retention, thresholds and idle collection proposed. Absence of lifecycle events
  is not itself proof of a failed stream. No history backend is selected now.

No source-plugin, Docker, stream/recovery or resource measurements were executed.
This is bounded adoption/research, not full source tracing, a new full-spec audit
or implementation authorization. Unrelated sibling work remains untouched.

## Auth Implementation Brief Research

2026-11-20, documentation inspection only, for the
[proposed first implementation slice](auth-implementation.md):

- The scaffold's Docker and release builds disable CGO and its container runs as
  non-root with read-only root filesystem. Persistent auth will need an explicitly
  writable, correctly owned state location, not a broad permission relaxation.
- `modernc.org/sqlite` package docs identify CGo-free operation; Go module proxy
  metadata returned `v1.62.0` as a candidate. Nothing was installed or compiled.
- SCS README/SQLite-store source documents server-side sessions and `*sql.DB`
  integration; Argon2id helper README documents configurable hashing/verification.
  These are candidate components, not an already-tested compatible dependency set.
- OWASP password-storage guidance lists the proposed 19 MiB/two-pass/single-lane
  Argon2id baseline. Parameters still require target-host benchmarking and bounded
  verification concurrency; the helper's defaults are not assumed suitable.

Links and concrete proposals are in the brief. Source branches/module metadata
are moving research references, not verified/pinned dependencies. Preparing the
brief and delivering the planning branch is authorized; implementation/default
acceptance is a separate explicit gate. No runtime tests were run for this research.

## Authentication Evidence

2026-11-19: scaffold route/configuration and security guidance were inspected;
there is no app login or session enforcement. The owner's reverse-proxy/WAF
deployment context does not select a trusted-header identity protocol or remove
the new [AUTH](../contracts/authentication.md) foundation requirement.

- [RFC 7617](https://www.rfc-editor.org/rfc/rfc7617): HTTP Basic sends Base64
  user/password credentials and is not secure without external transport
  protection such as TLS. Base64 is not encryption.
- [OWASP session management guidance](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html):
  consulted session/cookie and lifecycle guidance when evaluating form/session
  login, including protected transport, cookie protections, renewal and expiry.
  This supports evaluating sessions, not claiming that merely using cookies is
  secure or selecting a session library/storage mechanism.

HTTP Basic is not the same as a simple username/password login page. After the
comparison, the owner approved local form login with server-managed sessions
(AUTH-003) and deferred OIDC. Account/bootstrap, session/security and later OIDC
protocol details remain open. No auth, proxy, browser or credential-security tests
were executed.

## Operation Queue Evidence

2026-11-19, bounded review preceding owner approval of
[OPS-001](../contracts/operation-coordination.md):

- Local Compose `02-model.md` and `deploy.md` at the pinned spec baseline:
  project identity and service rolling-update/rollback parallelism, not a manager
  request queue contract. No inspected passage chooses refusal versus queueing;
  this is not an exhaustive absence claim across all Compose documentation.
- Source `mutation-coordination.md`: distinguishes queue/admission from execution
  ownership and documents immediate busy errors, bounded shell waits and a
  separate background adapter queue. Source guarantees and participant gaps do
  not approve a universal standalone policy. No plugin runtime tests were run.
- [Microsoft queue-based load leveling](https://learn.microsoft.com/en-us/azure/architecture/patterns/queue-based-load-leveling):
  reviewed the published guidance on buffering demand, controlled processing,
  backlog/latency, durability, duplicates and ordering. The retrieved page reports
  source commit `d73cd1632ffa489eff78a16bba4d101c510a1810`. This is architecture
  guidance, not a requirement to use an Azure service or external broker.
- [GitHub Actions concurrency](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-workflow-concurrency):
  read official source/reusable sections describing serialized execution and
  pending work, including default pending replacement and version-qualified queue
  options. Those semantics are comparative evidence, not our ordering or
  cancellation defaults; no universal FIFO guarantee was inferred.

The initial recommendation favored busy refusal for implementation simplicity.
After the owner requested scenarios and evidence, the recommendation changed to
bounded queueing for unattended CI. The owner explicitly approved B, with detailed
queue policies left open. These sources were read, not deployment behavior tested.

## Compose Specification Evidence

### Image Update Check Evidence

On 2026-11-24, the clean local source-plugin checkout at
`9d6b5a6cf9bba3e04de4504d0090d3ed875009ec` was inspected for update checks,
update preparation and rebuild-on-update settings. Source `update-check.md`
UPD-CHECK-11/13 individually approve correspondence with Docker's selected pull
target and explicit unknown when selection is uncertain; the checker has a
documented image-only platform propagation gap. Other source requirements keep
their stated approval qualifications. `StackUpdateService.php` and `Exec.php`
were read for checker entry points; `compose_update.sh` was read for current
preparation behavior, not executed. Source `build-on-update.md` describes a
global default and per-stack inherit/enabled/disabled preference; source
BOU-16/17/18 are individually approved but not verified as fulfilled. No
pull-on-check setting was established by this bounded inspection.

The clean local Compose Specification at
`6b3a2a93e77c30ded1aa8264307e74d1208a6eae` was read in `build.md` (image/build
interaction and `build.pull`) and `container_spec.md` (`pull_policy`). These
describe Compose policies, not a manager checker. The locally installed
`docker compose version` reported v2.24.1; no daemon, actual platform
selection, build, pull or SDK behavior was tested. Product UPD-001 records only
the owner's bounded default and accuracy decision; plugin behavior and optional
preparation settings are not automatically adopted.

The owner subsequently selected pull-on-check preparation without applying it
to the existing container, and emphasized matching Docker's actual architecture
variant selection. Source `update-check.md` links the reported
[mstrhakr/compose_plugin#201](https://github.com/mstrhakr/compose_plugin/issues/201):
its reported repeated positives motivate parity tests, but its diagnosis is not
independently verified. Source UPD-CHECK-11/12/13 distinguish actual selection,
established fallback and explicit uncertainty; no live parity test was executed
in that contract review. The owner requested consulting source contracts rather
than source-plugin code for subsequent refinement.

The owner then selected a global default and per-stack inherit/on/off choices
for pull-on-check. [UPD-003](../contracts/image-updates.md#upd-003-pull-on-check-setting-inheritance)
records that decision separately from the source plugin's rebuild preference.

After reviewing the source BOU contract's proactive-build meaning and
limitations, the owner selected an Off default for this product under
[UPD-004](../contracts/image-updates.md#upd-004-rebuild-on-update-default).
The source's exact fallback and Compose-policy choices remain separate review
questions.

The owner also selected global-default and per-stack inherit/on/off choices for
rebuild-on-update; [UPD-005](../contracts/image-updates.md#upd-005-rebuild-on-update-setting-inheritance)
records this without adopting the source's remaining build policies.

The owner selected the existing pull-on-check setting for an accurately
identified newer build base; [UPD-006](../contracts/image-updates.md#upd-006-pull-on-check-for-a-newer-build-base)
distinguishes base download from rebuilding or applying an app image.

The owner stated that explicit Compose-file options always take precedence
over manager preferences. [RES-007](../contracts/project-resolution.md#res-007-explicit-compose-options-take-precedence)
records that general direction and the reviewed `build.pull: false` build
scenario, without treating it as a decision about separate check-time downloads.

The owner separately confirmed a conservative UPD-006 rule: with explicit
`build.pull: false`, pull-on-check does not automatically download a newer
build base. This manager policy is not a claim that the Compose option prohibits
a separate pull.

For the owner's follow-up about profiles, source `profiles.md` and
`update-execution.md` were inspected at the same plugin revision. Source
UPD-RUN-13 individually approves not creating never-deployed services during
Update or Force Update; its approval does not settle every profile or stopped
container detail. Source STK-PROFILES-05 proposes selecting Update/check scope
from existing containers rather than saved profile defaults or history; the
source contract distinguishes that proposal from individually approved rows.
The owner subsequently selected the same-profile manual Update example;
[UPD-007](../contracts/image-updates.md#upd-007-manual-update-does-not-deploy-a-new-profile-service)
records that bounded standalone decision, not the broader source proposal.
The owner next selected preparation without changing a separate stopped
container during manual Update; [UPD-008](../contracts/image-updates.md#upd-008-manual-update-of-a-separately-stopped-service)
records the bounded source UPD-RUN-27 outcome without adopting its opt-in.
On 2026-11-25 the owner also selected eligible image preparation without
starting containers when the entire stack is stopped; [UPD-011](../contracts/image-updates.md#upd-011-manual-update-of-an-entirely-stopped-stack)
records that separate scenario without deciding all image eligibility or
failure behavior.
The owner next selected stopping a two-service manual Update before changing
containers if one image download fails after the other succeeds, retaining the
downloaded image and reporting the failure. [UPD-012](../contracts/image-updates.md#upd-012-stop-stack-update-after-image-preparation-failure)
records this bounded failure scenario, not rollback or all failure handling.
The owner next selected stopping further update work after an application
failure with partial changes, but explicitly requires an in-progress Compose
operation to finish first. [UPD-013](../contracts/image-updates.md#upd-013-application-failure-after-partial-update)
records this scenario without implying automatic rollback.
Previously, the owner distinguished the targeted action as service-level and Pull
and Up as stack-level, tentatively suggesting the latter is always shown.
[UPD-009](../contracts/image-updates.md#upd-009-separate-service-and-stack-action-scope)
records the scope distinction, not a visibility rule. Source OPS-LIFE-04
proposes image-preparing Up over selected deployment scope; source OPS-LIFE-13
individually approves a bounded service-isolation guarantee.
The owner then selected deployment scope for stack Pull & Up in the reviewed
selected-profile scenario; [ACT-001](../contracts/stack-actions.md#act-001-selected-deployment-scope-for-pull-and-up)
records that outcome without adopting source preparation details.
For a subsequent service-action question, Compose Specification
`workload_spec.md` (`depends_on`) was read at the same clean revision:
short syntax requires dependencies to start; `service_healthy` explicitly
requires health, and `service_completed_successfully` requires successful
completion. Local Compose CLI v2.24.1 help was read for `up --no-deps`,
`--wait` and recreation options. No Docker operation was run; this does not
verify SDK behavior or decide service-action dependency policy.
The owner subsequently selected native Compose dependency behavior, with a
warning that dependencies might also change, for the service update-and-start
action. [UPD-010](../contracts/image-updates.md#upd-010-native-dependencies-for-service-up)
records the deliberate departure from source OPS-LIFE-13's service isolation.
The owner next selected on-demand container log viewing with background
collection Off and requested a separate activity section for disconnects and
manager actions. [LIVE-005/006](../contracts/live-state.md#live-005-on-demand-container-logs-with-collection-off)
record these directions without deciding stack aggregation or activity retention.
The owner then selected native Compose logs behavior for a stack's live log
view, and requested a later cross-stack live logs page with filtering and
search. [LIVE-007/008](../contracts/live-state.md#live-007-stack-logs-follow-compose-logs)
record the bounded decisions. Local Compose CLI v2.24.1 `logs --help` confirms
the command's positional arguments are service names and `--follow` streams;
no actual logs or SDK parity were verified.
The owner next selected confirmed Down-then-folder deletion for an in-root
project including its nested data. [PROJ-012](../contracts/project-membership.md#proj-012-confirmed-stack-and-folder-deletion)
records the bounded standalone decision and source STK-LIFE-10/12 provenance;
external paths, runtime coordination and other removal policies remain open.
When asked about a separate non-destructive removal/exclusion capability, the
owner saw no need to hide or ignore a stack. Defer that capability rather than
adding persistent scan exclusions; existing discovery rules remain unchanged.
The owner next explicitly excluded Delete from the same-stack waiting queue,
proposing a force option to cancel running actions instead.
[OPS-003](../contracts/operation-coordination.md#ops-003-ordinary-delete-does-not-queue)
records ordinary busy refusal. The owner described a forced Delete interaction:
confirmation, visible stopping and deletion progress, and a cancellable Delete
request that does not interrupt action-stopping work.
[OPS-004](../contracts/operation-coordination.md#ops-004-forced-delete-progress-and-cancellation-direction)
records that direction. The owner subsequently chose to allow cancellation while
Down runs, followed by a short buffer after cancellation is disabled and before
folder deletion; approximately 200 ms was suggested, not fixed. Race handling
was subsequently refined as an atomic server decision between accepting
cancellation and reaching the cutoff, with late cancellation reported.
The owner corrected the response-timeout choice to 30 seconds, then skip folder
deletion and report an error if no browser response arrives; no response does
not establish disconnection. The owner simultaneously deferred Delete from the
initial basic-actions slice in favor of Up, Down, Restart and Update, with
possible additional basic actions. The owner then agreed to include Stop and
Start, with the basic distinctions recorded in
[ACT-002](../contracts/stack-actions.md#act-002-initial-basic-actions-and-startstop-distinction).
Local Compose CLI v2.24.1 `down`, `stop` and `start` help was consulted without
running Docker operations. The owner selected ordinary Down's reviewed
container/network removal and folder/volume/image preservation in
[ACT-003](../contracts/stack-actions.md#act-003-ordinary-down-preserves-files-volumes-and-images),
and requested network, image and volume management areas as important later
goals. The owner then selected native Restart rather than recreation;
[ACT-004](../contracts/stack-actions.md#act-004-native-restart-of-existing-containers)
records the bounded choice and source OPS-LIFE-15 qualification. Local Compose
CLI v2.24.1 `restart --help` was consulted without executing a lifecycle
operation. The owner next selected native Compose reconciliation for ordinary
Up and then selected an initially unchecked force-recreate control in its
confirmation;
[ACT-005](../contracts/stack-actions.md#act-005-ordinary-up-uses-compose-reconciliation)
records ordinary Up, and
[ACT-006](../contracts/stack-actions.md#act-006-optional-force-recreation-in-manual-up)
records the manual option with source OPS-LIFE-16/17 provenance. Local Compose
CLI v2.24.1 lifecycle help was consulted without executing an operation.
The owner then selected an initially Off wait-for-running/healthy Up option and
requested configurable global defaults for action-dialog options, including
force recreation. [ACT-006](../contracts/stack-actions.md#act-006-optional-force-recreation-in-manual-up)
now supersedes its earlier fixed Off per-invocation default, and
[ACT-007](../contracts/stack-actions.md#act-007-optional-wait-for-running-or-healthy-in-manual-up)
records the bounded wait option. The owner also suggested a separate Recreate
action, then clarified on 2026-11-25 that this was a misspeak: retain only the
Force recreate option in the Up confirmation.
The owner later selected retaining the effective options confirmed for an
accepted manual job, even when inherited defaults change before it starts.
[OPS-013](../contracts/operation-coordination.md#ops-013-confirmed-manual-job-options)
records that queue boundary without deciding future background or CI settings.
The owner then selected stopping a queued manual Up for reconfirmation when
its Compose file's image reference changes before execution.
[OPS-014](../contracts/operation-coordination.md#ops-014-reconfirm-queued-up-after-image-reference-changes)
records that scenario without deciding every input change or action.
The owner then selected pausing an edited stack's queue for any stack edit
until built-in editing exists, rather than considering only the proposed Down
example. [OPS-015](../contracts/operation-coordination.md#ops-015-pause-an-edited-stacks-queue)
records the affected-stack pause. The owner then selected one confirmed Resume
for waiting jobs rather than per-action reconfirmation, superseding OPS-014,
and preferred a brief pause reason rather than structured change review. The
owner clarified that the trigger is specifically any change to the resolved
Compose configuration, rather than every file write. Future settings and
confirmation options, change detection and other recovery details remain open.
The owner next selected pausing the affected stack when a queued action's
Compose configuration cannot be resolved, rather than failing that job.
[OPS-016](../contracts/operation-coordination.md#ops-016-pause-when-queued-action-inputs-cannot-resolve)
records fixing the resolution issue and confirming Resume without claiming an
unresolved configuration changed. On 2026-11-26 the owner superseded OPS-015/016
for initial confirmed manual action jobs with OPS-017's saved resolved snapshots;
the preceding sequence is retained as historical provenance.
The owner stated that two managed folders intentionally sharing a Compose
project name should not be blocked solely for the duplicate, and tentatively
suggested a prominent warning, possibly limited by activation. The owner
subsequently accepted a prominent warning on an activated stack when any other
known managed folder, including an inactive one, shares its project name on
the same engine.
[RES-008](../contracts/project-resolution.md#res-008-intentional-shared-compose-project-names)
records the bounded non-blocking choice; LIVE-004 owns the warning.
Shared-project coordination remains open.
On 2026-11-25 the owner selected bounded manual-job output replay while running
and for a one-hour prototype window after completion, with truncation indicated.
The owner described one hour as the prototype default for most things and longer
retention through TimescaleDB as a later direction, not a blanket rule for all
data types. The owner later reconsidered one hour as a default for most data,
considered 24 hours or size/entry limits, and requested revisiting other
retention decisions while noting that one hour makes sense for raw metrics.
The owner subsequently selected up to 24 hours for completed job output under
its existing size limits, then up to 24 hours for container logs under their
existing storage budget. The owner also selected up to 24 hours for container
state-change and event history while preserving the separately approved
pre-window state baseline, then selected bounded early state/event eviction
under pressure. The current implementation still enforces one-hour log and
state/event retention.
[OPS-005](../contracts/operation-coordination.md#ops-005-bounded-manual-job-output-replay)
records this without adopting the source plugin's terminal or retention
mechanisms. Source `ui-operations.md` was consulted for viewer independence
and missing-output qualifications. The owner then selected both per-job and
overall output limits, with a 1 MiB per-job limit and a 32 MiB starting total
storage target. The owner later selected a dedicated SQLite output database
shared by all jobs, rather than sharing an existing database or creating one
per job. Total-budget enforcement remains open; the target is not a verified
filesystem quota.
The owner selected oldest completed-job output before running-job output in
the reviewed total-pressure scenario, with truncation indicated and job status
retained. The owner then requested FIFO handling, avoiding readily identifiable
blank lines and repeated copies of replace-in-place progress. The owner
subsequently clarified that global FIFO supersedes completed-output priority:
discard oldest retained output first regardless of job state. The owner also
selected continuing an already running action with a warning when output
storage fails, without inferring the action's result from output loss.
The owner next selected access to retained completed output after application
restart without automatically reopening its viewer, and requested access to
the latest command output from stack and container details. OPS-005 records
the bounded restart behavior; [LIVE-009](../contracts/live-state.md#live-009-last-command-output-in-resource-details)
records drawer access; the initial approval left resource-to-job association
open.
On 2026-12-08 the owner approved output access following current signed-in
access to registered projects, enforced through one replaceable project-access
check; a general RBAC system is deferred until its permission model is designed.
The owner also selected the exact manager-visible registered folder path for
stack-to-job association, independent of host bind-source paths, and confirmed
that a container links only when its Compose project association resolves to
one registered stack; ambiguous matches do not expose or combine output.
The owner next selected an interrupted/unknown outcome, fresh stack
observation and no automatic rerun if app restart interrupts observation of
a running Up and its outcome cannot be confirmed.
[OPS-006](../contracts/operation-coordination.md#ops-006-unknown-manual-job-outcome-after-app-restart)
records that bounded scenario, informed by source UI-OPS-11 without adopting
its receipt mechanism.
The owner next selected reporting a manual Restart queued behind that Up as
not run after app restart, without automatic resumption, when it is confirmed
not to have begun. [OPS-007](../contracts/operation-coordination.md#ops-007-confirmed-unstarted-manual-restart-after-app-restart)
records this scenario without deciding queued CI or uncertain-start recovery.
The owner then requested a bounded block on new same-stack actions while the
earlier work may still run, rather than an indefinite lock, and selected an
explicit administrator override after an overlap warning if the check times
out. The owner selected 30 seconds before offering that override, or earlier
release when the work is confirmed stopped. Override interaction remains open;
elapsed time does not establish that the earlier work stopped and does not
automatically dispatch another action.
The owner then proposed a global queue with user-controlled pause, resume and
removal after restart.
For global concurrency, the owner selected Low/Medium/High worker presets of
1/2/4 plus Custom and requested Go workers consuming the queue.
[OPS-008](../contracts/operation-coordination.md#ops-008-global-queue-worker-concurrency-direction)
records that direction while leaving Custom bounds, unlimited concurrency and
queue ordering open. The owner then selected designing the shared queue for
future background jobs, including checks and updates, without bringing those
jobs or their scheduling policies into the initial action slice.
The owner subsequently selected starting the global queue paused after app
restart, retaining recoverable pending jobs for individual removal or
explicit resumption. OPS-007 supersedes its earlier discard/not-run decision.
The owner next selected warning on queue resumption when an earlier action's
outcome is unknown, replacing the previously selected 30-second check and
separate override. Resumption may overlap with work whose status is unknown;
the uncertain action is not automatically retried. The owner also selected
pausing new job starts during normal operation without cancelling already
running actions.
The owner subsequently clarified that the default recovery pause applies only
to affected stacks, not the global queue, and requested a setting with pause
by default and possible automatic retry or skip-and-continue choices. The
owner then selected Skip and continue without retry, retaining and displaying
the unknown outcome while later actions may proceed. Automatic retry and other
safety details remain to be refined. The owner also requested a historical
queue or equivalent view for reviewing past job status and outcome;
[OPS-012](../contracts/operation-coordination.md#ops-012-historical-job-outcomes)
records this without deciding its retention or storage.
The owner later selected up to 24 hours of completed job history, with a
separate cap of 10,000 completed records, oldest-first removal and visible
shortening under pressure. This entry cap is separate from output bounds and
is not a hard disk-size quota. The owner selected retaining output and enough
identifying metadata under its independent bounds when the history cap removes
a job record; the removed outcome is not thereby guaranteed available.
The owner then selected oldest-eligible queue scheduling that skips busy stacks
and requested Force stop for running jobs and Force start or Move to top for
pending jobs, likely using a details drawer. Those controls' effects and safety
boundaries remain under review. The owner favored Move to top and selected
cancelling and confirming stop before Force start when possible, with a
configurable wait and an explicit choice to proceed if stopping remains
uncertain. [OPS-009](../contracts/operation-coordination.md#ops-009-pending-job-priority-and-force-start-direction)
records the bounded direction. The owner then selected 30 seconds as the
initial global default for the configurable wait; its allowed range remains
undecided. The owner selected keeping other same-stack jobs pending while the
force-started job takes priority rather than removing them. The owner also
selected allowing the selected Force start job to run while the global queue
remains paused, without resuming other queued jobs.
The owner selected warning at 64 pending jobs and a ceiling of 1,024 pending
jobs, and requested global settings for startup queue state and retrying
partially finished actions. Those settings do not yet change the approved
affected-stack-pause/no-automatic-retry defaults. The owner proposed guarding against
background jobs accumulating while paused, then selected at most one pending
instance per scheduled task and target, with configurable repeat handling
defaulting to no change in queue position.
[OPS-011](../contracts/operation-coordination.md#ops-011-duplicate-pending-background-jobs)
records the direction; promotion ordering and running-job cases remain open.
The owner also proposed a setting to place new actions at the top or bottom of
the queue, then selected Top/Bottom with Bottom initially and same-stack
ordering preserved. The owner also requested per-stack pending limit and
overflow settings, suggesting one pending job by default and replacement or
warning as possibilities; those details remain under review. The owner then
selected global defaults with per-stack overrides for placement and pending
limit, and requested reuse of meaningful preset/Custom controls in global
settings without requiring every option or a stack-level slider. The owner
subsequently selected one pending action per stack as the initial default and
clarified that scheduled background jobs do not consume that manual-action
slot. The owner then selected warning and rejection as the default when that
manual slot is full, then clarified that the warning should show the pending
action and offer to cancel it and queue the new one instead. CI treatment,
alternate overflow policies and selection among multiple pending jobs remain
open.
The owner next selected confirmed Force stop for running jobs, with a warning
about partial effects and truthful stopping/uncertain status.
[OPS-010](../contracts/operation-coordination.md#ops-010-force-stop-a-running-job)
records that bounded direction without adopting source cancellation mechanisms.
The owner next chose a link from a container's associated stack to the stack
details drawer rather than showing stack-wide output in the container drawer.
LIVE-004/009 record this navigation direction; the current container
drawer displays its project label as text, not this new navigation.
The Delete timeout's relationship to viewer-independent jobs and force-path
safety remains for later review.

Bounded reading on 2026-11-19 at the clean local spec revision above:

- `03-compose-file.md`: preferred/default Compose filenames, ordered merging and
  relative paths based on the first Compose file's parent directory.
- `14-include.md`: included models have their own project-directory/path and
  interpolation environment semantics; include recursion is not filesystem
  discovery recursion or a manager membership policy.
- `build.md`, opening sections through Git context syntax: Git URLs can identify
  a ref and subdirectory for build context. This is not a manager stack-cloning
  API, webhook revision protocol or guarantee of fully reproducible deployment.
- `deploy.md`, opening purpose/attributes: optional service resource/platform
  deployment settings, not an external CI trigger format or approval workflow.

No CI webhook contract was found in the inspected sections; this is not a claim
of exhaustive absence across every spec file. The selected SDK/CLI's actual
support still needs independent validation. No new filename, merge, include or
build policy is approved merely by reading these sections.

On 2026-11-24, `15-profiles.md` was consulted at local Compose Specification
revision `6b3a2a93e77c30ded1aa8264307e74d1208a6eae`. It describes model
selection and explicit service targeting, not a manager profile-selection
policy or evidence of actual SDK/CLI support.

## CI Revision Conventions

Official sources retrieved on 2026-11-19; moving upstream branches, not pinned
provider/schema versions or runtime integration verification:

- [GitHub REST API schema](https://github.com/github/rest-api-description/blob/main/descriptions/api.github.com/api.github.com.json):
  `workflow-run.head_sha` identifies the head commit for the workflow run;
  `deployment.sha` is the commit and `deployment.ref` may be a branch, tag or SHA.
  These object schemas identify fields, not every webhook's envelope or proof
  that a workflow checked out and tested the same source revision.
- [GitLab webhook events](https://github.com/gitlabhq/gitlabhq/blob/master/doc/user/project/integrations/webhook_events.md#pipeline-events):
  pipeline events describe status changes; the example `object_attributes`
  includes `sha`, `ref` and `status`. A generic pipeline event is not by itself
  authorization or a command to deploy.

Use the supported integration's event-specific metadata rather than inventing
one universal provider payload. Bind the intended repository and immutable
revision, and separately define trusted sender, event/success selection and
authorization. Ordinary push events and arbitrary SHA fields do not establish
passing CI. This research supports GIT-003's existing owner-approved intent; no
provider adapter, webhook endpoint, protocol or automatic fallback was implemented.

## Network Evidence

Under `/code/docker.networks` inspected `README.md`, `docs/pages-inventory.md`
and bounded entrypoint/function evidence from
`source/docker.networks/include/ExecFunctions.php`, including action dispatch,
protection, deletion, connect/disconnect and template-persistence handoffs.
Identified `tests/template-persistence.php`; did not execute it or trace every
function/caller. The plugin documents network management, not a volume manager.
Current behavior is evidence, not standalone approval.

## SDK Research Baseline

Official entry points:

- <https://docs.docker.com/compose/compose-sdk/>
- <https://github.com/docker/compose>
- <https://github.com/compose-spec/compose-go>
- <https://docs.docker.com/reference/api/engine/>

The official documentation links above came from the handoff; they were not a
fresh full documentation audit. GitHub latest-release API and fixed upstream
Compose module manifest were checked directly on 2026-11-19:

- Compose latest normal release: `v5.8.0`, published 2026-11-17.
- compose-go latest normal release: `v2.17.0`, published 2026-11-16.
- <https://github.com/docker/compose/blob/v5.8.0/go.mod> declares module
  `github.com/docker/compose/v5`, Go `1.26.11`, compose-go/v2 `v2.17.0`,
  Docker CLI `v29.10.0+incompatible`, Moby API `v1.57.0`, Moby client `v0.6.3`
  and BuildKit `v0.33.1`.
- The scaffold uses Go `1.27.4`; satisfying the declared minimum does not prove
  third-party embedding, dependency resolution, helper availability or runtime fit.

Do not independently pick unrelated latest CLI/Engine module versions. During
the authorized spike, inspect official SDK examples and module replacement/vendor
constraints, choose coherent exact versions, inspect licensing/security, run
`go mod tidy` and actual compile/tests, and establish required external tooling
for the chosen operations (build, auth helpers, SSH, etc.). No Compose/Engine
dependency or SDK build was added/run in this phase. Recheck upstream before
the spike; these versions are research evidence, not permanent product pins.

## Observability Overlay Layering Report (2026-12-02)

The owner reported timeline detail layering defects and supplied three cropped
screenshots showing chart and record content painting above hover details.
Unchanged, SHA-256-verified copies are private in ignored `scratch/ui-references/`
as `observability-layering-tooltip-over-record.png`,
`observability-layering-chart-over-tooltip.png` and
`observability-layering-tabs-over-tooltip.png`. Do not commit or publish them.
This is a presentation correction to the existing LIVE timeline interactions,
not approval for new collection, retention or action behavior.

The owner then reported text selection interrupting timeline dragging and a
history warning despite populated charts. The additional unchanged screenshot
is private as `observability-history-warning-with-populated-charts.png`
(SHA-256 `a792392e393878381d941ec765ac4085fe19ec92b28144755087e32ec9f2c8c9`).
Read-only inspection confirmed deployed revision `394e0a2` and repeated identity
lookup errors `disk I/O error (6410)` in 83–396 ms without history deadlines.
The pinned SQLite source defines this as `SQLITE_IOERR_GETTEMPPATH`. The
deployed read-only scratch image has no temporary mount. A separate disposable
container with synthetic log history reproduced the same error; deployed
configuration, data and processes were not changed during investigation.