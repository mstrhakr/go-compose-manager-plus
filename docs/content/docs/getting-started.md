+++
title = 'Getting started'
url = '/getting-started/'
weight = 10
+++

## Run locally

<p>Install the Go version specified in <code>go.mod</code> (currently 1.27.5).
Set a temporary bootstrap account without placing its password in shell history:</p>
<pre><code>read -rp 'Admin username: ' APP_BOOTSTRAP_USERNAME
read -rsp 'Temporary admin password: ' APP_BOOTSTRAP_PASSWORD
printf '\n'
export APP_BOOTSTRAP_USERNAME APP_BOOTSTRAP_PASSWORD
make run</code></pre>
<p>Open <code>http://127.0.0.1:8080/</code>, sign in and complete the required
password change. Discovery is available on request; Docker access is disabled
by default. With Docker configured, manual Update is available in stack details.
Signed-in pages require
JavaScript. They open a page shell immediately and show a loading indicator
until the content is ready; retry if loading fails. Stop the server with Ctrl+C.</p>

## Run in Docker

<p>Install Docker Engine and Docker Compose. The
<a href="../examples/compose.yaml">example Compose file</a>
uses the planned <code>latest</code> image tag, which is not yet published.
Until a normal release exists, use the Linux amd64 <code>dev</code> tag for
testing instead; it can change and is not a production release. Save the example
as <code>compose.yaml</code>, change its image tag to <code>dev</code>, and
create a private <code>.env</code> file containing
<code>APP_BOOTSTRAP_USERNAME</code> and a strong temporary
<code>APP_BOOTSTRAP_PASSWORD</code>. Do not commit the file or place the
password in shell history. For example, edit the file privately and replace
both placeholders:</p>
<pre><code>APP_BOOTSTRAP_USERNAME=replace-with-admin-name
APP_BOOTSTRAP_PASSWORD=replace-with-strong-temporary-password</code></pre>
<p>Then start the app:</p>
<pre><code>chmod 600 .env
docker compose pull
docker compose up -d
docker compose logs -f</code></pre>
<p>Open <code>http://127.0.0.1:8080/</code> and complete the forced password
change. Compose binds the host port to loopback and stores account/session state
in its persistent <code>app-data</code> volume. Remove the bootstrap values from
<code>.env</code> after setup and run <code>docker compose up -d --force-recreate</code>
to remove them from the container environment. Docker access is disabled
by default; configure it before using manual Update.</p>

## Discovery and Docker inventory

<p>Mount a trusted project root into the container. Open <strong>Settings &gt;
Projects</strong>, save its in-container path as the discovery root, then choose
<strong>Scan for projects</strong>. Saving the root does not scan. Requested
scans examine direct-child directories. Discovered projects begin inactive;
activation grants permission only and does not start or modify containers.
Project paths shown in the app are container paths. A read-only project mount
prevents writes but is not a read-access sandbox for Compose references outside
the project directory.</p>
<p>Docker inventory requires both <code>APP_DOCKER_SOCKET</code> and a socket
mount. The app user must have permission to connect: inspect the host socket's
numeric group with <code>stat -Lc '%g' /var/run/docker.sock</code> and, if its
group has write permission, add that ID under <code>group_add</code> and recreate
the service. Inspect socket ownership and mode with
<code>stat -Lc 'uid=%u gid=%g mode=%a' /var/run/docker.sock</code>.
Docker API access is effectively host-administrative; a <code>:ro</code> socket
mount does not make API access read-only. Only grant it inside a trusted security
boundary. Inventory snapshots list running and stopped containers. Background
stats, state/event history and container logs are separate opt-in sources.
Manual Update is available for eligible stacks; general Up and Down controls
are not yet available.</p>
<p>On the Projects and Containers pages, use <strong>Customize columns</strong>
to choose visible columns and restore the defaults. Preferences are saved
separately for each view in your browser; the identifying column always stays
visible. The Projects table includes an Actions column with disabled Update,
Up and Down placeholders; none of them performs an operation yet.</p>
<p>Both inventories use the same table. Select a stack or container name to
open its details; stack rows no longer expand inline. The right-hand drawer
overlays the desktop inventory without resizing it, so you can select another
row directly. On narrow screens it fills the screen. Use the close control or
Escape to return to the list.</p>
<p>Saved details links load the inventory shell first, then open the selected
drawer with the same tabs and keyboard behavior. On narrow screens the drawer
is modal until closed.</p>
<p><strong>Overview</strong> shows current discovery/runtime information and
associations. <strong>Configuration</strong> shows read-only identity/location
information and, for containers, image and reported ports. These are snapshots;
use <strong>Refresh details</strong> for a new read. Unavailable Docker status
does not imply an empty stack. A removed/recreated container may no longer be
available when selected. Environment values and arbitrary Docker labels are
not displayed. The existing permission-only <strong>Activate</strong> control
is in stack details; general Up/Down actions, editing and tags/groups are not
yet available. Activating an eligible discovered stack updates its details and
the project list without leaving the page; activation does not start it.</p>
<p>When retained progress is available, a stack's <strong>Updates</strong> tab
shows the latest per-resource progress from a manager-run operation. This is
progress data, not a terminal log. Manual Update submission is also available
there; Up and Down submission controls are not yet available. Container details
do not show stack-wide output; when a
container resolves to one registered stack, use its stack-details link.</p>

## Check published images

<p>After configuring Docker access and scanning your project root, open a stack
on <strong>Compose projects</strong>, select its <strong>Updates</strong> tab,
then choose <strong>Check for updates</strong>. An inactive stack can be checked:
inspection does not activate or change it. The folder must still be available
with valid Compose inputs in the current discovery root.</p>
<p>Each physical container copy has its own result, including stopped copies.
<strong>Current</strong> means its immutable image ID matches the selected
published image configuration. <strong>Published image differs</strong> means
the registry configuration differs, not that an image has been downloaded or
is ready to apply. Expand a result to inspect the full container ID, observed
image ID, published configuration ID and selected platform.</p>
<p><strong>Inconclusive</strong> is not current: a missing container baseline,
uncertain platform, private registry, rate limit or connection problem may
prevent verification. Initial support is public HTTPS registries and Linux/amd64
without architecture variants. Build-based and non-pullable services are
<strong>Unsupported</strong>. Credential management is planned but deferred.</p>
<p>Manual checks join the shared action queue and worker limit. The Updates tab
automatically synchronizes status across open drawers, including while idle,
and displays the latest completed result again when details are refreshed or
reopened. Status is scoped to the current discovery root and Docker engine. If
JavaScript is unavailable, choose <strong>Refresh details</strong> to load the
latest status. A stale manual request is refused while a regular check is
already running. Retry a failed check; partial results and their checked time
remain explicit. Checking never pulls images, starts/recreates containers or
edits project files. Automatic regular scheduling is not available yet.</p>
<p>Earlier positive results remain visible as stale when a later check cannot
verify that copy or its image target. Each result keeps its original checked
time. A successful Docker snapshot can identify removed copies; their positive
history is shown for up to 24 hours from the first observed absence. An unknown
inventory does not prove a copy was removed.</p>
<p>Image-check observations share a 32 MiB storage budget. Running checks reserve
space before execution, and evidence needed to preserve results is protected.
If there is not enough room to start a check, it waits in the shared queue.
Job outcomes are retained separately.</p>

## Apply a manual Update

<p>On an active, available stack with Docker configured, open
<strong>Updates</strong> and choose <strong>Update</strong>. Review the stack,
the Update scope and captured rebuild option, then choose
<strong>Queue Update</strong>. Images are prepared and eligible running services
may be updated; stopped services stay stopped. Eligibility is determined when
the Update starts. The initial rebuild default is Off. Queueing confirms
acceptance only; it does not mean the action has started or succeeded.</p>
<p>If the resolved Compose configuration changes during confirmation, the app
shows a larger read-only comparison that can include sensitive values. Closing
the comparison does not confirm or cancel the preparation; use
<strong>Review configuration changes</strong> in the stack drawer to reopen it.
Review it and confirm the updated configuration; if it changes again, review the new
comparison. Confirmation remains disabled if the comparison cannot initialize.
Preparations expire after one hour, and canceling a preparation queues nothing.</p>
<p>If this stack's pending manual-action limit is full, the Updates tab shows
the queued action and offers explicit replacement. The existing action is not
canceled unless the replacement Update is accepted. A queued Update waits behind
same-stack work rather than running concurrently. If action coordination fails,
the service stops instead of continuing to accept work. Check its logs, resolve
the cause and review action status after restarting.</p>
<p>After acceptance, the Updates tab follows that specific job and displays
per-resource progress and its final outcome while the drawer remains open.
When retained, the Update work breakdown also shows how many currently known
work items succeeded or failed and which work was last recorded. The total
can grow as work is discovered. The overall percentage may include a labeled
timing estimate for the current work item; it can decrease when more work is
discovered and does not guarantee success. If a reliable estimate is not
available, the view says so.
When available, the result lists applied and skipped services and image
preparation status; older details may be removed under storage pressure.
Progress snapshots are not terminal logs. Only eligible running copies are
updated: stopped copies are not started, and a service with mixed running and
stopped replicas is skipped as a whole. A failed application may leave partial
changes; the app does not automatically roll them back. Review the reported
applied and skipped services before taking further action.</p>
<p>For a pull with an uncertain outcome, the image's progress entry may
include a diagnostic such as a timeout before Docker responded, an interrupted
stream or a missing completion message. This does not establish whether the
image was prepared. Older output and unavailable progress may not include a
diagnostic; an unknown outcome is not automatically retried. Image pulls allow
two minutes for Docker to begin responding; this is not a time limit on the
download itself.</p>
<p>The stack's <strong>Overview</strong> tab follows its most recently started
Update, showing overall progress and how many Updates are waiting for that
stack. A waiting successor does not hide an earlier result. Success, partial
completion, failure and unknown outcomes remain visible until you open that
job's result; a later Update starting replaces the older Overview indicator.
Choose <strong>Open Update details</strong> to open that exact job in
<strong>Updates</strong>. Refreshing details preserves the selected job and tab.
Progress held after failure or interruption is labeled; missing progress or
older start-order history is explicitly unavailable rather than guessed.</p>
<p>Opening a completed result clears its Overview indicator only for your
signed-in account, including after a restart. A result loaded in a hidden
Updates tab is not marked opened. If saving this status fails, use the displayed
retry control. Opening an unknown result does not acknowledge the uncertainty
for recovery, resume a paused queue or remove its Activity history.</p>

## Move between pages

<p>Overview, Projects, Containers, Observability, Activity and Settings update
without reloading the signed-in page. The navigation rail and secondary sidebar
frame stay in place; the sidebar's navigation and filters change for the selected
page. Expanded desktop sidebars share one width. On smaller screens the panels
stack, and long filter panels scroll independently.</p>
<p>While a page loads, the sidebar shows placeholders and the previous main view
remains visible until the new page is ready to start loading its content.
Back and forward work without a full reload. If navigation fails, the previous
view remains displayed; choose <strong>Retry navigation</strong>.
Saving Settings or requesting a discovery scan also updates the page dynamically.
If you navigate away while a Settings request is still in progress, it may
already have taken effect; check the settings when prompted to confirm.
An expired session may return you to sign-in.</p>

## View the shared queue

<p>Open <strong>Activity &gt; Queue</strong> to see waiting and running actions
and up to 100 recent outcomes. Use the Activity sidebar to filter by action,
status, or exact stack path. Applying or clearing filters and selecting a job
updates the Queue without reloading the page. Select a job to view its own status and, when retained and accessible, its
progress and result. Historical check observations are not proof of the current
image state. Queue status refreshes while the page is open; if refresh fails,
the displayed status may be out of date.</p>
<p>Placeholder shapes shimmer while workspaces, detail drawers, Update
status/output, Activity selections or configuration comparisons load.
Reduced-motion preferences disable the shimmer. Automatic background refreshes
keep existing content visible instead of replacing it with placeholders, and
running actions keep their actual status and progress. If a request fails,
read the displayed error and use its retry or refresh guidance.</p>
<p>Each Update has its own overall work percentage when available. Queued or
not-yet-discovered work is indeterminate; estimated progress is labeled and
may decrease as more work becomes known. Failed or interrupted jobs retain
their last served value when available. If progress or access to the stack is
unavailable, the Queue says so instead of guessing. A percentage of 100% is
not a success indicator; read the job's status and result. Other action types
do not yet show a percentage.</p>
<p>Job details can expire independently of queue outcomes. Notifications and
queue controls are not yet available on this page.</p>

## Metrics and container observability

<p>After configuring Docker access, open
<strong>Settings &gt; Containers</strong> to find <strong>Observability settings</strong>.
All sources start <strong>Off</strong> on a new installation.
The overall Low, Medium and High choices configure all three sources, including
logs, when you <strong>Save observability preferences</strong>.
Review the source cards before saving. Individual changes mark the overall
choice Custom without changing the other sources.</p>
<ul>
<li><strong>Container stats:</strong> Low samples activated stacks every
15 seconds; Medium every 5 seconds; High samples all running containers every
second. Custom allows a different scope and positive interval.</li>
<li><strong>Container state &amp; events:</strong> choose Off, Activated stacks
or All containers. Enabled scopes include stopped-container context and record
changes rather than an unchanged state every second. Overall Low/Medium select
Activated stacks; High selects All containers.</li>
<li><strong>Container logs:</strong> Low reads activated-stack backlog every
60 seconds; Medium every 30 seconds; High follows all containers live.
Readable stopped-container backlog is included. Custom changes capture scope
while preserving the current preset's delivery; choose a preset first if no
log preferences exist. Custom transport/save-frequency tuning is not available.</li>
</ul>
<p>Live log collection groups output into bounded writes rather than syncing
every line separately. It flushes at 128 records or approximately 256 KiB of
message text, with a one-second timer for smaller batches. Slow storage can
delay persistence further. Pending in-memory output is not yet durable; a
shutdown or interrupted stream is not guaranteed to flush it. This does not
change the Docker timestamps or promise complete replay.</p>
<p>The <strong>Container stats</strong> card shows the selected preset's scope
and sampling interval. The interval is read-only under a
preset; Custom unlocks those current values, not an older custom configuration.
Changing a storage target preserves the current capture values and does not
enable an Off source.</p>
<p><strong>Off</strong> stops a source and hides its retained history; it is not
a clear-history action. Preferences remain saved. Overall Off followed directly
by Custom restores the preceding source selections and values. Re-enabling
history shows only data still eligible for retention, not an unlimited archive.
Upgrades preserve existing stats/state enablement and the metrics target;
logs remain Off until explicitly enabled and saved.</p>
<p>On <strong>Overview</strong>, switch between CPU, memory and network charts.
These totals cover collected containers, not the Docker host's total usage.
For individual history, open <strong>Containers &gt; Observability</strong>,
apply filters in the first sidebar, and select a name in the second sidebar.
Without an explicit selection, the first available filtered identity is selected
by default. Filters and chart frames appear immediately; the container list and
selected history load with their own indicators. Switching containers updates
history only, leaving the filters, list, chart headings and axes in place while
plots and records load. A failed list or history request offers its own retry.
Browser back/forward restores the selection without a full page reload.
If Docker metadata is unavailable, available history is
shown by retained ID with a warning and a retry link; filters stay disabled and unknown facets
are not treated as an empty result or applied to a broader list. If the fresh
result excludes an explicitly selected identity, the view reports it unavailable
instead of showing a different container; clear filters or navigate again.
If fresh Docker metadata succeeds but the retained identity list cannot be read,
names and filters remain usable with an explicit incomplete-history warning.
The vertical timeline
and stacked charts share the selected time; selecting an observed event also
moves that selection. Missing observations remain gaps, not zero values.</p>
<p>A warning about the historical container list means history-only identities
could not be listed. Current Docker snapshot names remain available, and charts
and records for the selected container may still load independently.</p>
<p>The blue selection line stays in place while time ticks, event markers and
state bands move beneath it. Scroll over the timeline or drag its empty rail
to browse earlier observations; click or tap an empty point to select its time.
The minus, slider and plus controls change zoom without extending the retained
hour. Nearby records share a count badge to avoid overlapping labels; zoom in
or select the badge to separate them. Individual event markers and event rows
also select a time.</p>
<p>Overview and the selected container history follow the latest stored data
automatically. For the current 30-second chart buckets, the page refreshes its
stored history about every 15 seconds. Historical buckets use fixed time
boundaries, so a refresh does not reselect samples throughout the chart. The
newest partial bucket and chart scale can still change as data arrives or
leaves the rolling hour. This does not change collector sampling
or request another Docker snapshot. Use <strong>Pause following</strong> before
exploring older times; selecting or panning history also pauses it. Choose
<strong>Live</strong> to resume at the current end. Refresh pauses while this
tab is hidden and catches up when it becomes visible. A stale/reconnecting
status means the last successful history remains on screen while the read is
retried. Use <strong>Refresh Docker names &amp; filters</strong> to request a
fresh snapshot.</p>
<p>Numeric charts can include earlier instances after a Compose container is
replaced. This requires retained evidence for the same Docker engine, Compose
project, service and replica. Each physical instance keeps a separately labelled
series; gaps and counter baselines are not joined across replacements. One-off,
non-Compose, overlapping or ambiguous instances remain separate. Names alone
and older ID-only history are insufficient. State, events and logs still belong
to the selected physical container. Normal retention and storage pressure apply.</p>
<p>The blue badge shows the selected local time, including at the end of the
displayed snapshot. Hover <strong>Selected time</strong> for the date, time zone
and any fractional seconds; the time slider's accessible value includes those
details for screen readers. Event rows display UTC explicitly. Hover or focus
a marker or state band for its description and recorded time range; Escape
dismisses the detail. Use the round arrow at the bottom to return all charts to
the end of the displayed hour. This selects the current window end but does not
resume following; use <strong>Live</strong> for that. Keyboard users can use
arrow keys, Home, End, Page Up and Page Down
on the selected-time slider.</p>
<p>The records area contains state/event history and
<strong>Container logs</strong>. Log records show Docker time, stream and
message text. Stderr is a stream, not an inferred severity; application JSON
is not parsed. TTY output is merged and line-oriented, without dependable
stdout/stderr separation. Messages over 64 KiB are explicitly truncated.
The page shows at most 200 newest records within the 1 MiB query budget; an omission
notice indicates that the displayed result is not the entire matching history.</p>
<p>State health and lifecycle are separate. Striped red marks observed unhealthy
intervals; grey marks unavailable state observation and takes precedence over
red. A healthy observation after reconnect is labelled as observed on reconnect,
not assigned a fabricated recovery time during an unavailable interval.
One pre-window state baseline may be kept for context.</p>

### Storage pressure and empty charts

<p>Check <strong>Collection status</strong> in Settings first. The
storage-pressure warning is cumulative: its sample count and timestamp bounds
describe earlier removals, not necessarily the current collection cycle or a
continuous gap. Collection retains up to one hour, but storage pressure can
remove the oldest samples or logs earlier within that source's own database.
New-install targets are <strong>128 MB</strong> for metrics/state history and
<strong>256 MB</strong> for logs; existing targets remain unchanged. Units are
decimal B/KB/MB/GB, not reserved disk space or hard disk quotas. Deleted rows can
leave reusable pages without shrinking the file. The collector pauses writes when maintenance
cannot verify usable space and retries maintenance every five seconds.</p>
<p>A healthy collection status does not guarantee retained samples for the
selected container. Check filters, collection scope and whether the container
was recently recreated. If storage warnings persist, review the configured
target and available disk space; do not delete the state volume to reset a
chart. If the layout itself is broken after an upgrade, check the
<a href="../deployment/">reverse proxy caching guidance</a> before changing
collection settings.</p>
<p>Observability loads a fresh Docker snapshot and stored history before showing
the initial content. Subsequent history refreshes do not request Docker inventory.
Stored-history reads are bounded to five seconds. If
identity metadata is unavailable, filters remain pending and history-only IDs
are not presented as current Docker names or state. An expired history request
is reported as stale/unavailable, not as evidence that saved metrics preferences
are invalid. Slow storage can still delay a query while a SQLite transaction is active.
Previously recorded duplicate state rows are not deleted by an upgrade; normal
retention removes old in-window rows.</p>
<p>Docker request timeouts can also interrupt collection or delay the on-demand
snapshot used for container names and filters. Available retained charts are
shown by ID with a warning when identity metadata is unavailable; names are not silently
substituted with stale inventory. Reconnect observations
describe restored visibility, not inferred container restarts. Settings keeps
the complete error, including container IDs and Docker API paths, available for
diagnosis even on narrow screens.</p>
<p>State reconciliation limits concurrent Docker inspections and does not hold
the shared state-save lock while waiting for Docker. This avoids blocking metric
state saves behind a slow full-container refresh; it does not guarantee a
one-second sampling rate. Fresh Docker names and filters are still read on
Observability open, filter submission or container navigation.</p>

## Troubleshooting logs

<p>Set <code>APP_LOG_LEVEL=debug</code> and restart the manager for additional
diagnostics. Debug output includes startup/database timing, loaded collection
profiles and scopes, source-session starts/stops, metrics-cycle counts/timing,
live-log collection status, page/history-read timing and matched HTTP routes.
Normal Info logging remains quieter. Health checks and static-file requests
are excluded from request diagnostics.</p>
<p>Application diagnostics, standard-library server messages and Compose SDK
warnings use the same newline-delimited JSON format. Compose messages have
<code>source: "compose"</code>, preserve warning/error severity and may identify
the affected Compose file. This reformats the warning; it does not fix an obsolete
Compose attribute. Debug diagnostics do not copy request query strings, bodies,
cookies, authorization headers or captured container message text. SDK
debug/trace configuration dumps remain disabled. Per-message log-ingestion
diagnostics are deliberately omitted so collecting the manager's own container
does not create a logging feedback loop.</p>
<p>When sharing troubleshooting output, include the relevant timestamps, source
settings and errors, and review it for sensitive application details first.
These manager diagnostics are separate from the collected container output
shown in Observability.</p>

## Configuration

<p>The native binary reads exported environment variables, not dotenv files.</p>
<p>In the Compose example, <code>APP_ADDR</code> and <code>APP_DATA_DIR</code>
are fixed to the container listener and volume path. Change the Compose file
itself if those container paths need to change; <code>APP_PORT</code> controls
only the host port.</p>
<table>
  <thead><tr><th>Variable</th><th>Default</th><th>Purpose</th></tr></thead>
  <tbody>
    <tr><td>APP_ADDR</td><td>127.0.0.1:8080</td><td>Listen host and numeric port (1–65535)</td></tr>
    <tr><td>APP_LOG_LEVEL</td><td>info</td><td>debug, info, warn, or error</td></tr>
    <tr><td>APP_DATA_DIR</td><td>./data</td><td>Persistent SQLite state directory</td></tr>
    <tr><td>APP_DOCKER_SOCKET</td><td>unset</td><td>Optional absolute Unix socket path for inventory and opt-in stats/state/logs; socket access is effectively host-administrative</td></tr>
    <tr><td>APP_PUBLIC_URL</td><td>http://127.0.0.1:8080</td><td>Canonical app origin; remote origin requires HTTPS</td></tr>
    <tr><td>APP_TRUSTED_PROXIES</td><td>empty</td><td>Comma-separated immediate proxy CIDRs</td></tr>
    <tr><td>APP_BOOTSTRAP_USERNAME</td><td>unset</td><td>Required with password only for an uninitialized database</td></tr>
    <tr><td>APP_BOOTSTRAP_PASSWORD</td><td>unset</td><td>Temporary bootstrap password; remove from deployment env after setup</td></tr>
    <tr><td>APP_PORT</td><td>8080</td><td>Compose host port only</td></tr>
  </tbody>
</table>
<p>Bootstrap credentials are used only once; later environment changes do not
reset saved credentials. Docker administrators can inspect container environment,
so protect the temporary bootstrap values and remove them after first-run setup.
Compose persists app state in a dedicated <code>/data</code> volume.</p>
<p>The database is local persistent state, not a supported network-shared or
multi-instance database. Back it up consistently before upgrades or moving hosts.
If the volume is lost, the app cannot distinguish a genuinely new installation
from lost credentials; recovery/reset procedures are not implemented yet.</p>
