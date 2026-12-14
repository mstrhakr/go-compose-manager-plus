+++
title = 'Development'
url = '/development/'
weight = 30
+++

## Daily commands

<p>Install Go 1.27.5, Node 24, GNU Make, and a C compiler (Go race tests use CGO).
On Windows, use an appropriate Make/GCC toolchain or WSL for the local full suite;
native Windows behavior is separately checked by CI. Docs builds need extended
Hugo 0.169.0; Hugo resolves the pinned theme as a Go module. Docker is optional
until working on container surfaces.</p>
<pre><code>make setup       # once: locked npm tools and Playwright browsers
make test        # all Go, JS/unit/API, and desktop/mobile browser tests
make check       # above plus vet, formatting, build, assets, contracts
make fmt         # format Go code
make test-go      # focused race-enabled Go checks
make test-js      # Node unit tests and browserless HTTP tests
make test-e2e     # Chromium, Firefox, WebKit, mobile Chromium
make check-workflows # workflow lint and token/pin policy
make check-security  # npm audit and Go vulnerability analysis
make check-container # Docker build and vulnerability scan
make docs         # default docs build
make docs-contracts # opt-in preview including contracts
make docs-development # opt-in preview including contributor docs
make check-docs   # test public and opt-in site variants</code></pre>
<p>Linux browser system dependencies can be installed with
<code>npm exec -- playwright install --with-deps chromium firefox webkit</code>.
Run privileged OS installation yourself when your environment requires it.
VS Code's default Test task runs <code>make test</code>. No separate test.sh is
needed: a wrapper would only delegate to Make, never maintain a second test list.</p>
<p>Playwright starts/stops a dedicated Go server at 127.0.0.1:18080 and refuses
to reuse an unrelated existing listener. Two workers bound memory use; tests
do not retry failures. Reports and failure traces are local ignored artifacts.
Node unit tests use the built-in runner; HTTP and browser tests use Playwright.</p>
<p>The internal <code>updates.Check</code> foundation compares configured published
images with each observed container's immutable Docker image ID. It reads public
registry manifests and image configuration through the pinned
<code>go-containerregistry</code> client with anonymous authentication, bounded
HTTPS responses and no layer downloads. It does not use Docker credential
files, pull images or change containers. The shared action store persists bounded
job-time observations separately from configuration snapshots. Matching configuration
digests describe observed image identity, not pull readiness or deployment.
Initial support is Linux/amd64 without CPU-variant or OS-feature selection;
ambiguous indexes, other platforms, missing baselines and registry failures are
explicitly inconclusive. Build-based/non-pullable services are unsupported.
The check uses the Compose service platform before
<code>DOCKER_DEFAULT_PLATFORM</code>, then the Engine platform.
Action confirmation fingerprints also track the resolved default platform.
The stack drawer's Updates tab admits authenticated, CSRF-protected manual
checks to the same durable action queue and worker limit used by mutations.
Checks resolve their Compose inputs when execution begins, can inspect inactive
available stacks, and retain bounded, escaped job observations for status and
result presentation. Per-copy result reconciliation retains stale positive
evidence with its original check time, detects removal only from a successful
check-time Docker inventory and expires removed-copy presentation after 24
hours. A 32 MiB payload budget protects replay evidence; checks reserve space
before execution. The status is polled across open browsers; closing the drawer
does not cancel accepted work. Automatic regular-check scheduling and live
Docker pull parity remain unverified. Storage-pressure and removal-expiry
SQLite regressions passed in hosted CI run <code>48626314369</code> on revision
<code>ecc9c0c</code>; the local SQLite-backed test run was intentionally skipped.
Manual Update uses a persisted, authenticated confirmation and the production scheduler; its
read-only reconfirmation diff can include sensitive values for the signed-in
administrator. Responses use no-store; the comparison and request diagnostics
do not log configuration values.
The drawer follows the
accepted job's progress without treating queue acceptance as success. Run
<code>go test -race ./internal/updates ./internal/runtime -run 'TestRegistry|TestMetadataTransport|TestCheck|TestImageCheck|TestSnapshot'</code>
for focused fixture checks. These do not establish live Docker pull parity.</p>
<p>The Overview aggregate backend lives in <code>internal/actions</code>.
<code>Store.UpdateOverview</code> returns the most recently started Update for
an exact folder path and its pending Update count from one database snapshot.
Start order is recorded in the same transaction as reservation, independent of
output recording. Pending jobs do not replace an older started result.
Upgrades retain current running jobs but explicitly report missing historical
ordering rather than infer it from admission timestamps.
<code>Store.UpdateProgress</code> reads only the selected job's retained work,
distinguishes indeterminate from unavailable progress, and serializes the
last-served aggregate with action completion. Failed/unknown outcomes freeze
that value without acknowledging uncertainty or resuming a queue. Missing or
failed output recording remains unavailable. Overlapping older observations
cannot replace newer ones; an accepted running observation persists a compact
value and observation timestamp on the FULL-synchronous action connection.
The stack Overview and Updates detail views consume this shared aggregate.
<code>Store.UpdateProgressSnapshot</code> returns progress and the authoritative
job state from the same publication transaction, so completion during an output
read cannot pair terminal progress with a stale running label. The detail view
reuses its retained output read rather than fetching it twice. Overview polls
independently, keeps an exact-job Updates link and reports refresh failures
without clearing the previous status. Both endpoints retain authentication,
registered-project access checks and no-store responses. Queue rows use the
same job-specific snapshot owner, after one registered-project access lookup.
They show indeterminate pending work without reading output and show
unavailable progress for unregistered projects or failed reads. Running jobs
that finish while loading are grouped and filtered using the returned state;
terminal reads do not write progress. Queue refresh reads up to the existing
100 recent results plus running Updates, with each output bounded to 1 MiB and
the output store's best-effort total target at 32 MiB. Check/Up/Down jobs do not
receive a speculative percentage.</p>
<p>Work timing uses the median of at most 20 successful samples for each supported
type. With no history, the current fallback pace is 2 seconds for local image
checks, 60 seconds for pulls and 30 seconds for Compose application. The pace
is fixed when each phase starts and the final 10 percent of an active item's
share is withheld until it finishes. These are progress estimates, not action
timeouts; layer progress is not assumed to describe a whole image. History
read failures do not silently select a fallback. Build work remains unsupported.
Application schema v19 stores result-open markers by stable account and job,
cascading on account/job deletion. Successfully loading a terminal result in a
visible Updates tab or the selected Queue job records only presentation state
through a CSRF-protected POST. Loading a hidden Updates panel does not count.
View markers do not modify actions, Activity, recovery acknowledgements or
safety pauses. Failed saves are explicit and retryable; opening an old result
does not clear a newer job's indicator.</p>
<p>The internal Compose SDK execution boundary supports native Up and a separate,
service-scoped Update operation. Both use the configured Unix socket and check
the expected Engine identity before and after execution. Native Up accepts only
services with an image and explicit <code>pull_policy: never</code>; builds,
providers, models, jobs, image volumes and API-socket injection are refused.
Update receives only services whose complete all-running replica set was
revalidated by its caller. It narrows the saved Compose model, removes
dependencies and unreferenced project resources, pins each selected service to
its observed replica count, forces <code>pull_policy: never</code>, and refuses
unsupported selected services before calling SDK Up. Both operations add
Compose identity labels to a copy, not the saved snapshot. The Update boundary
also rejects selected bind, file-backed config/secret and credential-spec paths
that are unresolved or outside the resolved project working directory. Startup
inspects the manager container's actual daemon-reported mounts and gates image
pulls and Compose mutations on an identity-mapped discovery root. If inspection
or mapping verification fails, the server remains available with a persistent
read-only warning. Selected file-backed paths are also checked against nested
mount mappings before Compose runs. Changing the discovery root invalidates
the gate until restart. This boundary does not exclude races from external
Docker clients. Production startup configures the guarded executor and starts
the scheduler when Docker is configured. The stack Updates tab exposes manual
Update preparation and confirmation; general Up/Down controls and automatic
regular-check scheduling remain unavailable. Run
<code>go test -race ./internal/runtime ./internal/actions -run '^TestCompose'</code>
for the fake-engine and guard tests; they do not prove live daemon mount
identity or native Docker behavior.</p>
<p>Internal Update preparation is separate from native Up. It reads the saved
project, records initially running physical copies, prepares supported images,
and rechecks the complete per-service replica sets. A service with mixed
running/stopped replicas is skipped as a whole; any service replica-set change
during preparation also excludes that service. No newly started or added
service is included. Its report retains per-service preparation failures and
blocks all application when an eligible target failed preparation, while a
non-target preparation failure does not block ready targets. Omitted and
<code>always</code> policies pull; <code>never</code> requires a verified local image and
<code>missing</code>/<code>if_not_present</code> pull only when absent, except
for <code>latest</code>. Ambiguous local platform evidence fails safely.
Timed policies, build-based and dependent-image arrangements are explicitly
unsupported. The opt-in scheduler executor applies only narrowed eligible
services and atomically saves the preparation/application report with the job
outcome. Successful partial application is recorded as <code>partial</code>
without pausing the action lane; uncertain Compose execution is
<code>unknown</code>. The report excludes configured image references and raw
errors. The queue reserves 1 MiB per running Update against a separate 32 MiB
result-payload budget before execution. Under pressure it evicts oldest completed
details first, then acknowledged unknown details, while preserving job outcomes
and marking evictions. Unknown results remain protected until acknowledgement;
when capacity remains unavailable the Update stays pending and unrelated work
can proceed. Oversized reports are explicitly refused before application.
This is not a filesystem quota, ordinary result expiry is not implemented, and
the public unavailable-details presentation is not wired. A bounded live-Docker fixture
checks service-scoped convergence and revalidation; it does not prove safety
against concurrent external clients. Run
<code>go test -race ./internal/actions -run 'TestPrepareUpdate|TestComposeUpdateExecutor|TestSchedulerPersistsPartialUpdateWithoutPausingLane|TestUpdatePreparationOutcomeAndResultAreAtomic'</code>
for focused fixture checks.</p>
<p>The internal action-output store uses its own SQLite database and preserves
job identity independently of job outcomes. It keeps the newest 1 MiB per job,
marks truncation, and evicts globally oldest output under a best-effort 32 MiB
SQLite-file target. File lengths include the database and SQLite sidecars; this
is not a hard filesystem quota. Recording failures are returned and marked
unavailable when possible. Completed output can be expired explicitly after
24 hours. A bounded internal progress processor accepts Compose and Docker pull
events, coalesces same-phase snapshots by resource, and exposes latest
per-resource state to an in-process consumer. The scheduler captures output for
running mutations. Persistence runs asynchronously; queue or storage failure
marks output unavailable without changing the action outcome. Startup opens the
output database, expires completed output at startup and every five minutes,
and starts the scheduler only when Docker is configured. Scheduler startup
recovers interrupted action records as unknown. The authenticated stack
Updates tab reads the latest retained output by exact registered project path
and polls every two seconds while capture is running or finalizing; the
container drawer links to stack details only for a unique Compose-name match.
The viewer currently renders per-resource progress records, not arbitrary
command stdout. The stack Updates tab can submit a manual Update and follow its
accepted job; general Up/Down controls are not wired. The action and output databases are
separate; cross-database recovery remains unresolved, and interrupted output
may be incomplete. Output can contain sensitive data and is shown only through
the authenticated, registered-project access check.</p>
<p>For populated dashboard screenshots without a Docker connection, run
<code>npx playwright test tests/e2e/dashboard-preview.spec.js --project=chromium</code>.
This test renders the real dashboard templates and aggregate-chart builders
using clearly labeled synthetic container observations for the current last
hour. The Overview selector switches a single visible chart between CPU,
memory and combined network receive/transmit. It generates new timestamps on
every run, includes sample gaps and a
load spike, and writes light/dark 2560×1440 screenshots under
<code>test-results/dashboard-synthetic-*.png</code>. Preview data uses temporary
test state only; it does not seed the running application's database or enable
production collection.</p>
<p>The same browser command captures a single-container Observability preview:
separate filter and container-name sidebars, a vertical synchronized timeline,
stacked CPU/memory/network charts and observed events beneath them. It writes
light/dark 2560×1440, reduced-content-area and compact screenshots under
<code>test-results/observability-single-container-*.png</code>. Synthetic
snapshot names are test-only; real names and filters use an on-demand read-only
Docker snapshot, with retained IDs used for history absent from the snapshot.
The preview does not seed synthetic log records. Production logs are shown only
when their independent source is enabled; retained history is hidden while Off.</p>
<p>Observability isolates its workspace stacking context and its chart/record
pane. The sticky timeline occupies the higher local layer so its hover details
remain above charts, open series menus and record tabs without competing with
application-level overlays. The preview browser regressions check actual
overlapping paint order at wide and compact desktop widths in both themes.
The timeline rail suppresses native text selection and cancels native pointer
defaults when starting a pan; recorded text outside the rail remains selectable.</p>
<p>History database connections use in-memory SQLite temporary storage, including
replacement connections, so queries do not require a writable system temporary
directory in the read-only scratch image. This is query workspace only:
metrics/log records and WAL durability remain disk-backed. Identity queries
deduplicate before sorting the resulting IDs in Go, avoiding a sort of every
retained log key. Identity failures are logged separately for metrics and logs;
their page warning does not imply that independent charts also failed.</p>
<p>State snapshot reconciliation performs Docker list/inspect calls outside the
shared state-persistence mutex and limits inspection concurrency to the existing
eight-worker collector bound. Each completed observation rechecks stored state
and gaps while holding the persistence mutex; a refresh may close only the
shared gap it began reconciling, not a newer gap. Both stats-enabled and
state-only event watchers use this owner. Slow Docker calls can still delay
their own refresh, but must not hold state persistence hostage to network
timeouts.</p>
<p>Go tests use the standard testing and httptest packages. Add table-driven
configuration tests and handler tests near the implementation. For an individual
package, run <code>go test -race ./internal/web</code>.</p>
<p>The initial action foundation uses <code>discovery.ResolveActionProject</code>
on top of discovery's guarded <code>ResolveProject</code>. It preserves the existing local
interpolation environment, native default-file selection and explicit errors;
unsupported <code>COMPOSE_FILE</code> selection is still rejected.
<code>ConfigurationFingerprint</code> compares resolved configuration, including
profile-disabled services, without retaining or logging serialized secrets.
Comments, unused interpolation variables and unrelated application data writes
do not change the fingerprint. OPS-017 now selects confirmation-time snapshot
comparison and execution of saved confirmed configuration, superseding the
earlier queued configuration-change pause for initial manual jobs.</p>
<p>The internal <code>actions.Store</code> now prepares confirmations, repeats
resolved-configuration comparison and admits matching pending jobs atomically
into the protected application database (schema version 9). Effective options
are retained; a changed model returns a refreshed confirmation without admission.
Accepted job IDs make confirmation retries attach to existing work. Admission
rechecks administrator identity/setup, current-root membership and capacity
under SQLite writer ownership, including explicit pending replacement.
Caller identity and engine identity must come from trusted server boundaries,
not browser form fields; public action routes do not exist yet.
<code>actions.OpenStore</code> owns a separate FULL-synchronous connection to
the existing application WAL database; close the store when its owner stops.
The driver applies the durability setting to replacement connections too.
Ordinary application/session connections retain their previous settings; this
does not change metrics/logs database ownership.</p>
<p>Unaccepted confirmations expire after one hour; a configuration-change
reconfirmation keeps the original deadline. Accepted jobs do not expire on that
timer: retries attach while their job history remains. Schema 9 stores each
accepted confirmation's actual deadline so canceled-history cleanup cannot
discard a still-live retry record. The existing 24-hour/10,000-record canceled
history policy reclaims only unprotected records. When protected canceled history
fills the cap, admission fails explicitly without losing a requested replacement.
Prepare a fresh confirmation after expiry; no public confirmation UI exists yet.</p>
<p><code>discovery.MarshalConfiguration</code> produces secret-bearing snapshot
bytes for protected storage; <code>UnmarshalConfiguration</code> restores the
resolved model without source-file reads. Native canonicalization/defaults,
inactive service/job selection and resolved config contents are preserved.
Live action capture resolves inactive service environment/label files without
enabling those services or changing ordinary inventory discovery. Restoration
does not reread environment or label files.
Never log raw snapshots. LIVE-010 permits an authenticated manual Update
reconfirmation comparison to display resolved values. Payload caps are 1 MiB each and initially
64 MiB total, not filesystem quotas. Snapshots are conservatively retained;
deployment pins and safe reclamation are still pending. Focused validation is
<code>CGO_ENABLED=1 go test -race -count=1 ./internal/auth ./internal/actions ./internal/discovery ./internal/composeresolution</code>.
Production scheduler/executor wiring, output/history UI and the reconfirmation
diff are in progress. Snapshot restoration tests do not prove a lifecycle
executor avoids rereading environment or source references.</p>
<p>Internal action reservation uses SQLite writer ownership to select normal
jobs within the worker limit, preserving pending folder and confirmed
engine/project order. It returns an explicit list of pending jobs blocked by
inactive or changed membership while allowing unrelated eligible jobs to
proceed. It checks saved snapshot integrity before recording a running state.
A separate internal recovery operation marks interrupted running jobs unknown.
The internal scheduler acquires its own exclusive SQLite ownership transaction
before invoking it; direct recovery callers must establish the same boundary.
Failed
runtime lanes and unknown folder/runtime domains are recorded as durable pauses
independently of job history. Internal resume removes only the selected pause;
an unknown outcome requires explicit acknowledgement, without changing its
recorded outcome. Callers must authenticate and present the uncertainty warning;
there is no public resume control. These primitives are not wired to public
actions. The internal scheduler below adds runtime queue
controls and failure latching; safe startup integration, runtime/engine validation
and actual lifecycle effects remain unfinished.</p>
<p><code>actions.Scheduler</code> is a single-use internal owner around these
reservation/outcome primitives and an injected executor. It dispatches only saved
confirmed models and options, relying on the store for worker bounds, membership,
folder/runtime ordering and durable domain pauses. Normal global Pause stops new
reservations and lets reserved work finish; Resume wakes eligible work. This
pause is process-local and does not decide a persistent startup queue policy.
The owner must call Notify after committed queue or eligibility changes, including
admission, membership, settings or domain resume through any handle.
Wakes coalesce; idle and paused
schedulers do not poll or write the database.</p>
<p>Run the scheduler only with a server-owned context. It holds a write
transaction in <code>actions-owner.db</code> for its lifetime, acquires it
before recovering interrupted jobs, and retains it while draining reserved
work. This prevents a second cooperating scheduler using the same data directory
from recovering or starting jobs concurrently. It does not guard direct store
callers, external Docker clients, other data directories or filesystems without
reliable SQLite locking. Unexpected
reservation or outcome-persistence failures permanently halt new starts for that
scheduler, even if storage later recovers; other reserved work can finish and
attempt to record its outcomes. Run and Resume report the latched failure.
An outcome that cannot be recorded remains uncertain; no automatic retry or
fabricated completion occurs. Invalid or contradictory executor reports are
logged and recorded as Unknown with a durable domain pause when possible.
Do not construct a replacement scheduler to bypass a failure latch.
Controlled-executor race tests exercise this orchestration, not Docker effects.
No application startup, recovery presentation, public control or container
application executor is connected. The internal ownership guard does not establish a
complete application-level startup/recovery boundary.</p>
<p>For shorter interactive output, use <code>make check QUIET=1</code>.
Each check announces its start and completion; output is captured and printed
in full if that check fails. The default remains unchanged. This reduces
visible logs, not test runtime. For GitHub progress, <code>make pr-checks</code>
watches the current branch's PR, or use <code>make pr-checks PR=9</code>.
<code>make run-watch RUN=123</code> follows a specific Actions run with
<code>gh run watch --compact --exit-status</code>. These targets need an
authenticated GitHub CLI; PR watch output is the standard <code>gh</code> output
and may repeat status lines.</p>
<p>For an opt-in live Docker snapshot check, run
<code>CMP_LIVE_DOCKER=1 CMP_LIVE_ACK=/var/run/docker.sock make test-live-docker</code>,
replacing the acknowledgement with the exact socket path. It creates a
uniquely named disposable Compose container with no host mounts, ports, networks
or named volumes, then removes only a verified fixture container and its
anonymous volumes. It requires
the development image to be present locally; it does not pull, build or prune.
It is not part of <code>make check</code> and a crash can leave a fixture behind.
Use a disposable daemon when stronger isolation is needed.</p>
<p>For the opt-in guarded Update integration test, run
<code>CMP_LIVE_DOCKER=1 CMP_LIVE_ACK=/var/run/docker.sock make test-live-update</code>
against an approved socket. It requires the already-local
<code>postgres:16-alpine</code> image and builds a uniquely labeled fixture
image without pulling. The fixture has no host mounts, ports, networks or named
volumes. It checks two updated running replicas, mixed and stopped services,
an excluded dependency and an undeployed service, plus a replica stopped during
preparation. Cleanup checks the engine identity and fixture ownership before
removing fixture containers, anonymous volumes and the image tag; it never
prunes. Docker's build cache may retain a layer, and a crash can leave fixture
resources behind. The test is not part of <code>make check</code>; use a
disposable daemon for stronger isolation.</p>
<p>The test-only metrics spike can stream read-only stats for one explicitly
selected running container for ten seconds, writing only to a temporary
tstorage directory. It does not create, start or stop containers:</p>
<pre><code>CMP_METRICS_SOCKET=/var/run/docker.sock CMP_METRICS_CONTAINER=CONTAINER_NAME \
  go test -race -count=1 -run '^TestLiveStatsStorage$' -v ./internal/metricspoc</code></pre>
<p>Select a daemon and container only with their owner's permission. The socket
grants host-administrative access even though this test uses a read-only API
request. This short single-container test is not a representative resource
benchmark, retention implementation or continuously running collector.</p>
<p>To measure one hour of synthetic one-second samples for 1, 5, 25 and 50
containers without contacting Docker, run:</p>
<pre><code>CMP_METRICS_CAPACITY_TEST=1 go test -race -count=1 \
  -run '^TestSyntheticHourCapacity$' -v ./internal/metricspoc</code></pre>
<p>This writes temporary databases, verifies every series after reopening, and
reports directory sizes at the end of ingestion and after closing. Its generated
values and accelerated writes do not model production workloads or peak disk
usage and must not be used as storage guarantees.</p>
<p>For a disk-backed history-responsiveness regression without contacting Docker,
run the following on the filesystem being evaluated:</p>
<pre><code>CMP_METRICS_DISK_LOAD_TEST=1 go test -count=1 -timeout=5m -v \
  -exec 'env TMPDIR=/existing/writable/disk-directory' \
  -run '^TestDiskHistoryResponsivenessDuringCollection$' ./internal/metrics</code></pre>
<p>The temporary fixture contains 44 containers with 158,400 one-second stats
observations and recorded state. Managed stats and 44 independent per-container
log writers continue through twelve requests for identities, aggregate and selected-container charts,
state/events and selected logs. The test checks a two-second p95 responsiveness
budget (nearest-rank p95) and a shared five-second deadline per request.
It also verifies that every log writer and the stats writer committed new data.
It reports actual times;
these are regression budgets, not a production latency guarantee. Use real disk,
not tmpfs, for slow-storage acceptance. This does not populate a full log/event
hour, run authenticated HTTP pages, reproduce arbitrary host load or test Docker
driver/network coverage.</p>
<p>The runtime package also exposes a bounded, on-demand Docker stats snapshot
and conversion of two consecutive observations to CPU and I/O rates. It does
not start a collector. The caller must pass the previous observation only for
the same uninterrupted container instance and discard it after a disconnect.
Memory usage is raw Docker usage, not the CLI's cache-adjusted value. Missing
counters, resets and changing interface/device sets produce unavailable rates
instead of zero; platform support remains unverified.</p>
<p>A read-only Docker container inspection supplies a discrete running/health
state and start time. The sampler brackets each running stats request with
inspections, drops its baseline on errors or changes, and emits no stopped-state
zeroes. The opt-in application collector resolves the configured scope, updates
it on each collection cycle, and limits concurrent observations to eight.
Rates require an uninterrupted event stream and a stable container start time;
disconnects and errors discard rate continuity. Sampling intervals are targets,
not schedule guarantees.</p>
<p>Log capture uses the read-only Docker logs API, inspecting the
container's TTY setting before decoding. Finite reads require an end time;
live following uses an open-ended range with a caller-owned backfill start.
Low reads activated containers every 60 seconds; Medium reads them every 30
seconds; High follows all containers live. Periodic reads include stopped
containers' readable backlog. The log collector batches up to 128 records into
the managed <code>logs.db</code> during periodic reads and persists each live
record immediately. Records that age beyond the one-hour retention window
before a batch flush are discarded as expired. Periodic cursors advance only
through committed batch timestamps and reach the finite range end only after a
successful read; live reconnects resume from the latest acknowledged Docker
timestamp rather than wall-clock time.
Non-TTY frames preserve individual
Docker messages, including multiline and non-newline-terminated output; TTY
output is merged and line-oriented, without reliable individual partial-record
boundaries or stdout/stderr separation. It preserves message bytes with Docker
and receipt timestamps, container identity, stream and explicit truncation.
Messages are bounded to 64 KiB and frames to 1 MiB; malformed/oversized frames,
unavailable sources, consumer failures and following EOF return errors.
It does not parse application JSON or infer severity from stderr. SQLite log batches are bounded to 128 records;
selected-container and aggregate queries return at most 1,000 newest records
with a 1 MiB message-byte budget over a range of at most an hour, explicitly
indicating omitted results.
Duplicate output is preserved rather than silently treated as replay.
<code>OpenManagedLogs</code> now owns a dedicated <code>logs.db</code>, using the
same private-file, exclusive ownership, DB/WAL/SHM accounting and bounded
maintenance implementation as metrics history. Its log-only schema has its own
transactional pending-write marker and cumulative eviction history. Expiry is
strictly older than an hour and atomic within each database, not across files.
Log pressure evicts only oldest logs and cannot evict samples or state/events.
Prepared/committed interrupted batches are reconciled without automatic replay,
preserving original bytes and legitimate duplicates. Legacy metric-database
log records remain unchanged; destructive cross-database migration is not
implemented. Docker supplies no stable log-record IDs and its time-based replay
is best-effort: disconnected output may be missing or repeated, and status
reports this limitation. Custom keeps its selected Low/Medium/High
delivery preset; custom transport selection, save cadence/buffering/shutdown/
replay policy and lifetime cleanup remain deferred. No source-specific save
interval or dormant-history cleanup policy is exposed.</p>
<p>The SQLite metrics persistence foundation stores observations in a
separate <code>metrics.db</code>, preserving unavailable fields as SQL NULL.
Memory values use decimal text to retain the full unsigned Docker counter range.
Numeric samples may also retain immutable physical-ID-to-Compose-slot evidence
in the same managed sample transaction. The collector independently reads
Docker <code>/info</code> once per numeric cycle containing eligible native
Compose replica/explicit non-one-off metadata; inventory snapshots still use
only the container-list endpoint. Identity lookup failure is logged and leaves
numeric capture available by physical ID. Engine identity is not cached across
daemon changes. Selected charts include nonoverlapping proven replacements as
separate series, never cross-ID rate baselines. Observed active duplicates latch
ambiguity for retained slot evidence. Aggregate charts and state/event/log
selection remain physical-ID based. Orphan identity rows are pruned in the same
expiry/pressure-eviction transactions as their last numeric samples.
It persists observed event and state records but does not infer state between
snapshots. The collector reconnects the read-only Docker event stream and
deduplicates exact event replay keys (container, timestamp, kind and health).
State-only capture stores supported native create/start/stop/die/destroy/
restart/pause/unpause/OOM/health events. It inspects current context after
create/start/stop/die/restart/pause/unpause/health events; destroy remains an
event-only record because the container may no longer be inspectable. State
snapshots use their inspection times, never Docker event timestamps as
invented removal or recovery times. A shared Docker event-stream outage is
stored once and projected only onto containers with prior state context;
failed per-container inspections remain separate target-specific gaps.
Replay identities expire with their one-hour event records, and deduplication
cannot restore events missed during a disconnect. The approved inference of
zero values from specific known states, such as stopped, remains
unimplemented; an absent observation alone is not evidence of zero. A caller
can atomically delete
sample, event, state and log records before a cutoff, inspect SQLite file lengths,
inspect logical database page counts and reusable pages, attempt a WAL
checkpoint, and remove batches of oldest samples. Reusable pages are still in
the database file; reusing them can require additional WAL space. Each nonempty
sample eviction atomically updates a persistent cumulative count and timestamp
bounds; the bounds do not imply a continuous gap, and evictions made before
schema version 4 cannot be reconstructed. The persisted summary does not
describe event or state loss; the collector surfaces it as a warning when
collection is active.</p>
<p><code>ManagedStore</code> serializes reads, writes and maintenance under an
exclusive SQLite lock. Its caller supplies a byte limit. The collector runs
maintenance immediately and retries every five seconds, including while idle.
Maintenance expires records
older than one hour and attempts bounded oldest-sample eviction at a 90% active
logical-usage target. Its durable pressure gate prevents repeated eviction
when no measurable progress is made, including after reopening. It reports
paused writes and a cumulative eviction summary. A write can succeed before subsequent maintenance
fails; callers must distinguish <code>ErrWriteCommitted</code> and not retry
that committed batch. A failed commit returns
<code>ErrWriteOutcomeUnknown</code>; reconcile the batch before retrying it.
The managed store records a durable pending-write marker before each batch and
marks it committed in the same transaction as the data. A surviving marker
pauses maintenance and writes across reopening. The collector inspects the
atomic committed bit and clears the marker without replaying the interrupted
batch. The marker records the batch kind and start time, not the payload or a
replay identity. Event replay deduplication is separate; neither mechanism
reconstructs gaps. The implementation checkpoints frequently and its cost at
target sampling rates is unmeasured.</p>
<p>The authenticated Settings page stages and saves source-specific Stats,
State/events and Logs preferences. New installations start with all capture
Off; upgrades preserve prior metrics collection and state/event enablement but
leave logs Off until a delivery preset is explicitly saved. Overall Low,
Medium and High apply their concrete source values, Off hides retained history
without erasing it, and mixed settings show Custom. Stats retain the 15-second,
5-second and one-second transport profiles; State/events use Activated or All
containers independently of numeric stats and default to Activated while Off.
Logs use 60-second activated polling, 30-second activated polling or all-
container live-follow for Low, Medium and High. Custom preserves current
values and does not expose unapproved transport tuning. Independent decimal
starting storage targets are 128,000,000 bytes for metrics/state and
256,000,000 bytes for logs; they are configurable and are not changed by
collection intensity. Collection is default-off until explicitly enabled.
Enabling requires a configured Docker socket. Status shows
the latest cycle, event-stream state and failures. Once the collector has read
eviction history, Settings warns when storage pressure has removed samples,
including the cumulative count and timestamp bounds (not a continuous-gap
claim). To preserve default-off behavior, a disabled collector does not reopen
the metrics database on startup, so it cannot rediscover this warning until
collection is enabled. Preset size recommendations and the setup wizard remain
unimplemented.</p>
<p>This is not a hard disk quota: SQLite deletion does not itself shrink the
database, file lengths are not allocated blocks or peak usage, WAL and
transactions can exceed the target, and physical filesystem-full recovery is
unverified. If file length itself reaches the limit, maintenance pauses rather
than assuming row deletion will reclaim filesystem space. An eviction that
does not reduce active usage also pauses until accounting conditions change or
the configured limit increases. The collector retries maintenance every five
seconds; failed writes pause metrics collection but leave the rest of the app
usable.</p>
<p>Metrics and source settings are persisted separately from history. The Go
preset mapping supplies both rendered values and Save behavior, including
the server-side overall presets. Settings use revision checks to reject stale
updates. Saving settings while disabled does not open history databases or
access Docker. Collectors use persisted source opt-ins after restart and close
on disable or application shutdown. The setup wizard remains unimplemented.
The Containers observability view shows per-container charts for the last hour,
a shared time slider, observed lifecycle markers, a newest-first event list
capped at 200 entries, and a source switch for retained logs. State-only
capture inspects containers and stores lifecycle/health observations without
requesting numeric stats; when stats are also enabled, state observations are
sparse rather than copied at every stats tick. Observation times come from
Docker observations, not inferred transition times across disconnects. The
retained pre-window baseline and explicit observation-unavailable/unhealthy
duration spans provide context without inferring transitions across gaps. Chart,
slider, marker and list selection move the same selected-time cursor. A
contained local-time badge follows selection, with the date, time zone and
fractional seconds in the title/accessibility text; event rows remain UTC.
The bottom arrow selects the fixed window end, not live following. The view
does not claim Docker event history is complete. Signed-in page requests first
render a lightweight shell; an authenticated request then loads the workspace
without replacing the navigation rail. The browser times out the initial
workspace request after 30 seconds and offers a retry. JavaScript is required.
Observability instead renders filter controls and stable history frames in its
initial shell without reading Docker or stored history. Its inventory request
loads fresh names and filter facets, then selected history loads separately.
Container selection and same-filter browser back/forward navigation request only
history, preserving the filter/list DOM and visible chart headings/axes.
Pending plots and records are masked with local indicators; failures expose
local retries. Selection invalidation rejects obsolete responses, and a failed
request is not reported as a successful refresh merely because it completed.
Selected chart-series controls use physical-ID/metric keys so replacement
legend-label changes do not reset existing visibility choices.
Observability display requests time out after 15 seconds. If Docker
is unavailable, retained identities are shown with a warning and pending
filters do not apply incomplete metadata. Overview and selected-container history use separate GET
fragments to refresh stored records; they do not call Docker or start collectors.
For the current 30-second display bucket, following refreshes every 15 seconds.
The interval is half the displayed bucket, clamped to 5–60 seconds; timeline
zoom does not alter chart resolution. Pausing, selecting historical time, or
hiding the tab cancels refresh work, and visible following catches up immediately.
Errors return an unavailable status so the client retains and marks its last
successful history rather than replacing it with an empty success state.
The overview dashboard reads the opted-in
SQLite history and displays per-container CPU, Docker raw memory usage and
network receive/transmit rates for the last hour. It selects the latest stored
sample per 30-second display bucket without combining containers or changing
retained samples; bucket boundaries are fixed to the Unix epoch, with clipped
partial buckets at the rolling window edges, and missing buckets stay gaps.
An unaligned one-hour window can display 121 buckets. Disabled and unavailable states
are explicit. `tests/e2e/dashboard-preview.spec.js` exercises synthetic history
fragments with the production templates/assets and CSP; its fixtures do not
prove live Docker collector performance.</p>
<p>To measure one synthetic hour of SQLite samples for 1, 5, 25 and 50
containers without Docker, run:</p>
<pre><code>CMP_METRICS_SQLITE_CAPACITY_TEST=1 go test -count=1 \
  -run '^TestSyntheticHourSQLiteCapacity$' -v ./internal/metrics</code></pre>
<p>The test batches a minute of generated observations per transaction, checks
every observation after reopening, and reports file lengths at the end of
ingestion and after closing. These are not peak sizes or a realtime benchmark;
they do not establish storage limits or disk-full recovery.</p>
<p>To measure checkpointed sample-eviction WAL sizes in a synthetic local store,
run:</p>
<pre><code>CMP_METRICS_SQLITE_EVICTION_PROBE=1 go test -race -count=1 \
  -run '^TestBoundedEvictionCheckpointProbe$' -v ./internal/metrics</code></pre>
<p>The observed sizes are not worst-case bounds or safe budget defaults.</p>

## UI components

<p>Reusable server-rendered metric, chart and list panels are defined in
<code>internal/web/templates/partials/components.html</code>, with their Go
view types in <code>internal/web/components.go</code> and shared styles in
<code>internal/web/static/foundation.css</code>. Use unique, stable heading IDs
for each panel. Prefer the existing panels over copying page-specific markup.
The dashboard uses unavailable states until real data is available; sample data
exists only in <code>tests/ui-fixture/</code>, not an application route.</p>
<p>The chart's optional <code>Series</code> is a JSON string supplied by the
server, automatically escaped by the template. Serialize it with
<code>encoding/json</code> rather than concatenating input. Its object has finite numeric
<code>min</code> and <code>max</code> values, optional text <code>xLabel</code>
and <code>yLabel</code>, and a nonempty <code>series</code> array. Each series
has a label, a color from <code>blue</code>, <code>amber</code>,
<code>purple</code>, <code>green</code>, or <code>red</code>, and points with
strictly increasing numeric <code>x</code> and numeric or null <code>y</code>.
Values must lie within the shared range; null separates lines. Callers must
choose consistent units, meaningful labels, and an appropriate range. The
component does not fetch or aggregate data; chart freshness and authority remain
the caller's responsibility. Optional <code>xMin</code>, <code>xMax</code> and
<code>selectedTime</code> are numeric milliseconds when using timestamps. Charts
listen for <code>observability:timechange</code> events with
<code>detail.time</code> as a Unix-millisecond timestamp; chart clicks and
keyboard selection dispatch that event, allowing a timeline to synchronize
without coupling the component to one. Hover shows nearby series values, and
arrow keys move between recorded timestamps. The chart includes a data table,
an empty state and an explicit invalid-data error. With JavaScript disabled it
reports that chart data cannot be displayed.</p>
<p>List panels render semantic tables and optional native checkboxes; enable
<code>Selectable</code> only when a consumer needs selection. Local enhancement
provides a scoped select-all checkbox, count and a bubbling
<code>list:selectionchange</code> event whose <code>detail.selected</code> contains
the selected values. Disabled rows are excluded. Selection is ephemeral and
does not authorize or perform any operation. After htmx swaps, controls are
reinitialized from the new DOM; consumers own persistence, data refresh and
action policy. Inventory filters and ordering are server-rendered GET forms;
applying them requests a fresh snapshot and uses counts before filtering.
View navigation uses ordinary links and disabled buttons rather than an ARIA
tab widget; add real destinations only when their behavior is implemented.
With no JavaScript the individual native checkboxes remain usable.</p>
<p>Inventory column preferences use the reusable column customizer and are
stored independently per view in the browser. The first identifying column
stays visible. If browser storage is unavailable, the current page can still
change columns and reports that preferences could not be saved. Without
JavaScript, all columns remain visible and the customizer is hidden.</p>
<p>Run <code>npx playwright test tests/e2e/components.spec.js --project=chromium</code>
to render the actual templates in a test-only page, with populated, empty,
invalid and selectable examples. Browser screenshots are local test artifacts;
the fixture is not served by the application.</p>

## Dependencies and updates

<p>The auth slice uses third-party Go modules for SQLite, password hashing,
server-side sessions and CSRF protection. Use <code>go get module@version</code>
and <code>go mod tidy</code> when adding dependencies, and commit both module
files. Docker copies both automatically.</p>
<p>Dependabot checks Go modules/toolchain, npm, GitHub Actions references in
workflows, and Dockerfile base images. Weekly version updates group minor and
patch updates by ecosystem; majors get individual PRs. Security updates use
separate minor/patch groups and individual majors; their timing is independent
of the weekly version-update schedule. Groups do not cross ecosystems. Review
updates rather than automatically merging them. Go starts at 1.27.4 and
Hugo at 0.169.0, the latest stable releases checked for this first pass.</p>
<p>When updating Go, align <code>go.mod</code> and the Dockerfile tag/digest.
When updating Hugo, update the version and official release SHA-256 in
<code>.github/actions/setup-hugo/action.yml</code>; Hugo's binary is not managed
by Dependabot. Install that same Hugo version locally from the official release,
checking its checksum before running it.</p>
<p>htmx is pinned in package-lock.json and committed under internal/web/static
with its license and SHA-256 metadata. After an intentional package update, run
<code>npm run assets</code>, review the generated changes, then run
<code>make check-assets</code>. A Dependabot htmx PR updates npm metadata, not
these committed assets: CI will fail until a maintainer updates the assets in
the PR. Never execute PR code in a privileged workflow to do that automatically.
Builds do not download browser code from a CDN.
Node is not required to run an already-built executable or container.</p>
<p>Dependabot does not monitor every version embedded in arbitrary shell or JS:
GoReleaser and Hugo release URLs/checksums, govulncheck and actionlint invocations,
Buildx versions, and the Trivy image tag/digest in the scanner script need manual
version checks and reviewed updates. Node 24, Go versions in prose and other
duplicate pins also need coordination; a Docker or go.mod update does not rewrite
them all. Check upstream releases and independently verify downloaded checksums.
Direct Action pins are not a guarantee about transitive Actions or downloads.</p>

## Documentation

<p>Content lives in <code>docs/content/</code>. Architecture, development and
deployment pages are excluded from the default public site and enabled by
<code>hugo.development.toml</code>; contracts are independently opt-in.
Add any new contributor-only page to the exclusions in <code>hugo.toml</code>
before adding it to the content directory.
<code>make check-docs</code> builds and checks all four combinations in temporary
directories. Existing pages use HTML with TOML
front matter; Hugo also supports Markdown pages. Add a title and weight to include
a page in navigation. Layouts and CSS are local, avoiding theme/submodule drift.
CI builds the site with a project subpath to check GitHub Pages compatibility.</p>

## Continuous integration

<p>Protect main; use short-lived branches and squash PRs with Conventional Commit
titles. No permanent dev branch, mandatory second reviewer, or local commit hook.
The optional VS Code extension assists authoring; CI checks the PR title and the
squash defaults use it. Maintainers must preserve that checked message on merge.</p>
<p>CI detects changed surfaces and runs only relevant read-only jobs. Unknown
paths/shared tooling run broadly; failed detection or cancelled/failed checks
fail the final CI gate. Contract-only edits skip app jobs unless mixed with code.
When contract publication is enabled, those edits also validate the docs build.</p>
<p>Native Go CI covers Linux x64, Windows x64, macOS x64 and macOS ARM64.
Cross-compiling releases is not native execution evidence. Browser tests on
Linux exercise Chromium, Firefox and WebKit; WebKit is not a native Safari run,
and mobile emulation is not a physical-device test.</p>
<p>PR jobs never receive publishing secrets or write scopes. Privileged events
do not execute PR source; no public-PR self-hosted runners or cross-trust caches.
Dependency scans run on relevant changes and a schedule. Protected-main CodeQL
has security-report write scope, not PR access or package publication rights.</p>
<p>See the contract guide before behavioral changes. Structure checks do not
approve a requirement; report actual executed checks and remaining gaps.</p>
