+++
title = 'Operation Coordination'
weight = 6
+++
# OPS: Operation Coordination

**Status:** Draft / bounded same-stack queueing, global worker concurrency
direction, manual job viewer independence and bounded output replay approved;
confirmed manual configuration snapshots approved under OPS-017;
limited Delete decisions retained for deferred work; detailed queue and
lifecycle policies awaiting review

**Baseline:** Owner refinement on 2026-11-19, from product revision `7c42ef1`.
Documentation-only decision record; no operation executor or queue exists.

## Purpose And Scope

Coordinate competing manager-initiated mutations of the same stack, whether
requested manually or through CI. Separate accepting waiting work from owning
execution and from completing an operation. OPS-008 records a bounded global
concurrency direction; cross-stack/shared-resource coordination and
external-client safety are not defined here.

## Ownership

OPS owns shared admission/waiting and execution coordination, not Git deployment
sequencing, lifecycle-action effects, activation, credentials or UI layout. Manual
and CI callers consume one policy instead of implementing competing queues.
No broker, database, package structure or persistence mechanism is selected here.

Before implementation, trace submitters, admission/capacity decisions, queue
writers/readers, executors, output/status publishers, completion/failure reporting,
registration identity changes, removal/recreation, cleanup and startup/shutdown.
External Docker/Compose clients do not automatically participate in this boundary.

## Requirements

### OPS-001: Bounded Queueing For Same-Stack Mutations

Only one manager mutation executes for a stack at a time. When another otherwise
eligible manual or CI mutation arrives for that same stack and waiting capacity
is available, accept it as queued work rather than refusing solely because the
stack is busy, except for deferred Delete under OPS-003. Waiting capacity must be
bounded; no unbounded backlog is approved.

After restart, the explicit warned stack-resume decision in OPS-006/007 can
allow a new manager action while an earlier action's execution is uncertain.
The warned Force start decision in OPS-009 can likewise allow an overlap when
stopping the earlier job cannot be confirmed. The manager cannot guarantee
serialization with work it can no longer observe.

Queued work is visibly distinguishable from running work and from completion.
The caller can learn that a request is waiting; queue acceptance must not claim
that the requested changes have executed or succeeded. Queueing alone does not
authorize overlapping preparation or source changes to the same stack.

This settles bounded queueing instead of immediate busy refusal. Apart from
the reviewed manual replacement case below, coalescing, cancellation, expiry,
and future-job policies remain open. OPS-019 now settles the initial
predecessor-failure and authoritative persistence boundary.
Execution eligibility must be defined at the execution boundary, not inferred
forever from admission. OPS-007 and OPS-008 settle bounded restart and ordering
scenarios; OPS-018 now defines the initial execution domains and OPS-019 the
initial failure/durability boundary. Their protocol still requires verification.

For the global queue, warn when the number of pending jobs reaches 64. Permit
up to 1,024 pending jobs; running jobs do not count toward these thresholds.
When the pending queue is full, explicitly reject additional jobs rather than
silently losing them or reporting acceptance. An explicit replacement may be
accepted only if it respects the ceiling. Concurrent admissions must not exceed
the ceiling.

The initial per-stack limit is one pending manual action, excluding running
actions. The limit is configurable globally and individually overridable by a
stack under OPS-008. Scheduled background jobs do not consume that manual
slot; they remain subject to the global queue ceiling, applicable coordination
and OPS-011's separate duplicate-pending rule. By default, when the stack's
manual pending limit is full, warn and show the existing pending action. Offer
an explicit choice to cancel that pending action and queue the new one instead;
without that choice, do not accept the new action or change the existing one.
Replacement applies only to a still-pending action, not running work. Atomically
recheck the target and admission conditions so that if replacement cannot be
accepted, the existing pending action is not lost and the failure is reported.
Selection when several pending actions exist, CI treatment, queue placement
and other overflow policies remain to be decided.

**Approval:** Owner explicitly approved option B on 2026-11-19 for competing
same-stack manual and CI mutations, after reviewing busy refusal versus bounded,
visible queueing. On 2026-11-25 the owner selected a warning at 64 pending
jobs and a 1,024-job ceiling rather than a hard limit of 64, then selected an
initial limit of one pending manual action per stack, excluding scheduled
background jobs. The owner selected warning and rejection as the default when
that manual limit is full, then clarified that the warning should also offer
explicit replacement of the displayed pending action. Other detailed queue
policies remain under review.

**Source provenance:** Source STATE-LOCK distinguishes project exclusion from
queue/admission ownership and documents mixed busy-refusal/waiting mechanisms.
Compose's inspected service-update settings do not prescribe manager queueing.
External queue/concurrency guidance and limitations are recorded under
[operation queue evidence](../planning/sources.md#operation-queue-evidence).

**Enforcement:** Internal admission persists pending manual jobs and enforces
the global warning/ceiling, per-folder limit and atomic pending replacement
under SQLite writer ownership. An internal reservation primitive also uses
writer ownership to prevent concurrent normal claims of the same folder or
confirmed runtime project. Focused two-handle tests cover admission and
reservation. Production startup wires the scheduler and guarded Update executor.
Authenticated manual Update preparation, confirmation, cancellation and accepted-
job progress are exposed in stack details; this slice's route/browser and live
Docker behavior remain unverified. General Up/Down submission, external-client
runtime exclusion, exactly-once execution and complete participant coverage are
not claimed.

### OPS-002: Manual Jobs Independent Of Their Viewer

After an eligible manual action is confirmed and accepted, it runs as a
server-owned job independently of the browser and its output viewer. Offer live
operation output immediately, while allowing the user to leave and reopen the
viewer for the same job. Closing the viewer, navigating away or losing its
connection must not stop or repeat the action.

Distinguish queued, running, succeeded and failed work; a lost viewer or accepted
request is not evidence of completion. Reopening the viewer attaches to the
existing job, not a new dispatch. OPS-005 separately specifies bounded output
replay; neither decision promises that a job survives server restart.

**Approval:** Owner selected the server-owned job with immediate optional live
viewing on 2026-11-24, for confirmed manual actions. Cancellation, output
budget enforcement and longer retention, other interruption or restart recovery,
viewer placement and automatic actions remain separate decisions. OPS-006
records one bounded app-restart scenario.

**Source provenance:** Source UI-OPS describes requests for action execution
independent of navigation and viewer connections; its draft and terminal
mechanisms are not adopted wholesale.

**Enforcement:** Internal scheduler work uses a server-owned context and drains
reserved work without forwarding scheduler cancellation to its executor. It is
tested with controlled executors only. Public submission, viewer/output replay
and a real Docker executor remain unimplemented; this is not end-to-end viewer
independence evidence.

### OPS-003: Ordinary Delete Does Not Queue

Delete is deferred from the initial basic-actions slice. This decision is
retained for later refinement and does not authorize exposing Delete now.

An ordinary Delete request must not join the waiting queue. When a manager
action is running for that stack, report that Delete cannot proceed while the
stack is busy rather than starting Down or deleting files. Handling a stack with
queued but no running work remains to be refined.

**Approval:** On 2026-11-24 the owner explicitly excluded Delete from queued
same-stack mutations. Forced Delete is separately refined in OPS-004.

**Source provenance:** Source STK-LIFE-13 individually approves immediate
busy refusal for Delete. This standalone exception narrows OPS-001 without
adopting the source's entire waiting or lifecycle model.

**Enforcement:** Not implemented or verified.

### OPS-004: Forced Delete Progress And Cancellation Direction

Forced Delete is deferred from the initial basic-actions slice. The interaction
direction below is retained for later refinement, not current implementation.

For the proposed forced Delete of a busy stack, the owner wants confirmation
followed by visible progress through stopping actions and deleting the stack,
then a completion result. Offer cancellation of the Delete request while Down
is running and until a cutoff before folder deletion. If cancellation is
accepted, do not delete the folder; stopping actions already underway and Down
already underway must continue rather than being undone or interrupted by
cancellation of Delete.

After successful Down, disable cancellation before folder deletion and leave a
short buffer between that transition and starting deletion. The owner suggested
approximately 200 ms; the exact duration remains to be decided.

The server must atomically decide whether cancellation is accepted or the
cutoff is reached. If cancellation wins, the folder must not be deleted; if
the cutoff wins, a later cancellation must be reported as too late. A delay
alone does not settle a race, and a Cancel click is not an accepted cancellation
until the server confirms it.

For the later proposed browser-readiness interaction, the owner prefers waiting
30 seconds for a browser response, then reporting an error and skipping folder
deletion if no response arrives. Down may already have completed. A missing
response does not prove a browser disconnected. This proposed fallback would be
an exception to OPS-002's viewer-independent completion and needs connected
review alongside the handshake, cancellation cutoff and earlier buffer direction
before any future Delete implementation.

Stopping an action is not a rollback of effects it already produced. Criteria
for safe transition to Down, failures or uncertain stopping, queued work, and
external clients remain undecided. This interaction direction does not by
itself approve an executor or the complete force path.

**Approval:** On 2026-11-24 the owner described the confirmation, progress and
bounded cancellation interaction, including that cancelling Delete does not
cancel stopping actions. The owner subsequently selected cancellation through
Down, with a short buffer after disabling cancellation before folder deletion;
the suggested buffer duration was approximate. The owner approved the server
atomically deciding a cancellation racing the cutoff and reporting a late
cancellation. The owner later deferred Delete, preferring a 30-second
response timeout that skips folder deletion and reports an error for the
proposed browser-readiness interaction.

**Source provenance:** Owner decision; source cancellation details are not
adopted by this interaction direction.

**Enforcement:** Not implemented or verified.

### OPS-005: Bounded Manual Job Output Replay

Retain a bounded amount of a manual job's output while it runs, including
while its viewer is closed or disconnected. The prototype's completed-job
output retention window is up to 24 hours after completion, subject to the output
budgets and unresolved availability constraints. Reopening the viewer shows
retained earlier output for the same job as well as any new output. If older
output was truncated, indicate that the view is incomplete rather than
implying it contains the entire output.

Retained completed-job output remains accessible after an application restart
within that 24-hour window, subject to the same bounds and storage
availability. Retain enough metadata to find the output again without
rerunning the action. Do not automatically reopen the viewer after restart;
LIVE-009 owns the requested drawer access. Restart behavior for jobs that
were still running remains undecided.

When OPS-012's completed-job history cap removes a job record, do not remove
its retained output solely for that reason. Keep enough identifying and
resource-association metadata to find applicable output independently of the
history record, subject to the existing output retention and storage bounds.
Do not present an unavailable job outcome as known. Exact metadata and storage
recovery remain to be refined.

Bound output both per job and in total. The prototype per-job limit is 1 MiB
(1,048,576 bytes) of retained output. When a job exceeds that limit, discard
oldest output and retain the newest within the bound, including when a single
output chunk exceeds the limit. Store job output in one dedicated SQLite
database shared by all jobs, separate from the existing application, metrics
and container-log databases. This does not decide where job status is stored.
The starting overall job-output storage target is 32 MiB (33,554,432 bytes),
accounting for the database and applicable SQLite overhead, including WAL
and shared-memory files. Output payload bytes alone do not prove a disk bound;
this target is not a hard filesystem quota. Apply it as a best-effort target:
account for SQLite files, evict oldest output under pressure, and explicitly
report unavailable or incomplete output if space cannot be reclaimed.
Cross-database recovery remains to be decided.

When total-budget pressure requires discarding retained output, use global
first-in, first-out ordering: discard the oldest retained output first,
regardless of whether its job is running or completed. Mark affected output as
truncated; do not delete a job's status merely because its output was
discarded.

If output storage fails while an action is already running, allow the action
to continue rather than stopping it solely because output cannot be saved.
Keep draining its output as needed so the storage failure alone does not block
the action, without accumulating an unbounded replacement buffer.
Report output recording as unavailable and the retained output as incomplete
when reporting is possible; do not treat output loss as proof that the action
succeeded or failed. This does not promise that warnings or job status survive
an unavailable store or server restart.

Avoid retaining blank-only lines when they can be identified safely and
without undue complexity. Use received progress updates to refresh a live
progress display even when same-phase snapshots are coalesced from retained
replay. Represent replace-in-place progress as updates rather than accumulating
repeated redraws as separate output. Do not remove genuine repeated messages
or meaningful failure information merely because their text is repeated.
Present progress independently for each reported resource; do not imply one
stack-wide percentage from independent resource totals. Exact progress framing
and storage remain to refine. UPD-034's later overall Update percentage counts
finished versus known work items rather than averaging independent resource
totals, and includes a labeled historical-timing estimate for items without
reported progress. The owner selected the same overall-progress approach for
other supported queued actions as they are added. This does not authorize
those actions. If an action fails, retain its last progress value and show
Failed rather than advancing to 100% just because the attempt ended. Exact
item boundaries and timing details remain to refine.

**Approval:** On 2026-11-25 the owner selected bounded replay during the job
and after completion, with an indication of truncation, then selected a
one-hour completed-output window for the prototype. The owner described
one hour as the prototype default for most things and longer retention through
a later TimescaleDB option, then reconsidered that general default and
requested revisiting non-metric retention. The owner subsequently selected an
up-to-24-hour output window, superseding the earlier one-hour choice while
retaining the existing size limits.
The owner then selected both per-job and overall output limits, with a 1 MiB
per-job limit and a 32 MiB starting overall target. The owner initially chose
completed-output-first eviction, then selected global FIFO instead. The owner
requested avoiding readily identifiable blank lines and repeated progress
redraws, and selected continuing an already running action with a warning
when output storage fails. The owner selected one dedicated SQLite output
database shared by all jobs, then selected completed-output access after an app
restart without automatically reopening the viewer. Job-status storage,
other in-flight job restart cases, handling of expired output and future
longer-retention behavior remain separate decisions.
The owner later selected retaining available output independently when the
completed-job history cap removes its job record. On 2026-12-08 the owner
selected best-effort enforcement of the overall storage target, rather than a
hard filesystem cap, with explicit reporting when space cannot be reclaimed.
The owner also selected using progress updates to refresh the live display
without requiring every same-phase progress snapshot to be retained, and
presenting concurrent progress independently per reported resource rather than
as an inferred stack-wide percentage.

**Source provenance:** Source UI-OPS describes viewer independence and
explicit retention/missing-evidence concerns; this standalone decision does
not adopt its terminal, receipt or cleanup mechanisms wholesale.

**Enforcement:** An internal, independently owned output database stores
manual-job identification and byte chunks separately from job outcomes. It
retains the newest 1 MiB per job and evicts globally oldest bytes under
best-effort file-size pressure, marking incomplete output. It includes SQLite
database, WAL, shared-memory and journal file lengths in the target; this is
not a hard filesystem quota. It reports write failures and attempts to mark
recording unavailable. Completed output can be explicitly expired after 24
hours. The internal scheduler can start the output record for a running
mutation and attach a per-job progress processor. It accepts Compose and Docker
pull events, coalesces same-phase snapshots into per-resource retained state,
and exposes latest per-resource snapshots to an in-process consumer. Its queue
and resource count are bounded; storage pressure is reported without blocking
event producers or changing the action outcome. Production startup opens the
output store, expires completed output at startup and every five minutes, and
starts the scheduler only when Docker is configured. The scheduler recovers
interrupted action records as unknown. The authenticated stack viewer finds
the latest output by exact registered project path, displays per-resource
progress and stops polling after capture completes. Unknown outcomes recovered
after restart may have incomplete retained progress; output/job recovery across
the separate databases remains unresolved. Public action admission controls
and live Docker execution are not yet exposed or verified.

**Verification (2026-12-08):** On Linux/amd64, focused race-enabled tests on
the implementation based on `5cc14e2` exercised exact per-job retention, the
actual 32 MiB file target, global FIFO eviction, unreclaimable pressure,
recording failures, explicit expiry, concurrent writes, reopening and
exclusive ownership across processes. Subsequent full checks and serial
actions/metrics race suites did not pass: SQLite `fsync` stalls and test
timeouts prevented completion. The exclusive ownership test passed again
in isolation. These tests do not establish a hard filesystem quota or
production output capture and replay.

**Progress boundary verification (2026-12-08):** Linux/amd64 race-enabled
fixtures exercised isolated processors for concurrent invocations, safe
pre-execution initialization failure, Compose SDK progress against a simulated
Docker socket, per-resource latest snapshots, phase retention, queue pressure
and Docker image-pull progress parsing. Output-store progress replacement,
schema migration and configured scheduler capture have focused SQLite-backed
tests, but those tests were not run locally after repeated `fsync` stalls.
Application startup and viewer integration were unverified at that revision.

**Production action output viewer verification (2026-12-08):** On Linux/amd64,
the working tree based on `2d90282` adds production startup wiring and the
authenticated stack viewer. Focused non-SQLite progress parsing, view-state,
stack association and template tests passed; `go vet ./...`, asset checks,
JavaScript/HTTP tests and the Chromium resource-details suite passed. The
browser fixture uses explicitly synthetic progress; no live Docker action was
run. SQLite-backed output-store and scheduler tests were skipped per owner
direction, and startup/recovery was compile-checked but not exercised
end-to-end. See the [verification record](../verification.md#production-action-output-viewer-2026-12-08).

### OPS-006: Unknown Manual Job Outcome After App Restart

When the app restarts while a manual action was running and its actual outcome
cannot be confirmed, identify the affected job as interrupted by the app
restart with its outcome unknown. By default do not automatically rerun it or
report success or failure without evidence. The label describes interrupted
manager observation, not proof that Docker work stopped or was rolled back.

Request a fresh read-only stack state snapshot and report if it is unavailable;
the observed state is not proof of the earlier command's outcome. Keep enough
job metadata to identify the affected job after restart, subject to storage
availability. The user can inspect retained output under OPS-005 and choose
what to do next.

By default, pause pending actions for the affected stack when an earlier
action's outcome is unknown. This recovery pause does not pause unrelated
stacks or the entire global queue. When the user chooses to resume the affected
stack, warn that the earlier action may still be running or have made partial
changes, and that subsequent actions may overlap with it. The user can choose
whether to resume despite that uncertainty; declining leaves that stack
paused. This replaces the earlier 30-second check and separate override; it
does not claim that the earlier work has stopped.

The owner requested a setting with pause as the default and possible automatic
retry or skip-and-continue choices. For Skip and continue, retain the
interrupted action's unknown outcome, do not retry it, and allow later actions
for that stack to proceed automatically. Show the uncertainty because earlier
work may still overlap. Automatic retry eligibility and safety, the setting's
scope, and other recovery details remain to refine; selecting this direction
does not authorize silently retrying an uncertain action under the default policy.

**Approval:** On 2026-11-25 the owner selected unknown outcome, state refresh
and no automatic retry for the reviewed running-Up restart scenario, followed
by a bounded block on new same-stack actions while earlier work may still be
running, then selected an explicit warned administrator override after a
30-second timeout. The owner subsequently replaced that check and separate
override with a warning and explicit choice when resuming the paused queue.
The owner subsequently clarified that the default recovery pause applies only
to affected stacks, and requested configurable retry or skip-and-continue
alternatives. The owner then selected the reviewed Skip and continue semantics.
OPS-007 owns retained pending work; automatic retry details, storage failure
and other recovery cases remain separate decisions.

**Source provenance:** Source UI-OPS-11 calls for explicit missing evidence
and no fabricated completion after restart; its source contract does not prove
reboot recovery. This standalone decision does not adopt its receipt mechanism.

**Enforcement:** The internal scheduler acquires a separate SQLite ownership
lock before invoking recovery, marks persisted running jobs unknown and
conservatively blocks their folder and runtime domains before dispatch.
The lock remains held until reserved work drains; focused subprocess and
failure tests cover cooperating scheduler instances. This protects only
participants using the same ownership database and filesystem locking; it
does not exclude external Docker clients or direct store callers.
Application startup remains unwired, and recovery does not request a fresh
state snapshot, provide a warned public resumption or prove Docker work stopped.
An internal resume primitive requires explicit uncertainty acknowledgement
and preserves the unknown outcome. On 2026-12-01 the owner deferred an
app-enforced duplicate-process guard and startup recovery until executor
integration; this internal guard does not by itself complete that integration.

### OPS-007: Confirmed Unstarted Manual Restart After App Restart

After an app restart, retain recoverable pending jobs that are confirmed not to
have begun and show them in the global queue, where the user can remove
individual pending jobs. Under OPS-006's default recovery policy, pause an
affected stack if its earlier action's outcome is unknown; allow unrelated
stacks' eligible work to proceed rather than pausing the global queue because
of that uncertainty. Retain enough queue information across app restart to
support this behavior; independent global-pause settings, storage failures
and uncertain start evidence remain separate decisions.

When the user pauses the queue during normal operation, stop starting new jobs
but allow already-running actions to finish. Pausing the queue does not request
cancellation of those actions. Explicit Force start can run the selected job
as a one-job exception under OPS-009 while the queue remains paused.

For the reviewed example of a manual Restart queued behind a running Up,
keep the confirmed-unstarted Restart pending instead of reporting it as not
run and discarding it. An in-progress action whose outcome is unknown remains
distinct from pending work and is not automatically retried under OPS-006's
default policy.
OPS-006 governs the warning and user choice on resumption when earlier work
has an unknown outcome.

**Approval:** On 2026-11-25 the owner selected no automatic resumption for
the confirmed-unstarted queued manual Restart scenario, then selected a
paused global queue retaining recoverable pending jobs for user removal or
explicit resumption. This supersedes the earlier discard-and-report-not-run
decision. The owner later superseded the global recovery pause with a pause
only for affected stacks. The owner also selected letting already-running
actions finish when the queue is paused during normal operation. Uncertain
start evidence, storage failure, CI-specific behavior and safe subsequent
admission remain separate decisions.

**Source provenance:** Direct standalone owner decision, not an adoption of
source-plugin queue or recovery mechanisms.

**Enforcement:** Pending jobs are persisted, and an internal reservation
primitive leaves pending jobs untouched during interruption recovery. The internal
scheduler's transient global Pause stops new reservations without canceling
reserved work; Resume wakes eligible work. Startup integration, public queue
controls, pending removal and recovery presentation remain unimplemented.

### OPS-008: Global Queue Worker Concurrency Direction

Provide a global queue for stack actions, with Go workers taking eligible
work from the queue. A global concurrency setting controls how many stack
actions may execute concurrently across different stacks. The initial
proposed presets are Low: 1, Medium: 2 and High: 4 concurrent actions, and
the owner selected these bounded presets plus a Custom option. All settings,
including Custom, preserve OPS-001's same-stack serialization.

Workers select the first eligible pending action in queue order, preserving
requested order within each stack except for an explicit Force start under
OPS-009. If the first pending action's stack is busy, a worker may skip it
to start the next eligible action for a different stack; that does not permit
two managed actions to execute concurrently for the busy stack, subject to
OPS-001's uncertainty exceptions.

Provide a setting for placing newly submitted actions at the top or bottom of
the queue, with Bottom as the initial default. Top prioritizes new actions
relative to other stacks but does not bypass earlier pending actions on the
same stack. Force start remains the separately confirmed exception in OPS-009.
Each stack can inherit the global placement default or override it.
Interaction with future background jobs remains to refine.

The owner requested a Force stop control for each running job, likely in a job
details drawer, and pending-job priority controls. OPS-009 records the
reviewed Move to top and Force start direction; OPS-010 records the bounded
standalone Force stop behavior. Exact presentation remains to be refined.

Design the shared queue to accommodate future background jobs, including
update checks and background updates. Lightweight status refreshes remain
outside this direction. Background checks are read-only and updates mutate containers; OPS-022 now
places image checks in the shared queue and worker limit. Other scheduling,
priority, coordination and resource limits require separate decisions. This
does not authorize implementing background jobs in the initial action slice.

The Custom control may be a slider; its allowed range and whether an
unlimited choice is offered were initially undecided. On 2026-11-26 the owner
selected Medium / 2 workers as the initial default, Custom from 1 through 16,
and no Unlimited option for the prototype. Presets remain 1/2/4. Lowering worker
or pending limits does not cancel running work or discard accepted pending
jobs; the new limits constrain subsequent admission/starts. These are
provisional limits, not measured safe host limits. OPS-018 owns execution-domain
serialization. OPS-006/007 record the reviewed paused-queue
restart and resumption decisions.

The owner requested global settings for startup queue state and retrying
partially finished actions. OPS-006/007 record the default affected-stack pause
and a bounded Skip and continue choice; automatic retry, independent
global-pause behavior and other safety effects need refinement. OPS-011 records
a bounded decision on duplicate pending background jobs; other scheduling
details remain open.
The owner also requested settings for a per-stack pending-action limit and
overflow behavior, suggesting choices such as replacement or warning without
accepting the new job. OPS-001 records the initial limit of one pending manual
action, the exclusion of scheduled background jobs and the default full-slot
warning with explicit replacement; each stack can inherit or override the global
limit default. CI treatment, alternate overflow policies, replacement selection
when several jobs are pending and setting scope remain to be decided. The
overall worker count and global queue ceiling stay global.

For appropriate global settings, reuse a slider or selector with meaningful
presets such as Low, Medium, High and Custom, omitting choices that do not
apply. The owner wants per-stack overrides for settings where they make sense;
this is not a requirement to add an override or slider to every setting.
Stack-level presentation and other override scopes remain to refine.

**Approval:** On 2026-11-25 the owner selected bounded Low/Medium/High
concurrency presets plus Custom, and requested Go workers consuming a global
queue. The owner then selected designing that shared queue for future
background jobs, and selected eligible scheduling that skips busy stacks.
The owner later selected configurable Top/Bottom placement, initially Bottom,
preserving same-stack order, and global defaults with stack overrides for
placement and the pending limit. OPS-001 records the pending manual-action
default. On 2026-11-26 the owner approved the default, Custom bounds and
non-destructive resizing above; background/CI and additional overflow options
remain deferred.

**Source provenance:** Direct standalone owner decision; source-plugin queue
mechanisms and concurrency limits are not adopted by this direction.

**Enforcement:** An internal reservation primitive applies the current worker
limit and skips busy domains while preserving folder and runtime-lane pending
order. It reports jobs blocked by changed membership without stopping unrelated
eligible jobs. The internal scheduler dispatches saved models through an injected
executor, wakes after committed changes/completion without idle polling, and has
controlled-executor evidence for bounds and domain ordering. Production wiring,
Force start, priority changes and runtime/engine validation remain unfinished.

### OPS-009: Pending Job Priority And Force Start Direction

Offer Move to top for a pending job, prioritizing it among waiting jobs while
respecting the worker limit, queue pause and same-stack serialization. Its
priority does not bypass earlier pending actions on the same stack.

Offer a distinct, confirmed Force start for a selected pending job. Request
cancellation of the running job on that stack and prioritize the selected
job once the earlier job is confirmed stopped. For this explicit action,
starting it may use one temporary extra worker beyond the configured limit.
Cancellation is not rollback: warn that earlier effects may already have
occurred.

Force start is available while the global queue is paused: run only the
selected job and keep the rest of the queue paused. The uncertain-action
warning and explicit choice remain required when applicable; Force start does
not automatically resume other jobs.

Keep the stack's other pending jobs in the queue; the selected Force start job
goes ahead of them. Do not remove those jobs automatically.

If stopping cannot be confirmed within a configurable wait, prompt the user
that the prior action may still be running and ask whether to start anyway.
Only an explicit affirmative choice permits starting under that uncertainty;
otherwise do not start it. The wait defaults to 30 seconds and can be changed
in global settings from 1 through 300 seconds. At most one temporary extra
worker is allowed globally. If that extra capacity is occupied, do not silently
exceed it; retain the pending job and report that Force start cannot yet use an
extra worker.

For the initial prototype, Force start bypasses scheduling order, user pause
and the normal worker limit under this bounded exception. It does not bypass
authentication, saved-snapshot availability or the selected action's meaning:
forced Update does not become Up or lose its stopped/missing-service guards.
OPS-006's uncertain-outcome acknowledgement remains required. Cancellation
failures and the precise stop-confirmation mechanism require truthful reporting
and implementation verification, not fabricated stop evidence.

**Approval:** On 2026-11-25 the owner favored Move to top and requested Force
start, selected cancellation and confirmation before starting when possible,
and requested a configurable wait followed by an explicit overlap warning
and choice when the prior stop cannot be confirmed. The owner then selected
30 seconds as the initial global default and selected keeping the stack's
other pending jobs rather than removing them. The owner also selected allowing
the selected Force start job to run while the rest of the queue remains paused.
On 2026-11-26 the owner approved the bounded bypass above, the 1-300 second
wait range and one global extra worker, retaining cancellation-first and
explicit uncertain-overlap consent.

**Source provenance:** Direct standalone owner direction. Source-plugin
cancellation or queue-priority mechanisms are not adopted by this decision.

**Enforcement:** Not implemented or verified.

### OPS-010: Force Stop A Running Job

Offer Force stop for a running job. Before requesting cancellation, require
confirmation and warn that partial changes may remain; stopping does not
automatically roll them back. After the request, show that stopping is in
progress until the result is known. Report the actual result if confirmed;
if termination cannot be confirmed, show that stopping is uncertain rather
than claiming the job stopped.

**Approval:** On 2026-11-25 the owner selected this confirmation, cancellation
request and truthful-result behavior. The exact cancellation mechanism,
timeout, output, job terminal states, queue release, child processes and
external Docker effects remain separate decisions.

**Source provenance:** Direct standalone owner decision; source-plugin
cancellation mechanics are not adopted by this direction.

**Enforcement:** Not implemented or verified.

### OPS-011: Duplicate Pending Background Jobs

For future scheduled background work, allow at most one pending instance of
the same scheduled task for the same target, whether the queue is paused or
running. By default, when another schedule tick occurs while that instance is
pending, do nothing: do not add another copy or change the pending job's
position.

The owner requested a setting for handling a repeated tick, with doing nothing
as the default and moving the pending job up as a possible alternative. The
setting's scope and promotion ordering remain to refine, including interaction
with same-stack order. Task identity, running-job deduplication, missed ticks,
failure handling and background scheduling policy remain separate decisions.
This does not authorize implementing background jobs in the initial slice.

**Approval:** On 2026-11-25 the owner selected at most one pending instance
per scheduled task and target, and requested configurable repeat handling
that defaults to no change.

**Source provenance:** Direct standalone owner decision; source-plugin
scheduling and deduplication mechanisms are not adopted by this direction.

**Enforcement:** The internal queue admission primitive deduplicates pending
scheduled image checks by project and engine under writer ownership. It does
not yet dispatch checks or implement other background task types.

### OPS-012: Historical Job Outcomes

Provide a history of jobs so users can return to inspect their status and
outcome after they leave the active queue. Distinguish confirmed outcomes
from an interrupted action whose outcome is unknown. A historical record does
not imply the corresponding action was rolled back or that all output remains
available. OPS-005 separately owns bounded output retention and replay.

For the prototype, retain completed job records for up to 24 hours after
completion, subject to a separate cap of 10,000 completed records. Remove
oldest completed records first when the cap requires it. Storage pressure may
also remove older records sooner; make shortened history visible rather than
implying a guaranteed complete 24-hour record. The entry cap is not a hard
disk-size quota and does not replace the separate command-output limits.
Removing a record for this cap does not itself remove its retained output;
OPS-005 owns that output and its independently bounded identifying metadata.

**Approval:** On 2026-11-25 the owner requested a historical queue or similar
view for looking back at job status and outcome, then selected an up-to-24-hour
completed-job window with a separate cap of 10,000 completed records. Exact
history layout, storage, access, restart durability, resource association and
handling of interrupted, cancelled or removed pending jobs remain to refine.

**Source provenance:** Direct standalone owner direction. Source-plugin
receipt and terminal history mechanisms are not adopted by this direction.

**Enforcement:** Not implemented or verified.

### OPS-013: Confirmed Manual Job Options

When a manual action is confirmed and accepted into the queue, retain the
effective options shown and confirmed for that job, including values inherited
from global or stack defaults. Later changes to those defaults affect newly
confirmed jobs that use them, not an already accepted job. If a pending job
is recoverable after restart under OPS-007, retain its confirmed options with it.

**Approval:** On 2026-11-25 the owner selected fixed options at queue
admission, including inherited defaults, for manual jobs. This does not settle
when future background or CI jobs resolve settings, nor does it freeze Compose
files or decide execution-time target revalidation. OPS-017 separately freezes
the confirmed resolved configuration for initial manual action jobs.

**Source provenance:** Direct standalone owner decision.

**Enforcement:** Internal preparation retains displayed effective options
through reconfirmation and admission; persisted jobs preserve them across
database reopening. Focused tests cover changes to inherited defaults.
The authenticated manual Update confirmation UI and production Update executor
are implemented; general Up/Down confirmation and browser verification remain
incomplete.

### OPS-014: Reconfirm Queued Up After Image Reference Changes

The owner initially selected requiring a new Up confirmation when its
Compose file changes from image A to image B while queued. The owner later
replaced that per-action reconfirmation with the affected-stack pause and
single Resume confirmation in OPS-015. The existing job's confirmed options
remain governed by OPS-013.

**Approval:** On 2026-11-25 the owner selected reconfirmation for this queued
Up scenario, then superseded that choice with OPS-015's Resume confirmation.
Neither historical choice selected an immutable Compose-file snapshot.
OPS-017 subsequently replaces the configuration-change pause with a confirmed
resolved-configuration snapshot for initial manual action jobs.

**Source provenance:** Direct standalone owner decision.

**Enforcement:** Not implemented or verified.

### OPS-015: Pause An Edited Stack's Queue

**Supersession:** On 2026-11-26 OPS-017 replaced this rule for initial confirmed
manual action jobs. The wording below is historical, not a current requirement
to pause those jobs or adopt newer configuration on Resume.

For the initial actions, a change to a stack's resolved Compose configuration
pauses that stack's queue, including when inputs are edited outside the manager.
An edit that does not change the resolved configuration does not trigger this
pause. Show that the stack is paused because its configuration changed. Normal
queued starts for that stack stop; unrelated stacks are not paused, and
already-running actions are not cancelled merely because of the pause.

Allow the user to confirm Resume once for the paused stack rather than
reconfirming each waiting action. After that confirmation, eligible queued jobs
may run against the updated configuration, subject to normal revalidation;
their previously confirmed action options remain fixed under OPS-013. Another
resolved configuration change pauses the stack again. Provide a brief reason
for the pause, such as in stack activity or the Resume confirmation; a
structured change list or diff is not required by this decision.

**Approval:** On 2026-11-25 the owner selected pausing the affected stack's
queue for any stack edit until built-in editing is available, then selected one
Resume confirmation rather than per-action reconfirmation. The owner clarified
that the trigger is specifically any resolved Compose configuration change, not
every file edit. The owner raised a possible future setting and confirmation
option, without selecting their behavior. Configuration comparison and change
detection, execution-time races, and the interaction with Force start remain
to be refined. OPS-016 records one resolution-failure scenario.

**Source provenance:** Direct standalone owner decision.

**Enforcement:** The shared guarded Compose resolver and resolved-configuration
fingerprint foundation are implemented with focused regression coverage.
No job coordinator consumes them yet; automatic change detection, queue pause
and Resume were never implemented or verified. The helpers remain available
for OPS-017's confirmation comparisons.

### OPS-016: Pause When Queued Action Inputs Cannot Resolve

**Supersession:** On 2026-11-26 OPS-017 replaced the requirement to re-resolve
current source files before starting an initial confirmed manual action job.
Later invalid or unreadable source files do not invalidate its saved snapshot.
The wording below is historical; resolution must still succeed during the
OPS-017 confirmation flow.

When a queued manual action is ready to start but its stack's Compose
configuration cannot be resolved, for example because an input is invalid
or unreadable, pause that stack and report the resolution failure. Keep the
action pending; do not start it using stale or unresolved inputs, and do not
claim the configuration changed merely because resolution failed. Unrelated
stacks remain eligible.

After the issue is fixed and the configuration resolves successfully, the
user can confirm Resume for the affected stack. Normal execution-time
revalidation still applies.

**Approval:** On 2026-11-25 the owner selected pausing for this queued-action
resolution failure rather than failing the individual job. Failure detection,
other input errors, recovery after restart and concurrent changes remain to be
refined.

**Source provenance:** Direct standalone owner decision.

**Enforcement:** Not implemented or verified.

### OPS-017: Confirmed Resolved Configuration Snapshots

For the initial manual Up, Down and Update jobs, capture the resolved Compose
configuration when the user opens the action confirmation. On each confirmation
attempt, resolve again and compare with the snapshot associated with the
confirmation being accepted. If the resolved configuration differs, do not
admit or execute the action: present an updated confirmation associated with
the new snapshot and require confirmation again. Repeat this comparison on
every confirmation attempt until the resolved configuration matches. A
resolution failure blocks confirmation and is reported; do not accept a prior
snapshot as a silent fallback. LIVE-010 owns the approved read-only resolved
configuration diff and renewed-confirmation presentation.

Once confirmed and accepted, save the final confirmed resolved configuration
with the job and execute that exact snapshot, not newly resolved source files.
Retain the execution context needed to preserve its resolved project identity,
path anchors and profile definitions/selection. UPD-015 separately permits
Update to target defined running services in inactive profiles; it does not
change Up's selected profile scope. A fingerprint alone is not an
executable snapshot. Effective action options remain fixed under OPS-013.

Later source edits, including changes to the resolved project name or image
references, do not pause or retarget that accepted job. Current source files
becoming invalid or unreadable do not by themselves block its execution.
New action confirmations resolve the current inputs independently. This
supersedes OPS-015/016's live-source revalidation and configuration-change pause
for these manual jobs; OPS-014 remains historical.

This snapshot freezes resolved Compose configuration, not build-context
contents, bind-mounted data, external secret/config files or Docker runtime
state. It does not waive authentication, admission, runtime eligibility,
serialization or uncertain-outcome recovery requirements. Background/CI
snapshot policy remains separate. OPS-020 now owns snapshot bounds/protection,
RES-009 retained deployment configurations and ACT-008 Apply configuration.
Executor fidelity and recovery still need implementation verification; this
decision does not approve displaying or logging resolved secret values.

**Approval:** On 2026-11-26 the owner selected capturing a snapshot on pressing
Up, comparing again on every confirmation, repeating confirmation on any
difference, and saving/running the last confirmed snapshot. When explicitly
asked about later edits while queued, the owner selected running the saved
snapshot without pausing or retargeting, acknowledging revision of earlier
guards. This applies to the initial confirmed manual action jobs discussed;
it does not approve a broader bypass of other guards.

**Source provenance:** Direct standalone owner decision. Compose Specification
interpolation rules describe resolution before per-file merge, not manager
snapshot timing or queue policy. No source-plugin snapshot mechanism is adopted.

**Enforcement:** Internal Prepare/Confirm compares resolved fingerprints on
every unaccepted confirmation and returns a refreshed confirmation without
admitting changed configuration. Accepted jobs persist their final snapshot;
focused tests restore it after source deletion and database reopening.
Stored manual Update confirmations are bound to the current user/auth version,
retain their original one-hour deadline when refreshed, and are consumed
atomically with admission.
The fingerprint now includes the resolved `DOCKER_DEFAULT_PLATFORM`, which
can affect image preparation. Previously accepted snapshots using the older
fingerprint remain readable, but their original confirmation did not compare
that default platform.
The authenticated manual Update reconfirmation flow and read-only diff
are implemented, and admission notifies the production scheduler. General Up/Down
confirmation remains absent; browser/CSP behavior and live Docker execution
remain unverified.

### OPS-018: Folder And Confirmed Runtime Project Execution Domains

Normal initial action jobs serialize both per registered folder and per Docker
engine plus confirmed resolved project name. Two folders sharing that runtime
project share one execution lane; a folder changing names does not permit
overlapping normal mutations for that folder. Use the job's saved identity,
not a name freshly read from edited files.

Preserve execution order within the shared runtime lane across folders. Top
placement and Move to top cannot bypass earlier pending jobs in that lane;
Force start remains the explicitly confirmed exception in OPS-009. Per-folder
pending limits remain per registered folder, not a new shared admission cap.
Different eligible domains can run within the global worker limit.

ACT-008's Down-old/Up-new sequence must coordinate both runtime identities and
its folder so another manager job cannot race either phase. Locks do not
exclude external Docker clients or establish ownership of shared resources.

**Approval:** On 2026-11-26 the owner approved the remaining prototype policy
package, including both domains and shared-lane order.

**Source provenance:** Direct standalone approval; no plugin lock implementation
is adopted.

**Enforcement:** Pending admission records the caller-supplied engine identity
and resolved project name. Top placement and internal normal reservations
preserve earlier folder and shared runtime-lane predecessors; reservation
serializes both domains across database handles. Internal scheduler runs now
hold an exclusive ownership transaction for the shared action database's data
directory; the production scheduler is wired with verified engine binding.
Move to top and two-identity transitions remain unimplemented.

### OPS-019: Initial Failure And Authoritative Storage Boundary

Never start initial action work without durably accepted job, effective options
and saved configuration snapshot state. Acceptance is not execution success.
If authoritative job storage fails, stop new starts, allow already-running work
to finish and explicitly report unavailable/uncertain outcomes where evidence
cannot be durably recorded. Do not invent completion or automatically retry.
OPS-005's output-recording failure remains independent of authoritative job
storage and does not alone stop running work.

Pause the affected runtime lane after a failed action or uncertain mutation,
retaining pending work for explicit Resume or removal. A non-application image
preparation failure alone does not pause successfully applied work under
UPD-017, but its incomplete outcome remains visible. OPS-006/007's default
unknown-outcome recovery and warned Skip and continue remain applicable.
Automatic retries are deferred from the initial implementation.

**Approval:** On 2026-11-26 the owner approved this failure/durability boundary
as part of the remaining prototype policy package.

**Source provenance:** Direct standalone approval.

**Enforcement:** Admission commits job, options and snapshot atomically; focused
storage-failure tests reject acceptance and preserve the pending replacement
target. The action store owns a FULL-synchronous connection to the existing
application WAL database, including driver-created replacement connections.
Ordinary application/session connections keep their existing settings; separate
metrics/log database ownership is unchanged. This relies on the filesystem's
flush guarantees, not simulated proof of power-loss safety.
Internal reservation verifies active membership and snapshot integrity
before marking a job running, and refuses starts when the reservation write
fails. Recorded failed runtime lanes and unknown folder/runtime domains are
conservatively blocked by durable pauses independent of job-history retention.
Internal resumption releases only the specified pause and requires explicit
acknowledgement for unknown outcomes; public authentication and warning
presentation are not wired. The primitive does not implement an
application-wide storage-failure latch or production startup recovery.
The internal single-owner scheduler now latches unexpected reservation or outcome
storage failures, refuses Resume after failure, stops new starts and drains
reserved work. Controlled-executor tests exercise failure/recovery interleavings.
Production startup wires the scheduler and guarded Update executor; startup
recovery behavior and exactly-once execution across the database and Docker are
not promised.

### OPS-020: Bounded Protected Configuration Snapshots

Initial starting caps are 1 MiB per resolved configuration snapshot and 64 MiB
total saved snapshot payload, with a configurable total budget. These are
provisional payload limits, not measured filesystem quotas or host-safety
guarantees. Account for actual payloads before admission; sharing an identical
snapshot must not weaken identity, context or secret protection.

Never silently evict snapshots needed by pending jobs or by deployments that
may still have unreclaimed resources under RES-009, including partial/unknown
executions. If protected data plus a new snapshot cannot fit, explicitly reject
admission without starting work or discarding an existing replacement target.
Unneeded history may be removed within the independent job-history policy;
ordinary completed-history expiry does not authorize losing a required
deployment configuration.

Treat snapshots as secret-bearing protected application data. Do not log raw
values. Do not send them to browsers except for LIVE-010's authenticated
manual Update reconfirmation comparison, subject to its no-store policy.
No encryption-at-rest guarantee is implied. Storage layout, actual enforcement,
safe retention and snapshot round-trip fidelity must be verified before public
execution is enabled.

**Approval:** On 2026-11-26 the owner approved the proposed snapshot caps,
protected retention, failure behavior and secret-bearing storage qualification.
On 2026-12-08 the owner approved the narrowly scoped LIVE-010 browser
disclosure exception, superseding the earlier prohibition for that comparison.

**Source provenance:** Direct standalone approval.

**Enforcement:** Protected application SQLite storage enforces per-snapshot
size, configured total payload accounting and byte-identical deduplication
before admission. Unexpired manual Update confirmation payloads also count
toward that configured budget and release their payload on cancellation,
admission or expiry. Focused tests cover exactly 1 MiB, one byte over, budget
failure without replacement loss, integrity and restoration fidelity.
Accepted snapshots are conservatively retained even when canceled metadata
expires; safe snapshot reclamation and deployment protection remain
unimplemented. No raw snapshot HTTP surface or lifecycle executor exists.

### OPS-021: Bounded Confirmation Lifetime And Retry Protection

Unaccepted initial manual-action confirmations expire one hour after preparation.
Reconfirmation for changed configuration does not extend that lifetime. After
expiry, preparing a fresh confirmation is required; expiry never admits work.
Retries of an accepted confirmation still attach to its retained job, including
a canceled job, rather than admitting it again.

Protect an accepted ID from canceled-history reclamation until its confirmation
has expired. Persist the actual confirmation deadline rather than deriving it
from job age. Continue the existing 24-hour/10,000-record canceled-history policy
only where retry protection allows reclamation. When protected canceled history
fills the 10,000-record cap, explicitly reject new admission rather than evict
live retry records or lose a requested pending replacement. Ordinary history
cleanup cannot resurrect canceled work.

**Approval:** On 2026-12-01 the owner selected "One-hour confirmations with
protected retry records and cap rejection (recommended)" when asked which policy
to implement for PR #28's cleanup/idempotency defect.

**Source provenance:** Direct standalone owner decision, not a Compose or
source-plugin expiration rule.

**Enforcement:** Internal Prepare/Confirm enforces the deadline, including after
writer ownership. Schema 9 preserves actual accepted deadlines; cleanup skips
protected IDs, and admission rejects the full protected-history boundary without
replacing pending work. Focused race regressions cover expiry, retained retries,
reclamation and the actual 10,000-record cap, with prior-schema migrations.
Schema 17 persists user/auth-version-bound manual Update confirmations;
reconfirmation preserves their original deadline, while cancellation,
admission and periodic expiry remove unaccepted payloads. The authenticated
manual Update confirmation surface is implemented; general action confirmation
and browser verification remain incomplete. See the
[verification record](../verification.md#one-hour-action-confirmation-and-retry-protection)
for prior executed checks and the manual Update confirmation foundation record
for this partial implementation and its validation limits.

### OPS-022: Image Checks Use The Shared Action Queue

Scheduled and manual image-update checks are stack actions and use the shared
action queue and its global worker-concurrency limit, even though checking is
read-only. OPS-011's bounded duplicate-pending scheduled-work rule applies;
UPD-025 separately refuses a stale manual duplicate of a running regular check.
UPD owns checking effects and eligibility, including inspection of inactive
stacks. This decision does not add activation requirements or permit mutation.

**Approval:** On 2026-12-04 the owner chose one queue and the existing shared
worker limit, explaining that image checks are stack actions even when nothing
changes. Background priority, interaction with mutations, admission details,
failure handling and other action types remain separately scoped.

**Source provenance:** Direct standalone owner decision, not an adoption of
source-plugin queue behavior.

**Enforcement:** The internal action queue durably admits scheduled and
authenticated manual image checks alongside mutations, including checks for
inactive available projects. Checks count toward the global pending ceiling but
not the manual per-stack slot. The internal dispatcher reserves checks using
the shared worker limit and binds their runtime lane before execution. The
internal scheduler resolves current inputs and passes them to a read-only
image-check executor. Job-time observations and outcomes are committed
together; the authenticated Updates control displays shared queued/running
status and the latest completed result. A stale manual request is refused while
a regular check is running. Protected observation records prevent job deletion.
Automatic regular-check scheduling and bounded observation cleanup remain
unimplemented; production startup wires the shared scheduler and executor.

### OPS-023: Scheduled Image Check Waits For Same-Stack Mutation

When a scheduled image check becomes due while a mutation is running for the
same stack, queue the check until that mutation finishes. A busy stack does not
prevent workers from starting eligible work for other stacks within the shared
worker limit. OPS-011 prevents duplicate pending instances of the same
scheduled task for the target.

**Approval:** On 2026-12-04 the owner chose waiting behind the running mutation
rather than checking concurrently against a changing stack. OPS-024 records
the reverse Update/check scenario. Mutation failure handling, priority and
Force start behavior for checks remain separate.

**Source provenance:** Direct standalone owner decision, not an adoption of
source-plugin queue behavior.

**Enforcement:** Internal reservation prevents a check from overlapping a
running mutation in the same folder or runtime lane. A focused test exercises
an independent check while the mutation is running. Production startup wires
the shared scheduler; automatic regular-check scheduling remains unimplemented.

### OPS-024: Manual Update Waits For A Same-Stack Check

When an image check is running for a stack and a manual Update is requested
for that stack, queue the confirmed Update behind the check. Do not cancel
the check or start the Update concurrently merely to bypass it. Other eligible
stacks may use available workers. Update retains its existing confirmation,
eligibility and safety rules.

**Approval:** On 2026-12-04 the owner considered canceling the check for an
Update, then chose ordinary queue ordering rather than a special exception.
OPS-025 records the known read-only check failure scenario; Force start
behavior for checks remains separate.

**Source provenance:** Direct standalone owner decision, not an adoption of
source-plugin queue behavior.

**Enforcement:** An internal scheduler test queues an Update sharing a running
check's runtime lane and verifies that it starts only after the check finishes,
while another stack proceeds. Production startup wires the shared scheduler;
automatic regular-check scheduling remains unimplemented.

### OPS-025: Continue Queued Work After A Read-Only Check Failure

When a running read-only image check fails with a known check failure, such as a
registry being unreachable, show the failure and continue eligible queued work
for that stack rather than pausing its lane solely for that failure. A queued
confirmed Update remains subject to its own preparation, eligibility and
execution failure rules. This does not weaken OPS-019's authoritative storage
failure or uncertain mutation boundaries.

**Approval:** On 2026-12-04 the owner chose continuing queued work rather than
pausing the stack after the read-only check failure. This does not settle
unknown check termination or other background-job failures.

**Source provenance:** Direct standalone owner decision, not an adoption of
source-plugin queue behavior.

**Enforcement:** The internal outcome store records known check failures
without creating a lane pause; mutation failures and unknown outcomes retain
their existing pause behavior. Focused tests cover a queued mutation following
a failed check. Check execution and public failure presentation are not wired.

### OPS-026: Manual Action Priority Over Pending Bulk Checks

When a bulk image check is queued and a manual action is requested on a
different stack, prioritize that manual action over scheduled checks that have
not started. Do not interrupt running checks. Applicable same-stack ordering
and the shared worker limit remain in force.

**Approval:** On 2026-12-05 the owner selected manual-action priority rather
than ordinary queue order for this cross-stack scenario. Priority interactions
for other background jobs and other same-stack cases remain separate.

**Source provenance:** Direct standalone owner selection, not an adoption of
source-plugin queue behavior.

**Enforcement:** Internal reservation rechecks for an eligible manual action
under its transaction before reserving a check. Focused fixtures cover priority
and independent work. The production dispatcher is not wired.

### OPS-027: Resolve Image Check Configuration At Execution

A queued image check resolves the stack's current Compose configuration when
the check starts, rather than using a snapshot captured when it was queued.
Unavailable or invalid inputs are reported explicitly. This does not change
OPS-017's saved confirmed snapshots for initial manual mutation jobs.

**Approval:** On 2026-12-05 the owner selected execution-start resolution for
queued image checks so their evidence describes the current configuration.
Runtime identity coordination, evidence invalidation during or after a check,
and recovery of unavailable inputs remain separately scoped.

**Source provenance:** Direct standalone owner selection, not an adoption of
source-plugin queue behavior.

**Enforcement:** An internal resolver loads current inputs for a running check
only when its runtime identity is already reserved, rechecks discovery context
and refuses a changed project name. Focused fixtures cover changed inputs,
invalid inputs and unavailable membership. The internal scheduler invokes that
resolver before passing the model to its executor. Production dispatch and
invalidation during or after checking remain unimplemented. OPS-028 specifies
one pre-reservation invalid-input failure scenario. If running-check input
resolution fails, the internal scheduler records the input failure reason with
the failed outcome; public reporting remains unimplemented.

### OPS-028: Continue An Update After Check Input Resolution Fails

When a scheduled image check is pending, Compose input resolution fails before
the check starts, and a confirmed Update waits behind that check, mark the
check failed and report the input error. This includes invalid, missing or
inaccessible inputs and interpolation errors. Let the Update proceed using its
already-confirmed configuration snapshot, subject to its existing safeguards.
Do not treat the failed check as evidence that the image is current.

**Approval:** On 2026-12-05 the owner selected failing the invalid-input check
and continuing the Update rather than leaving both waiting. The owner then
confirmed the same outcome for other Compose input-resolution failures because
the resolver does not distinguish them reliably. This does not settle
other automatic retry timing, cancellation, storage failures or unavailable
project membership. OPS-029 separately covers regular checks without a
waiting Update.

**Source provenance:** Direct standalone owner decision, not an adoption of
source-plugin queue behavior.

**Enforcement:** The internal dispatcher records a durable, secret-free input
failure reason when a same-folder confirmed Update is waiting, then permits the
Update's saved snapshot to be reserved. The internal scheduler reports the
failure with a secret-free error and job ID. Focused tests cover invalid and
missing files, stale discovery context, persistence and storage failure.
Production execution and user-visible failure reporting are not wired.

### OPS-029: Fail Unresolvable Regular Checks Without A Waiting Update

When an otherwise eligible regular image check cannot resolve its Compose
inputs before starting, fail it and report the input failure even if no Update
is waiting behind it. Do not leave it pending merely to wait for the inputs to
be fixed or treat the failure as current-image evidence. The next regular
attempt follows the configured interval; a user may request a manual check
sooner. OPS-028 continues to govern a confirmed Update waiting behind the check.
Membership failure and interrupted or uncertain execution remain separate.

**Approval:** On 2026-12-07 the owner chose visible failure followed by the
next regular interval or a manual retry, rather than leaving the check pending
until its inputs become available.

**Source provenance:** Direct standalone owner decision; no source-plugin retry
policy is adopted.

**Enforcement:** The internal dispatcher marks an eligible check with
unresolvable inputs failed and records a safe reason even without a waiting
Update. The internal scheduler logs the failure. Production scheduling, manual
retry and user-visible failure reporting remain unimplemented.

## Dependencies

- Depends on [AUTH-001 through AUTH-006](authentication.md) for user-bound local-session
  authentication and shared app access checks around
  submission and job/output reads. Exact authorization, queued-work revocation
  and execution-time revalidation policy remain unresolved.
  AUTH-005's forced password-change step cannot be bypassed by action/job routes.
- Depends on [PROJ-002/008/009](project-membership.md) for entry-path-specific
  active membership and the absence of a deactivate action. Identity/removal
  lifetime and queued-work handling still require connected review.
- Depends on [RES](project-resolution.md) for identity/inputs, whose identity
  naming policy is approved but adoption/revalidation remains unresolved.
  OPS-017 owns initial manual job configuration snapshots; RES continues to
  own resolution semantics and RES-009's deployment history. ACT-008 owns
  explicit configuration transition effects.
  Lifecycle-action contracts still need adoption;
  a folder/display name is not proof of a safe runtime target.
- Depends on [RES-010](project-resolution.md#res-010-manual-update-uses-identity-mounted-project-paths)
  for verified host/container path identity and the global read-only fallback
  that disables Docker mutations when the mapping cannot be established.
- Consumed by [LIVE](live-state.md) for queued/executing presentation and
  optional manual-job viewing under OPS-002 and drawer access under LIVE-009.
  Metrics and viewer transport are not execution ownership or completion evidence.
  LIVE's owner-requested overall action/activity timeline must use actual
  operation status rather than infer success or causation from nearby Docker
  container events. Operation-history persistence and container linking remain
  unresolved; no executor or history implementation is approved by that UI scope.
  LIVE-010 consumes OPS-017's snapshots for read-only reconfirmation diffs.
  LIVE-013 places a future shared queue view in the Activity page, including
  recent job outcomes and action-type filtering; controls remain to refine.
- Consumed by [ACT](stack-actions.md) and [UPD](image-updates.md) for OPS-017's
  initial manual job configuration snapshots; action effects and Update runtime
  eligibility remain with those contracts.
  ACT-008 also consumes OPS-018's multi-identity execution coordination.
- UPD consumes OPS-022's shared queue and worker limit for image checks; UPD-025
  owns the stale manual duplicate warning and shared checking presentation.
  OPS-023 and OPS-024 define the reviewed same-stack waiting scenarios; OPS-025
  defines continuation after a known read-only check failure and OPS-026
  prioritizes manual actions over pending bulk checks on other stacks. OPS-027
  selects execution-start configuration for image checks; OPS-028 resolves the
  reviewed invalid-input failure ahead of a confirmed Update.
- Consumed by [GIT-002/003/005](git-stacks.md): CI deployment is unattended after
  explicit enablement/request and retains its selected Git commit while waiting.
  Queue policy cannot silently replace the commit within an accepted request.
- Consumed by proposed manual lifecycle mutations in the
  [product plan](../planning/README.md#safety-and-ownership-before-execution).
  Shared-resource operations and external clients need separate participation
  analysis; this is not a whole-host or every-path coordination guarantee.

## Acceptance Cases

- Scheduled and manual image checks use the shared action queue and global
  worker limit without requiring stack activation or authorizing mutation.
- A scheduled image check waits behind a running mutation on the same stack;
  other eligible stacks can use available workers.
- A confirmed manual Update waits behind a running check on the same stack,
  rather than canceling it or starting concurrently.
- A known read-only image check failure is shown and does not alone pause the
  stack's lane or prevent eligible queued work from continuing.
- A manual action on another stack takes priority over pending scheduled bulk
  checks without interrupting running checks.
- A queued image check resolves current configuration when it starts; invalid
  or unavailable inputs are reported rather than silently substituted.

Owner-approved outcome scenarios, not implemented or executed tests:

- A stack mutation is running; another eligible manual or CI mutation is
  admitted with waiting capacity available. It is visibly queued, not refused
  merely as busy, and does not execute concurrently with the first mutation.
- Warn at 64 pending jobs; running jobs do not count. At 1,024 pending jobs,
  reject additional jobs that would exceed the ceiling, including concurrent
  admissions; an explicit replacement may proceed only within that ceiling.
- A stack initially allows one pending manual action, excluding running actions
  and scheduled background jobs. The limit can be changed globally or overridden
  for that stack; background jobs remain subject to applicable global and
  duplicate-pending limits.
- When a stack's manual pending slot is full, the warning identifies the
  existing pending action and offers explicit replacement. Declining leaves it
  unchanged and does not accept the new action. Confirming replaces it only
  if it is still pending and the new action can be accepted; failure does not
  silently discard the existing pending action.
- The global queue uses the selected Low, Medium or High worker concurrency
  of 1, 2 or 4 stack actions respectively, without running two actions for
  the same stack concurrently. Custom remains subject to that same-stack rule.
- When stack A is running and its next pending action precedes stack B's
  pending action, an available worker can start B while A waits. Pending
  actions for each stack retain their requested order unless explicitly
  Force started under OPS-009.
- New actions enter at the configured top or bottom, initially Bottom; Top
  does not make a later action overtake earlier pending work for the same stack.
- A stack without a placement or pending-limit override inherits the
  corresponding global default; the worker count and total ceiling stay global.
- Initial concurrency defaults to 2 workers; Custom accepts 1-16, not Unlimited.
  Lowering limits preserves running and pending work while restricting new
  admission/starts.
- Jobs from two folders with the same engine/project name share one ordered
  execution lane. A folder's name change cannot create simultaneous normal
  execution for that same folder.
- A failed action pauses its lane and retains waiting work; a successful
  application with only non-application preparation failures does not pause
  solely for those failures.
- Authoritative job storage failure prevents new starts, not continued
  execution of already-running work; missing durable outcomes are not success.
- An oversized snapshot or exhausted protected snapshot budget rejects
  admission and leaves any pending replacement target intact.
- Completed-job history removal cannot evict a snapshot still needed to reclaim
  a deployment that may have resources.
- A manual Up confirmed with Force recreate Off remains Off when it starts,
  even if the global default changes to On while it waits. A subsequent
  confirmation uses the new default.
- An Up confirmation presents resolved image A. If confirming resolves image B,
  no job is admitted; show an updated confirmation for B. A further change to C
  requires another confirmation. Only a matching confirmation can accept a job.
- Comments, unused interpolation variables and unrelated application data writes
  that do not change resolved configuration do not require reconfirmation.
- If inputs cannot resolve during confirmation, report the error and do not
  accept a job using the earlier snapshot.
- A queued manual job accepted for resolved image A still executes its saved
  configuration A after source files change to image B, change project name or
  become unreadable. Those changes do not pause or retarget this job.
- A file change after the final matching confirmation cannot substitute newer
  resolved configuration at execution; the saved snapshot is used instead.
- Recoverable confirmed-unstarted jobs retain their configuration snapshots and
  options after restart; OPS-007's recovery controls still apply.
- Move to top prioritizes a pending job without bypassing the worker limit,
  queue pause or earlier pending work for its stack.
- Force start requests cancellation of a running same-stack job. If it is
  confirmed stopped, the selected job can start with one temporary extra worker.
  If stopping remains uncertain after the configured wait, initially 30 seconds,
  the selected job starts only after an explicit warned choice to proceed despite
  possible overlap.
- Where a stack's configured limits permit multiple pending jobs, Force
  starting a later one leaves the others in the queue and prioritizes the
  selected job ahead of them.
- Force start can run the selected job while the global queue is paused,
  without resuming the rest of the queue.
- Force stop requires confirmation with a partial-effects warning, shows
  stopping while awaiting the result and reports uncertainty if termination
  cannot be confirmed.
- The global queue design can accommodate future background jobs without
  requiring background checks or updates in the initial action slice.
- A repeated schedule tick for an already pending task and target does not
  create a duplicate; by default it also leaves the pending job's position
  unchanged, including when the queue is paused.
- A queued deployment still targets its requested Git commit under GIT-003;
  waiting does not authorize retargeting it to a newer branch head.
- A waiting receipt or queue status is not reported as running or successful
  completion of the requested operation.
- A confirmed manual action continues when its output viewer closes, the user
  navigates away or the viewer connection is lost; reopening observes the same
  job without dispatching it again.
- Reopening a running or recently completed manual job shows retained earlier
  output within the prototype's up-to-24-hour completed-output window. If the
  bound truncated older output, the viewer indicates this.
- After an application restart within that window, retained completed-job
  output can be opened without automatically reopening its viewer or rerunning
  the action.
- Job output has both per-job and total bounds. Exceeding the 1 MiB per-job
  limit, including with a single oversized chunk, retains the newest output
  within that bound and indicates truncation.
- Job-output storage uses a 32 MiB starting overall target, accounting for
  applicable storage overhead without assuming payload bytes equal disk usage.
- All jobs' retained output uses one dedicated SQLite database, separate from
  application, metrics and container-log databases.
- Under total-budget pressure, discard oldest retained output first even if it
  belongs to a running job and newer output belongs to a completed job.
  Indicate truncation and retain the affected job's status.
- Replace-in-place progress updates do not accumulate as duplicate redraws in
  saved output; genuine separate repeated messages remain visible.
- If output storage fails during a running action, the action is not stopped
  or blocked solely by that failure. Report recording loss when possible and
  keep its actual operation result distinct.
- After an app restart during a manual Up whose outcome cannot be confirmed,
  show the interrupted/unknown outcome, request a fresh stack snapshot and
  do not automatically rerun under the default policy or claim the operation
  succeeded or failed without evidence.
- By default, an unknown action outcome after restart pauses the affected
  stack, not unrelated stacks. Choosing Resume presents a partial-effects and
  possible-overlap warning; declining keeps that stack paused, and accepting
  does not retry the uncertain action.
- If Skip and continue is explicitly configured, an interrupted action remains
  marked outcome unknown and is not retried; later stack actions may proceed
  automatically, with the uncertainty visible.
- Users can revisit job status and outcome in history after jobs leave the
  active queue; an unknown outcome is not presented as success or failure.
- Completed job history has an up-to-24-hour window and a separate cap of
  10,000 completed records; remove oldest completed records first when needed
  to enforce the cap and indicate when available history has been shortened.
- When that cap removes a job record, its independently retained output can
  still be found where applicable, subject to OPS-005's own retention bounds,
  without claiming that the removed outcome is available.
- If an app restart interrupts an Up with a manual Restart queued behind it,
  and that Restart is confirmed not to have begun, retain it pending in the
  global queue rather than executing it automatically under the default
  affected-stack pause. The user can remove it or explicitly resume that stack.
- Pausing the queue during normal operation prevents ordinary new job starts
  without cancelling actions already running; explicit Force start may run
  only its selected job while the queue stays paused.
- When work for a stack is running, an ordinary Delete is refused as
  busy without joining the queue, starting Down or removing project files.
- When cancellation of a forced Delete is accepted, the folder is not deleted,
  while action-stopping work already underway continues.
- When cancellation of a forced Delete is accepted while Down is running, Down
  continues and the project folder is not deleted. If Down succeeds and Delete
  proceeds, cancellation is disabled before a short buffer and folder deletion.
- A cancellation racing the cutoff has exactly one outcome: accepted with no
  folder deletion, or too late after the cutoff. The delay is not relied on to
  decide the winner.

Pending scenarios include detailed full-capacity and concurrent-admission
handling, multiple pending requests, predecessor failure, cancellation/expiry,
removed/recreated stacks, changed inputs, lost credentials and other server
interruption/restart cases.

## Decisions

- 2026-11-19: The initial recommendation favored busy refusal to reduce initial
  implementation complexity. After scenarios/source review, the recommendation
  changed to bounded queueing for this unattended-CI product: refusal moves retry
  responsibility to each caller, while queues absorb temporary contention.
- 2026-11-19: Owner approved B, bounded same-stack queueing, for manual and CI
  mutations. This is a standalone decision, not adoption of every plugin lock
  timeout or GitHub pending-run replacement behavior.
- 2026-11-25: Owner selected warning at 64 pending jobs and rejecting
  additional jobs at 1,024 pending jobs globally, then selected one pending
  manual action per stack as the initial default, excluding scheduled
  background jobs. The owner selected warning and rejection as the default
  behavior when the per-stack manual limit is full, then clarified that the
  warning should offer explicit replacement of the displayed pending action.
- 2026-11-24: Owner selected independent server-owned manual jobs with immediate
  optional output viewing; leaving or reopening the viewer does not stop or
  repeat the action. OPS-005 later selects bounded output replay; exact limits
  and interruption policies remain open.
- 2026-11-25: Owner selected bounded manual-job output replay while running
  and initially for one hour after completion, with truncation indicated. The
  owner later selected up to 24 hours within the existing bounds. The owner
  also selected a 1 MiB per-job limit and a 32 MiB starting total storage
  target, whose actual enforcement depends on the storage arrangement. The
  owner selected completed-output-first eviction when completed and running
  output both compete for that budget, then superseded it with global FIFO.
- 2026-11-25: Owner requested FIFO handling, avoiding readily identifiable
  blank lines and avoiding repeated saved copies of replace-in-place progress.
  The owner clarified that global FIFO supersedes completed-output priority.
- 2026-11-25: Owner selected continuing an already running action and warning
  about lost output if output storage fails.
- 2026-11-25: Owner selected a dedicated SQLite output database shared by all
  jobs, leaving job-status storage and recovery separate.
- 2026-11-25: Owner selected on-demand access to retained completed-job output
  after application restart, without automatically reopening the viewer.
- 2026-11-25: Owner selected an interrupted/unknown outcome, fresh state
  observation and no automatic rerun for the reviewed in-flight Up restart,
  then requested a bounded block on new same-stack actions while earlier work
  may still be running. The owner then selected an explicit warned administrator
  override after a 30-second check, with earlier release when stopped is confirmed;
  the owner subsequently superseded the check and separate override with a
  warning and explicit user choice on resumption. The owner later limited the
  default recovery pause to affected stacks and requested configurable
  automatic retry or skip-and-continue alternatives. The owner selected Skip
  and continue without retry while preserving and displaying unknown status.
- 2026-11-25: Owner selected reporting a confirmed-unstarted manual Restart
  queued behind that Up as not run after app restart, without automatic
  resumption. The owner later superseded that discard decision with a paused
  global queue that retains recoverable pending jobs for user removal or
  explicit resumption, and selected letting running actions finish on a
  normal-operation pause. The owner later changed the recovery pause from
  global to affected stacks only.
- 2026-11-25: Owner selected a global queue with Go workers, bounded
  Low/Medium/High concurrency presets of 1/2/4 and a Custom option. Custom
  bounds and unlimited concurrency remain under review. The owner subsequently
  selected the same queue as the future home for background jobs, with their
  detailed policies deferred, and selected eligible scheduling that
  skips busy stacks. Force stop and pending-job priority controls were requested.
  The owner requested startup queue and interrupted-action retry settings and
  selected at most one pending scheduled job per task and target, with
  configurable repeat handling defaulting to no change. The owner selected
  configurable top-or-bottom placement, initially Bottom, and proposed a
  per-stack pending limit and overflow settings. The owner selected global
  defaults with stack overrides for placement and the pending limit, and
  requested reuse of meaningful preset/Custom controls in global settings.
- 2026-11-25: Owner favored Move to top respecting limits and requested Force
  start with cancellation, a configurable wait initially set to 30 seconds
  and an explicit choice if stop remains uncertain. The owner selected keeping
  other same-stack jobs pending rather than removing them, and allowing the
  selected Force start job to run while the queue remains paused. Remaining
  Force start details need refinement.
- 2026-11-25: Owner selected confirmed Force stop with a partial-effects warning,
  stopping progress and truthful or uncertain outcome reporting.
- 2026-11-26: Owner selected OPS-017's repeated snapshot comparison during
  confirmation and execution of the saved confirmed configuration. Later edits
  do not pause or retarget accepted initial manual jobs, superseding OPS-015/016
  for that scope. Other guards and background/CI policy are not revised.
- 2026-11-25: Owner requested a historical queue or equivalent view for
  reviewing past job status and outcomes, then selected up to 24 hours of
  completed job history with a separate cap of 10,000 completed records.
  Presentation remains open.
- 2026-11-24: Owner excluded ordinary Delete from queueing behind same-stack
  work. The owner described forced Delete confirmation, visible phases and
  cancellation that does not interrupt stopping actions. The owner later chose
  to allow cancellation during Down, with a short buffer after its cutoff
  before folder deletion, and approved an atomic server decision for a
  cancellation racing that cutoff. The owner later deferred Delete and preferred
  a 30-second no-response error that leaves the folder intact. Its interaction
  with viewer independence and safe execution needs later refinement.
- Open: Numerical capacity, ordering/coalescing, fairness, cancellation, expiry,
  full-queue behavior, predecessor failure, durability/restart and resource limits.
- Open: Exact stack/runtime identity domain, safe execution-time revalidation,
  source/configuration changes, shared resources and lifecycle cleanup.
- 2026-11-26: The owner approved the initial policy package: OPS-018 execution
  domains, OPS-019 failure/durability, OPS-020 protected snapshots, OPS-008
  default/bounds/resizing and OPS-009 bounded Force start. Earlier open items
  above are historical where these bounded decisions settle them; external
  clients, future jobs and technical verification remain qualified.
- 2026-12-01: The owner initially selected a cross-platform process lock before
  restart recovery, then clarified that shared-volume replicas are out of scope
  and deferred both the duplicate-process guard and recovery startup wiring
  until executor integration. The lock would only guard two processes using
  one data directory; it is not a replica/load-balancing feature.

## Verification

Internal admission, confirmation, snapshot and migration race tests now exist.
Their bounded results and full-suite qualifications are recorded in the
[admission verification record](../verification.md#persistent-action-admission-foundation).
No scheduler, lifecycle execution, public action/diff UI or deployment-history
fulfillment is claimed. Source documentation was inspected, not plugin
enforcement reproduced. Document checks validate structure, IDs and references,
not fairness, safe execution, cross-client coordination or whole-contract
fulfillment.