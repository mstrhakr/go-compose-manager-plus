# Contract Reuse Map

**Status:** Candidate mapping, 2026-11-19. Not a standalone approved contract,
compliance assessment, full extraction or implementation authorization.

The local source collection reports 55 candidates, 17 detailed/partial drafts,
zero wholly approved contracts and zero fully verified contracts. Individual
approved entries inside drafts retain their source scope. Source approval and
standalone adoption are separate decisions. No standalone behavioral requirement
is approved merely by appearing here.

The [source register](sources.md) pins the inspected checkouts. Source IDs remain
unchanged in this map; adopted standalone requirements should receive their own
stable IDs and link back here. Preserve Observed, Documented intent, Proposed,
Approved and Verified as distinct labels. Do not make unpublished GitHub links.

## First Connected Slice

Current adoption starts in [RES](../contracts/project-resolution.md): selected
portable outcomes from approved STK-FILES-13/14/18/19 are adopted under the owner's
reuse direction. Source qualifications are retained; Basic/Advanced, Unraid path
rules and reopened exact-list proposals are not imported. RES-001 now records
approved native/file-based runtime naming with display-only UI labels and no
manager name override for the prototype. RES-006 now approves native selection
first, deferring manager ordered-file controls without disabling native input
mechanisms. Identity/adoption edge cases and env/profile details remain open.
[LIVE](../contracts/live-state.md) records
dashboard scope and SSE preference separately from unapproved recovery mechanics.

| Source boundary / IDs | Inspected source status | Portable candidate / proposed acceptance evidence | Standalone adaptation or unresolved choice |
| --- | --- | --- | --- |
| STK-ID-01/02/07/11 | Draft; 02's saved-pin trust policy individually approved in plugin | Distinguish registration/display/path/runtime identity; preserve explicit identity across display rename; unresolved identity cannot silently retarget an action. Test two projects, rename, daemon failure and missing inputs. | No legacy-plugin naming/migration rules imported. Decide name precedence, explicit adoption, duplicates and retargeting/active-work policy. Saved metadata is not proof of Docker ownership. |
| STK-LIFE-01/02/03/05/08/11/14/18 | 01/02/03/05/08 proposed; 11/14/18 approved in plugin | Discovery/listing is distinct from deployment and ownership of existing files. Source-approved 11 says no silent placeholder in an external folder; 14 keeps an unconfigured registration visible; 18 uses directory discovery for plugin membership. | Standalone [PROJ-001/002/003](../contracts/project-membership.md) approve automatic listing beneath the selected root, initially inactive, with permission-only activation before manual or automatic changes. Activation does not run Compose, rewrite project files or enable schedules. Exact discovery/storage rules remain open. Decide empty-directory support, collisions and removal separately from plugin Delete's Down-plus-folder-delete policy. |
| STK-FILES-01/02/03/07/11/13/14/18/19 | 01/02/03/07/11 proposed; 13/14/18/19 approved with source qualifications | Keep source location separate from input selection; preserve native path anchors, file order, explicit env selection and precedence. Missing explicitly selected env blocks action rather than falling back; changing a reference alone does not edit sources. Test spaces, external paths, overrides, COMPOSE_FILE, missing files and independent interpolation env. | Do not import Git env precedence, `/mnt`/`/boot` allowlists, Basic/Advanced mode or managed label layers. Decide exact configuration fields and native default behavior before coding. Do not freeze discovery into an allegedly equivalent manual list. |
| STK-PROFILES | Draft; not fully reviewed in this staging pass | Distinguish available, configured, invocation-selected and historical profiles. Acceptance needs profile-disabled services and no silent expansion of action scope. | Full source requirement selection is pending; no invented profile IDs/defaults or automatic selection. Review this boundary before approving the first action contract. |
| OPS-LIFE-01/02/03/04/05/06/07/10/14 | Draft candidate wording, with subsequent source decisions | Give Up and Stop deliberate, native meanings; distinguish Stop, Down, Restart, recreate and Update. Assert selected-project effects and absence of unexpected teardown/volume deletion. | Up may pull/build under native Compose policy: decide this explicitly, do not claim a universal no-network guarantee. Initial proposed actions are Up/Stop only, not Update or Down. Inspect full affected requirements before action implementation. |
| STATE-LOCK-01/02/03/09/10/11 | Draft proposals with documented participation limits | One mutation owner per coordination domain; recheck identity/eligibility under ownership; stale checks cannot publish as current. Test same-project contention, different-project policy, failure and removal/recreation interleavings. | Exact lock/storage/queue/restart model is open. Project locks alone do not coordinate shared networks/volumes/files or external clients. Plugin locks/epochs are mechanisms, not mandatory Go APIs. |
| UI-OPS-01/02/05/07/09/11 | Draft, not whole-contract approval | Accepted, queued, running, completed, failed and unknown are not interchangeable. Viewer closure/timeouts do not manufacture completion. Test reconnect, delayed callbacks, rejected dispatch, restart and same-name recreation. | SDK progress is not a shell exit-code/PTY protocol. Define owned jobs and terminal outcomes appropriate to the SDK; retention/cancellation/durability remain decisions. |
| STATE-META | Partial draft with individual source decisions | Keep authoritative registration/job state distinct from cached runtime projection; unavailable is not empty. Enumerate publishers, readers, invalidators and cleanup. | Select actual requirements only after deciding what state exists. Plugin icon caches and cleanup ratios are not MVP requirements. |

Only bounded portions were inspected. This is not a claim that every row's full
document, implementation, callers, tests or approval history was traced. In
particular profiles and state metadata remain dependency-review gates. Source
tests were not executed as part of this staging task.

Standalone follow-up in [PROJ-005/006/007](../contracts/project-membership.md)
narrows root-scan eligibility to recognized Compose projects, makes discovery
on-demand or optional during setup, and adds individual folder selection without
a prerequisite scan. PROJ-001's automatic inclusion applies when a requested
scan runs, not continuously. The plugin's directory membership is not adopted
as a rule to list arbitrary data folders. The owner selected the four standard
Compose filenames for initial discovery and deferred `.env`-only `COMPOSE_FILE`
discovery; other recognition details and picker path policies remain open.

Standalone [OPS-001](../contracts/operation-coordination.md) now owns approved
bounded same-stack queueing and serialized execution for manual/CI mutations.
Source STATE-LOCK's mixed busy errors and waits are evidence, not adopted
timeouts or queue mechanisms. Detailed ordering, cancellation, full-capacity,
restart and participant/revalidation rules remain open.
OPS-021 subsequently adds the owner-approved one-hour confirmation lifetime,
protected retry-record retention and rejection when protected canceled history
fills its cap. This standalone decision does not import plugin receipt semantics.

On 2026-11-26 OPS-018/019/020 and amendments to OPS-008/009 settle the initial
execution domains, failure/durability, snapshot protection, worker defaults and
bounded Force start. Future-job and external-client policies remain distinct.
Standalone [OPS-017](../contracts/operation-coordination.md#ops-017-confirmed-resolved-configuration-snapshots)
now owns confirmation-time resolved snapshot comparison and saved configuration
execution for initial manual jobs. It supersedes OPS-015/016's later-source
pause/re-resolution for that scope, without adopting plugin snapshot mechanisms
or deciding background/CI policy. Runtime eligibility and identity-transition
decisions remain distinct from frozen configuration.
The internal admission foundation now persists matching confirmed snapshots
and effective options, with transactional capacity/replacement and pending
shared-lane ordering tests. This is bounded implementation evidence, not
source-plugin adoption or verified scheduler/executor/UI behavior. Internal
normal-job reservations, durable failure pauses and explicit interruption marking
now have separate focused evidence. A bounded internal scheduler consumes these
primitives through controlled executors, with event-driven wakeups, transient
global pause/resume and latched coordination failures. Production startup now
wires the scheduler and guarded Update executor, and the authenticated manual
Update confirmation, diff and accepted-job progress UI are in progress.
Synthetic browser/CSP coverage exists, but live Docker verification remains absent; this does not establish
whole-contract fulfillment. See the
[verification record](../verification.md#durable-action-pause-foundation).
Standalone [LIVE-010](../contracts/live-state.md#live-010-read-only-resolved-configuration-diff-on-reconfirmation)
owns the read-only resolved snapshot diff for OPS-017 reconfirmation, allowing
full values for the signed-in administrator without logging or caching. The
owner requested a larger modal on 2026-12-09; notifications are deferred.
This is not source-plugin editor
adoption or approval to implement full editing.
Standalone [OPS-002](../contracts/operation-coordination.md#ops-002-manual-jobs-independent-of-their-viewer)
also approves manual jobs independent of their viewer with immediate optional
live output, without adopting source terminal or retention mechanisms.

Standalone [UPD-001](../contracts/image-updates.md#upd-001-check-only-default-and-accurate-pull-target)
records check-only defaults and accurate Docker pull-target correspondence.
Source UPD-CHECK-11/12/13 support this bounded decision; source-platform limits,
other proposed checker rows and rebuild-on-update policy are not wholesale
standalone approvals. [UPD-002](../contracts/image-updates.md#upd-002-pull-on-check-prepares-without-applying)
approves a bounded prepare-without-apply scenario.
[UPD-003](../contracts/image-updates.md#upd-003-pull-on-check-setting-inheritance)
selects inheritance for pull-on-check only; builds, other settings and update
execution remain open. [UPD-004](../contracts/image-updates.md#upd-004-rebuild-on-update-default)
selects an Off default for proactive rebuilding, not the source plugin's
complete build or fallback policy. [UPD-005](../contracts/image-updates.md#upd-005-rebuild-on-update-setting-inheritance)
selects global-default and per-stack inheritance for rebuilding.
[UPD-006](../contracts/image-updates.md#upd-006-pull-on-check-for-a-newer-build-base)
uses pull-on-check for a bounded base download without claiming the app is built.
[RES-007](../contracts/project-resolution.md#res-007-explicit-compose-options-take-precedence)
records the owner's broader Compose-option precedence over manager preferences,
including the source BOU-18 `build.pull: false` scenario.
[UPD-007](../contracts/image-updates.md#upd-007-manual-update-does-not-deploy-a-new-profile-service)
adopts the bounded manual same-profile case from source UPD-RUN-13 without
settling Force Update or the rest of source profile targeting.
[UPD-008](../contracts/image-updates.md#upd-008-manual-update-of-a-separately-stopped-service)
adopts the source UPD-RUN-27 preparation-only default for a separately stopped
service, without adopting its include-stopped option.
[UPD-014](../contracts/image-updates.md#upd-014-select-runtime-targets-at-start-and-narrow-before-application)
adds execution-start runtime selection and narrowing-only pre-application
revalidation for ordinary manual Update, without broad source-plugin profile,
dependency or mixed-replica adoption.
[UPD-015](../contracts/image-updates.md#upd-015-include-defined-running-services-from-inactive-profiles)
adds defined running inactive-profile services to Update's application scope,
without adopting STK-PROFILES-05 wholesale or changing Up profile selection.
[UPD-016](../contracts/image-updates.md#upd-016-prepare-eligible-images-across-all-defined-services)
extends eligible preparation to all defined services, including inactive and
never-deployed ones, for later Up/create use without changing native Start.
[UPD-017](../contracts/image-updates.md#upd-017-non-application-preparation-failures-do-not-block-ready-targets)
allows ready application despite non-application preparation failures, with
explicit incomplete-preparation reporting; UPD-012's application-target
preparation barrier remains.
[UPD-018](../contracts/image-updates.md#upd-018-guarded-running-copy-and-dependency-application)
guards running-copy-only application and no dependency expansion; unsupported
safe execution must be reported, not replaced with Up.
[UPD-019](../contracts/image-updates.md#upd-019-regular-read-only-checks-cover-available-in-root-stacks)
selects all available registered stacks in the current root for regular
read-only checks, including inactive stacks. It is a standalone owner decision,
not adoption of plugin scheduling defaults; cadence, evidence retention,
coordination and inline presentation remain to refine. UPD-020 subsequently
selects an initial configurable six-hour interval managed in Settings, without
adopting plugin scheduling or lifecycle behavior.
UPD-021 selects regular checks On by default for new installations, with an Off
control. UPD-022 extends the On default to existing installations without a
preference.
UPD-023 selects an immediate first check when enabled stacks become eligible,
including newly found stacks before they join the bulk schedule. UPD-024
preserves the schedule across restarts and checks promptly if overdue.
UPD-025 requires shared checking status and refusal with a warning for stale
manual duplicates of a running regular check; other concurrency remains open.
UPD-026 retains an earlier published-image difference as stale with its checked
time and failure indication after a subsequent regular check fails.
UPD-027 allows the inline Update action in that prior-positive scenario without
changing existing action safety, confirmation or eligibility rules.
UPD-028 keeps an earlier positive result visibly stale when its configured
image reference or platform changes, while allowing normal confirmed Update.
UPD-029 retains successful service and physical-copy results from mixed regular
checks while failed results remain stale or inconclusive. UPD-030 treats a
removed or replaced copy's earlier evidence as history rather than enabling
Update for its replacement, retained for up to 24 hours; other invalidation
remains open.
OPS-022 directs scheduled and manual image checks through the shared action
queue and its worker limit; it does not adopt plugin coordination behavior.
OPS-023 queues a scheduled check behind a running same-stack mutation.
OPS-024 queues confirmed manual Update behind a running same-stack check rather
than canceling the check.
OPS-025 continues eligible queued work after a known read-only image check
failure while showing that failure.
OPS-026 prioritizes a manual action on another stack over pending bulk checks,
without interrupting running checks.
OPS-027 resolves the current Compose configuration when a queued image check
starts instead of using a queued snapshot.
OPS-028 fails a pending check whose Compose inputs cannot be resolved and
allows a confirmed Update behind it to proceed using its saved snapshot;
membership failure and retry policies remain separate.
OPS-029 also fails an unresolvable regular check without a waiting Update,
with the next regular attempt at the configured interval or a manual retry.
[RES-009](../contracts/project-resolution.md#res-009-retain-configurations-for-potentially-unreclaimed-deployments)
and [ACT-008](../contracts/stack-actions.md#act-008-explicit-apply-configuration)
retain potentially unreclaimed configurations and authorize explicit
Down-old/Up-new. No source-plugin migration/rollback mechanism is adopted;
snapshot rollback and editor/save hooks are deferred.
[UPD-009](../contracts/image-updates.md#upd-009-separate-service-and-stack-action-scope)
distinguishes targeted service actions from stack-level Pull & Up; source
OPS-LIFE-04/13 do not automatically settle the standalone action effects.
[UPD-010](../contracts/image-updates.md#upd-010-native-dependencies-for-service-up)
chooses native Compose dependency behavior for the service action, a deliberate
departure from source OPS-LIFE-13's scoped isolation.
[ACT-001](../contracts/stack-actions.md#act-001-selected-deployment-scope-for-pull-and-up)
selects deployment scope for the reviewed stack Pull & Up scenario without
adopting all source preparation behavior.
[PROJ-012](../contracts/project-membership.md#proj-012-confirmed-stack-and-folder-deletion)
selects confirmed Down-then-folder deletion for the bounded in-root case,
including nested data and excluding implicit volume/image removal. Source
STK-LIFE-10/12 inform it without adopting the plugin's whole Delete workflow.
The owner later deferred Delete from the initial basic-actions slice.

Later owner clarification in PROJ-008/009 limits the extra activation gate to
discovery-added stacks. Explicit manual additions and cloning a repository as a
new Git stack start active, and there is no deactivate option. This supersedes
earlier generalized pre-activation language, not separate automation opt-ins.

## Git And Deployment Candidates

Owner-requested [GIT-001](../contracts/git-stacks.md) adds product capability scope,
not approval of the source plugin's detailed behavior or an implementation date.
Source feature-outline sketches and inventory entries were inspected in this
pass; Git implementation/callers/tests and historical evidence were not traced.

| Source boundary | Candidate responsibility | Standalone decisions still required |
| --- | --- | --- |
| GIT-LIFE / GIT-STORAGE | Clone/source ownership, adoption, removal and filesystem safety | PROJ-008 makes successful new Git-stack creation active immediately. Managed clone versus existing checkout, root/picker paths, local files, subdirectories, deletion and failed/partial creation remain open. Unraid mount/array rules do not transfer automatically. |
| GIT-CHECK / GIT-DEPLOY | Revision preview/validation versus source preparation and deployment | Branch/tag/commit selection, Compose inputs, image policy, dirty files, partial effects and recovery; no assumed atomic runtime rollback. |
| GIT-AUTO | Separate checking/notification from authorized deployment | CI/webhook triggers are standalone requested scope, not proof of existing plugin support. Decide opt-in, auth, revision binding, delivery ordering/replay and shared job ownership; no polling default adopted. |
| CRED-VAULT / CRED-GIT | Private repository authentication and scoped credential lifecycle | HTTPS/SSH/provider mechanisms, storage/redaction, host trust, rotation/revocation and reference failures; Git credentials are not deployment-trigger authorization. |

GIT consumes PROJ-008/009's explicit-creation and no-deactivation semantics, plus
future shared identity/input/action, coordination, credentials and publication
owners. Active membership does not authorize unconfigured CI automation or
duplicate runtime policy in a webhook handler. Full source extraction and standalone policy refinement remain
pending; no source-plugin Git approval or enforcement is claimed.

Standalone [GIT-002](../contracts/git-stacks.md) now approves deployment without
per-run UI confirmation for an explicitly enabled CI integration receiving an
authenticated, authorized trigger for an active stack. Source plugin notification
or deployment modes are not adopted wholesale. Standalone GIT-003 selects the
immutable commit supplied by CI rather than latest branch head at execution;
existing provider metadata should be used where applicable. Enablement mechanism,
provider/event mapping, repository/ref authorization, authentication details,
replay/order and contention remain open.

Standalone GIT-004 selects GitHub as the first CI integration. The GitLab research
above remains comparative evidence, not an initial-delivery requirement. This
provider priority does not define repository-host restrictions or add a generic
multi-provider framework; exact GitHub event mapping still needs refinement.

GIT-005 further requires explicit deployment intent from CI rather than treating
workflow success as a deployment request. This is a standalone owner decision,
not an adopted plugin scheduling rule or a chosen GitHub wire protocol.

## Network And Volume Candidates

No existing volume-management contract was supplied. Network-plugin behavior is
observed/documented evidence, not an approved standalone contract. Proposed new
standalone boundaries below have no requirement IDs yet; assign stable IDs during
actual extraction/refinement rather than inventing approved contracts here.

| Boundary | Evidence and proposal | Acceptance scenarios to agree |
| --- | --- | --- |
| Network inspection/protection | Network README and ExecFunctions describe system/default protection, current attachments and meaningful errors. Consider immutable resource IDs plus names/labels/ownership and fresh checks. | Docker unavailable versus zero networks; connected/protected resource; delete/recreate with same name; shared/external Compose network; secret-bearing options redaction. |
| Attachment policy | Unraid persists Additional Networks, with stopped-container changes pending recreation; direct Engine attachment is not equivalent to editing Compose configuration. | Runtime-only attachment later undone by Compose; stopped container; aliases/static IP; container ID change; external owner; persistence failure after runtime success. Decide whether this is supported at all initially. |
| Volume inspection/removal | Compose identity evidence includes labelled volumes; Engine volume APIs and spec provide mechanisms, not product deletion policy. | Running/stopped container consumers; anonymous/named/external/shared/plugin-backed volumes; same-name replacement; daemon errors; concurrent external use; irreversible partial effects. |
| Shared-resource coordination | Project operations and host-resource changes can intersect multiple owners. Centralize policy; no independent resource-action bypass around project safety. | A project Up races resource remove; two projects share a network/volume; use changes after preview; external Docker clients race after our check. Define conservative refusal and residual limits, not an impossible atomic host-wide guarantee. |

System-style Unraid network-name heuristics, template XML, version thresholds,
native Additional Networks and Post Arguments conflict rules are adapter evidence.
Do not carry them over as generic Ubuntu rules. Do not claim a safe-to-delete
resource from a label or stale attachment count alone.

## Before A Contract Becomes Implementable

1. Read the selected source entries and their latest approval/supersession sections.
2. Recover the smallest connected standalone behavior; label deliberate differences.
3. Obtain owner decisions on material ambiguities; record date and exact scope.
4. Add a standalone contract under `docs/contracts/`, using the inherited format
   and stable IDs, with one owner per shared guarantee and reciprocal dependencies.
5. Convert the selected outcomes into implementation-independent acceptance tests,
   including negative effects and deterministic concurrency/restart interleavings.
6. Implement only the authorized slice, then record actual checks, revision,
   environment and residual limits separately from approval.

Source PHP/shell code is a case study, not code to port. Scope extraction must
not silently authorize a shared Go service for the existing plugin or changes
in any sibling repository.