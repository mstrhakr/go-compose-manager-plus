# Product Staging Verification

## Navigation Review Follow-up

Date: 2026-12-15. PR #50 review found two navigation races. Workspace
navigation now aborts active htmx synchronization owners before fetching;
newer Activity requests or Settings saves cancel a pending workspace fetch.
An interrupted Settings request is explicitly reported as possibly completed.

Four focused race scenarios passed in Chromium, Firefox, WebKit and mobile
Chromium. The existing five persistent-navigation scenarios passed in each
browser project. One combined run passed 15 desktop cases but lost its mobile
fixture when a concurrent HTTP runner cleared Playwright output; the five
mobile cases passed in a separate run. The HTTP tests initially failed to start
because the browser runner held the same port, then all seven passed after it
finished. Node unit, asset, contract, documentation and link checks passed.

The original PR CI run passed Go on Ubuntu, Windows and both macOS runners,
but its browser job was canceled at its 20-minute limit after browser
installation took over 17 minutes. Before cancellation, the first-login test
also failed on its obsolete 272px sidebar expectation. Locally it reproduced
and passed after measuring the approved 240px outer sidebar. A complete hosted
run for the corrected head is still required. Local SQLite-backed Go tests,
full `make check`, and live Docker verification remain unrun.

The follow-up review of `30974a0` identified interrupted initial loading and
Observability selection races. The subsequent review also found drawer
selection could be overwritten by pending navigation. These were reproduced
and corrected: a failed navigation exposes the retained workspace's retry,
and newer Activity, Settings, container, inventory or resource-drawer
interactions cancel pending navigation. Thirty-six focused navigation cases
passed across Chromium, Firefox, WebKit and mobile Chromium. Hosted CI passed
on `30974a0`; the follow-up correction requires its own CI run.

A later review found canceled Back/Forward loads could leave the displayed page
and address bar out of sync. Navigation now restores the last committed URL
when a history load is canceled or fails, and syncs it after local Activity
and Observability navigation. The Back-plus-drawer-and-reload regression,
failed-load retry, preserved local Activity job URL, Observability selection,
late inventory completion and adjacent Activity/drawer cancellation cases
passed: 28 tests
across Chromium, Firefox, WebKit and mobile Chromium.

A later review assessment identified fragment-only Back/Forward as refetching
the current workspace. LIVE-014 now requires same-path/query fragment changes
to preserve the view and update the committed URL without another workspace
request. The focused regression passed in all four browser projects with
`npm run test:e2e -- --grep "fragment-only Back navigation" --workers=1`.

The follow-up review of `729700c` found that htmx could still process a
fragment-only Back transition whose history entry came from Activity job
selection, replacing the shared workspace. The same-path/query handler now
stops that event before htmx's history listener. A regression confirms the
selected job and persistent sidebar survive Back without an htmx history
restore request; it passed in Chromium, Firefox, WebKit and mobile Chromium
with `npm run test:e2e -- --grep "fragment-only Back after Activity selection"
--workers=1`. Hosted CI run `49645710641` passed all required checks and the CI
gate on `729700c`; this review correction requires its own hosted run.

Hosted CI run `49635734189` still failed the first-login settings assertion.
Its browser artifact showed the final settings view with Stats Off after the
test selected Medium; the old success-status check could match an earlier save.
The test now waits for each settings POST and htmx request to settle, verifies
Medium is selected before submitting, and the Playwright server explicitly
clears `APP_DOCKER_SOCKET`. The focused first-login test passed against an
isolated local server with `PLAYWRIGHT_PORT=19837 npx playwright test
tests/e2e/home.spec.js --project=chromium --workers=1 --grep "first login
forces password setup"`. A full hosted rerun is still required.

The local `PLAYWRIGHT_PORT=19837 make check` attempt failed during Go race
tests: the output-store ownership probe was killed, and action/metrics tests
timed out while SQLite `fsync` calls remained blocked. No Go files changed.
Separate `npm run test:js`, `make docs`, `make check-docs` and
`make check-contracts` checks passed. The full local browser suite was not
reached; the focused browser cases above passed. The latest hosted run must
validate the remaining checks on the updated head.

## Image Pull Response Timeout

Date: 2026-12-15. On `feat/activity-shell`, based on `94f0c21`, the owner
selected a two-minute response-header timeout for image pulls only. The pull
transport is separate from the existing five-second ordinary and streaming
response-header timeout. There is still no whole-pull HTTP timeout. Uncertain
pulls continue to block application and are not automatically retried.

Race-enabled runtime tests passed, including an isolated Unix-socket response
after five seconds, a shortened real response-header timeout and the exact
two-minute transport configuration. Focused race-enabled Update preparation
and executor barrier tests passed. Compile-only Go tests, vet, build, asset and
contract checks, and documentation build/link checks passed. The two-minute
deadline was not waited out in real time. No live Docker calls, retries, queue
changes or uncertainty acknowledgements were performed. Local SQLite-backed Go
tests, live pull verification and full `make check` remain unrun. The earlier
uncertain pull's cause is still unknown.

## Image Pull Uncertainty Diagnostics

Date: 2026-12-15. The reported Update prepared two images, then the final
image was uncertain; Compose application was not attempted. The retained
warning does not distinguish the cause. The Docker streaming transport has a
five-second response-header timeout, but existing evidence does not establish
whether that timeout or another condition caused the reported outcome.

On `feat/activity-shell`, based on `7ba9827`, future pull warnings now include
bounded, fixed diagnostics for pre-header transport failure/timeout,
cancellation, HTTP status, undecodable or interrupted output, output limits,
empty error details, mismatched image completion and absent completion.
The messages do not expose raw transport errors or response contents. They do
not retroactively identify the previous failure, change timeouts, retry pulls,
or mark uncertain preparation successful. The existing unknown-outcome and
no-application barriers remain unchanged.

Focused in-memory runtime, output-template and Update executor tests exercise
diagnostics, sanitization, cancellation and uncertain preparation barriers.
An isolated Unix-socket server that withholds response headers also reproduced
the configured five-second timeout and its new warning; it does not prove that
the reported live pull followed the same path. Focused tests passed with the
race detector. Go compile-only, vet and build, asset and contract checks, and
documentation builds and link checks passed.
No live Docker calls, job retries, queue changes or uncertainty acknowledgement
were performed. Local SQLite-backed Go tests, live pull verification and full
`make check` remain unrun.

## Persistent Sidebar Navigation

Date: 2026-12-15. Scope: the owner's LIVE-014 persistent-sidebar amendment
on `feat/activity-shell`, based on `ec673fa`. The document, header, main rail
and secondary sidebar frame remain in place across the current signed-in
pages. All expanded desktop secondary panels use 240px; compact layouts stack
and scroll long filters without covering the main content. Settings categories
now occupy that shared frame rather than a separate nested panel.

Navigation uses skeletons, a bounded request timeout, explicit failure/retry
feedback and latest-request ownership. Main content retains shell-first loading;
Observability still loads inventory/history independently. Pending navigation
pauses old live following, including when inventory finishes during navigation.
Failed navigation resumes the retained view. Activity back/forward preserves
its filter values and main-only restoration without caching job output.
Settings saves/scans update dynamically and refresh the global read-only safety
warning without changing permission, scan or mutation-gate policy.

Real-template browser screenshots with synthetic data and production CSP were
opened and compared at desktop, 900px and 390px widths in light/dark themes.
Geometry checks measure the shared width, retained DOM identity and absence of
compact overlap/overflow; focused controls remain reachable inside scrolling
panels. Checks also cover keyboard/touch, reduced motion, retry, superseded
requests, late initial/inventory responses, session expiry, no-JavaScript output,
drawer activation and existing history/Update presentation.

The two browser files passed 62 Chromium cases. The other three projects
reported 178 passes, six existing screenshot/popup skips and two Firefox
timeouts. Those two cases subsequently passed with one worker. An earlier
parallel HTTP runner removed the browser runner's trace directory; the affected
run was repeated with isolated output. No automatic test retries were enabled.
The multi-surface, two-theme timeline layering check has a 60-second test budget;
its WebKit runs completed in approximately 33-35 seconds.
After the final safety-warning refresh change, 44 focused checks passed across
all four browser projects with one worker, including both timed-out Firefox
cases, persistent navigation, Settings responses, activation, initial loading
and Activity history/session expiry.

Node unit checks (19), HTTP checks (7), Go compilation without executing tests,
vet, build, assets, contract structure and documentation variants passed.
Full `make check`, SQLite-backed Go tests, live Docker and native non-Linux
verification remain unrun. Browser fixtures do not establish persisted Settings
or queue outcomes. The uncertain Update image pull remains unexplained; no
live retry, queue resume, acknowledgement or Docker mutation was performed.
This branch remains local, unpushed and unreleased.

## Signed-In Loading Skeleton Pass

Date: 2026-12-15. Scope: LIVE-001 loading presentation on `feat/activity-shell`,
based on `c10e19b`. A shared escaped template supplies placeholders for initial
Update status/output, Activity selections and foreground htmx requests. Drawer
requests and Observability filter metadata have local placeholders; the
configuration comparison shows placeholders until its editor is ready.
Request-scoped cleanup removes the originating indicator on completion,
failure or cancellation without hiding a newly inserted nested loader.
Automatic polls preserve existing content and action percentages are unchanged.

Real-template browser captures use synthetic data and production CSP, not live
Docker or queue persistence. Desktop and compact light/dark captures were opened
and compared with prior states. The comparison's initial overlay covered a
compact label; a second iteration confines it to the editor frame.
The resource-details browser suite passed 129 cases across Chromium, Firefox,
WebKit and mobile Chromium, with three existing non-Chromium popup skips.
After including explicit result-marker retry requests, 20 focused browser
checks passed for that retry, live cleanup and Observability loading/failures.
The Node unit suite (19), HTTP suite (7), embedded assets, contract structure
and documentation variants passed.
Compilation without executing Go tests (`go test ./... -run '^$'`), `go vet ./...`
and whitespace checks passed. Full `make check` remains unrun because the owner
prohibits local SQLite-backed Go tests.

### Follow-ups At That Stage

- The shared persistent sidebar and dynamic cross-page navigation were still
  outstanding after this loading-only slice. Subsequent implementation is
  tracked under LIVE-014; skeletons alone do not satisfy that requirement.
- The reported final image's uncertain pull outcome remains unexplained. This
  UI pass neither fixes the pull nor establishes successful Update completion.
  More-specific pull diagnostics and Update workflow refinement remain pending.
  No live job retry, queue resume, acknowledgement or Docker mutation was
  performed.
- This branch is local, unpushed and unreleased; current development images do
  not contain these UI changes.

## Granular Observability Skeletons

Date: 2026-12-15. Observability inventory and selected-history loading use
shimmer placeholders while retaining text, local failure and retry states, and
reduced-motion support. Twelve synthetic tests passed across Chromium,
Firefox, WebKit and mobile Chromium, covering loading, failures, retry and
selection. Desktop and compact light/dark history screenshots were compared
against the prior indicators. Asset, contract and documentation checks passed.
At that stage other loading states remained outstanding. This does not verify
a live Docker connection or cross-page navigation.

## Live View Cleanup

Date: 2026-12-15. As a prerequisite for dynamic page navigation, htmx
cleanup of an Overview or Observability live view now cancels its refresh
timer and in-flight work and detaches its document/window listeners. Synthetic
Chromium, Firefox, WebKit and mobile Chromium tests exercised replacement,
following and granular container selection. This is not yet cross-page
navigation implementation or live-Docker verification.

## Initial Workspace Skeletons

Date: 2026-12-15. The initial signed-in workspace shell uses placeholder
shapes, with an accessible loading message, reduced-motion support and an
explicit error/retry state. At that stage independent loading indicators in
granular Observability and other controls were unchanged. Synthetic delayed
responses passed focused Chromium, Firefox, WebKit and mobile Chromium tests
for loading, failure, retry and reduced motion. Desktop and compact light/dark
captures were compared with the pre-change shell. The browser test server
initializes a fresh SQLite database; fixtures do not verify live backend state.

## Activity Queue Sidebar

Date: 2026-12-15. Scope: LIVE-013/014 Activity Queue presentation and local
filter/job navigation on `feat/activity-shell`, based on `411372d`. The
secondary sidebar remains in place when filtering or opening a job. Back and
forward restore filter values; Activity is excluded from htmx's local history
cache. Request and history-load failures remain visible. Ordinary navigation
between application pages, a shared persistent sidebar across those pages and
the requested app-wide skeleton loading treatment remain outstanding.

Synthetic browser tests use actual templates and production CSP, not live queue
data. Desktop and compact captures were compared with the prior view and the
owner's private reference. Focused Chromium, Firefox, WebKit and mobile Chromium
checks passed for queue output, filters, exact-job navigation, failure feedback
and server-rendered no-JavaScript output, including session expiry during
history restoration. `go test ./... -run '^$'`, `make test-js check-assets`,
`make check-contracts check-docs` and whitespace checks passed. The browser
test server initializes a fresh SQLite database; fixtures do not verify queue
persistence or live Docker. Full `make check` was not run because the owner
prohibits local SQLite-backed Go tests.

## Browser Regression Follow-up

Date: 2026-12-14. Updated the stale refresh-error assertion to match the
existing message. The previously excluded action-output regression passed in
Chromium and mobile Chromium using synthetic fixtures. This does not add
live-Docker or SQLite-backed Go test evidence.

WebKit CI later exposed CSP warnings caused by Playwright's own screenshot
stylesheet injection. Captures are now limited to Chromium, while WebKit still
checks the same interactions, geometry and CSP errors. The two affected tests
passed locally in both WebKit and Chromium with synthetic fixtures.

After merge, main CI exposed a race in the synthetic drawer test: it could
interact with the old drawer before a refresh replaced it. The test now waits
for that replacement before checking keyboard navigation. Five repeated runs
each passed in Chromium and mobile Chromium using synthetic fixtures.

## Migration Fixture Follow-up

PR CI found two migration fixtures that retained the v19 result-view table
while replaying older migrations. Both fixtures now remove it before replay.
The fixes compile locally; their SQLite-backed tests require CI verification.

## Windows CI Follow-up

Windows CI exposed timing tests dependent on clock resolution and a Queue test
using a Unix-only absolute path. Work-item estimate selection now distinguishes
consecutive items even if their start timestamps match. Deterministic
non-SQLite regressions and the portable-path test passed locally with `-race`;
native Windows verification remains for CI.

## Queue Update Progress

Date: 2026-12-14. Scope: UPD-034 Update percentages in the existing viewable
Queue on `docs/refine-update-queue-flow`, based on `d299d38`. Queue controls,
notifications and non-Update work percentages remain outside this slice.

- Each Update row reads the same exact-job aggregate as Overview and Updates.
  Queued work is indeterminate without reading output; failed/unknown jobs show
  their last-served frozen value where available. Missing recording, denied
  project access and per-job read errors are explicit, not guessed. Progress
  failures are logged and do not hide the rest of the Queue.
- A completion racing with a Queue refresh uses the returned authoritative job
  state for grouping and filtering. The recent list remains limited to 100;
  Queue polling does not acknowledge results or change recovery pauses.
  Terminal aggregate reads omit the running-only publication write. Each
  refresh can read the retained output of up to 100 recent and 16 running
  Updates, at most 1 MiB per job; the separate store has a best-effort 32 MiB
  total target. Throughput on a heavily populated real queue is not measured.
- Non-SQLite Queue rendering, per-job access, failure, race/grouping,
  bounded-history, aggregate and progress-processor regressions passed with
  `-race`; `go test ./... -run '^$'`, focused `go vet`, `go build ./...`,
  Node unit tests, contract checks, documentation/link checks, public Hugo
  build, embedded-asset verification and whitespace checks passed.
- Six synthetic Chromium/mobile-Chromium tests passed with actual templates and
  production CSP, covering running/estimated, waiting/indeterminate,
  failed/unknown frozen or unavailable states, focus across refresh and
  regrouping, refresh errors, exact-job keyboard navigation, filters and
  server-rendered no-JavaScript output. Desktop and compact light/dark
  screenshots were compared with the pre-change Queue and preserved outside
  version control. The Playwright server initialized a fresh SQLite database;
  synthetic route fixtures do not verify real queue persistence.

The new SQLite-backed Queue integration regression and existing persistence,
publication and route-authentication regressions were compiled but not run
locally under the owner's restriction. Full `make check`, Firefox/WebKit and
live-Docker Update verification were not run. The previously documented
unrelated stale-wording browser test was not included in this targeted run.

## Overview Update Integration

Date: 2026-12-14. Scope: UPD-034 stack Overview integration on
`docs/refine-update-queue-flow`, based on `6288401`, with explicit owner selection
of per-account result-open tracking. This is not Queue-percentage integration
or live Update execution evidence.

- Overview polls the latest-started Update, shows known/estimated, indeterminate,
  unavailable and frozen progress, retains distinct terminal outcomes and shows
  the waiting count. Its link opens the exact job in Updates; refresh preserves
  that job and the selected tab.
- Updates uses the same durable aggregate. A snapshot API returns authoritative
  job state with progress, including completion racing with output reads.
  Detail rendering reuses one retained-output read, preserving missing-record
  semantics and recording the observation time before that read.
- Schema v19 stores account/job result-open markers. Only a visibly opened
  terminal result sends the CSRF-protected presentation-state POST. Hidden-tab
  preloading does not count. Failed saves are explicit and retryable; opening
  unknown results does not acknowledge uncertainty or resume safety pauses.
- Focused non-SQLite web/aggregate/processor regressions passed with `-race`.
  Full compile-only `go test ./... -run '^$'`, focused `go vet`, `go build ./...`,
  contract checks, documentation/link checks, public and isolated developer Hugo
  builds, embedded-asset verification and whitespace checks passed.
- Synthetic actual-template Chromium and mobile-Chromium drawer coverage:
  **41 passed, 1 skipped** (the existing mobile-inapplicable modified-link case).
  Exact-job navigation, hidden versus visible result reads, save failure/retry,
  refresh/tab preservation, later-job replacement, missing history, unavailable
  data, refresh failure/recovery, keyboard/focus, touch and no-JavaScript
  regressions were exercised. New polling/navigation runs used the production
  CSP with no CSP errors. Desktop/compact light/dark screenshots were compared
  against the pre-change desktop captures and retained outside version control.
  Iteration corrected the new link's 44px target and initialized its htmx
  result-open trigger before dispatch.
- The pre-existing `stack output displays independent progress...` browser test
  remains excluded from this run because it expects stale refresh-error wording;
  its unchanged message mismatch is not counted as a pass.

SQLite-backed per-account persistence/isolation, restart, job-deletion cleanup,
reservation/publication and route-authentication regressions were compiled but
not executed locally under the owner's restriction. Playwright's server did
initialize a fresh SQLite database; synthetic route fixtures do not verify
real aggregate publication or result-open persistence. Full `make check`,
Firefox/WebKit and live-Docker verification were not run. Queue percentages
subsequently advanced in the slice above; notifications and Queue controls
remain separate work.

## Overview Update Aggregate Backend

Date: 2026-12-14. Scope: backend preparation for UPD-034, not UI integration.
Update reservation now records durable start ordering in application schema
v18. The backend selects the most recently started Update for an exact stack
path plus its pending count; an unstarted successor does not replace a result.
Historical ordering unavailable on upgrade is explicit rather than inferred.

The shared work decoder bounds input and distinguishes an evicted first-line
prefix from later corruption. The aggregate backend distinguishes
indeterminate and unavailable data, uses fixed per-type timing paces with a
10% active-item holdback, and retains the last-served aggregate for failed or
unknown outcomes. Publication is guarded by running state and observation
time, without modifying recovery pauses. Missing/failed recording is not
replaced with fabricated progress.

SQLite-backed migration, reservation atomicity, start-order selection,
overlapping publication, completion-race, interrupted recovery and reopen
regressions were added for CI; they have not been run locally under the
owner's SQLite-test restriction. Focused non-SQLite aggregate, decoder,
progress-processor and web tests passed under the race detector. Targeted
`go vet`, `go build ./...`, contract checks and the isolated opt-in developer
documentation build passed. Full `make check` was not run. No visual UI
changes were made in this backend slice. Overview integration and result-open
tracking subsequently advanced in the integration slice above; Queue
percentages and live-Docker verification remain outstanding.

## Update Work-Item Recording

Date: 2026-12-14. Environment: Linux development container. Scope: record
distinct image preparation and eligible Compose application milestones for
Update jobs through the existing asynchronous progress processor.

- Focused non-SQLite tests exercised shared image deduplication, failed
  preparation, discovery of application work and an uncertain application.
  The progress processor and these cases also passed under `go test -race`.
- A follow-up added bounded timing-history persistence: successful samples are
  grouped by work type and limited to 20 per type. The asynchronous producer's
  sample selection passed a focused race test. Migration, database retention
  and restart regressions were added but not run locally under the SQLite test
  restriction.
- The asynchronous progress writer now persists a fixed timing estimate for
  each active work phase, using the median of its recent successful samples.
  With no samples it uses provisional per-type paces of 2 seconds for local
  image checks, 1 minute for pulls and 30 seconds for Compose application.
  Focused non-SQLite race tests cover stable estimates and history-read
  failures.
- The Updates detail view now displays the latest retained work counts and
  phase, distinguishing an interrupted job's last recorded work and reporting
  unavailable work data. It also shows an estimated aggregate percentage with
  a 10% active-item holdback. Failed and unknown outcomes show progress as
  unavailable because the last displayed value is not yet retained; the
  approved failure-freeze behavior remains outstanding. Per-resource layer
  progress is not assumed to be progress for a whole work item.
  Focused non-SQLite race tests covered
  estimates, failure, uncertainty and discovery; synthetic desktop/mobile
  Chromium checks passed. The browser test server initialized SQLite; synthetic
  browser data does not verify live Docker or persistence. A pre-change browser
  regression test failed on an existing mismatch in its refresh-error text
  assertion. Queue percentages and Overview indicators remain unimplemented.
  A SQLite reopen regression for failed estimates was added but not run locally.
  Contract checks and an isolated Hugo build passed. Full `make check` and
  live-Docker verification were not run.

## RES-010 Same-Path Manual Update Gate

Date: 2026-12-11. Environment: Linux development container. Scope: verify the
manager container's daemon-reported mount identity, gate Docker mutations on an
identity-mapped discovery root, preserve read-only views when verification
fails, and reject selected Update paths that are outside or remapped.

- `go test ./internal/runtime -count=1` and
  `go test -race ./internal/runtime -count=1` passed. Synthetic Docker API fixtures
  cover manager identity/state, reported bind and tmpfs mounts, path
  normalization, identity mapping, nested remaps, and root-change serialization.
- `go test ./internal/web -run 'TestManualUpdateIsDisabledWhenDockerMutationGateIsClosed|TestReadOnlyWarningPersistsAcrossAuthenticatedShellViews' -count=1`
  passed. The manual Update admission check and persistent warning are also
  guarded in server code.
- `go test ./internal/actions ./cmd/server -run '^$'` passed as a compile-only
  check.
- The Chromium first-login/dashboard browser flow passed with a 90-second test
  timeout, and the focused single-container observability preview passed after
  scrolling its first record into view. Desktop and compact warning screenshots
  were inspected in light and dark themes; the warning remained legible without
  horizontal overflow.
- `GOOS=windows GOARCH=amd64 go test -c ./internal/runtime -o /tmp/runtime-windows.test.exe`
  passed as cross-compilation only, not native Windows test execution.
- `go vet ./...`, `go build ./...`, `make check-contracts`, `make check-docs`,
  `make docs`, `npm run assets:check`, `make check-security`,
  `make check-container`, and `git diff --check` passed.
- `go test` fake-Compose regressions cover selected in-root bind sources,
  outside/relative/missing and symlink-escaping bind sources, file-backed
  configs/secrets/credential specs, nested remaps, and ignoring unsupported
  paths on unselected services.
- SQLite-backed tests were not run locally per request, so full `make check` was
  not run. Live Docker verification remains outstanding; synthetic daemon
  responses and browser tests do not establish behavior against a real Docker
  daemon or misconfigured running deployment.
- Hosted CI run `48812192780` passed on `2ed64d1`, including Linux, Windows,
  Apple Silicon macOS and Intel macOS Go tests, browser, container, contracts,
  docs, JavaScript, security and workflow checks. The Windows run verifies the
  native test suite; local Windows verification was compile-only.
- A review follow-up rejects symlinked discovery roots and symlink traversal in
  selected file-backed paths, and checks intermediate mounts before application.
  Focused runtime tests exercise these cases with synthetic mounts; live-Docker
  behavior and races with external filesystem changes remain unverified.
- Further follow-ups check declared named volumes and selected existing
  containers' inherited mounts before application, and reject `volumes_from`.
  Focused runtime and race tests cover plain local volumes, bind-backed volumes,
  inherited binds and inspection failures; a synthetic Docker HTTP endpoint
  exercises volume inspection and a missing-volume response. These observations
  are not atomic with Compose application; external Docker changes and live
  Docker behavior remain unverified.

## Larger Manual Update Comparison Modal

Date: 2026-12-09. Environment: Linux development container. Scope: present
LIVE-010 reconfirmation in a larger modal, retaining explicit approval, cancel,
no-store and full-value rules. Closing the modal leaves the preparation intact
and a drawer button reopens it. Notifications are deferred.

- Chromium synthetic tests passed for the modal, read-only editors, keyboard
  focus, Escape/reopen, error reporting, reconfirmation and dark contrast.
  Desktop and compact screenshots were inspected in both themes against the
  earlier drawer comparison. These fixtures are not live Docker evidence.
- The same two modal and contrast cases passed in WebKit and mobile Chromium.
  Firefox timed out navigating to the synthetic page before either case could
  exercise the modal.
- The escaped template and synthetic-preview Go tests passed without SQLite.
  Go compile-only, contract, asset, documentation and whitespace checks passed.
- SQLite-backed tests and `make check` were not run locally per request.
  Authenticated live-Docker reconfirmation remains unverified.

## Final Manual Update Review Follow-Up

Date: 2026-12-09. Environment: Linux development container. Scope: wake the
action scheduler after discovery changes, stop HTTP service on scheduler
coordination failure, drain progress persistence during shutdown, and improve
dark-mode configuration diff contrast.

- Compile-only Go tests, `go vet` for the changed packages, `go build ./...`,
  Node unit tests, asset and contract checks, `make docs`, and `git diff --check`
  passed.
- Synthetic diff and interaction tests passed in Chromium, Firefox and mobile
  Chromium. Both WebKit cases initially timed out setting up a page; the dark
  contrast case passed in an isolated WebKit retry. The contrast test checks
  the rendered fixture's text against both highlight backgrounds at 4.5:1.
- Chromium dark desktop and compact screenshots were inspected against the
  earlier synthetic light comparison; they are not live Docker evidence.
- New SQLite-backed scheduler, discovery and server lifecycle tests were not run
  locally per request; CI must verify them. `make check` was not run locally
  because it includes those tests. Authenticated live-Docker Update remains
  unverified.

## UPD-025 Idle Drawer Synchronization Follow-Up

Date: 2026-12-08. Environment: Linux development container. Scope: synchronize
idle as well as active open image-check drawers, avoid replacing unchanged
results, scope visible status to current discovery membership and Docker engine,
and validate the discovery execution context atomically with check completion.

- `go test ./internal/actions ./internal/discovery ./internal/web -run '^$' -count=1`:
  passed compile-only; no SQLite-backed tests executed.
- `go test ./internal/web -run '^TestImageCheck(ViewSynchronizesIdleAndActiveStatusWithoutUnchangedSwaps|RevisionTracksVisibleScopeAndJobState)$' -count=1`:
  passed the non-SQLite view/revision regressions.
- `go vet ./internal/actions ./internal/discovery ./internal/web`: passed.
- `make check-contracts`, `make docs`, and `git diff --check`: passed.
- Focused Chromium and WebKit runs of the queued-check, multi-drawer and
  configuration-diff scenarios passed against synthetic fixtures. Desktop and
  compact screenshots were inspected; these are not live Docker evidence.
- The full resource-drawer browser file passed 48 tests with three skips; one
  unrelated Firefox container-selection test timed out, then passed in
  isolation. The new status, race and diff cases passed in all four projects.
- The native queued-check refresh and stale-poll race cases subsequently passed
  in all four browser projects (eight tests).
- `make test-unit check-assets check-contracts docs check-docs` and
  `go build ./...`: passed.

SQLite-backed tests for root/engine result scoping, transactional finish
validation and HTTP 204 behavior were added or updated but intentionally not
executed. The full Go suite, `make check`, and live Docker operations were not
run. A Docker engine identity is checked before and after the executor, but
the external daemon cannot be locked atomically with the SQLite finish
transaction; a brief identity-change race remains.

## Manual Image Checks Through The Shared Queue

Date: 2026-12-08. Environment: Linux development container. Scope: authenticated
manual image-check admission, shared queue execution/status presentation and the
OPS-022/024 queue interaction. The approved bounded scope preserves inactive
available-stack checking, existing scheduled-check de-duplication, the global
pending ceiling and shared worker limit. This does not implement regular-check
scheduling or broaden result-retention policy.

- `go test ./internal/actions ./internal/web -run '^$' -count=1`: passed as
  compile-only; no SQLite-backed tests executed.
- `go test ./internal/web -run '^TestImageCheckViewPollsSharedPendingStatusAndStopsAfterCompletion$' -count=1`:
  passed the non-SQLite view/polling regression.
- `go vet ./internal/actions ./internal/web`: passed.
- `make check-contracts`: passed structure and stable-ID checks.
- `make docs`: passed with Hugo 0.169.0.
- `git diff --check`: passed after the final edits.

SQLite-backed admission, queue interleaving and HTTP-route regression tests were
added or updated but intentionally not executed per request. See the follow-up
above for subsequent browser verification. No live Docker behavior, regular
scheduler or bounded observation cleanup is verified by this change.

Date: 2026-11-19. Environment: Linux development container. Scope: initial
product scaffold and planning, imported from published go-template main
`f281859b8c912ab7e251c7b2a6ddcaf6e663393b`. This record applies to the bootstrap
commit containing it; it does not inherit the template's release evidence.

## Executed

- Initial imported scaffold: `make check-go` passed vet, Go race tests, formatting
  check and build.
- After module rename: first `make check-go` caught a test import still using
  go-template; corrected it, then the same command passed all three Go packages.
- `npm ci --ignore-scripts`: passed; install audit reported zero vulnerabilities.
- `make test-unit check-contracts`: passed 14 Node tests and structure/stable-ID
  checks for two inherited contracts. This does not approve their behavior.
- `git check-ignore scratch/manager.sh`: confirmed uploaded script files ignored.
- Planning/instruction relative-link check and `git diff --check`: passed.

- Final `make check`: passed Go vet/race tests/format/build, 14 Node unit tests,
  6 API tests, 24 desktop/mobile browser tests, embedded-asset verification and
  both inherited contract structure/stable-ID checks.
- `make check-workflows`: passed workflow policy checks and Actionlint.
- `make check-security`: npm audit and govulncheck reported no vulnerabilities.
- `make docs`: passed the default Hugo build with warnings fatal.
- Contract-inclusive Hugo build with `hugo.toml,hugo.contracts.toml`: passed
  with warnings fatal.
- GitHub readback: public visibility; active main/version-tag rulesets;
  secret scanning, push protection and Dependabot security updates enabled;
  SHA-pinned selected Actions with read-only default tokens; squash-only merges;
  release approval configured. Release, container, docs and contract publishing
  variables are explicitly false.

## Not Verified By These Checks

No Compose SDK installed or built; no Docker management behavior exists.
No source-plugin test suites were run. No representative Ubuntu VM measurement,
resource budget, auth, persistence, lifecycle/restart recovery or network/volume
mutation guarantee is verified. Script inspection remains pending.

Native hosted Windows/macOS runs, container runtime, image scans, published
downloads/images/docs, signing, release approvals and consumer attestation
verification are not implied by template imports or local Linux tests.
The owner approved public visibility on 2026-11-19. The public-only GitHub setup
helper completed successfully, with readback confirming active protected-main
and immutable-version-tag rulesets, selected SHA-pinned Actions, disabled
release/container publishing and a release environment requiring owner approval.
This settings readback is not evidence that hosted workflows have run.

## Local Authentication Slice

Date: 2026-11-20. Branch: `feat/local-auth`, based on product main `f3f3820`.
Scope: AUTH-001 through AUTH-006 implementation slice for one-time local admin
bootstrap, local login, forced initial password change, SQLite-backed sessions,
protected dashboard shell and container/Compose configuration. This is partial
contract enforcement, not a production Compose manager.

- `go test ./cmd/server ./internal/auth ./internal/config ./internal/web -count=1`:
  passed.
- `PLAYWRIGHT_PORT=18127 npm run test:js`: passed, 7 tests.
- `PLAYWRIGHT_PORT=18128 npm run test:e2e`: passed, 9 tests; 3 expected skips
  because the one-time provisioning case runs only in desktop Chromium.
- `docker compose config --quiet`: passed.
- `make check`: passed Go race tests, vet, formatting and build; 14 Node unit
  tests, 7 HTTP tests, 9 browser tests with 3 intentional skips; asset and
  contract structure checks.
- `make check-security`: npm audit found no vulnerabilities; govulncheck found
  no reachable vulnerabilities, while reporting one advisory in an imported
  package whose vulnerable function is not called.
- `make docs`: passed with Hugo 0.169.0.
- `docker buildx build --no-cache --load -t go-compose-manager-plus:dev .`:
  passed. A disposable non-root, read-only container and dedicated data volume
  passed login, initial password change and restart persistence checks. A second
  container verified login over the Docker bridge. The image was not published
  or scanned; access through the remote Docker host's published port was not
  verified from this development container.

## 2026-11-21 Follow-Up

Environment: Linux development container. Scope: finish and revalidate the
pending `feat/local-auth` work before delivery.

- `make check`: passed Go race tests, vet, formatting and build; 14 Node unit
  tests, 7 HTTP tests, 9 browser tests with 3 intentional skips; asset and
  contract structure checks.
- `make check-security`: npm audit reported zero vulnerabilities;
  govulncheck reported no reachable vulnerabilities.
- `docker compose config --quiet`: passed.
- `docker buildx build --no-cache --load -t go-compose-manager-plus:dev .`:
  passed.
- `make docs`: not run successfully because Hugo is not installed in the
  current environment.
- A follow-up disposable container smoke could not reach its published or Docker
  bridge port from this development environment, so no additional HTTP
  authentication result is claimed beyond the container verification recorded
  above.

- Initial PR CI found that the Windows test incorrectly expected POSIX mode
  bits, and the container smoke job omitted the required bootstrap credentials.
  The test now checks POSIX mode only on applicable systems; both validation
  and release-image smoke jobs provide disposable test credentials. Locally,
  `go test ./internal/auth -count=1`, `PLAYWRIGHT_PORT=18148 make check`,
  `make check-workflows`, and the Docker liveness smoke passed. Native Windows
  and hosted workflow results for the fixes require CI verification; Windows
  data-directory ACL protection is not tested by the POSIX mode check.
- `node scripts/scan-image.mjs go-compose-manager-plus:dev`: failed on
  CVE-2025-47909 in `github.com/gorilla/csrf`. The Go reachability scan reports
  the affected code is not called, and this application does not configure
  `TrustedOrigins`; nevertheless the image scan blocked the dependency. The owner
  approved retaining token and browser-origin protections while replacing the
  library. The replacement uses `nosurf` masked double-submit tokens with a
  host-only cookie (and `__Host-` prefix on HTTPS), strict same-origin checks,
  and Go's cross-origin middleware; it is not the previous signed cookie.
- After the review fixes, `PLAYWRIGHT_PORT=18148 make check` and
  `make check-security` passed; the latter reported no vulnerabilities.
  `docker buildx build --load -t go-compose-manager-plus:auth-review .`
  and `node scripts/scan-image.mjs go-compose-manager-plus:auth-review`
  passed, with zero image findings. Focused tests cover schema-v1 migration,
  stale session commits after logout, expiry cleanup, oversized auth forms and
  per-client login-key limits. Session cleanup runs on subsequent session
  commits: expired data is cleared and revoked token markers remain until the
  absolute session deadline, preventing stale requests from restoring them.
  No hosted run of these changes is claimed yet.

The dashboard is a visual/authenticated shell with explicit placeholders. Docker
Engine/Compose discovery, real status, network/volume management and lifecycle
actions are not implemented. Remote administration is not certified; configure
TLS/proxy trust carefully and do not expose Docker socket access.

## Fixture-Only Compose Resolution Proof of Concept

Date: 2026-11-21. Linux development container, branch
`feat/compose-resolution-fixtures`, based on `4db7c0d` with the fixture changes
uncommitted during these checks. Compose specification checkout:
`3a4a6995e4a971f6173dff9130cb3e38e6738651`; model loader:
`github.com/compose-spec/compose-go/v2` v2.17.0; Go 1.27.4. The loader is not
the Compose orchestration SDK.

- `COMPOSE_FIXTURE_COMPARE_CLI=1 go test ./internal/composeresolution -count=1 -v`:
  passed. The installed Docker Compose CLI v2.24.1 `config --format json` agreed
  on name and service image for five valid fixtures: top-level name and `.env`
  interpolation, directory-derived name and override, default filename
  precedence, required interpolation from controlled environment, and absolute
  `COMPOSE_FILE` inputs. These comparisons do not invoke the daemon.
- Loader-only assertions check selected ordered filenames, an explicit env file
  with native discovery, explicit Compose files taking precedence over
  `COMPOSE_FILE`, errors for missing explicit Compose/env files, malformed YAML
  and missing required interpolation, and unchanged fixture contents and
  directory entries.
- `PLAYWRIGHT_PORT=18148 make check`: passed Go race tests, vet, formatting and
  build, 14 Node tests, 7 HTTP tests, 9 browser tests with 3 intentional skips,
  and asset and contract structure checks.
- `make check-security`: passed npm audit and govulncheck with no vulnerabilities.
- `make check-container`: built and scanned the Linux amd64 image, with zero
  reported findings.
- `make docs`: could not run because Hugo was not installed.
- `go run github.com/gohugoio/hugo@v0.169.0 --source docs --minify --panicOnWarning`:
  passed using Hugo v0.169.0 as a temporary Go-run tool.
- The same Hugo invocation with `--config hugo.toml,hugo.contracts.toml`
  passed the contract-inclusive documentation build.

These are disposable fixtures with a controlled environment, not integration
with real projects or a claim of full RES compliance. Relative `COMPOSE_FILE`
paths, includes, profiles, parent-directory discovery, broader CLI versions and
the product's process-environment policy remain unverified. In this loader
version, relative `COMPOSE_FILE` paths are resolved against the process working
directory, not the supplied fixture working directory; no product policy is
inferred from that behavior. File checks cover the fixture directory contents,
not metadata or arbitrary external paths. No host scanning, project persistence,
Docker socket access, UI integration or container operation was exercised.

## Persistent Discovery Slice

Date: 2026-11-21. Linux development container, branch `feat/read-only-discovery`
based on `4f8215b`; results refer to the uncommitted implementation alongside
the branch's decision and schema commits. The slice implements a single saved
root, requested direct-child scans, persistent listings and permission-only
activation. It uses compose-go v2.17.0 without inheriting the manager process
environment. It does not connect to Docker or run Compose actions.

- `go test ./internal/discovery ./internal/web ./internal/auth ./cmd/server -count=1`:
  passed. Cases cover schema v1/v2 migration with auth/session preservation,
  root and project persistence, stale scan/activation rejection, discovery of
  valid and invalid projects, missing/restored entries, local interpolation,
  skipped symlinks, failed scans, authenticated requests and activation without
  implicitly discovering other projects.
- `PLAYWRIGHT_PORT=18148 make check`: passed after activation revalidation;
  includes Go race tests, vet, build, 14 Node tests,
  7 HTTP tests, 9 browser tests with 3 intentional skips, assets and contract
  structure checks. The browser flow exercised discovery/activation in desktop
  Chromium and the resulting dashboard on mobile Chromium.
- `make check-security`: passed npm audit and govulncheck, no vulnerabilities.
- `make check-container`: Linux amd64 image built and scanned with zero findings.
- Contract-inclusive Hugo v0.169.0 build via `go run` passed.

The scanned project filesystem is external to manager-owned state: it can change
after validation, and activation is not a guarantee of safe targeting by future
actions. Path restoration is not identity proof. Availability is last-scan state,
not live status. `COMPOSE_FILE` selection is explicitly unsupported during this
slice, and `.env` defaults referring to missing variables can be conservatively
flagged. The bounded `.env` reader checks references in file order and limits
file and statement sizes. Compose input references may read outside the project folder if
accessible to the process; a read-only mount prevents writes but is not a read
sandbox. No native-host, Docker operations, full Compose compatibility or
comprehensive contract compliance is claimed.

## UI Foundation Slice

Environment: Linux development container. The dashboard was restructured using
the owner's supplied design reference; the reference's simulated runtime data
and actions were not implemented. The theme follows the system or an explicit
browser-local selection. Discovery and permission-only activation remain the
only project workflows in this slice.

- `PLAYWRIGHT_PORT=18176 make check`: passed Go vet, race tests and build,
  14 Node tests, 7 HTTP tests, 17 browser tests with 3 intentional skips,
  embedded-asset and contract-structure checks.
- Chromium exercised first login, password setup, discovery errors, keyboard
  navigation, scanning, activation, theme persistence, no-JavaScript and
  touch-enabled mobile scanning. Login and theme behavior were also exercised
  in Firefox, WebKit and mobile Chromium. Desktop checks measure the header,
  rail, sidebar and telemetry dimensions and test horizontal overflow.
- Desktop dark and mobile light screenshots were inspected locally. This is
  not a pixel-comparison test against the reference, nor native-device evidence.
- `make docs` could not run because the Hugo binary is not installed;
  `go run github.com/gohugoio/hugo@v0.169.0 --source docs --minify --panicOnWarning`
  passed instead.

Runtime telemetry, Docker integration and management actions remain unimplemented.
The supplied reference was inspected as text, not executed or included in the app.

## Reusable UI Components

Environment: Linux development container. Scope: server-rendered metric, chart
and selectable list panels, compact filter styling, and a test-only component
fixture. The production dashboard continues to show unavailable runtime data;
the fixture is not an application route and its data is synthetic.

- `PLAYWRIGHT_PORT=18187 make check`: passed Go vet, race tests and build,
  14 Node tests, 7 HTTP tests, 37 browser tests with 3 intentional skips,
  embedded-asset and contract-structure checks.
- Browser coverage exercises chart ranges, missing samples, accessible data,
  empty and invalid states, independent multi-selection, disabled entries,
  keyboard operation, htmx reinitialization, no-JavaScript behavior, themes
  and responsive overflow in Chromium, Firefox, WebKit and mobile Chromium.
  Desktop and mobile dark/light fixture screenshots were inspected locally.
- `PLAYWRIGHT_PORT=18188 npx playwright test tests/e2e/components.spec.js
  --project=chromium --project=mobile-chromium`: passed 10 tests after adding
  touch-selection and chart-data removal checks.
- `make check-security`: npm audit and govulncheck reported no vulnerabilities.
- Hugo 0.169.0 documentation build through its Go runner passed. A standalone
  Hugo executable is not installed.

These are component-level results, not evidence of live Docker metrics,
filtering, bulk operations, real-device testing or production accessibility
certification.

PR review follow-up: `PLAYWRIGHT_PORT=18191 make check` and the Hugo 0.169.0
Go-runner build passed after preserving missing chart observations in the
accessible table, namespacing list events, and correcting text contrast.
Browser tests assert at least 4.5:1 contrast for the reviewed theme colors.

## Discovery Scan Diagnostics

Environment: Linux development container. Based on merged UI revision
`ccf1865`, this bounded follow-up adds categorized scan failure logs without
logging paths or file contents. It does not change scanning, activation, or
failed-scan retention policy under PROJ-006, PROJ-010 and PROJ-011.

- `go test ./internal/web ./cmd/server -count=1`: passed, including a failed
  authenticated scan that preserves the previous project state and logs a
  `not_found` category without the root path.
- `PLAYWRIGHT_PORT=18192 make check`: passed Go vet/race/build, 14 Node tests,
  7 HTTP tests, 37 browser tests with 3 intentional skips, asset and contract
  structure checks.
- `make check-security`: npm audit and govulncheck reported no vulnerabilities.
- Hugo 0.169.0 documentation build through its Go runner passed.

The reported user's container and host filesystem were not accessed; the
previously shared Compose configuration had no projects bind mount. The exact
cause of that deployment's failure remains unverified until tested there.

## Compact Development Checks

Environment: Linux development container. `PLAYWRIGHT_PORT=18193 make check
QUIET=1` passed with per-phase progress; `PLAYWRIGHT_PORT=18194 make check`
passed with default output. Node tests verify the quiet runner prints complete
failure output and retains its exit status, and that GitHub watch targets
forward selectors and report failures. `make -s pr-checks PR=9` successfully
read completed PR checks. `make check-workflows`, `make check-security`, and
the Hugo 0.169.0 Go-runner docs build passed. An actual failing GitHub run and
native non-Linux Make environments were not exercised.

## On-Demand Docker Snapshot

2026-11-22, Linux development container, branch `feat/read-only-runtime-status`
based on `cafa352`: the app reads Docker Engine API v1.40 only on explicit
dashboard refresh. It groups container summaries by Compose project name; this
is not filesystem ownership evidence or authorization for actions.

- `CMP_LIVE_DOCKER=1 CMP_LIVE_ACK=/var/run/docker.sock make test-live-docker
  QUIET=1` passed against Docker Engine 29.5.3. It created a uniquely named
  Compose fixture container, verified its `created` state and service label
  through the snapshot, removed its verified container ID and checked removal.
  No image pull, build, published ports, host bind mounts or global cleanup was
  used. The fixture did not exercise a running or exited container.
- `PLAYWRIGHT_PORT=18198 make check QUIET=1` passed Go vet, race tests and
  build, Node, HTTP and browser tests, asset verification and contract checks.
- A temporary, isolated app instance using the current binary, separate
  ephemeral state, a read-only playground mount and the host socket was
  exercised in Chromium. It scanned 27 playground projects, displayed a
  successful Docker snapshot and resolved names for all 27. Desktop and mobile
  viewport checks reported no horizontal overflow. It was stopped and removed.
- `make check-security` passed npm audit and govulncheck. `make docs` could not
  run because Hugo was not installed; the pinned `go run
  github.com/gohugoio/hugo@v0.169.0 --source docs --minify --panicOnWarning`
  build passed.
- `make check-container` built the Linux amd64 image and scanned it with Trivy;
  no vulnerabilities were reported. The local build image and scanner image
  remain available in Docker's image store.

The shared daemon is not isolated by a read-only socket bind mount. No project
lifecycle action, running-state fixture, automatic refresh, events, metrics,
remote-administration certification or full Docker compatibility is claimed.

PR review follow-up: the live Docker test was rerun after fixing cleanup to
remove and verify the fixture's anonymous volume along with its container.
The authenticated handler regression also checks that a project restored since
the last discovery scan can display current runtime status without changing
saved discovery availability or activation.

## Project And Container Inventory Foundation

Linux development container, branch `feat/project-container-views` based on
`b97ca66`: distinct authenticated inventory pages use the existing read-only
Docker container-list endpoint. Visiting either page requests a snapshot; the
overview still requests one only on refresh. Go integration tests use a mock
Unix-socket daemon to cover unlabelled and stopped containers, escaped names,
same-name folders, unresolved inputs, empty and failed snapshots, authentication
gates and the one-request-per-view boundary. Discovery form redirects are
restricted to local inventory pages or the overview.

- `go test ./internal/runtime ./internal/web` passed focused tests.
- `PLAYWRIGHT_PORT=18208 make check QUIET=1` passed Go vet and race tests,
  build, Node, HTTP, browser, asset and contract checks. The authenticated
  inventory interaction test runs in Chromium, including keyboard, a simulated
  mobile touch viewport, long paths, no JavaScript and overflow checks; the
  other browser projects skip that bootstrap-dependent interaction.
- `make docs` passed with Hugo 0.169.0.

This slice was not tested against a live Docker daemon. Its tests do not establish
native mobile behavior, continuous freshness, lifecycle control or resource
ownership, and no such behavior is claimed.

Inventory redesign follow-up on the same branch: server-rendered search, sorting
and facet combinations have unit and authenticated mock-daemon HTTP coverage,
including stale selected facets and no-match results. Chromium exercised filter
controls without JavaScript and in a simulated mobile touch viewport. Mock
screenshots were captured across multiple iterations, including a filtered view,
light theme and mobile layouts; these are design checks, not live-Docker or native
mobile evidence. `PLAYWRIGHT_PORT=18211 make check QUIET=1` passed after fixing
the shared component fixture.

The inventory filter sidebar and overview host panel use native disclosure
controls. The main navigation can expand to labels and remembers its setting
in browser storage; storage errors are reported. Desktop keyboard, simulated
mobile touch and JavaScript-disabled disclosure paths are covered by the browser
test. The expanded navigation is a browser enhancement and remains icon-only
without JavaScript.

The owner approved separate Overview, Projects and Containers primary entries,
with disabled placeholders for Resources, Activity and Settings. The shared
view-navigation component renders a current page link and disabled future
subviews in the contextual sidebar; these placeholders do not implement or
approve the corresponding functionality. Project status labels are shared by
the dashboard, inventory rows and inventory filters.
`PLAYWRIGHT_PORT=18219 make check QUIET=1` and `make docs` passed after these
changes. Browser checks cover current and disabled navigation entries as well
as the desktop keyboard, simulated touch and JavaScript-disabled paths above.

## Docker Metrics Storage Proof Of Concept

2026-11-22, Linux x86_64 development environment, branch
`spike/docker-metrics-storage`, based on `c723364`. The owner approved a bounded
proof of concept and a read-only test against the running Compose Manager
container on the shared Docker daemon. No container was created or modified.
The test uses the Docker Engine v1.40 per-container stats stream and a temporary
tstorage v0.3.6 database, not the application SQLite database. Only a
test-only package imports tstorage; no collector is started by the app.

- `go test -race -count=1 ./internal/metricspoc` passed deterministic tests
  for sample mapping, missing observations and clean storage reopen.
- `CMP_METRICS_SOCKET=/var/run/docker.sock CMP_METRICS_CONTAINER=compose-manager-plus go test -race -count=1 -run '^TestLiveStatsStorage$' -v ./internal/metricspoc`
  passed. The ten-second stream produced ten responses and 59 metric points
  (nine CPU, ten each of raw memory, network receive/transmit and block
  read/write counters); all points were readable after close and reopen.
  The resulting temporary directory was 1,678 bytes after close; Go reported
  144,944 bytes allocated during the measured test loop.
- `make check-security` reported no npm or Go vulnerabilities.

The sample uses raw memory usage and cumulative network/block byte counters,
not CLI-adjusted memory or derived rates. CPU requires a prior valid counter
sample. The first stream response lacked usable previous CPU counters, so it
was not stored as zero. The test removes its temporary database.

This short single-container run does not measure Docker daemon overhead,
production memory usage, multi-container scale, retention or downsampling,
hard disk budgets, crash recovery, long-running collection, native Windows/macOS
behavior or performance on a representative low-power machine. The directory
size and Go allocations are observations for this run, not preset budgets.
tstorage's retention is partition-based, and its own shutdown requires callers
to stop writers before close. Compatibility, recovery and retention need
additional investigation before the dependency is used by the running app.

Subsequent static inspection of tstorage v0.3.6 found that its public storage
interface exposes insert, select and close, but no oldest-first eviction or
storage-budget API. Its retention check runs hourly and applies to disk
partitions based on partition creation time; the two writable memory
partitions and WAL also need accounting. Its asynchronous partition flush
errors are logged rather than returned by the insert that triggered the flush.
These observations do not establish that the approved early-eviction, one-hour
history, warning or recovery behaviors can be enforced. A safe design and
targeted tests are needed before enabling collection.

### Synthetic One-Hour Storage Measurement

2026-11-22, Linux x86_64 development container, branch
`spike/docker-metrics-storage`, based on `a3b010d`. An opt-in synthetic test
inserted six generated metrics per container at one-second timestamps for one
hour, using five-minute tstorage partitions, an unbuffered WAL and 64-character
container labels. No Docker daemon was accessed.
`CMP_METRICS_CAPACITY_TEST=1 go test -race -count=1 -run '^TestSyntheticHourCapacity$' -v ./internal/metricspoc`
passed and verified the count of every series after closing and reopening:

| Containers | Scalar points | Bytes at end of ingestion | Bytes after close |
| ---: | ---: | ---: | ---: |
| 1 | 21,600 | 588,824 | 208,971 |
| 5 | 108,000 | 2,938,242 | 1,037,813 |
| 25 | 540,000 | 14,686,381 | 5,183,340 |
| 50 | 1,080,000 | 29,371,640 | 10,365,393 |

These are individual file lengths observed in one accelerated run, not peak
disk use or allocated filesystem blocks. The data values are synthetic and
compressibility, WAL and partition behavior depend on workload; this does not
measure Docker overhead, process memory, realtime collection, deletion,
filesystem exhaustion, crash recovery or the production storage design.
The results do not set preset budgets or validate oldest-first eviction.

### Docker Stats Conversion Foundation

2026-11-22, Linux x86_64 development container, branch
`spike/docker-metrics-storage`, based on `a2d9ff6` with these changes
uncommitted during the checks. The runtime package can request one bounded
read-only Docker stats response and convert consecutive observations from the
same uninterrupted container into CPU utilization and network/block byte
rates. Raw memory usage and limit preserve missing values. Counters are
compared per interface or block device so resets and membership changes do not
become false rates. The caller must discard its previous sample across a
disconnect or container identity change. No background collection is wired.

- `go test -race -count=1 ./internal/runtime ./internal/metricspoc`: passed,
  using fixture and mock HTTP responses; the opt-in live test was skipped.
- `PLAYWRIGHT_PORT=18334 make check QUIET=1`: passed Go race tests, vet, build,
  Node, HTTP and browser tests, asset verification and contract structure.
- `make docs`, `make check-docs` and `git diff --check`: passed.

The new on-demand endpoint and calculations have not been tested against a live
daemon, all platform/cgroup variants, a scheduler, storage or the UI. The
five-second snapshot timeout is not a streaming implementation or proof of the
one-second target. Retention enforcement, safe eviction and recovery remain
unimplemented.

### tstorage Partition Write Failure Probe

Linux development container, branch `spike/docker-metrics-storage`, baseline
`4b3862d`. A temporary, subsequently removed race-enabled Go test inserted one
point into a temporary tstorage v0.3.6 database with an unbuffered WAL. It
simulated an exhausted data file by linking the test partition's `data` file to
`/dev/full`, without filling the filesystem. `Close` logged a no-space error
but returned nil. After removing the simulated failed partition's data link and
metadata, reopening did not recover the point from the WAL. The test passed in
the sense that it reproduced this failure, not that storage met the contract.
No Docker daemon was accessed.

This confirms a specific failure mode, not the behavior of every full-disk or
crash scenario. In this case the library's partition flush logs an encoding
failure instead of returning it, and its normal close path can remove the WAL.
Capturing the log alone therefore does not prove that acknowledged history can
be recovered. The owner subsequently selected SQLite for the initial store;
the approved pause, warning and retry behavior still needs verification.

### SQLite Metrics Persistence Foundation

Linux development container, branch `spike/docker-metrics-storage`, based on
`ca69169` with the changes uncommitted during these checks. A separate SQLite
metrics database can atomically insert and query numeric container observations,
retain missing fields, reopen, and logically delete observations before a
specified cutoff. It is not connected to the application or Docker. The owner
selected SQLite for the initial one-hour implementation; TimescaleDB and a
migration path are future possibilities, not implemented.

- `go test -race -count=1 ./internal/metrics ./internal/runtime`: passed.
  Tests include reopening, missing versus zero, time boundaries, duplicate
  transaction rollback, concurrent calls, unsupported schemas, cancellation,
  and retry after a simulated SQLite page-limit failure.
- `PLAYWRIGHT_PORT=18334 make check QUIET=1`: passed Go race tests, vet and
  build, Node, HTTP and browser tests, asset verification and contracts.
- `make docs`, `make check-docs` and `git diff --check`: passed.

The page-limit test is not a real filesystem-full, WAL-write or crash-recovery
test. Logical deletion does not guarantee filesystem space is returned. No
one-hour expiry scheduler, storage-budget accounting, early eviction, warning,
write-pause/retry mechanism, event/state storage, collection, migration,
performance measurement or live Docker test is verified by this slice.

Review of `3304849` found that a Docker memory value above SQLite's signed
integer range rejected the entire batch. The follow-up stores memory values as
decimal text and migrates version-one rows transactionally. Focused race tests
cover the full unsigned range, reopening and migration. This does not resolve
the storage-budget or collector gaps listed above.

The follow-up also adds unwired persistence for discrete container state and
observed lifecycle/health events, and a bounded read-only Docker event stream.
`go test -race -count=1 ./internal/runtime ./internal/metrics` passed with
mock HTTP responses, idle-stream cancellation, persistence, invalid records,
ordering and reopen tests. The event stream does not reconcile snapshots,
reconnect, replay, deduplicate or enforce scope, and has not been tested against
a real daemon. State snapshots do not establish continuous state between
observations. Event/state retention and budget accounting are not implemented.
An initial full check encountered two Firefox fixture setup timeouts; the
focused Firefox component suite subsequently passed, followed by
`PLAYWRIGHT_PORT=18334 make check QUIET=1`, `make docs`, and `make check-docs`.

### Synthetic SQLite One-Hour Measurement

Linux development container, branch `spike/docker-metrics-storage`, based on
`aed51d0`, with the measurement test uncommitted. The command
`CMP_METRICS_SQLITE_CAPACITY_TEST=1 go test -count=1 -run '^TestSyntheticHourSQLiteCapacity$' -v ./internal/metrics`
passed. It writes one-hour synthetic observations containing seven numeric
values per container, batching each simulated minute into one SQLite
transaction, and checks every observation after close and reopen. No Docker
daemon was accessed.

| Containers | Observations | File lengths at end of ingestion | Database file length after close |
| ---: | ---: | ---: | ---: |
| 1 | 3,600 | 3,382,336 bytes | 954,368 bytes |
| 5 | 18,000 | 7,565,560 bytes | 4,542,464 bytes |
| 25 | 90,000 | 26,628,256 bytes | 22,814,720 bytes |
| 50 | 180,000 | 49,698,184 bytes | 45,305,856 bytes |

The ingestion column sums database, WAL and shared-memory file lengths; neither
it nor the after-close size represents peak or allocated disk usage. Generated
values and minute-sized transactions do not model real workloads, one-second
commits or a collector's CPU, memory, daemon or filesystem overhead. This
measurement does not test eviction, physical disk exhaustion, crash recovery or
set preset budgets. Two earlier attempts were interrupted because they were
too slow; their temporary test data was inspected and removed.

### SQLite Migration And Retention Primitives

Linux development container, branch `spike/docker-metrics-storage`, based on
`1ce627c`, with changes uncommitted during these checks. Review found that the
version-one and version-two schema migrations were nested under new-database
creation: existing databases retained their older schema. The earlier
version-one test checked only that an old sample could be read, not that the
schema actually advanced. The corrected migration and tests exercise both
upgrade paths and the resulting event, state and full-width memory writes.

The unwired store now supports a transactional cutoff across sample, event and
state records, logical SQLite file-length accounting and an explicit WAL
checkpoint that reports blocking readers. `go test -race -count=1
./internal/metrics ./internal/runtime` passed, including a forced transaction
failure with rollback, exact-cutoff preservation, reopen, file accounting and
blocked-checkpoint retry.
`PLAYWRIGHT_PORT=18334 make check QUIET=1`, `make docs`, `make check-docs` and
`git diff --check` also passed.

An additional unwired oldest-first sample eviction operation returns its
removed time range and keeps event history intact. `go test -race -count=1
./internal/metrics ./internal/runtime` passed ordering, tied timestamps,
reopen, empty store and injected-transaction-failure checks. This is logical
deletion only: it does not by itself recover disk space or warn users.

These are not a scheduled one-hour retention implementation or a budget
controller. Logical deletion can leave allocated database pages behind; file
lengths are not atomic snapshots or filesystem block counts. Filesystem-full
recovery, earliest-first pressure eviction, warning and write pause/retry,
collector startup and shutdown, and Docker integration remain unverified.

### Durable Sample-Eviction Summary

Linux development container, branch `spike/docker-metrics-storage`, based on
`c209dcf` with changes uncommitted during these checks. Schema version 4 records
a cumulative sample-eviction count and the oldest and newest removed sample
timestamps in the same transaction as each nonempty eviction. The bounds do not
describe a continuous gap or identify affected containers. The summary persists
across normal expiry and reopen; it cannot reconstruct prior evictions in
version 3 or earlier. No acknowledgement or automatic clearing policy is
implemented.

The focused metrics and runtime race tests cover reopen, concurrent evictions,
schema-version-3 migration, injected delete and summary-write failures, and
count overflow: `go test -race -count=1 ./internal/metrics ./internal/runtime`
passed. `PLAYWRIGHT_PORT=18334 make check QUIET=1`, `make docs` and
`make check-docs` passed. These checks do not establish crash or physical-disk-full
recovery. The store remains unwired: it has no user-facing warning, budget
controller, write pause/retry, scheduled retention or collector.

### SQLite Page-Reuse Probe

Linux development container, branch `spike/docker-metrics-storage`, based on
`b6fe3c6` with changes uncommitted during these checks. The focused real-SQLite
test `go test -race -count=1 -run
'TestDeletedPagesCanBeReusedWithoutShrinkingDatabase|TestPageUsageReportsCancellationAndClose'
-v ./internal/metrics` passed. With 5,000 synthetic samples and a simulated
SQLite page-count limit, oldest-first deletion of 4,000 retained the event and
the remaining samples. After a successful WAL checkpoint, the database still
measured 983,040 logical bytes, but 184 of its 240 4,096-byte pages were on
SQLite's freelist. Inserting 2,000 new samples reused pages without increasing
the database page count; the freelist fell to 90 pages and the WAL grew to
428,512 logical bytes before its checkpoint. The eviction itself had produced
a 795,192-byte WAL before its checkpoint. The resulting samples and
eviction summary survived reopening.
`go test -race -count=1 ./internal/metrics ./internal/runtime`,
`PLAYWRIGHT_PORT=18334 make check QUIET=1`, `make docs` and `make check-docs`
passed for the page-accounting change.

This is one synthetic workload, not a budget recommendation. SQLite freelist
pages are reusable within the database, not reclaimed filesystem space; WAL
growth can exceed the proposed 10% headroom even when reusable pages exist.
These measurements do not establish peak, allocated-block usage, physical
disk-full recovery, an eviction batch size or a safe resume rule. The new
page-accounting method is an unwired observation, not budget enforcement.

In a separate synthetic store with the same sample shape and 40 oldest-first
batches of 100, checkpointing between batches, the largest WAL observed after
a batch was 70,072 bytes; the database remained 983,040 bytes. The event and
page cap in the first probe were not included in this second store. This is
not a worst-case bound: real rows, indexes, readers, other writers and storage
errors can change the result, and checkpointing each batch has a cost. Run the
opt-in probe with `CMP_METRICS_SQLITE_EVICTION_PROBE=1 go test -race -count=1
-run '^TestBoundedEvictionCheckpointProbe$' -v ./internal/metrics`.

### Managed Metrics Store Foundation

Linux development container, branch `spike/docker-metrics-storage`, based on
`0d26687` with changes uncommitted during these checks. A separate managed
store now owns a SQLite connection with exclusive locking, serializes its
read/write/maintenance calls and closes after in-flight work. The caller must
schedule maintenance, including when idle, and supply the storage limit.
Maintenance expires samples, events and states strictly older than one hour,
checkpoints the WAL, and calculates active logical usage by subtracting
reusable database pages from the lengths of the database and sidecars. It
attempts at most one 128-sample oldest-first pressure eviction per call. The
eviction summary and a pressure gate commit atomically with deletion. A
subsequent attempt is blocked if active usage has not decreased; the gate
survives reopening. If total file length reaches the limit, it pauses rather
than treating reusable pages as returned filesystem space. Status reports the
last pause and cumulative eviction record; writes that commit before subsequent
maintenance fails return a distinct committed-write error. Commit failures
report an unknown write outcome rather than promising a rollback; callers must
reconcile before retrying.

Focused Go race tests exercise retention boundaries for all three record types,
ordering and recovery under synthetic pressure, no-progress behavior across
reopen, transactional gate and deletion failures, cancellation, concurrent
writes, shutdown, version-four migration, and a competing writer in a separate
process. SQLite `max_page_count` simulates a full database and subsequent
retry; it is not a physical filesystem-full test.
Deferred-constraint failures test the unknown-outcome error and subsequent
maintenance for sample, event and state commits. An in-process latch now keeps
maintenance and subsequent writes paused until the caller acknowledges that
the uncertain batch was reconciled. At that revision the latch was not persisted
across restart.
`go test -race -count=1 ./internal/metrics ./internal/runtime`,
`PLAYWRIGHT_PORT=18334 make check QUIET=1`, `make docs` and `make check-docs`
passed.

This path is not yet connected to app startup, settings, a scheduler, collector
or user-facing status. It is not a hard quota, does not verify physical disk
availability, and its WAL peaks, checkpoint overhead, crash behavior and
high-frequency multi-container throughput are not established. The cumulative
eviction summary is not a precise per-container gap or a user warning. Normal
expiry and transactions can temporarily grow the WAL beyond the limit. The
underlying raw store remains an unwired primitive, not a bypass for a future
collector. LIVE-003 remains partially implemented and unverified.

### Metrics Settings And Maintenance Scheduling

Linux development container, branch `spike/docker-metrics-storage`, based on
`64580e4` with changes uncommitted during these checks. Application schema
version 4 adds an initially empty metrics-settings table; its absence of a row
means disabled and unconfigured. Settings enforce the approved preset scopes
and intervals, require an explicit storage budget, and reject stale updates.
Saving settings does not start collection or alter metrics history. Tests cover
version-3 migration, preservation of discovery data, default-off, reopen,
concurrent update rejection and validation.

An unwired maintenance loop immediately runs the managed store's maintenance,
reports every attempt, and retries on a caller-supplied interval until
cancellation. A SQLite integration test verifies idle one-hour expiry; a
deterministic test exercises a failed attempt, recovery and shutdown. It does
not start automatically and is not the Docker collector. The settings UI,
app lifecycle integration, freshness and gap reporting remain unimplemented.
`go test -race -count=1 -run
'TestMaintenance|TestScheduledMaintenance|TestSettings|TestConcurrentSettings|TestOpenDatabaseMigrates'
./internal/metrics ./internal/auth`, `PLAYWRIGHT_PORT=18334 make check QUIET=1`,
`make docs` and `make check-docs` passed.

### Read-Only Container Sampling

Linux development container, branch `spike/docker-metrics-storage`, based on
`c4bfd86` with changes uncommitted during these checks. A read-only Docker
inspection request validates full container identity and returns discrete
state, health and start time. A missing Docker config object yields unknown
health rather than an assumed absent health check. A single-owner sampler inspects before and after each
running stats request and discards its baseline on a failed or changed
observation. It does not infer zero for stopped containers. Rates require an
explicit continuity assertion from its caller as well as a matching nonzero
start time; matching start times alone cannot prove no intervening pause or
event-stream gap.

The focused race tests exercise healthy/unknown/no-health-check states,
malformed responses and IDs, stopped containers, failed requests, reset and
instance change. An integration test uses a mock read-only Unix Docker socket,
the real runtime client and the managed SQLite store to persist and retrieve
state and samples. It does not implement scope selection, event-stream
reconciliation, app startup, settings UI, collector freshness or user warnings.
No live Docker test or throughput measurement was performed.
`go test -race -count=1 ./internal/runtime ./internal/metrics`,
`PLAYWRIGHT_PORT=18334 make check QUIET=1`, `make docs` and `make check-docs`
passed.

### Durable Managed Write Guard

Linux development container, branch `spike/docker-metrics-storage`, based on
`c4d92e4` with changes uncommitted during these checks. Schema version 6 adds
a pending-write marker. The managed store records the batch kind and start
time before each write, and marks the pending write committed atomically with
its samples, events or states. A surviving marker pauses maintenance and writes
after reopening until explicitly acknowledged. Tests cover a prepared marker,
a committed marker, real deferred-constraint commit failures for all three
batch kinds, a committed event followed by failed marker cleanup, and the
version-five migration. These use close and reopen and injected SQLite failures,
not power-loss testing or a physical full filesystem.

The marker is not a batch payload or replay identity. It cannot alone recover
events, deduplicate a replay, or identify an interrupted batch after the marker
has already been cleared. The collector, event continuity and recovery policy
remain unimplemented. This adds extra SQLite transactions; throughput at the
target sampling rates has not been measured. Collection remains off.

`go test -race -count=1 ./internal/metrics ./internal/runtime`,
`PLAYWRIGHT_PORT=18334 make check QUIET=1`, `make docs` and `make check-docs`
passed.

### Metrics Preference Settings Page

Linux development container, branch `spike/docker-metrics-storage`, based on
`34f3dd8` with changes uncommitted during verification. The authenticated
Settings page saves preset or custom metrics preferences and an explicit byte
target, using revision checks to reject stale saves. It cannot turn collection
on and states that collection is unavailable. The page does not create
`metrics.db` or start Docker collection.

HTTP tests cover anonymous and forced-password-change gates, CSRF, forged enable
fields, stale saves, validation, preset and custom values, and database reopen.
Desktop and mobile browser coverage exercises the form without JavaScript,
keyboard submission, touch focus, persisted values and horizontal overflow.
The wizard, enable/disable control, running collector, pressure warning and
history remain unimplemented.

`go test -race -count=1 ./internal/web ./cmd/server`,
`PLAYWRIGHT_PORT=18334 make check QUIET=1`, `make docs` and `make check-docs`
passed. The first targeted browser attempt timed out while the web-server Go
build was still starting; subsequent targeted and full browser runs passed.

## Inventory Column Customizer

2026-11-22, Linux development container, branch `spike/docker-metrics-storage`,
based on `2480184` with the column customizer changes uncommitted during these
checks. The Projects view and the shared Containers list panel expose the same
browser-local column controls. The identifying column stays visible; without
JavaScript, all columns remain visible. This does not implement metrics or logs.

- `go test -race ./internal/web ./tests/ui-fixture`: passed.
- `PLAYWRIGHT_PORT=18334 npx playwright test tests/e2e/components.spec.js tests/e2e/home.spec.js --project=chromium --project=mobile-chromium`:
  passed 23 tests with one intentional bootstrap skip before the final test
  additions.
- `PLAYWRIGHT_PORT=18334 make check QUIET=1`: passed Go race tests, vet and
  build, Node, HTTP and desktop/mobile browser tests, asset verification and
  contract structure checks. Browser tests exercise the populated shared list
  fixture, real project rows, keyboard, simulated touch, reload, restore,
  blocked browser storage, htmx reinitialization and no-JavaScript behavior.
- `make docs`, `make check-docs` and `git diff --check`: passed.

Real container rows were not exercised against a Docker daemon for this UI
change; the populated shared list fixture covers the same table component.
At `193500f`, a review found that replacing the customizer's options inside
an htmx swap left event handlers referring to the removed controls. The fix
uses the current controls and preserves the in-page selection when browser
storage is unavailable. Focused Chromium and mobile Chromium tests cover the
partial swap; `PLAYWRIGHT_PORT=18334 make check QUIET=1` passed with the fix.

## Opt-In Metrics Collector

2026-11-23, Linux development container, branch `spike/docker-metrics-storage`,
based on `802b209` with implementation changes uncommitted during verification.
The authenticated Settings page now controls a persisted opt-in collector.
Disabled mode does not open `metrics.db` or access Docker. Enabled collection
uses the one-hour managed SQLite store, targets the selected interval, caps
concurrent per-container observations at eight, saves discrete states/samples,
and observes lifecycle/health events from a reconnecting Docker event stream.
Activated scope resolves Compose project names and matches Docker project
labels, including shared names; leaving scope retains history but drops rate
baselines. Rates remain unavailable unless event continuity and container
identity are stable. Identical event replay keys are deduplicated and their
identities expire atomically with the one-hour event records.

Pending write markers carry a committed bit atomically with batch records. On
reopen, the collector reconciles and clears a marker without replaying the
batch. The Settings page reports collector health and cumulative sample
evictions with timestamp bounds that are not claimed to represent a continuous
gap. Because default-off mode does not reopen the metrics store, a prior
eviction warning is not rediscovered after a restart until collection is
enabled.

Temporary SQLite and mock Unix Docker sockets cover opt-out/no database
creation, collector start/stop on settings changes, shared-name scope,
sample/state/event persistence, duplicate event replay, rate continuity,
eviction status and transactional recovery. Authenticated HTTP tests cover
session/CSRF gates, validation, stale settings and refusing opt-in without a
configured Docker socket. Browser tests cover profile-to-Custom transitions,
preset resets, storage-limit edits, keyboard/touch use and mobile overflow.

- `go test -race -count=1 ./internal/metrics ./internal/runtime ./internal/web ./cmd/server`:
  passed.
- `PLAYWRIGHT_PORT=18334 npx playwright test tests/e2e/home.spec.js --project=chromium --project=mobile-chromium`:
  passed 9 tests with one intentional mobile bootstrap skip.
- `PLAYWRIGHT_PORT=18334 make check QUIET=1`: passed Go race tests, vet, build,
  Node, HTTP and desktop/mobile browser tests, asset verification and contract
  structure checks.
- `make docs`, `make check-docs` and `git diff --check`: passed.

No live Docker daemon, throughput, physical disk-full, abrupt power-loss,
Windows/macOS or hosted CI verification was performed. The approved zero
inference from a known stopped state remains unimplemented pending metric and
time-boundary rules. The overview chart slice below does not add a per-container
gap ledger, dedicated Containers observability view, timeline event markers/list,
historical logs, preset sizing recommendations or TimescaleDB. SQLite deletion
does not impose a hard physical disk quota.

## Dashboard Charts And Shared Time Selection

2026-11-23, Linux development container. The authenticated overview displays
per-container CPU percentage, Docker raw memory usage, and network receive and
transmit rates from the active managed SQLite store. It selects the latest
recorded observation in each 30-second display bucket (at most 120 points per
container across the last hour), preserves missing buckets as gaps, and does not
combine values across containers or change retained samples. Dashboard project
content is a summary linking to the detailed Projects view.

The reusable SVG chart shows hover values, a keyboard-operable data table and
shared selected-time cursors. Clicking or using the arrow keys emits
`observability:timechange` with `detail.time` as Unix milliseconds; the overview
charts listen to the same event. This supports a future timeline consumer, but
does not implement a timeline or claim that clicking adjusts one that is not
present.

- Focused storage, collector, dashboard serialization, discovery and runtime
  handler tests passed.
- `PLAYWRIGHT_PORT=18334 make check QUIET=1`: passed Go race tests, vet, build,
  Node, HTTP, desktop/Firefox/WebKit/mobile browser tests, asset verification and
  contract structure checks.
- `make docs`, `make check-docs` and `git diff --check`: passed.

No live Docker-backed dashboard collection or platform-specific verification
was performed. Collection remains opt-in; disabled and unavailable states were
covered without opening the metrics database from dashboard reads.

## Aggregate Overview Dashboard Presentation

2026-11-23, Linux development container, branch
`feat/dashboard-aggregate-overview`. Overview now presents aggregate CPU,
Docker raw memory and combined receive/transmit throughput from existing opt-in
container samples. Per-container chart lines remain on Observability. An
aggregate bucket is shown only when every returned container series has a value
for that metric; otherwise it remains a gap. The UI labels these as
collected-container totals and explicitly says host-level resources are not
collected. Collection, retained samples and the one-hour range are unchanged.

- `go test ./internal/web`: passed aggregate sum/gap, degraded-history and
  per-container Observability regressions.
- `npm run test:e2e -- --grep='first login forces password setup before protected dashboard and works on mobile'`:
  passed in Chromium; Firefox, WebKit and mobile Chromium skip this
  bootstrap-only flow by design.
- `make check QUIET=1`: passed Go race tests, vet, build, Node and HTTP tests,
  the complete browser suite, asset verification and contract structure checks.
- `make docs && make check-docs`: passed public/opt-in Hugo variants and local
  link validation.
- Browser layout assertions cover 2560×1440 and narrower desktop widths from
  1440 through 620 pixels, checking for horizontal overflow and visible charts.

No host-level data source or live Docker collection was added or verified.
Aggregate totals are derived from independently recorded container samples and
are not simultaneous host measurements.

## Fixed Desktop Shell And Independent Scrolling

2026-11-23, Linux development container, branch
`feat/dashboard-aggregate-overview`, based on `3362254`. The desktop shell keeps
navigation and side panels in place while the main pane scrolls. Scrollable
sidebar contents and Settings navigation retain access at short viewport
heights; panel collapse and reopen controls remain available. At 900 CSS pixels
and below, the existing compact layout retains document scrolling.

- `PATH=/config/.local/bin:$PATH make check QUIET=1`: passed Go race tests,
  vet, build, Node, HTTP, browser, asset and contract checks.
- `PATH=/config/.local/bin:$PATH make docs`, `make check-docs`, and
  `make check-security`: passed documentation builds/link checks and npm/Go
  vulnerability scans.
- The authenticated Chromium flow tests independent pane scrolling, keyboard
  and wheel input, Settings navigation and collapse/reopen. The full browser
  suite includes compact-layout touch interactions; its duplicate authenticated
  bootstrap flow is intentionally skipped in other browser projects.

The requested right-side project/container details panel is a future direction;
it and Compose actions were not implemented or verified in this slice. Native
mobile browsers and the development-image rebuild were not tested.

## Metrics Settings And Large Chart Usability

2026-11-23, Linux development container, branch `feat/settings-metrics-ui`,
based on `6f6f49e` with changes uncommitted during verification. The Settings
page now separates category navigation from the selected content, presents
Low/Medium/High/Custom as accessible profile choices, and only exposes custom
scope and interval controls for Custom. Storage targets accept B, KB, MB and
GB, convert decimal units exactly to whole bytes, and retain legacy byte-only
form submissions. Initial setup defaults to MB, with the unit selector
embedded at the trailing edge of the numeric input. If JavaScript is
unavailable, the server still changes the profile to Custom when the saved
storage target changes; CSS reveals Custom controls when Custom is selected.

Dashboard chart series controls are collapsed by default and bounded when
opened. Every line remains available and can be individually hidden; chart
geometry remains fixed, hover values include only visible lines, and touch
selection can show a tooltip that is dismissed by tapping elsewhere.

- `go test ./internal/web -run 'TestMetricsSettingsAuthenticatedConfiguration|TestMetricsStorageLimitUnits|TestFormatStorageLimitRoundTrips' -count=1`:
  passed.
- `npx playwright test --project=chromium --project=mobile-chromium tests/e2e/components.spec.js tests/e2e/home.spec.js --grep "renders chart series|keeps large chart legends|first login forces password setup"`:
  passed desktop and mobile chart cases and the desktop settings flow; the
  bootstrap test intentionally skips its duplicate mobile run.
- `make check QUIET=1`: passed Go race tests, vet, build, Node, HTTP, complete
  desktop/Firefox/WebKit/mobile browser tests, asset verification and contract
  checks.
- `make docs && make check-docs`: passed.
- `make check-security`: passed npm audit and govulncheck with no findings.

The 40-series case uses the component fixture; it is not evidence from a live
Docker workload. The storage-write issue reported earlier had resolved before
this change and was not reproduced, so no root cause is claimed. Live Docker,
physical disk-full behavior and Windows/macOS remain unverified.

## Authenticated One-Hour Observability Timeline

2026-11-23, Linux development container, branch `feat/observability-timeline`,
based on `6ee8015` with implementation changes uncommitted during verification.
The authenticated Containers observability view uses the same last-hour range
as the charts, presents observed lifecycle events and synchronizes the slider,
markers, event list and chart cursors. The event query is bounded; the UI
displays the newest 200 events and identifies when older events were omitted.
The route reads stored history without requesting a live Docker snapshot, and
the UI does not claim that Docker event history is complete.

- `go test ./internal/metrics ./internal/web`: passed.
- `npm run test:e2e -- --grep='timeline markers and keyboard selection|authenticated observability route'`:
  passed the timeline interaction in Chromium, Firefox, WebKit and mobile
  Chromium.
- `npm run test:e2e -- --grep='first login forces password setup before protected dashboard and works on mobile'`:
  passed the authenticated route flow in Chromium; the other three projects
  were intentionally skipped by the test's single-bootstrap-account guard.
- `make check QUIET=1`: passed Go race tests, vet, build, Node, HTTP, complete
  desktop/Firefox/WebKit/mobile browser tests, asset verification and contract
  structure checks.
- `make docs && make check-docs` and `make check-security`: passed, including
  npm audit and govulncheck with no findings.

No live Docker daemon, event-replay completeness, physical disk-full,
platform-specific or historical-log behavior was verified. The event display
limit does not establish a retention policy; the broader LIVE-003 contract
remains partially implemented and unverified.

PR review follow-up keeps event-row selection inside the shared timeline
boundary and preserves exact millisecond timestamps from chart/event selections
while the range slider continues using one-second keyboard steps. The selected
event row and marker expose their current state, and fractional milliseconds
remain visible in the selected-time label. Browser regressions exercise the
rendered authenticated page layout and non-second-aligned chart/event times.
The focused timeline tests passed in Chromium, Firefox, WebKit and mobile
Chromium; the authenticated rendered-page interaction passed in Chromium, with
the other projects intentionally skipped by the single-bootstrap-account guard.

## Automatic Documentation Publishing

2026-11-23, Linux development container, branch `feat/settings-metrics-ui`,
based on `5810f98` with changes uncommitted during verification. The Pages
workflow now listens for completed CI runs and proceeds automatically only
when the run succeeded for a same-repository push to the default branch. The
source job checks that its SHA is still the branch head and that the commit
changes Hugo documentation (or contracts when contract publication is enabled)
before the build/deploy jobs run. `PUBLISH_DOCS=true` remains required; manual
publication remains available with its explicit confirmation.

- `npm run test:unit`: passed, including a workflow-policy regression.
- `make check-workflows`: passed YAML/actionlint and workflow policy checks.
- `gh variable list`: confirmed `PUBLISH_DOCS=true`.
- `make docs && make check-docs`: passed.

The GitHub Actions workflow itself has not yet run on the updated default
branch. A successful CI-triggered Pages deployment therefore remains to be
confirmed after merge.

## Switchable Overview Chart

2026-11-23, Linux development container, branch
`feat/dashboard-aggregate-overview`, based on `79df7ef` with these changes
uncommitted during verification. Overview displays one chart at a time with
CPU, memory and network selectors; network retains receive/transmit together.
Native radio controls support keyboard, pointer and touch selection, including
display switching without JavaScript. Collection, aggregation, last-hour range
and selected-time synchronization are unchanged; Observability retains its
per-container views.

- Focused authenticated and synthetic dashboard browser tests passed.
- `make check QUIET=1`: Go vet/race tests/build, Node and HTTP tests passed;
  browser validation initially failed two existing Firefox fixture-navigation
  hooks. New switcher cases passed in all four browser projects.
- Both Firefox failures passed a targeted rerun; subsequent
  `make test-e2e QUIET=1` passed the complete browser suite.
- `make check-assets check-contracts QUIET=1`: passed.
- `make docs && make check-docs`: passed; updated documentation also passed
  `make check-docs` and `git diff --check`.
- Fresh 2560x1440 light/dark screenshots were generated from current-hour,
  explicitly labeled synthetic samples and inspected locally.

No live Docker workload, host telemetry, native mobile device, container build
or new security scan was exercised for this presentation-only slice. Existing
unavailable-resource placeholders and raw chart-number formatting remain;
this does not claim complete UniFi visual alignment.

## Single-Container Observability Workspace

2026-11-23, Linux development container, branch
`feat/dashboard-aggregate-overview`, based on `44b9336` with implementation
changes uncommitted during checks. The owner requested the actual UniFi
Observability layout, not nearby dashboard/topology screens: separate filters
and a slimmer filtered-name list, a vertical timeline, stacked charts and
records underneath. The supplied recording was decoded locally; the latest
1434x768 screenshot represents part of an unscaled 1080p desktop occupied by
Chrome. Browser captures include a 1256x668 application-content viewport and
2560x1440 light/dark views; these are layout evidence, not pixel-identical
reproduction or owner acceptance of final appearance.

The view defaults to the first filtered container. Names and filter values use
one authenticated, on-demand read-only Docker snapshot; retained event/state
and metric identities remain available with ID-based labels if absent from
the snapshot. Queries do not enable collection. CPU, raw memory and network
charts show only the selected container; receive/transmit share the network
card. Event selection is scoped before the newest-200 limit, so unrelated busy
containers cannot displace the selected container's events. Unknown or
filtered-out explicit selections return 404 instead of an all-container view.

- `go test ./internal/web ./internal/metrics`: passed. Tests exercise isolated
  events, state/event-only identities, range expiry, default and filtered
  selection, exact network values and original observation timestamps,
  filter-preserving links, and authenticated
  mock-Docker snapshot requests with escaped names.
- Focused browser checks passed Chromium, Firefox, WebKit and mobile Chromium.
  An initial WebKit failure exposed reversed native Home/End behavior for a
  vertical RTL slider; explicit vertical keyboard handling corrected it.
  Screenshot inspection exposed filter-content spill on compact screens and
  legend-popup overflow; bounded internal scrolling and popup sizing corrected
  both. An old horizontal touch coordinate was updated for the vertical control.
- `make check QUIET=1`: passed Go vet/race tests/build, Node and HTTP tests,
  supported desktop/mobile browser projects, asset and contract checks.
- `make docs check-docs check-security QUIET=1`: passed Hugo variants/local
  links, npm audit and Go vulnerability analysis with no findings.

Browser regressions cover separate sidebar ordering/widths, single-container
isolation, filter application and empty results, vertical pointer/touch and
keyboard selection, exact event/chart synchronization, native no-JavaScript
navigation and record tabs, and compact overflow including open chart controls.
The reduced-content viewport must show the third chart and at least 90% of the
first event row; mere existence of a bottom-section placeholder is insufficient.

Container-log collection, retention/access policy, live-Docker history,
native-platform behavior and container checks were not exercised or added.
The log tab explicitly reports unavailability rather than presenting lifecycle
events as application logs. Mobile feature scope remains undecided after the
owner questioned desktop parity: existing access is preserved with bounded
reflow, not certified as a final phone experience. No workflow changes or
workflow checks are part of this slice.

## Docker Log API And SQLite Foundation

2026-11-23, Linux development container, branch
`feat/dashboard-aggregate-overview`, starting at `e5b8282` with the foundation
uncommitted during checks. The owner approved beginning Docker API log
collection with original messages plus metadata, local one-hour SQLite history
and optional longer-history infrastructure later. This slice implements the
API/storage foundation only; production collector, settings and log views are
not wired while consent and shared pressure/replay policy remain unresolved.
Commands below used `/config/.local/bin` prepended to `PATH` for the persistent
Make/GCC tools.

- `go test -race ./internal/runtime ./internal/metrics`: passed. An initial
  upgrade regression caught the version-8 migration nested inside the version-6
  path: a genuine version-7 database did not acquire the log table. The migration
  was corrected and rechecked against fresh and legacy databases, including a
  surviving pending event-write marker.
- `make check QUIET=1`: passed Go vet, all race tests/build, Node/HTTP tests,
  Chromium/Firefox/WebKit/mobile Chromium, assets and contract structure.
  These are existing UI regression checks, not verification of a new log UI.
- `make docs check-docs check-security QUIET=1`: passed default/opt-in Hugo
  variants and local links, npm audit and Go vulnerability analysis; no findings.
- Final finite/follow input guards were validated with
  `go test -race ./internal/runtime ./internal/metrics -run 'Test(ReadContainerLog|DockerLogAPI)'`:
  passed. The caller owns live-follow backfill selection; elapsed time between
  calculating a full-hour start and opening the reader must not spuriously
  reject that start. Finite reads have an explicit end and following reads are
  open-ended, with EOF reporting unavailable continuity.

Regressions preserve individual stdout/stderr frame messages under fragmented
HTTP reads, including multiline text and consecutive non-newline-terminated
records. Protocol review against Moby `v28.5.1` corrected initial newline-based
frame concatenation: Docker timestamps each frame, including partial lines.
TTY output is a merged line-oriented stream, with explicit limitations on
reconstructing individual partial-record boundaries and source stream identity.
Tests cover exact nanosecond filtering despite second-granular request bounds,
64 KiB message truncation followed by an intact next record, malformed/oversized
frames, unavailable sources, consumer errors and idle-follow cancellation.
Source-error messages do not reproduce application output.

SQLite regressions preserve original message bytes, including whitespace, CRLF,
NUL and non-UTF-8 bytes, timestamp/stream/truncation metadata, and legitimate
identical messages across reopening. Queries filter one container before
newest-first limiting, support explicit aggregate reads and signal omitted
records. Results are bounded to 1,000 records and 1 MiB of message bytes; an
exact-byte-budget test verifies the threshold, not just record count.
Batch validation/SQL failure rolls back all writes. Log-only identities join
the existing history inventory without fabricated names or associations.
An actual runtime-client-to-SQLite test uses the existing temporary mock Docker
Unix socket, then runs the real managed maintenance owner: a record at exactly
one hour survives, and at one hour plus one nanosecond it expires. A failure on
log expiry rolls back sample/event/state/log deletion and event replay expiry.

No real Docker socket or workload, live logging-driver/cache/rotation/recovery
behavior, native Windows/macOS, physical disk-full or secure-erasure behavior
was exercised. Logical expiry does not guarantee forensic removal of bytes from
SQLite pages or media, and the existing byte target is not a hard filesystem
quota. Production capture, durable managed log writes, reconnect deduplication,
capture-disabled lifecycle/access behavior, log tabs/aggregation, TimescaleDB
and dedicated log infrastructure remain pending. No workflows, container image
or dependency manifests changed; workflow/container checks were not run.

## Observability PR Review Corrections

2026-11-23, Linux development container, PR #23, based on `2ef2b29` with
corrections uncommitted during validation. Three Copilot review findings were
confirmed and corrected:

- Selected-container chart reads pass the ID through the collector and managed
  store, restricting SQL rows before window ranking and bucket allocation.
  Overview retains the all-container query. Regressions check query routing,
  exact selected readings/gaps, missing and invalid IDs, and isolation from an
  unreadable sample belonging to another container.
- The bounded compact name sidebar retains internal scrolling despite the
  general compact-shell overflow rule. Browser regressions add a long list,
  check containment at 900/620/390 CSS pixels and focus-scroll to the last link.
- An unavailable Docker snapshot displays its unavailable message rather than
  asserting an empty snapshot. Authenticated HTTP regressions distinguish no
  configured socket, failed snapshot and successful empty inventory.

`go test -race ./internal/metrics ./internal/web` and the focused compact-sidebar
browser test passed. The latter passed Chromium, Firefox, WebKit and mobile
Chromium after correcting the test's focus reset between viewport cases.
`make check docs check-docs QUIET=1` passed Go vet/race tests/build,
Node/HTTP/browser suites, assets/contracts and public/opt-in documentation
builds/local links. Commands used `/config/.local/bin` prepended to `PATH`.
Security checks passed earlier on the same PR before these corrections; no
dependency, workflow or container surface changed. No new live-Docker,
native-device or physical-pressure verification is claimed.

## Observability Presentation Alignment

**2026-11-24; implementation authorized for approved LIVE-003 presentation,
not unresolved collection policy.** Started from clean `9065078` on
`feat/container-log-collection`. This is an independently completed subset of
the requested logging/Settings/Observability slice, not completed production
logging or full Settings migration.

Three visual passes used the private Observability timeline, selection and
event-marker references without copying their assets into the application:

1. Replaced the detached multiline time readout and solid blue range track
   with a selection-following clock badge, neutral slim track, minor ticks and
   visible event focus/hover ordering.
2. Clamped the badge inside both window edges, preserved the full date/time
   zone/fractional seconds in caption/accessibility text, added a shortcut to
   the fixed window end, and reduced desktop chart height so both fixture event
   rows remain at least 90% visible at 1256 x 668.
3. Reviewed selected-event alignment, light/dark contrast and compact access.
   Tests require the middle-selection badge center within 8 pixels of the rail
   midpoint and text/background contrast of at least 4.5:1. Screenshots include
   the reference viewport, 2560 x 1440, selected-event states and compact views.

Settings identifies Containers > Observability and contains the existing
stats preferences in one card. Go owns the preset table used by Save and HTML;
local JS reads the rendered mapping rather than duplicating cadence/scope
values. Presets show named scopes and make the interval read-only. Custom
unlocks that same interval control and discards no sibling values. Selecting a
new preset replaces previous custom stats values while leaving storage intact.
Changing storage marks Custom only after applying the chosen preset, including
without JavaScript; the authenticated regression checks exact stored scope,
interval, budget, revision and disabled state. Without JavaScript, presets
remain readable and users save a preset before Custom to edit its values.

Executed:

- `go test -race ./internal/web -count=1` passed.
- Targeted timeline and Settings workflows exercised Chromium, Firefox,
  WebKit and mobile Chromium, plus keyboard, touch, no-JavaScript navigation,
  selection isolation, compact overflow and stale/authenticated Settings Save.
- `make check QUIET=1` passed Go vet/race tests/build, Node unit and HTTP tests,
  the complete browser suite, asset verification and contract structure.
  Commands used `/config/.local/bin` prepended to `PATH`.
- `make docs check-docs check-contracts check-security QUIET=1` passed public
  and opt-in documentation builds/local links, contract structure and security
  checks; dependency vulnerability checks reported no vulnerabilities.

During iteration, fixed a missing import in the preview fixture and used
outcome-based interval editability assertions after a Firefox property-handle
assertion crashed on the complete fixture. Real edits and the final full
browser suite passed. An earlier unrelated Firefox legend timeout also passed
in isolation and in the final full suite. No timeout increase, retries or
browser exclusions were introduced.

The existing enable checkbox, disabled-preference editing, one-hour history,
pressure handling, collection lifecycle and log-unavailable view remain.
Production logs, three independent sources/overall presets, state/event
mappings, child seeds, Custom log delivery/flush, shared pressure,
replay/reconciliation and Off/history effects are still gated. No synthetic
health/unavailable spans are inferred from missing metric samples. No live
Docker, native-device, physical-pressure, container or hosted-CI verification
is claimed for this presentation-only subset; workflow/dependency/container
surfaces were unchanged.

## Separate Observability Budget Sizing Evidence

**2026-11-24:** the owner selected separate metric-sample and log budgets, but
did not choose default amounts. Ran the existing opt-in measurement:

```sh
PATH="/config/.local/bin:$PATH" CMP_METRICS_SQLITE_CAPACITY_TEST=1 \
  go test ./internal/metrics -run '^TestSyntheticHourSQLiteCapacity$' -count=1 -v
```

All four cases passed and reopened/checked all samples. Each represents one
synthetic hour at one sample per second per container, inserted in minute
batches. Rounded decimal MB:

| Containers | Samples | DB + WAL + SHM at ingestion end | DB after close |
| --- | --- | --- | --- |
| 1 | 3,600 | 3.41 MB | 0.98 MB |
| 5 | 18,000 | 7.59 MB | 4.57 MB |
| 25 | 90,000 | 26.66 MB | 22.84 MB |
| 50 | 180,000 | 49.73 MB | 45.33 MB |

These are sample-only storage observations, not peak file usage, per-source
quota accounting, live throughput or a production one-hour guarantee.
State/event/log records are absent; log-driver volume, original message sizes,
index overhead, WAL activity and source accounting still need consideration.
The measurement does not approve any default or preset amount and does not
change existing collection or pressure behavior.

## Three-Database Direction

**2026-11-24:** the owner selected `app.db`, `metrics.db` and `logs.db`,
amending the earlier same-history-file direction. This is a decision record,
not executed migration: existing application state/settings remain in `app.db`,
and the current log API/SQLite foundation still stores logs in `metrics.db`.
The intended `logs.db` split, its defaults/accounting/maintenance, cross-store
expiry/recovery and migration remain unimplemented and unverified.

The owner subsequently chose independent initial storage targets of 128 MB
for metrics history and 256 MB for logs, in decimal units, with all sources Off
on new installs and existing configured amounts preserved. This is an approved
amount decision, not executed defaults/migration enforcement or a capacity
guarantee. Named storage-preset mappings, file accounting and pressure behavior
remain unsettled.

The owner then selected source-local rolling eviction: oldest eligible samples
or logs may be removed in bounded batches within their own database, with
separate shortened-history warnings and existing file/reusable-page/pause/retry
safeguards. No cross-store eviction, borrowing or early state/event pressure
eviction is selected. This is not executed pressure verification; the
foundation still lacks managed production log writes and a dedicated log DB.

The owner selected hiding retained source history while Off without erasing
it. This matches the existing disabled-stats presentation, but independent
state/log control enforcement, dormant cleanup and in-flight buffer handling
remain unimplemented/unverified. Normal age eligibility and state-baseline
exceptions are not changed by recording the visibility decision.

## Dedicated Managed Log Storage Core

**2026-11-24:** implemented the approved storage subset, not production
collection or complete Settings migration. `OpenManagedLogs` owns a separate
log-only `logs.db` schema (version 1) and reuses the existing connection,
exclusive-lock, file/page accounting, maintenance and transactional write
reconciliation implementation. Metrics schema 8 and legacy log rows remain
unchanged; opening the new store neither copies nor deletes legacy history.

New regressions verify:

- The two history databases can be owned simultaneously without cross-writes.
  Log pressure leaves samples, events, states and metric availability intact.
- Original CRLF/NUL/non-UTF8 bytes, stream, timestamps, truncation and legitimate
  duplicates survive managed writes and reopening.
- Log insert rollback leaves no partial records; committed cleanup failures
  retain the transactional marker. Both prepared and committed interrupted
  writes reconcile after reopening without automatic replay.
- Pressure removes one bounded oldest-first log batch and reports only log
  eviction counts/time bounds. No-progress retries and reopening preserve the
  guard; increasing the target can recover. Ordinary expiry is separate from
  shortened-history reporting, with exact one-hour and one-nanosecond-over
  checks.
- A foreign versioned database is rejected. POSIX log-file permissions are
  private; Windows ACL enforcement is not inferred from a POSIX mode check.
- The simulated read-only Docker logs API round trip now uses managed
  `logs.db`, with original messages and exact age-boundary expiry.

Focused managed-log tests and `go test -race ./internal/metrics ./internal/web
-count=1` passed during iteration. An initial full parallel-package run hit the
existing collector activation timeout (active/connected but only two stats
reads before its five-second deadline); the exact test passed in isolation.
No timeout increase or retry configuration was added.
`GOFLAGS="-p=1" make check QUIET=1` then passed Go vet/race tests/build,
Node/HTTP/browser suites, assets and contract structure with serial Go packages
on the shared host. This is local Linux/browser evidence, not hosted or other
native-platform CI.

Production transport/UI integration, cross-store migration, advanced Custom
delivery, in-flight stop/flush and cleanup/replay policies are not verified by
these storage checks.

## Independent Observability Sources And Production Capture

**2026-11-24:** implemented the approved LIVE-003 source/settings and capture
subset on `feat/container-log-collection`. New installations keep all sources
Off. Application schema 6 preserves legacy stats settings, target and state
enablement without enabling logs. A single transaction saves overall/source
revisions and retained Off/Custom preferences; configuration reads use one
consistent SQLite snapshot. Explicit Custom does not revert merely because its
values match a preset.

The source cards expose stats presets/current readonly values, independent
state/event scopes including stopped-container context, and log Low/Medium
periodic backlog versus High live-follow. Separate exact decimal storage targets
are not replaced by collection presets. Log Custom edits scope while preserving
an explicitly established preset delivery; advanced transport/save controls
remain unavailable. Off hides history without erasing preferences; overall
Off-to-Custom restores the preceding source selections. No-JavaScript users
save a selection before editing its values, as explained in the page.

Production capture uses the dedicated managed log store. Fake Docker streams
exercise a quiet live message becoming readable before stream closure, bounded
periodic capture, original bytes and legitimate duplicates, stopped backlog,
source isolation, cancellation and retention. Review corrections avoid replaying
acknowledged committed batches, advancing reconnect cursors to wall-clock time,
blocking all readable targets behind one unreadable container, or reporting
healthy collection while a follower/storage failure remains.

State capture persists sparse lifecycle/health changes, retains one
pre-window baseline and projects explicitly recorded unavailable-observation
intervals. Shared outages are recorded once, with target-specific inspection
gaps separate. Grey unavailable spans override striped unhealthy spans; truncated
state results suppress unsafe interval inference. Reconnect labels describe
the new observation, not an invented transition timestamp. Lifecycle tests cover
pause/unpause and newly observed containers as well as running/exited states.

Focused combined runtime/auth/metrics/web race suites and Chromium preview tests
passed during iteration. Settings browser regressions cover readonly preset
values, current-value Custom, source siblings, overall Off/Custom restoration,
storage edits, no-JavaScript fallback, and compact containment. The authenticated
browser flow also verifies saving Off preferences, explicit enablement requiring
a Docker socket, and touch access. The first complete browser run found stale
stats-only labels in that authenticated flow; these expectations were updated
to the independent-source UI and the exact test then passed.

The subsequent complete `GOFLAGS="-p=1" make check QUIET=1` passed Go vet,
all Go race suites, build, Node/HTTP tests, the four-project browser suite,
asset verification and contract structure. `make docs check-docs check-security
QUIET=1` passed documentation variants/links and dependency checks. No workflow
files or dependency manifests changed; container publication and native
Windows/macOS execution await hosted CI.

Limits remain: capture is not an exactly-once log archive; Docker reconnection
can replay output and cannot establish complete continuity. Advanced Custom
transport/save cadence, destructive legacy-log migration, explicit clear-history
controls, identity/baseline cleanup lifetime and manager lifecycle actions are
not implemented or approved by these checks. Private visual references and
synthetic screenshots are not Docker/native-platform verification.

### Production-CSP And State-Capture PR Corrections

PR #24's Copilot review identified eight concrete issues. The timeline
correction uses data coordinates with self-hosted initialization, not CSP-blocked
inline styles, and positions spans from the bottom to match the vertical axis.
The browser fixture now sends the production CSP; geometry assertions exercise
both span kinds and fragment initialization. All 20 preview checks passed across
Chromium, Firefox, WebKit and mobile Chromium. Final light/dark captures also
confirmed that an opaque grey overlay fully masks unhealthy striping.

State-capture corrections admit new-container events by configured scope rather
than a stale stats snapshot, reconcile event-driven lifecycle observations, and
refresh activated-project scope while the stream stays connected. Shared
outages close only after successful snapshot reconciliation, with target-specific
unavailability preserved until each persisted observation; all-failed inspection
is not treated as an empty successful scope. Watcher/settings/storage health are
separate, so successful maintenance cannot disguise a failed capture operation.
The Stats Off status reset preserves an independently active state connection.
Focused deterministic regressions and combined auth/metrics/web race suites
passed. The initial hosted CI and a later timeline-fix revision passed Linux,
Windows, both macOS jobs, browser, docs/contracts, container and security checks;
final state-fix hosted checks remain required before merge.

## Observability Reliability And Fixed-Cursor Follow-Up

Date: 2026-11-24. Branch: `fix/observability-reliability-timeline`, based on
main `a8e9ad0`. Scope: the owner's reported SQLite 6410 error, blocked history
pages, duplicate unchanged state observations and reference-aligned timeline;
LIVE-003 retention, source enablement and independent databases are unchanged.

### Storage And Sparse-State Evidence

- SQLite 6410 is `SQLITE_IOERR_GETTEMPPATH`. The previous chart window query
  reproduced this exact error with 43,200 samples in an unprivileged chroot
  containing writable `/data` but no temporary directory. The replacement
  index-ordered stream passed the same fixture, checking the newest reading in
  every one of 120 buckets for each of 12 containers. This is a scratch-like
  filesystem reproduction, not evidence from the owner's actual Docker host.
  No writable-root workaround, temp-store policy or schema change was added.
- Chart iteration is linear in matching samples, with output-bounded
  container/bucket memory and sorted container IDs. Selected-container filtering,
  missing buckets and unsigned memory readings retain existing behavior.
- Sampling and event/scope reconciliation now compare against one state cache
  under the existing persistence mutex. The focused shared-writer regression
  verifies two actual observations survive four unchanged subsequent cycles
  and that a delayed sample cannot rewind a newer state. Local and shared gaps
  still require a newer reconnect observation. Existing retained duplicates
  are not retroactively erased.
- A follow-up focused race regression also verifies that a confirmed committed
  state write advances the shared cache even if subsequent maintenance fails.
  The maintenance error remains visible; after explicit pending-write
  reconciliation, unchanged inspection/sampling does not repeat that committed
  observation. Both state writers retain this acknowledgement boundary.
- Focused metrics/web race checks passed for shared sparse history, state-only
  lifecycle capture and unavailable-history navigation. The lifecycle fixture
  uses inspection acknowledgements rather than a five-second polling race.
- The initial full `make check QUIET=1` passed vet and all other Go packages,
  but stopped at `TestCollectorRunOptInPersistsEventsAndStopsOnDisable`'s
  existing five-second activation deadline. An isolated run also failed.
  Replacing both collector owners with unchanged main sources through a Go
  overlay reproduced the same deadline failure before first-cycle completion.
  This is a local baseline limitation, not a passing full-suite result.

The precise cause of the owner's intermittent Observability hang and every
deployed duplicate record has not been traced on their host. Query reproduction
and shared-cache regressions establish narrower fixes; they do not prove every
deployment issue resolved or authorize destructive database cleanup.

### Timeline And Page Evidence

The blue cursor now stays fixed within the rail while ticks, state spans and
markers move beneath it. Zoom-dependent nonoverlapping count badges split a
six-record cluster into two groups of three. Maximum zoom explains how to use
the records list for coincident events. Gap hover/focus describes unavailable
observation with local date/time bounds, and Escape dismisses it without
requiring keyboard focus inside the timeline. No live refresh was added.

Generated light/dark panels and a full dark hover capture were opened and
compared with the private references after multiple visual passes. Corrections
included panel/axis geometry, the horizontal zoom capsule, dark panel background,
opaque grey hatching over unhealthy striping, a genuinely round return button
and readable selected-time contrast. The one-hour label, honest snapshot
"Latest" wording and darker accessible blue intentionally differ from references.
No numerical visual-similarity percentage was measured.

Focused Chromium, Firefox, WebKit and mobile Chromium checks exercised scrolling,
dragging, fixed positioning, clustering, coincident events at maximum zoom,
keyboard/fractional-time synchronization, production CSP, fragment initialization
and no-JavaScript navigation. The four-project run passed 15/16; its remaining
mobile assertion incorrectly compared screen coordinates across automatic page
scrolling. After switching to rail-relative coordinates, that complete mobile
case passed. The older standalone component fixture was also updated to the
current timeline contract. Firefox needed a 90-second test budget on this host.

History reads share a five-second context budget after Docker snapshot loading.
Snapshot identities and an explicit alert survive unavailable history/settings;
the focused web race regression passed. The subsequent full Go attempt again
hit the baseline activation deadline, then exhausted the metrics package's
ten-minute suite budget while executing SQLite filesystem synchronization.
Other Go packages passed. This remains failed local full-suite evidence.
Node/HTTP tests, docs variants/links and dependency checks passed separately;
final hosted checks remain required.

### Structured Troubleshooting Diagnostics

The owner's follow-up requested useful Debug output and uniform manager log
formatting. Startup/database timings, source configuration/session boundaries,
metrics-cycle counts/timings, bounded live-log status and workspace/history/HTTP
route timings now use the existing application logger. Info remains quiet.
Routes are logged by their matched pattern, not query strings or request data.
Live log ingestion itself does not emit per-message diagnostics, avoiding a
self-capture feedback loop.

The differently formatted obsolete-`version` warning was traced to compose-go's
logrus logger, not an external Docker CLI process. A startup bridge preserves
severity/message/fields through the application's JSON handler. Standard-library
logs and HTTP server errors use the same handler. SDK debug/trace dumps stay
disabled even when application Debug is selected. The existing pinned logrus
dependency is now direct; no dependency version changed.

Race tests passed using an actual Compose file that triggers the obsolete
attribute warning, checking single-line JSON, preserved severity/fields,
newline/quote escaping, standard logging and repeated configuration without
duplicate hooks. The request regression verifies useful matched-route timing,
excludes query/body/cookie/authorization sentinels, and remains silent at Info.
Targeted metrics/web/logging race checks passed across sampling, state-only
capture, sparse/committed state history and independent log health. The live-log
integration case initially missed its short deadline in a combined run; isolated
unchanged-main and current-source runs both passed. Vet/build, Node unit tests,
asset verification, contract structure, docs variants/links and dependency
checks passed. The previously documented full local gate failures remain
qualifications, not converted to successes by these focused checks.

The complete subsequent four-project browser run passed 84 cases with three
intentional bootstrap skips; the remaining authenticated flow still attempted
to tap the old native timeline slider. Its touch caller now selects through the
visible viewport, and its no-JavaScript assertion checks the disabled control.
The entire authenticated desktop/touch flow then passed at the default
30-second test timeout. This was an obsolete test interaction, not a reason to
make the hidden keyboard control pointer-interactive.

Copilot review identified a reconnect interleaving: a sampling observation
captured before a shared gap could be discarded and still allow the cycle to
close that gap. A deterministic regression reproduced the closed gap with no
fresh reconnect observation, including a newer state from the other writer.
Gap-related rejection now reports incomplete reconciliation before stale-cache
filtering. Shared-gap opening uses the same persistence lock as reconciliation,
so a disconnect cannot slip between observation validation and gap closure.
Focused race checks cover the rejected cycle and a later genuinely observed
recovery, shared sparse writers, commit acknowledgement and snapshot recovery.

The review also corrected selected-time badge hit testing and dark-theme filled
control contrast. Four browser projects passed the actual badge hover and
measured foreground/background contrast checks (4.5:1 for the hovered count,
3:1 for the return icon), along with scrolling, grouping and gap tooltips.
The first added tooltip assertion incorrectly assumed a four-digit year; the
corrected check verifies the title matches the full accessible timestamp.
New generated screenshots preserve both themes and the disconnection hover.
Hosted CI passed all gates at `aaf57a3`, before these review follow-ups; final
revision results remain a separate delivery gate.

All hosted Go platform checks passed at `1911f90`; WebKit found a pointer-test
geometry issue. The downloaded trace showed the now-hoverable selected-time
label covering the default center of the event button at maximum zoom. The
event-count badge itself remains visible beside the label, so both count-hover
checks now target that visible badge instead of an occluded part of its parent.
No forced pointer action, larger timeout or pointer-inaccessible timestamp was
used to bypass the failure. Copilot's follow-up on `1911f90` reported no open
findings; deployment-specific uncertainty and local gate failures remain noted.
The corrected scenario then passed in all four local browser projects with the
previously disclosed 90-second shared-host budget; Firefox took 51.8 seconds and
WebKit 32.0 seconds. The repository's default CI timeout remains unchanged.

## Resource Details Drawer (LIVE-004)

**2026-11-24, `feat/resource-details-drawer`, based on `969437b`:** the owner
authorized the reusable base and relevant read-only stack/container information,
then explicitly removed stack-row expansion in favor of the shared container-style
table. No new lifecycle actions, editable settings or tags/groups are implemented.
The owner's unrelated workspace edit is preserved and excluded.

The shared Go model/escaped partial displays Overview and read-only Configuration.
Selection matches only a registered stack path or an exact current Docker ID,
independently of list filters; stale/unknown selections fail explicitly.
Container image, status, creation and ports come from the existing bounded
read-only list response, not additional inspect calls or arbitrary labels/env.
HTMX fragment reads resolve only the selected registered stack, not every stack's
Compose inputs again. The existing Activate form retains its permission-only
backend/CSRF/eligibility behavior, including the previous-root disabled state.

Desktop details overlay a 400px right panel without changing main-content bounds.
On narrow screens the native dialog is full-width and modal. Tests exercise
keyboard tabs, focus return, Escape/close, pointer/touch entry, long-name/port
overflow, independent scrolling, ordinary no-JS links, CSP, stale request replacement,
explicit request failures and closing an in-flight request without late reopening.
The first close implementation used a plain event where htmx expects event
details; the cancellation regression caught it and the CustomEvent correction
passes. The full gate also caught the separately owned UI-fixture row shape;
its optional details href now matches the production list model.

Executed on Linux:

- `CGO_ENABLED=1 go test -race ./internal/web ./internal/runtime -count=1`
  passed after updating the affected discovery/activation assertions.
- All four new drawer cases passed in Chromium, WebKit and mobile Chromium at
  the normal timeout. All four passed in Firefox with local
  `--workers=1 --timeout=90000`; earlier Firefox cold page setup/navigation
  exceeded the repository's unchanged 30-second default.
- The real authenticated `first login` browser flow passed with its existing
  no-JS phase plus desktop and touch contexts (11.7 seconds). An earlier run
  correctly failed because the updated row locator still matched a full folder
  path rather than its display-only basename; selection now uses the actual name.
- `make docs` and `make check-security` passed; audit and govulncheck reported
  no vulnerabilities.

Synthetic previews use the actual templates/assets and production CSP, clearly
labeled as synthetic. Successive captures were opened and compared with the
private references: narrower overlay, segmented tabs, card separation and a
bounded long-name header were refined. No numerical similarity claim is made.
The screenshots do not prove live Docker host behavior or approve future actions.
Final capture inspection also found the existing table hover rule overriding the
new selected-row background. The drawer selection rule now retains its visual
priority while hovered, with an outcome assertion in the shared-table browser case.
Final gate evidence and limits:

- The first `make check` passed all Go race packages, vet, build, 17 Node tests
  and seven HTTP tests before browser collection exposed the UI-fixture mismatch.
  The fixture was corrected rather than weakening the component template.
- A second `make check` failed the unchanged
  `TestCollectorRunOptInPersistsEventsAndStopsOnDisable` five-second startup
  deadline during a 526-second metrics-package run. The same isolated failure
  was reproduced on untouched merged main `5f75bba` in a temporary detached
  worktree; that worktree was removed. It is not attributed to the drawer, and
  no collector policy or startup timeout was changed to hide it.
- The complete browser suite then passed with the disclosed local
  `--workers=2 --timeout=90000`: **101 passed, three existing single-bootstrap
  account skips**, across Chromium, Firefox, WebKit and mobile Chromium. This
  does not establish a default-timeout CI pass.
- Final standalone `go vet ./...`, `go build ./...`, `make check-assets`,
  `make check-contracts`, `make docs` and `git diff --check` passed.

The full default local gate is therefore **not green**. Native macOS/Windows
and hosted CI on this branch, live Docker-host checks, and packaging/workflow
checks were not executed for this slice. No platform support or production-host
recovery is inferred from Linux tests or synthetic previews.

## Main CI Chart-History Deadline Correction

**2026-11-24, same branch:** the owner explicitly included the post-merge
[main CI failure](https://github.com/mstrhakr/go-compose-manager-plus/actions/runs/45423136665)
at `5f75bba`. Its macOS Intel race job failed
`TestChartSeriesLargeHistory` at `store_test.go:196` with
`read chart metrics: context deadline exceeded`, after 30.01 seconds.

The test created its 30-second context before opening the database, constructing
43,200 observations and inserting/indexing the fixture. The chart read inherited
only the remaining time. A local race-enabled CPU profile of the uncorrected
test took 27.76 seconds total; fixture insertion accounted for substantially
more CPU than chart selection. This is evidence of a shared preparation/read
budget, not proof of a failing SQL query or a new production timeout requirement.

The fixture now uses the test lifecycle context. Only after insertion does the
test start its **unchanged 30-second chart-read deadline**. Preparation and read
durations are logged separately. All 12 containers, 120 buckets per container
and exact latest-recorded CPU values are still checked. No samples were removed,
assertions skipped, SQL/window sorting reintroduced, or production/CI timeout
increased.

`CGO_ENABLED=1 go test -race ./internal/metrics -run
'^TestChartSeriesLargeHistory$' -count=3 -v` passed on Linux: preparation took
15.36, 15.48 and 16.68 seconds; reads took 4.52, 4.49 and 4.33 seconds.
The corrected test also passed in the first full Go race suite described above.
Native macOS Intel reproduction and hosted CI verification on this branch remain
unexecuted; local success does not establish a native-platform CI pass.

## Initial Action Resolution Foundation

**2026-11-26, Linux, `feat/actions`, baseline `211cc7c`:** the owner authorized
beginning Up, Down and Update implementation. This first slice exposes the
existing guarded discovery resolver as a full Compose model and adds a
resolved-configuration fingerprint. Existing path, local-environment and
unsupported-input safeguards are preserved.

Focused discovery and Compose-resolution race tests passed. They exercise
image, interpolation, override, service-environment, extension and inactive
profile changes; comments, unused interpolation variables and application
data writes leave the fingerprint unchanged. Fingerprinting does not enable
disabled services or rewrite inputs. Invalid models and missing interpolation
values return errors without an actionable project or process-environment leak.
These checks use Compose-go fixtures, not live Docker operations.

`make check QUIET=1` passed vet and the changed Go packages, but failed in
metrics collector timing tests and exhausted the metrics package's ten-minute
budget during SQLite synchronization. The isolated collector-activation test
also failed on a clean detached worktree at the unmodified baseline `211cc7c`;
that temporary worktree was removed. This is failed full-suite evidence, not
a successful app check. Focused live-log persistence, reconnect and exclusive
store cases passed separately while the activation case still failed.

Node unit and HTTP tests passed. Browser checks reported 98 passed, six skipped
and four Firefox timeouts in component/timeline tests; this is not a passing
browser suite. Asset verification, application build, vet, `make docs`,
documentation variants/local links, contract structure and whitespace checks
passed. Queue
admission/persistence, automatic configuration monitoring, pause/resume,
execution and UI integration remain unimplemented. This foundation does not
fulfill OPS-015/016 or any lifecycle action contract.

On 2026-11-26 the owner subsequently superseded OPS-015/016 for initial confirmed
manual jobs with
[OPS-017](contracts/operation-coordination.md#ops-017-confirmed-resolved-configuration-snapshots).
The foundation's existing checks do not verify confirmation loops, saved
executable snapshots or execution without source re-resolution. This later
documentation-only decision does not change the historical test results above.
For the snapshot decision record, `make check-contracts`, `make docs`,
`make check-docs` and `git diff --check` passed. No app tests or Docker lifecycle
checks were run for this documentation-only revision.

## Persistent Action Admission Foundation

**2026-11-26, Linux, `feat/actions`, baseline `9ec01d4`:** continuing authorized
initial Up/Down/manual Update implementation, this slice adds internal
Prepare/Confirm and durable pending admission. Public actions remain disabled.
The unrelated workspace-file edit is excluded.

Executed focused validation:
`CGO_ENABLED=1 go test -race -count=1 ./internal/auth ./internal/actions ./internal/discovery ./internal/composeresolution`
passed: auth 77.928s, actions 122.634s, discovery 19.996s and Compose resolution
1.208s. Cases cover:

- Repeated changed-model confirmations admit nothing until matching; inherited
  effective options remain fixed while new confirmations see new defaults.
- Accepted-ID retries do not redispatch; jobs/options and the accepted model
  survive database reopening and source deletion. Returned models are fresh
  copies; corrupted saved payloads are rejected.
- Final transactional identity/setup and current-root activation checks,
  atomic replacement rollback on budget and injected persistence failures,
  and concurrent admission across two database handles.
- Warning at 64 pending jobs, exactly 1,024 accepted with concurrent final-slot
  contenders, running work excluded, and Top respecting folder/shared-lane
  predecessors even after a folder's configured name changes.
- Actual 1 MiB snapshot acceptance, one-byte-over rejection, byte-identical
  deduplication, total payload accounting and no replacement loss on exhaustion.
- Canceled metadata bounded to 24 hours/10,000 records on admission while
  snapshots remain retained.
- A genuine schema-v6 migration preserves authentication, sessions, discovery
  activation and observability settings. Older simulated-downgrade fixtures
  remove v7 tables before replaying migrations rather than weakening production
  migration consistency.

Snapshot fixtures exercise environment, config/secret contents, healthchecks,
extensions, inactive profiles and native defaults without source-file reads.
Environment-derived config content was omitted by native marshaling; explicitly
retaining it also closes a fingerprint gap. Unsupported/lossy round trips are
rejected. These checks do not prove lifecycle execution fidelity.

`go build ./...`, changed Go formatting, `git diff --check` and
`make check-security` passed (npm audit: zero vulnerabilities; govulncheck:
none found). `make test-js check-assets docs check-docs check-contracts QUIET=1`
passed Node/HTTP tests, assets, public/opt-in documentation builds, local links
and contract structure.

`make check QUIET=1` passed vet and every Go package except metrics, including
actions (130.424s), auth (81.233s), discovery (20.715s) and web (102.937s).
It failed in `TestStatsEventWatcherAdmitsLifecycleEventsBetweenSampleCycles`
(state persistence reported a canceled context) and
`TestCollectorRunOptInPersistsEventsAndStopsOnDisable` (collector activation),
then timed out after ten minutes while the retention fixture opened SQLite
and waited in fsync. The activation failure was previously reproduced on
clean baseline `211cc7c`; the other current failures were not separately
baseline-reproduced. No metrics implementation or test timeout was changed.
This is a failed full app check, not a green delivery gate. Make stopped before
browser checks; browsers were not rerun for this backend-only slice.

This is partial internal enforcement of OPS-001/013/017/018/019/020, not whole
contract fulfillment. There is no HTTP action binding, verified engine caller,
scheduler/domain execution ownership, restart recovery, executor, live output,
redacted diff/settings UI or Apply configuration. Canceled-history cleanup
does not establish the full completed-history/output subsystem. Snapshots are
conservatively retained; safe reclamation and deployed-resource pins are
unfinished. Existing protected app storage is not encryption at rest; payload
limits are not filesystem quotas. No live Docker lifecycle, rendered UI,
container packaging or native Windows/macOS verification was performed.

## Internal Action Reservation Foundation

**2026-12-01, Linux, `feat/actions`, baseline `67e7900`:** internal reservation
serializes the worker-capacity check, pending-order selection, active membership
and saved-model integrity checks, and transition to running under SQLite writer
ownership. Observed outcomes can be recorded; failed runtime lanes and unknown
folder/runtime domains conservatively block later claims. Explicit interruption
recovery marks persisted running jobs unknown without claiming Docker stopped.

`CGO_ENABLED=1 go test -race -count=1 -run 'Test(Claim|ConcurrentClaims|ReservationPersistence|RecoveryKeeps|FailureBlocks)' ./internal/actions`
passed. The cases exercise simultaneous claims across two database handles,
busy-lane skipping, folder changes and shared-lane predecessors, worker limits,
membership/snapshot errors, an injected reservation write failure, failed-lane
blocking, and reopening saved jobs with an interrupted action and deleted source.
Reopening is a database simulation, not a process crash or live Docker test.

`make docs check-docs check-contracts QUIET=1` and `git diff --check` passed.
`make check QUIET=1` passed vet and the Go race tests for all packages except
metrics, including actions (422.418s). Metrics failed
`TestCollectorPersistsReadOnlySamplesAndStates`,
`TestStatsEventWatcherAdmitsLifecycleEventsBetweenSampleCycles` and
`TestCollectorRunOptInPersistsEventsAndStopsOnDisable`, then hit the
ten-minute package timeout during a SQLite fsync in
`TestManagedLogsSeparateDatabaseAndPreserveOriginalBytes`. The latter two
collector failures were also observed in the preceding admission slice; only
the activation failure has previously been reproduced on the clean baseline.
Make stopped before its JS, browser, asset and contract stages. This is not a
passing full app check. A separate `make test-js check-assets QUIET=1` passed
Node, HTTP and asset checks; browser tests were not run for this backend slice.

The primitives are not connected to an executor, worker loop, startup or UI.
Exclusive startup is a caller precondition for interruption recovery and is not
enforced. On 2026-12-01 the owner deferred both an app-enforced duplicate-
process guard and restart-recovery startup wiring until executor integration;
shared-volume replicas are out of current scope. Warned resume/skip controls,
user queue pause, runtime/engine
validation, an application-wide storage-failure latch, output, deployment
retention, multi-identity transitions and lifecycle effects remain unimplemented.
Corrupt saved configuration returns an error rather than being skipped. No
external Docker client is coordinated. These checks do not establish complete
OPS compliance.

**2026-12-01 review follow-up, baseline `dae6b71`:** the earlier reservation
primitive stopped at the first job with inactive or changed project membership,
preventing unrelated eligible work. Reservation now reports all such blocked
pending job IDs and selects an unrelated eligible job; same-domain predecessors
are still respected. Corrupt snapshots remain explicit errors. Focused
`CGO_ENABLED=1 go test -race -count=1 -run 'Test(Claim|ConcurrentClaims|ReservationPersistence|RecoveryKeeps|FailureBlocks)' ./internal/actions`
passed. No scheduler or public action route consumes these reports yet.

## Durable Action Pause Foundation

**2026-12-01, Linux, `feat/actions`, baseline `445ac97`:** the reservation
review found that failed and unknown outcomes were being used directly as
pause records. That made normal resume impossible and could silently release
a failed lane if job history were removed. Schema v8 backfills existing
failed/unknown jobs into separate durable pauses. Recording a failure or
interruption and its pause is atomic; removing job history does not remove a
pause. Internal resume releases one specific pause and requires explicit
acknowledgement for unknown outcomes without changing the historical outcome.

`CGO_ENABLED=1 go test -race -count=1 -run 'Test(Claim|ConcurrentClaims|ReservationPersistence|RecoveryKeeps|FailureBlocks|PauseStorageFailure|OpenDatabaseMigratesV[367]|OpenDatabasePreservesLegacyCapture)' ./internal/actions ./internal/auth`
passed before the additional concurrent-resume case. The expanded run timed out
after ten minutes in SQLite fsync with a heavily loaded shared host.
An isolated changed-path race run covering interruption acknowledgement,
history removal, atomic pause-write failures, concurrent resume across two
handles and genuine v7 migration then passed for actions and auth.
`make docs check-docs check-contracts QUIET=1` passed.

`make check QUIET=1` passed vet but timed out in the actions, auth, metrics and
web packages while the host was heavily loaded; it stopped before JS, browser,
asset and contract stages. The output includes SQLite activity and fsync waits;
these timeouts are not passing results. The full check started before the
additional concurrent-resume test was added.

After resuming, the focused action/auth race selector above was rerun and passed,
including concurrent resume and rejecting missing or null saved options.
The latter review fix prevents incomplete saved options from silently becoming
false defaults when a job is read or claimed.
`GOFLAGS=-p=1 make check QUIET=1` passed vet and all Go packages other than
metrics, including actions (141.155s), auth (12.868s) and web (177.462s).
Metrics failed `TestCollectorRunOptInPersistsEventsAndStopsOnDisable`,
`TestCollectorStreamsAndPersistsContainerLogs`, and
`TestLiveReconnectResumesFromAcknowledgedDockerTimestamp`; the package was
then killed after running too long (725.084s). Only the collector activation
failure has previously been reproduced on the clean baseline. The full check
again stopped before JS, browser, asset and contract stages.
Separately, `make test-js QUIET=1` passed on retry after an initial HTTP test
server startup timeout; `make check-assets docs check-docs check-contracts
QUIET=1` and `git diff --check` passed. Browser tests were not run for this
backend slice.

Resumption is not exposed to users; a future authenticated caller must present
the required uncertainty warning and consume blocked-job reports. Automatic
restart recovery, global pause and authoritative-storage failure latching remain
unwired. Pauses remain protected until explicitly resumed; their storage is not
currently capped. No Docker actions or native Windows/macOS tests were run.

## History Read Contention Correction

**2026-12-01, Linux, `feat/actions`, baseline `0adcc77`, LIVE-003:** the owner
authorized a separate metrics-reliability correction on the action-foundation
branch before PR delivery. Public action execution remains disabled.

The three previously failing collector activation/live-log/reconnect tests
failed again on this shared host's disk-backed temporary storage. A bounded
temporary-file probe measured individual `fsync` calls at 456-1,333 ms.
The same unchanged tests passed with temporary databases on tmpfs in 3.598s.
This isolates the five-/four-second test windows from storage latency; it
does not identify the user's deployed Docker host's exact blocking operation.

A deterministic regression holds a managed write after its records commit
but before marker cleanup and maintenance finish. Before the fix, metrics
and log container-identity queries both exhausted their one-second contexts
even though SQLite was available. They now read the committed data, including
source-filtered identities, charts, logs and transactional state history.
Reads share the existing single SQLite connection and can still wait for an
active SQL transaction. No additional connection, writer or relaxed durability
setting is introduced. Maintenance/write serialization, pressure gates and
interruption reconciliation remain intact. Expired history requests no longer
misreport a settings-read deadline as invalid metrics settings.

Focused race-enabled managed-store/state-history regressions passed with
tmpfs temporary databases (7.765s). The contention regression also passed on
the slow disk (17.180s including database setup/finalization), with both
subtests completing their history reads inside the one-second read deadline.
The production Docker deployment and its representative workload have not
been reproduced; complete-container aggregate gaps, including missing network
counters, remain unchanged. No lifecycle mutation was enabled or executed.

## Slow-Disk History And Log Write Amplification

**2026-12-01, Linux, `feat/actions`, baseline `e699f14`, LIVE-003:** deployed
Docker logs on the owner's shared host confirmed identity-query deadlines and
2.2-3.3-second successful history loads. These were read-only observations; no
production configuration, data or running container was changed.

The first correction was insufficient: a temporary, disk-backed fixture with
44 containers and 158,400 observations timed out its second identity/chart
request after 5.011s during durable collection. This is not a tmpfs-only
acceptance task. PR #28 remains draft pending the follow-up and delivery gates.

The follow-up uses indexed seeks for the latest full observation per chart
bucket instead of sorting or decoding every retained sample in Go. Missing fields on the latest
observation remain missing; neither older values nor partial aggregate totals
are substituted. Maintenance no longer checkpoints immediately before expiry;
the post-expiry checkpoint, accounting, bounded eviction and interruption gates
remain. Live log streams now flush on 128 records, approximately 256 KiB of
message payload, or a one-second timer. One record can cross the byte threshold;
each message remains capped at 64 KiB. An unbuffered decoder channel provides
backpressure, and cancellation/error joins the decoder. Committed-write
acknowledgements, FULL synchronous mode and SQLite-exclusive ownership remain.
Uncommitted memory is not durable; this adds no shutdown-flush/replay guarantee.

Executed on disk-backed temporary databases:

- The complete metrics race suite passed (71.033s).
- Focused burst, quiet-stream timer, 129-record, byte-bound and failed-write
  cancellation tests passed with the race detector. A 32-line burst uses one
  durable batch instead of 32; a failed write does not advance the cursor.
- Existing reconnect and committed-cleanup-failure regressions passed.
- Chart regressions preserve latest readings, missing buckets/fields, unaligned
  bucket origins, selected-container isolation and large retained histories.
- The initial optimized metrics-only workload on the mounted `fuse.shfs`
  filesystem passed while the race suite ran: 17 requests, median 1.281s,
  p95 1.378s, maximum 1.482s.
- The expanded mounted-disk workload including log writes and selected-container
  chart/state/event/log reads passed: 12 requests, median 1.307s, p95 1.628s,
  maximum 1.710s. This version used three write batches per writer; a subsequent
  version keeps both collectors writing throughout the read measurement.
- With 44 independent per-container writers active throughout, the grouped-query
  prototype failed its first request after 19.972s while the browser suite was
  running and host load was approximately 94. This counterexample is not erased
  by the lighter-load results. After browser activity ended, adjacent mounted-disk
  control/final runs used the same sustained workload: grouped query median
  1.304s, maximum 1.915s; indexed bucket seeks median 678ms, maximum 715ms.
  An earlier indexed-seek run had median 726ms and maximum 1.146s.
  The measured improvement is not proof of responsiveness under the earlier
  extreme host pressure. No host processes or production services were stopped.

The final workload retains stats writes and 44 independent 32-record log-burst
writers throughout twelve read requests, rather than merely starting three
write batches. It checks a two-second nearest-rank p95, five-second shared
request contexts, and that every log writer and the stats writer committed
new data. The event query has no seeded events; this is not event-volume
capacity evidence.

`make check QUIET=1` passed vet, all Go race packages, build, Node unit and HTTP
tests before the final indexed-seek refinement. Browser tests reported 92 passed,
6 skipped and 10 timeouts, including fixture navigation and simple controls,
during the heavy-load period; the command did not pass or reach its final asset
and contract stages. `make docs check-docs check-contracts QUIET=1` passed all
documentation variants, local links and contract structure. The final query
passed chart race regressions and partial/oversized-bucket timestamp-limit
coverage. A final full check is recorded separately when completed.

Final executed follow-up checks:

- The final mounted-disk workload passed including committed data from all 44
  log writers and newly collected stats: 12 requests, median 708ms, nearest-rank
  p95/maximum 806ms (18.862s including setup and cleanup).
- The final `make check QUIET=1` again passed vet, all Go race packages, build,
  Node unit and HTTP tests. Browser results improved to 100 passed, 6 skipped,
  with two Firefox timeouts (Observability navigation and theme reload).
  Both failed cases then passed together with one Firefox worker, without
  changing test timeouts (21.1s). Neither complete `make check` run was green.
- `make docs check-docs check-assets check-contracts QUIET=1` passed with the
  final documents, all site variants, local links and embedded assets.

## Action Foundation Review Corrections

**2026-12-01, Linux, baseline `19388b2`, OPS-017/019, PR #28:** three confirmed
review findings were corrected without enabling public actions or Docker effects.

- Action capture resolves inactive services' environment and label files using
  the pinned Compose SDK while retaining their inactive selection. Ordinary
  inventory discovery still follows the prior native active-profile behavior.
- Protected snapshot restoration disables both environment and label file
  resolution. Saved values remain usable after the files are deleted.
- The action store owns a FULL-synchronous connection to the application's
  existing WAL database. Driver configuration applies after connection
  replacement; ordinary page/session connections retain NORMAL mode. This avoids
  introducing extra synchronous session commits while enforcing authoritative
  action acceptance, reservation, outcome and pause durability.

Focused race tests passed for inactive-file reconfirmation, source-independent
active/inactive snapshots, reconnecting FULL action connections and the existing
confirmation/persistence loop (actions 8.382s, discovery 1.218s). The complete
affected-package suite also passed with the race detector (actions 111.554s,
discovery 8.859s). Actual writer-closure/reopen regressions passed separately
(2.218s). `make docs check-docs check-contracts QUIET=1` passed. A complete
application rerun and native hosted verification of this review slice remain
pending; the unresolved admission-retention policy still blocks delivery.
These checks inspect SQLite configuration and normal durable transaction behavior,
not actual power-cut survival or physical storage honesty. A separate review
finding remains unresolved: canceled-job history cleanup can remove admission
idempotency records, allowing an old confirmation to be admitted again. No
confirmation lifetime or receipt-reclamation policy is silently selected here.

## One-Hour Action Confirmation And Retry Protection

**2026-12-01, Linux, baseline `8176435`, OPS-021, PR #28:** the owner explicitly
selected one-hour confirmations with protected retry records and cap rejection.
This subsequently settles the remaining review policy above.

Prepare records a one-hour deadline. Changed-configuration reconfirmation keeps
that deadline; Confirm checks expiry before re-resolution and again after
obtaining SQLite writer ownership. An accepted confirmation still attaches to
retained history after expiry. Canceled-history cleanup preserves live retry
records using the actual persisted deadline, not job creation/completion age.
If protected canceled history fills 10,000 records, admission fails before
replacing pending work. Other canceled history retains the existing 24-hour/
10,000-record policy, evicting only unprotected records, even when protected
records are older.

Schema 9 adds the confirmation deadline to action metadata. Prior v7/v8 jobs
retain their data and pauses, with an explicit expired deadline for legacy
in-memory confirmations that cannot survive a manager restart. Snapshot payload
format and conservative retention are unchanged. Public routes, executor and
Docker lifecycle effects remain disabled.

Regressions cover one-hour preparation, unchanged reconfirmation deadlines,
retained accepted-job attachment, rejection after canceled-history pruning,
serialized expiry checks, the actual 10,000 protected-record boundary, no
replacement loss, reclaiming an expired newer record ahead of protected old
records, and genuine v7/v8 migration fixtures. Executed results follow when
available; approval alone is not verification.

Executed: focused expiry/cap/history/reconfirmation race regressions passed
(actions 50.470s), as did both prior-schema migration fixtures (auth 1.625s).
The final `make check QUIET=1` passed vet, all Go race packages (including the
optimized 10,000-record fixture), build, Node unit and HTTP tests. Browser results
were 101 passed, 6 skipped, with one WebKit test timeout in the large
Observability navigation scenario. That case then passed alone without changing
timeouts (27.6s including setup). The complete local command was not green and
did not reach its final asset/contract stages. Separate `make docs check-docs
check-contracts QUIET=1` passed all site variants and links; the preceding
unchanged-asset checks passed. Latest hosted validation remains required before
merge and dev-image publication.

The hosted Go timeout exposed a test assuming that committed state and
`StateCollecting` publish atomically. The watcher test now waits for both and
cancels/joins its watcher before closing the test HTTP server, including on
assertion failure. Production status-publication semantics are unchanged.

These fixtures are not a full log/event-hour, authenticated-page benchmark or
proof of arbitrary overload tolerance. Native hosted platforms, the new dev
image and actual Docker network-counter availability still need separate
verification. Strict network aggregate gaps are not silently changed to zero.

## Observability Overlay Layering And Timeline Dragging

On 2026-12-02, the owner reported timeline details painting beneath chart and
record content, and dragging the rail selecting text. Work began from clean
main `394e0a2` on `fix/observability-overlay-layering`. Private screenshot
provenance is in the [source register](planning/sources.md#observability-overlay-layering-report-2026-12-02).

The sticky timeline's stacking context trapped its tooltip below later-painted
detail descendants. The workspace and detail pane now isolate their layers,
with the timeline above the detail pane locally, not above application overlays.
The rail prevents native selection and cancels native pointer defaults when
starting a pan; event selection and copying text elsewhere are unchanged.

Chromium reproduced both defects before correction: actual overlapping paint
order failed, and dragging selected several timestamp labels. Real-browser
screenshots after correction were compared with the before capture and supplied
crops; tooltip text remains unobscured above charts, open series menus and record
tabs. Synthetic fixtures use production templates/assets/CSP, not live data.

`make check QUIET=1` passed every stage after the layering correction, before
the additional drag change. After that change, all twelve focused cases passed
with one worker across Chromium, Firefox, WebKit and mobile Chromium, covering
1440/900-pixel layouts, both themes, hover/focus/Escape, continued dragging and
absence of native text selection. Earlier combined WebKit cases exceeded the
existing timeout; separate per-viewport cases passed without changing limits.
The viewport-specific regression is desktop/compact-desktop evidence, not
native-phone visual parity. A final combined application check follows the
separately reported read-only-container history correction.

## Read-Only Container History Query Workspace

On 2026-12-02, the owner reported an Observability warning even when charts
loaded in deployed dev revision `394e0a2`. Read-only logs confirmed historical
identity queries failing with `disk I/O error (6410)` in 83–396 ms, without a
deadline. In the pinned SQLite implementation, 6410 is
`SQLITE_IOERR_GETTEMPPATH`. The deployed scratch container has a read-only root
and no temporary mount. Charts can succeed because this is an independent
identity-list query, not a chart failure.

The exact identity-query failure was reproduced with 131,072 synthetic log
records covering 44 IDs in a disposable container based on the deployed image.
Only its anonymous `/data` volume was writable; no host paths, Docker socket,
network access or production data were mounted. The test binary was copied
into a temporary probe image; the container ran with `--read-only --network
none --cap-drop ALL --security-opt no-new-privileges`. It failed before the
correction with the same 6410 error, not a timeout.

History connections now initialize SQLite scratch storage in memory through
the driver's connection URI, including replacement connections. This does not
move stored observations or WAL files into memory, relax FULL durability, change
exclusive ownership or require a writable root filesystem. Identity queries no
longer combine DISTINCT and ORDER BY, which could sort all retained log keys
before deduplicating. Go sorts only the resulting distinct IDs; ordering,
source enablement and history-only identity semantics are preserved. Error
context now distinguishes log and metrics identity queries, and the warning
explains why selected charts and records may still be available.

Focused metrics race regressions passed in 60.536s. They exercise large log
identity results, exact sorted/deduplicated IDs, URI-special directory names,
connection replacement, large chart history and separate log persistence.
The corrected read-only-container run passed both the 131,072-log/44-ID case
and a 43,200-sample/12-container identity/chart case, including replacement
connections. These are native Linux Docker checks of the query/storage
boundary, not a claim that the updated image has been deployed or that
arbitrary overload, physical disk failures or missing network counters are
fixed. Final combined validation results follow below.

Final validation: `make docs check-docs check-contracts QUIET=1` passed.
The production Docker image built successfully. `make check-container` did not
pass: Trivy's vulnerability-database download consumed approximately eleven
minutes and its scan deadline expired before analysis completed. This is not a
successful vulnerability scan or a vulnerability finding.

The final `make check QUIET=1` passed vet but reached the metrics package's
ten-minute cumulative Go test deadline while
`TestManagedConcurrentWritesAndClose` had been running for 37 seconds. It did
not reach build, Node, HTTP or browser stages in that run. Other Go packages
completed, including actions, auth and web. The active concurrency test and
existing sparse-state/reconnect regressions subsequently passed together,
unchanged, in 557.010s. Host load sampled near completion was 69.45 with
84.48/95.02 longer averages. The package deadline alone does not establish a
deadlock, but the complete final gate is not green and delivery is not verified.
Earlier complete layering validation and the twelve final focused browser
passes remain separate evidence, not a substitute for that final gate.

## Real Docker Observability Inspection

On 2026-12-02, at baseline `20966ae` on
`fix/observability-overlay-layering`, the owner requested an isolated,
Docker-connected instance and screenshot comparison against the saved private
references. The initial worktree was clean. The native Linux server ran on
loopback port 18082 with fresh, session-local application/history databases and
a disposable administrator. The deployed container, its configuration, its
data and the other Docker workloads were not changed. Stats used High/all
running containers, state used All containers, and logs remained Off.

The instance discovered 44 containers, including 40 running containers.
Its collected database contained 1,333 real samples across 40 containers at
the final read-only inspection. Selected-container CPU, raw memory and both
network directions rendered from actual observations, not synthetic fixtures.
Overview CPU/memory aggregates also rendered. One sampled container had no
recorded network rates, and the Overview network chart correctly reported
that no complete aggregate observations were available. Missing values were
not converted to zero or partial totals.

Chromium screenshots covered Overview, Observability and Settings at 1366px
in both themes, plus compact/narrow inspections at 900px and 390px. Captures
were opened alongside the private observability layout, grouped timeline,
dashboard and older settings references. These compare panel structure,
spacing, colors, marker grouping and overlay placement; different resources,
fresh sparse history and nonidentical interaction states prevent pixel-match
claims. The real-data timeline passed keyboard selection, hover/Escape and
label-drag/no-native-selection assertions. Its tooltip remained visible over
the records pane. Generated screenshots were retained privately outside the
test runner's output directory; no reference images were committed.

The inspection reproduced narrow Settings overflow when collection diagnostics
included full container IDs and Docker API paths. Status and alert messages
now wrap within the settings panel without truncating or hiding diagnostics.
Before/after screenshots were opened and compared. The focused browser
regression checks complete diagnostic text, actual rendered text bounds and
document overflow in both themes under the production CSP.

Important remaining findings, not fixed by this presentation change:

- Observability still waits for an on-demand Docker snapshot before reading
  retained history. One debug-timed request spent 5,096 ms in the workspace
  with only 51 ms in history reads. Another took 6,780 ms with 1,707 ms in
  history reads. Removing the earlier SQLite temporary-directory failure
  does not remove this separate Docker-dependent wait.
- Docker list/inspect/stats requests repeatedly reached their five-second
  deadlines. Collection remained degraded, with sparse measurements and
  observed reconnect records rather than inferred restarts. At shutdown,
  347 of 383 retained state records were explicitly reconnect observations.
  This reproduces repeated reconnect context on this host; it does not
  establish the cause of the owner's separate upgraded server's old records.
- Failed complete collection cycles took 121,902 and 325,408 ms. Their total
  time includes observation and persistence/maintenance work; the individual
  contributions were not isolated. Docker pressure, state/gap write
  amplification and storage maintenance require further investigation before
  claiming reliable high-cadence collection under this load.
- Browser processing also stalled independently of HTTP response time.
  Initial host load was 39.75; a later sample reached 356.99. These results
  are observations of a shared, severely overloaded host, not a controlled
  latency benchmark or proof that any one subsystem caused the load.

Validation:

- Native server builds passed before and after the CSS correction.
- `make docs && make check-docs` passed all public/opt-in builds and links.
- `npm run assets:check` and `git diff --check` passed.
- The focused overlay, drag and new diagnostic-wrapping cases passed in
  Chromium: four tests with one worker and unchanged timeouts.
- The attempted four-browser run did not complete. Firefox exceeded its
  180-second browser-launch timeout and another context setup exceeded the
  existing test deadline. The run was stopped as host pressure worsened;
  Firefox/WebKit/mobile validation of the new wrapping case remains open.
- Manual live desktop interaction checks passed, and narrow dark Settings
  changed from horizontal overflow to no overflow. A later narrow-light
  navigation timed out, so the complete final screenshot matrix is not green.
  Native touch, no-JavaScript and htmx reinitialization were not rechecked in
  this live pass.
- `make check QUIET=1` was attempted with an explicit 120-second shared-host
  safety cap after stopping the preview/browser workload. It exited 124
  without a completed-phase result. The full gate is incomplete, not passed.
  No container/security scan was rerun for this CSS-only runtime correction;
  the preceding container-scan qualification remains unchanged.

Both temporary preview runs were stopped, the loopback listener was verified
closed, and the owned browser-test server was stopped. No deployment, push,
merge or image publication occurred in this inspection.

## State Reconciliation Network Lock Contention

On 2026-12-02, at baseline `e776161` on
`fix/observability-overlay-layering`, the owner authorized continuing the
investigation of page waits and collection stalls. The worktree was clean.
The bounded correction preserves LIVE-003's observed-state, sparse-history,
unknown-gap and reconnect semantics; it does not introduce cached inventory,
alter scope, change aggregation or enable management actions.

Both the stats-enabled and state-only event watchers held the shared
state-persistence mutex around `reconcileStateSnapshot`. That function performed
a Docker list followed by sequential inspections of every eligible container.
Thus forty-four inspections reaching five-second deadlines could hold this
mutex for minutes, preventing the numeric collector from saving completed
observations. This is a confirmed coupling in addition to the earlier live
Docker failures; it does not establish that it accounts for every millisecond
of the measured failed collection cycles.

The shared reconciliation owner now performs list/inspect I/O outside the
persistence mutex, with at most eight inspections in flight for that refresh.
Completed observations still serialize state/gap checks and persistence with
the numeric collector. Failed inspections preserve unavailable-observation
handling. Before closing a shared gap, reconciliation rechecks that its start
still matches the gap seen before the refresh; it cannot close a gap opened
later by another writer. No durable storage or WAL guarantees were relaxed.

Validation:

- The new deterministic watcher regression blocks Docker list and inspect
  responses and proves another writer can acquire the shared persistence
  mutex in both modes. Eight inspection requests must start while their
  responses are withheld, proving reconciliation is no longer sequential.
  Cancellation releases the blocked work without requiring Docker recovery.
- A second regression rolls the shared gap forward while a refresh is in
  progress and verifies that the newer gap remains open.
- Both new cases passed with race detection on normal disk-backed fixtures:
  `go test -race -count=1 ./internal/metrics -run
  '^(TestStateWatchersDoNotSerializeDockerReconciliationWithPersistence|TestStateReconciliationDoesNotCloseNewerSharedGap)$'`
  completed in 29.455 seconds, then 41.686 seconds with the final assertion
  that outstanding mock inspections never exceed the eight-worker bound.
- A Go overlay of both unchanged baseline source files, keeping the new tests,
  failed in both watcher modes with "Docker list blocked unrelated state
  persistence". The worktree was not reverted for this before/after check.
- Seven selected race tests passed using a compiled test binary with
  `TMPDIR=/dev/shm` for their fixture databases: the two new cases plus
  reconnect snapshots, sparse shared writers, partial/failed reconciliation,
  empty successful reconciliation and activated-scope refresh in both modes.
  These fast functional checks isolate ordering from mounted-disk latency;
  they are not slow-disk or end-to-end Docker performance evidence.
- The first broader normal-disk focused run failed short fixture deadlines,
  including an existing activated-scope refresh test. The gap-rollover test
  was corrected to complete its mock HTTP response before exercising slow
  database writes, and the concurrency test no longer demands completion of
  unrelated baseline writes within a five-second window.
- `go vet ./internal/metrics` and `git diff --check` passed.
- `make docs check-docs check-contracts QUIET=1` passed.
- A broader RAM-fixture run passed all `TestState.*` cases, empty successful
  reconciliation, numeric/state persistence and interrupted-log-write
  reconciliation. The five deadline-sensitive cases reported below also
  passed unchanged with RAM-backed fixtures.

`make check QUIET=1` passed vet but failed its normal-disk Go race stage.
The metrics package reached its ten-minute cumulative deadline while the
interrupted-log-write case had run for six seconds. Before the deadline,
short timed collector/event/log cases also failed, including quiet-stream
flushing and reconnect. Other Go packages passed, including actions, auth,
runtime and web. Build, Node, HTTP, browser and asset stages were not reached.
A normal-disk run using the unchanged baseline runtime reproduced three
deadline-sensitive failures: lifecycle-event admission, opt-in collector
startup and live-log persistence. The other two cases passed on that baseline
rerun; not every failed timing is classified as independently reproduced.
No deadlines, durability settings or suite skips were changed to obtain a pass.
The full gate is not green and this is not merge/release verification.

The on-demand page-snapshot wait, per-record durable state/gap write costs and
real overloaded-Docker throughput remain separate concerns; this slice does
not claim them resolved. No live Docker collection or browser workload was
restarted for this locking correction.

## History-First Observability And Resolution-Aware Following

On 2026-12-03, the pending implementation of the owner's 2026-12-02
[bounded LIVE-001/003 decision](contracts/live-state.md#approved-live-history-delivery-2026-12-02)
was recovered and reviewed on `fix/observability-overlay-layering`, baseline
`750a735`, then committed as `8882014`. This is implementation and verification
of that subset, not approval of the remaining LIVE draft, an SSE implementation
or a guarantee of collector throughput.

Initial Observability HTML reads stored history without calling Docker.
Authenticated inventory delivery obtains one fresh snapshot separately;
metadata-dependent filters remain disabled/pending until it succeeds.
History-only IDs do not acquire invented current metadata. The initially
selected identity remains stable when names arrive. An explicit unknown or
filtered-out identity is unavailable rather than a different container or an
all-container query. Synchronous `runtime=1` navigation remains available as
the manual/no-JavaScript metadata-refresh path.

Overview and selected-container Observability refresh stored-history fragments
without restarting collectors or replacing the application shell. Current
thirty-second chart buckets use fifteen-second display refreshes. The shared
interval helper takes half the displayed bucket, bounded to five through sixty
seconds; these are implementation work bounds, not a measured freshness SLA.
Timeline zoom does not change chart resolution. Historical time selection
pauses following; Live resumes. Hidden tabs cancel view work and catch up only
if following. Failed reads retain explicitly stale history, and late responses
cannot replace a paused view. Metric/record selection, series visibility,
menus, zoom, focus and scroll are retained across successful chart swaps.

Recovery review corrected an extra closing layout element, restored record tabs
beneath the charts and the existing first-filtered-container default, moved
metadata status inside the actual scrolling sidebar, and restored explicit
unavailable-identity handling. Browser assertions were updated to address the
specific status notice now that a page can legitimately contain multiple
status regions. Overlay geometry tests scroll their target surface into view
before comparing overlapping paint order; deadlines were not increased.

Executed evidence:

- `go test -race -count=1 ./internal/web ./cmd/server` passed, including
  authenticated fragment access, no Docker calls from history reads, explicit
  identity rejection and the blocked-Docker history-first regression.
- The new collector mutex/concurrency and newer-gap race regressions passed
  again on normal disk in 2.248 seconds.
- `go build ./...`, Node unit tests, HTTP tests, asset verification, contract
  structure and `make docs check-docs check-contracts QUIET=1` passed.
- `make check-security QUIET=1` passed: npm and Go vulnerability checks reported
  no vulnerabilities.
- Real Chromium with production templates/assets and CSP exercised inventory
  loading/failure, identity stability/exclusion, no-JavaScript navigation,
  refreshed chart/record values, stale-read recovery, cancellation, historical
  keyboard pause/Live resume, control preservation and compact/desktop layout.
  The visibility regression dispatches a simulated visibility lifecycle in a
  real browser; it is not native OS tab-suspension evidence.
- Generated before/after screenshots at 1366 by 900 and 390 by 844 in both
  themes were preserved privately in session files. Final captures were opened
  alongside the owner's private timeline reference and earlier captures.
  Separate filters/names, fixed-cursor timeline, stacked charts, lower record
  tabs, explicit live controls and unclipped metadata status were checked.
  Preview observations are synthetic; no production DB was seeded and no live
  Docker collector was started in this delivery pass.
- The first full local `make check QUIET=1` passed vet but failed health-check
  and collector-startup deadlines on the heavily loaded shared host.
  The separate web/health race run passed afterward. The first complete local
  browser matrix had 148 passes, nine skips and three failures: the now-fixed
  ambiguous status selector and two WebKit overlay deadlines. The subsequent
  run passed Chromium, but Firefox exceeded existing deadlines and was stopped
  rather than continuing to overload the host. This is not a green local
  full-suite claim.
- PR #30's initial hosted validation at `8882014` passed the browser matrix,
  Linux/Windows/macOS ARM Go checks, docs, contracts, JS/assets, security and
  container validation. The remaining hosted gates, review, final revision,
  protected merge and published-image evidence must be verified separately.

The earlier real-Docker inspection and read-only scratch-container reproduction
remain separate evidence above. These UI checks do not prove sustained
overloaded-host latency, power-loss durability or elimination of per-record
state/gap transaction costs. Strict incomplete network aggregates still remain
gaps; no partial or zero-valued replacement was introduced.

### PR Review Follow-Up

Copilot review of PR #30 identified three confirmed issues, corrected in
`21cc9f0`:

- A successful fresh Docker snapshot was being discarded if the independent
  retained-identity lookup failed. The handler now renders usable fresh names
  and filters with an explicit incomplete-history warning, preserving an
  explicit identity when the failed lookup cannot establish its absence.
  Invalid snapshots and failed Docker requests remain errors.
- Refresh completion could overwrite a failed-read warning with the time of
  the last successful refresh. The stale/reconnecting state now remains
  visible throughout the retry interval, not just during a pending retry.
- Focus restoration could confuse an unnamed time input with a record-type
  radio. Saved focus now includes the element's name, value and type, so the
  selected Container logs radio retains keyboard focus.

The full web race suite passed after these corrections in 133.459 seconds,
including the actual asynchronous inventory handler with a successful mock
Docker snapshot and failed history lookup. Seven focused Chromium cases passed
in 2.6 minutes, including a failed-read interval before retry, record-radio focus
across swaps, hidden-view pause and fresh final screenshots. The browser
fixtures remain synthetic.

A second local `make check-go QUIET=1` attempt passed vet but failed under shared
host contention: an action-resume test reported SQLITE_BUSY, and actions/metrics
reached cumulative test deadlines. This action failure was not independently
reproduced on the unchanged baseline and is not classified as such. The scoped
web and collector results above do not turn that local full gate green.
The branch must still pass protected hosted validation on its final revision.

## Signed-In Workspace Loading

Date: 2026-12-03. Branch: `fix/observability-initial-loading`, based on
`ac11fc8`. The owner approved shell-first loading for signed-in pages,
automatic warned history-by-ID fallback when Docker names fail, and a
JavaScript requirement for signed-in pages. Login and initial password setup
remain immediate.

- `go test -race -count=1 ./internal/web`, `make check-assets`,
  `make check-contracts`, and `make docs` passed after the final changes.
- The authenticated Chromium workflow passed with a delayed initial response,
  failure and retry, unavailable identity, a missing Docker socket, disabled
  JavaScript, responsive interaction and a deep-linked resource drawer.
  Handler and synthetic-history tests separately exercise retained IDs,
  unavailable metadata, filtered scope and the visible warning.
- Nineteen synthetic production-template Chromium preview cases passed.
  Desktop and compact captures in both themes were compared with earlier
  private captures; the initial compact loading layout was corrected and
  recaptured. These fixtures do not establish live Docker collection behavior.
- `make check` during implementation passed vet, all Go race packages, build,
  Node tests and HTTP tests, but failed the browser matrix. An overlapping local Playwright run
  removed two Firefox trace files; the affected Firefox cases passed in
  isolated reruns. Two WebKit layering tests exceeded their deadlines.
  One affected WebKit case also timed out in an isolated copy of unchanged
  `ac11fc8` on this host. The full local gate is not green; hosted browser
  checks and sustained slow-host behavior remain unverified.

### Loading Review Follow-Up

Review of `7218337` found that a deep-linked resource drawer was visible after
the workspace's out-of-band insertion but never initialized. Its tabs and focus
handling were absent, and narrow-screen content was not modal. The drawer now
initializes after the workspace swap as well as a direct details swap.

The strengthened authenticated Chromium workflow failed on the missing Overview
tab before the fix and passed afterward. It verifies tab selection, hidden
inactive panels, selected-row highlighting, heading focus and modal behavior
after a compact reload. Desktop and compact screenshots were inspected; this
is synthetic discovery data without a Docker connection. `make docs` and
`git diff --check` passed. The first browser attempt timed out starting the
server under host contention; a separate server build and subsequent runs
completed. These focused results do not replace the full-gate qualifications
above.

On 2026-12-04 the review rerun of local `make check` passed vet and every Go
race package except metrics, whose cumulative ten-minute deadline expired in
`fsync` during `TestManagedCommittedWriteReportsMaintenanceFailure`. The same
test passed alone with race detection in 19.873 seconds; the full local gate
remains failed, not reclassified as a proven baseline failure. Web race tests
passed in 123.097 seconds. Asset and contract checks also passed.

[PR #31 hosted CI](https://github.com/mstrhakr/go-compose-manager-plus/actions/runs/47349391028)
passed at `1dd07b1`: native Linux, Windows, Apple Silicon macOS and Intel macOS
Go checks; browser matrix (151 passed, 9 expected skips); Node/HTTP, docs,
contracts, container and security checks; and the required CI gate. Workflow
validation was path-skipped. Copilot review raised no code findings or inline
threads, but requested scrutiny of the earlier browser failures; this hosted
matrix supplies the missing passing multi-browser evidence without changing
timeouts or storage durability. It does not erase the shared-host local limit
or establish live Docker collection outcomes.

## Internal Action Scheduler

Date: 2026-12-04. Branch: `feat/action-scheduler`, based on `6bca6f2`.
The owner selected bounded internal orchestration with controlled executors:
normal queue pause/resume and stopping new starts after authoritative
coordination/storage failure. Production startup/recovery, public controls and
real Docker mutations remain unwired; no persistent startup queue policy is
selected.

- `go test -race -count=1 ./internal/actions` passed in 433.593 seconds.
  Controlled executors exercise saved-model dispatch after source deletion,
  shared-runtime ordering, worker bounds, pause and graceful drain, admission
  wakeups, durable failure/uncertainty pauses, failed reservation without
  execution, and an outcome-write failure while another job finishes.
  Recovery of storage does not clear the scheduler's failure latch or
  automatically retry uncertain work.
- Scheduling uses coalesced notifications after committed queue/eligibility
  changes and execution completion, not idle database polling. Future production
  callers must notify after membership, settings, admission and resume changes.
  Exclusive manager ownership remains a caller precondition, not an implemented
  duplicate-process guard.
- `make docs`, `make check-contracts` and whitespace checks passed.
- `make check QUIET=1` passed vet and the action race suite again (465.122
  seconds), along with every other Go package except metrics. The metrics
  package exceeded its cumulative ten-minute deadline during `fsync` in
  `TestVersionSevenLogMigrationPreservesExistingHistoryAndPendingWrite`.
  That test passed alone with race detection in 18.237 seconds.
  The gate stopped before build, Node/HTTP, browser and asset/contract phases.
  No timeout, durability setting or metrics implementation was changed.
  This local full gate is failed; these results neither establish Docker action
  outcomes nor prove the metrics timeout is a baseline failure.

## Scheduler Ownership And Recovery Integration

Date: 2026-12-07. Branch `feat/image-update-checks`, based on `bd79bbd`.
Internal scheduler runs acquire a separate SQLite ownership transaction before
recovering interrupted jobs and retain it until reserved work drains. The
transaction protects cooperating schedulers using the same ownership database;
it does not protect direct store callers, other data directories, external
Docker clients or filesystems without reliable SQLite locking.

- Focused action scheduler race tests passed, including a separate-process
  ownership probe before and during drain, a competing scheduler, recovery
  before dispatch, recovery write failure, and existing scheduler failure
  and pause/drain cases. `go vet ./...`, `go build ./...`,
  `make check-contracts` and `git diff --check` passed.
- No production startup, mutation executor, recovery UI, Docker mutation or
  live Docker verification was added. Full `make check` was not run on the
  shared host; these tests do not establish native cross-platform behavior or
  an application-level duplicate-process guard.

## Replacement Numeric History (LIVE-011, 2026-12-04)

Branch `fix/observability-continuity-loading`, base `b69eff6`, Linux development
host. The owner-approved database-backed slice preserves raw physical IDs and
adds slot metadata within the existing managed sample transaction and budget.
Selected charts can include proven nonoverlapping replacements as distinct
physical series; aggregate, state, event and log semantics are unchanged.

Focused metrics tests passed for reopen persistence, physical-ID boundaries,
missing baselines, engine/project/service/replica isolation, unknown identity,
conflicting evidence rollback, overlap/active-duplicate isolation, identity
expiry and pressure eviction. Migration regressions passed in the same metrics
invocation (204.894 seconds). Docker identity/inventory tests passed separately,
including malformed/missing identity rejection. Contract structure and
whitespace checks passed. Final focused race tests passed for metrics (137.421
seconds), web (103.760 seconds) and runtime (1.028 seconds), including a denied
engine-identity lookup that logs a warning while numeric capture succeeds.
These synthetic fixtures alone do not establish live-host replacement proof;
the bounded live check below supplies additional evidence.

### Bounded Live Replacement Review

On the shared Linux host, a temporary opt-in test used an isolated, randomly
named Compose project with the already-local `postgres:16-alpine` image running
only `sleep`. It had no network, ports or bind mounts, and used a read-only
filesystem, dropped capabilities, and memory and PID limits. Collection was
scoped to the temporary activated project. Two real collector cycles were run
before and after Compose recreated the container. A selected one-hour chart
query returned both distinct physical IDs as separate series, each with at least
two retained samples including a numeric memory observation; the first CPU and
network-rate samples on each ID had no inherited baseline. This exercised the
real Docker snapshot, inspect, stats, engine identity, managed writes and chart
query, not the production collector lifecycle, event stream or browser. Event
continuity was simulated for the test. The temporary test file was removed and
all three exact disposable project names were checked empty after cleanup.

The first attempt returned only one series using a one-minute chart window after
a slow recreation; the test did not inspect which samples fell in that window.
A second attempt hit its test-only 90-second Compose deadline during recreation.
The successful attempt used a one-hour query window and a four-minute test-only
Compose deadline; no application timeout or storage policy was changed.

## Granular Observability Loading (LIVE-001, 2026-12-04)

Same branch/base as LIVE-011 above; evidence applies to the UI commit containing
this record, following numeric commits `d414c33` and `261294a`.

- The authenticated initial shell renders filters and history frames without a
  Docker or stored-history read. Inventory and selected history load separately.
  Selection changes only history; filter/list DOM, headings and axes remain
  visible. Plot/record loading and retry states remain local.
- Final browser selection: **15 passed in 58.4 seconds**, covering Chromium,
  WebKit and touch/mobile Chromium. Cases exercise keyboard/touch selection,
  delayed and failed history, local retry, refresh preserving selection,
  same-filter back navigation without inventory reload, late response rejection,
  replacement legend changes preserving hidden series, metadata loading/errors
  and excluded explicit selections without substituted history.
- Real templates/assets and the production CSP were used with explicitly
  synthetic data. Desktop (1440 x 900) and compact (390 x 844), light/dark
  screenshots were captured and opened against the private owner references.
  The former whole-workspace spinner is deliberately replaced by retained
  filters, list, chart frames/labels and local indicators. A second comparison
  removed stale record counts during loading. No pixel-equivalence claim or
  private reference publication.
- `go vet ./...`, `go build ./...`, `make docs`, `make check-contracts`,
  Node unit tests (17), HTTP tests (7), embedded asset checks, script syntax and
  whitespace checks passed separately after implementation.

### Broader Gate Failures And Limits

- `make check QUIET=1` **failed** in the metrics race suite (611.533 seconds).
  Other Go packages passed, including web (211.036 seconds). Metrics reported
  timed state/log capture failures and quiet-stream flush failures, then reached
  its cumulative ten-minute deadline during a reconnect test. The gate stopped
  before build, Node, browser, asset and contract phases; separately executed
  checks above do not turn this full gate into a pass.
- The same three timed collector/event/log tests failed on untouched base
  `b69eff6` in a detached worktree (29.924 seconds), as well as on the changed
  tree (27.601 seconds). This establishes those specific baseline failures on
  this host, not a baseline classification for every metrics failure. The
  comparison worktree was removed; durability and deadlines were not weakened.
- The broader browser attempt was stopped after repeated Firefox request/load
  timeouts. A focused Firefox retry also failed before the initial history
  refresh completed; its trace did not establish the product-side cause. A later
  isolated default-timeout attempt stalled during Firefox page setup while its
  process was observed blocked in disk I/O. The same selection/retry scenario
  subsequently passed in Firefox with a 90-second test budget (30.2 seconds
  reported for the test). This is a focused retry, not a passing full Firefox suite.
- The full authenticated Chromium scenario exercised the new loading/retry
  stages, then failed at the existing touch discovery `Scan complete`
  notification assertion. An earlier attempt exhausted the scenario's overall
  deadline. A subsequent isolated serial Chromium run passed the complete
  authenticated scenario (21.6 seconds); the earlier failure's cause remains
  unproven, and no discovery behavior was changed.
- A final three-engine focused run initially could not start its server within
  60 seconds while Go validation was active. Rerunning after Go completed passed
  all 15 cases above. No browser runners overlapped.
- The bounded live replacement check above did not mutate existing workloads.
  No image release, native non-Linux test or hosted protected-gate evidence was
  produced. The full local gate remains failed; no protection was bypassed.

### Full-Gate Follow-Up

The same five previously failing collector/log race cases passed with test
databases in `/dev/shm`; four failed when the same compiled test binary used
the default temporary filesystem. This supports a local filesystem-latency
explanation without proving every earlier failure had the same cause. A serial
Go-package `make check` run using a test-execution wrapper to put temporary test
data in tmpfs passed vet, all Go race packages, build, Node and HTTP checks.
Its browser suite failed: 150 passed, nine skipped and nine failed. Four failures
were an outdated no-JavaScript expectation superseded by the owner-approved
signed-in shell requirement; the test now checks the actual warning and
disabled filters. A synthetic chart freshness check also measured the fixture's
age since creation rather than checking its generation time; it now verifies
the timestamp against the actual fixture-generation interval.

The corrected no-JavaScript preview passed in all four browser projects. The
authenticated Chromium flow, including a real-server no-JavaScript check, passed
in isolation. Previously failing WebKit hover cases passed in a serial
90-second-budget rerun; an earlier Firefox component case still timed out in
that rerun. A second full gate passed through Go race, build and Node/HTTP, but
its browser phase was stopped when the owner reported a separate chart
instability. Neither full run passed. Tmpfs results do not verify durable disk
behavior, and no application timeout or durability setting was changed.

### Stable Chart Buckets (LIVE-001/LIVE-003, 2026-12-04)

On `fix/observability-continuity-loading`, a regression reproduced historical
values changing when the one-hour window advanced by 15 seconds. The chart
query now anchors 30-second buckets to fixed epoch boundaries, clipping the
first and last buckets to the rolling window. It retains the latest actual
sample per bucket, separate physical series and missing-data gaps. A partial
current bucket and the chart's automatic vertical scale can still change.

Focused Go race tests passed for selected and aggregate history across refresh,
clipped edges and end exclusion, negative and near-limit timestamps, gaps and
the 121-bucket unaligned-hour bound. Test databases used `/dev/shm`; this does
not verify durable disk behavior. Documentation build and contract structure
checks passed.

A synthetic browser regression rendered production templates and assets under
the production CSP, using two 15-second-apart windows queried from a real
SQLite metrics store. It verified unchanged historical CPU, memory and network
points, new edge data and a retained series control. Chromium, WebKit and
mobile Chromium passed; Firefox timed out setting up its page before the test.
A 90-second Firefox retry was stopped after its browser process blocked in disk
I/O. The Chromium before/after screenshots were compared with the owner's
private references and each other; fixture data, viewport and theme differ, and
this is not a live Docker/browser validation or pixel-equivalence claim.

The first full `make check` after the fix passed vet but failed the Go race
phase: `TestCollectorChartReadsUseOnlyActiveManagedStore` assumed exactly two
window-relative points. The active store returned the expected observation
among three aligned buckets. The test was corrected to assert that observation
by timestamp and value; the failed run did not reach later gate phases.
That corrected assertion passed ten consecutive focused race runs. A second
full gate passed vet, all Go race packages, build and Node unit tests, then
failed to start HTTP tests because the stopped Firefox retry had left its test
server on the configured port. That exact orphaned server and its temporary
data were removed; the gate did not reach browser, asset or contract phases.
Running the remaining checks separately passed Node unit tests and HTTP tests.
The browser suite was interrupted after 43 Chromium passes and four Firefox
component-test setup timeouts; two Firefox tests were interrupted and 123 tests
did not run. The new chart regression was among the Chromium passes. Asset and
contract checks passed separately. Neither full `make check` passed.

A later isolated Firefox retry of the stored-history chart regression passed
with a 90-second test budget (35.0 seconds for the test). This confirms that
focused scenario on Firefox, not the full Firefox suite.

Further full-gate attempts passed vet, all Go race packages, build, Node and
HTTP tests, but did not pass the default browser gate. With Firefox profiles
and test data on tmpfs, all Firefox cases passed; two WebKit hover cases exceeded
the default 30-second budget. A separate serial run of all four browser
projects with tmpfs profiles and a 90-second test budget passed 163 cases with
nine configured skips. The two WebKit cases took 42.1 and 34.3 seconds in that
run. Asset and contract checks passed separately. A full `make check` has not
passed on this host; tmpfs results do not establish durable disk behavior.

## Internal Published Image Checker (UPD-001, 2026-12-04)

On `feat/image-update-checks`, following scope commits `6b9ace9` and `25b7e75`,
the first internal checker compares registry image configuration digests with
each observed physical container's immutable Docker image ID. It includes
defined inactive-profile services without deploying them. Missing baselines,
unsupported build/pull policies, registry failures and uncertain platform
selection remain explicit rather than becoming current/available results.
Result reuse is confined to one check; results are not persisted or interpreted
as download readiness or applied updates.

Focused race tests for `internal/updates` and `internal/runtime` passed.
Fixtures cover single and multi-platform manifests, pinned references,
anonymous bearer-token access, physical current/older/stopped copies, inactive
and undeployed services, private-registry failure, ambiguous variants and
duplicate/unknown platforms, mismatched config digests, cancellation, immutable
Docker image inspection, metadata size limits and read-only HTTPS requests.
No layer-download or Docker mutation endpoint is used in these checks.

`go vet ./...`, `go build ./...`, documentation build and contract structure
checks passed. The first security scan found GO-2026-6865 in the registry
client's introduced compression dependency; upgrading it to v1.20.2 resolved
the report. The subsequent npm audit and govulncheck passed.

There is no public check control or manual Update executor yet. Initial remote
platform support is Linux/amd64 without CPU-variant or OS-feature selection.
No live registry/Docker pull-equivalence, native non-Linux, browser or container
validation is claimed. Metrics tests and the full local gate were not rerun,
per the owner's request to use focused local checks and CI for the full suite.

## On-Demand Published Image Check UI (UPD-001, 2026-12-04)

On `feat/image-update-checks`, after foundation commit `817f667`, the stack
drawer's Updates tab exposes an authenticated, CSRF-protected check. Only an
available registered project in the current discovery root is resolved through
`ResolveActionProject`. Inactive project/profile definitions remain inspectable
without activation or deployment. Discovery changes during a check invalidate
publication; results are not stored or used as preparation/application approval.

Focused Go race tests passed for the checker, Docker metadata and web integration.
The web fixture exercises the real resolver, checker, Docker Unix-socket client,
HTML rendering and both fragment and native form responses. It includes a
stopped physical baseline and an inactive-profile missing service. Rejected
unknown/old-root/invalid-input checks do not reach Docker, registry failures are
not current/available, check-only leaves activation and Compose files unchanged,
and partial/error rendering does not expose raw source errors.

Sixteen targeted browser cases passed across Chromium, Firefox, WebKit and
mobile Chromium, serially with memory-backed profiles and default 30-second
case deadlines. These use synthetic evidence with production templates, assets
and CSP; they are not live registry/Docker integration. They cover local loading
and disabled controls, retry/error retention, keyboard focus, expanded evidence,
touch, desktop/compact overflow, Escape cancellation, discard-on-reopen, native
already-loaded form fallback and existing drawer replacement/geometry behavior.
Before/after screenshots were inspected in desktop and compact light/dark
states. Results were condensed into expandable per-copy summaries after the
initial image comparison. Signed-in shell navigation still requires JavaScript.
An earlier disk-backed run exposed focus restoration and fixture-routing issues
which were corrected; Firefox also hit the host's existing setup/request stalls.
No default full-browser or full local gate success is claimed.

A temporary probe called the production anonymous registry client against
`index.docker.io/library/alpine:3.23` for Linux/amd64 and obtained a configuration
digest. It used no Docker socket or layer downloads, and was removed afterward.
This verifies one live public metadata path, not Docker/Compose pull-target
equivalence or a live physical-container comparison. Other platforms/variants
remain inconclusive; credential management remains deferred.

Manual Update, background checks and persisted check status are not implemented.
`go vet ./...`, `go build ./...`, `make docs check-contracts`,
`npm run assets:check` and `make check-security` passed after the UI integration.
The full local gate/metrics suite remains deferred per owner direction; hosted
CI and container/native-platform evidence for this branch are still pending.

## Project Discovery Settings (LIVE-012, 2026-12-04)

On `feat/image-update-checks`, based on `3345717`, discovery-root editing and
requested scanning moved to Settings > Projects. Focused web race tests passed
for authentication, redirects, validation, scanning, inactive projects, failed
scan state preservation and existing Observability settings. Saving the root
does not scan.

Synthetic production-template previews passed in Chromium, Firefox, WebKit and
mobile Chromium, including category navigation and desktop/compact overflow.
Desktop and compact screenshots in light and dark themes were compared with
existing Settings captures. The authenticated Chromium flow passed with keyboard,
touch, errors, shell loading and the already-loaded no-JavaScript fallback.
One run hit the default 30-second test timeout; a retry with a 90-second limit
passed. Synthetic previews are not live Docker validation.

`go vet ./...`, `go build ./...`, `make docs check-assets check-contracts` and
`git diff --check` passed. The full local gate and metrics suite were not rerun
per owner direction; hosted CI and native/container checks remain pending.
Automatic discovery, scheduled image checks and manual Update are not included.

## Image Check Preference Storage (2026-12-05)

The internal image-check preference store initializes On and a six-hour
interval for new databases and upgrades from schema 9. Focused tests cover
upgrade preservation, restart persistence, invalid intervals and stale saves.
The store is not connected to a Settings control or scheduler; it does not
perform checks or change existing on-demand behavior.

`go test -race -count=1 ./internal/updates ./internal/auth` passed (as part of
a combined run). Focused action queue race tests, existing on-demand web flow,
`go vet ./...`, `go build ./...` and `make check-contracts` passed. The combined
full actions-package run was stopped after exceeding five minutes; focused
action tests passed separately. The full `make check`, metrics suite and hosted
CI were not run for this slice.

## Scheduled Image Check Queue Admission (2026-12-05)

Schema 11 preserves existing action jobs and preferences while allowing
scheduled checks without a user or saved mutation snapshot. Internal admission
checks current-root availability without requiring activation, serializes
concurrent duplicate admissions, and uses the existing global pending ceiling.
Scheduled checks do not consume or replace the manual per-stack slot. The
mutation-only dispatcher explicitly reports them as blocked; it does not yet
resolve or execute checks. No production scheduler or automatic check is wired.

Focused Go race tests cover admission across independent database handles,
queue limits, mutation coexistence and existing action admission/reservation;
v7/v8/v10 migration fixtures preserve jobs, pauses and preferences. Existing
image preference and legacy migration tests, `go vet ./...` and `go build ./...`
passed. The full local gate, metrics suite and hosted CI were not run.

## Read-Only Check Failure Coordination (2026-12-05)

Focused action race tests passed for known failed checks allowing a queued
mutation to proceed, unknown checks retaining acknowledgement requirements,
mutation failure pauses and rollback when pause storage fails. Check dispatch
and user-visible failure reporting are not wired.

## Running Image Check Input Resolution (2026-12-05)

Focused Go race tests exercise current Compose inputs for a running check,
including an inactive project, changed image, changed runtime project name,
invalid inputs, unavailable membership and missing reservation. The resolver
rechecks discovery revision after reading. This does not implement runtime-lane
reservation, dispatch, or invalidation after resolution.

The running job and discovery membership are now read in one database
statement, avoiding a mixed snapshot if completion or membership changes
between separate reads. The resolver still requires its caller to own the
running reservation; it cannot protect against a caller releasing that
reservation during execution.

## Image Check Lane Reservation (2026-12-05)

Focused Go race tests cover runtime-alias serialization across database handles,
the shared worker ceiling, manual-action priority, discovery revision changes,
and invalid inputs not preventing a separate check. Candidates are resolved
outside the database write transaction and reservation rechecks eligibility.
At this point the reservation was not invoked by the dispatcher or production
scheduler; the subsequent section records internal dispatcher integration.

## Internal Queued Check Dispatch (2026-12-05)

Focused scheduler and action-store race tests exercise current-input resolution
after a check is reserved, manual priority, the worker ceiling, runtime aliases,
and a failed check followed by a queued Update while an independent action
proceeds. Invalid candidate inputs are reported as blocked, not executed.
The internal executor is a test fixture: no production scheduler, regular
checking, retained evidence, or check-result presentation is wired.
An additional scheduler fixture invokes the real read-only checker with fake
Docker and registry adapters and verifies that the registry sees the edited
image and the checker reports the differing physical baseline. It does not
establish production result publication or partial-result policy.
At this point an invalid pre-reservation check blocked its same-folder
successor; OPS-028 subsequently approved the narrower recovery below.

The complete `internal/actions` race suite, `go vet ./...`, `go build ./...`,
and `make check-contracts` passed after these slices. Full `make check`, local
metrics tests, hosted CI and production integration were not run.

## Check Input Failure Before Confirmed Update (OPS-028, 2026-12-05)

Focused Go race tests exercise invalid and missing Compose files after an
Update was confirmed, durable check failure and reason, the original saved
Update configuration, absence of a lane pause, stale discovery context, a
failed outcome write, and migration from schema 11. Existing authentication
migration tests also passed. Public failure presentation, regular scheduling
and Update execution remain unwired; other queue recovery policies remain open.

The internal queue now returns the committed pre-start failure as a distinct
notice, including when a subsequent reservation fails. A scheduler fixture
verifies that it logs the check ID and safe failure reason before continuing
the Update, without logging Compose contents. This does not implement public
failure presentation.

## Running Check Input-Failure Reason (2026-12-07)

Focused action race tests verify that a reserved check's input failure reason
is persisted without pausing its lane and cannot be attached to a mutation.
The scheduler passes the reason for resolver input failures to the same outcome
transaction. This is internal state only; it is not user-visible check
evidence or production scheduler integration.

- `go test -race -count=1 ./internal/actions -run 'Test(RunningCheckInput|CheckInputFailureReason|UnknownCheckOutcome|FailedReadOnlyCheck|Scheduler|UnresolvableCheck)'`: passed.
- `go vet ./...`, `go build ./...`, `make check-contracts` and
  `git diff --check`: passed.
- Full `make check` and hosted CI were not run for this slice.

## Unresolvable Regular Check Without A Waiting Update (2026-12-07)

Focused action race tests passed for invalid inputs with no waiting Update,
continued processing of another check, a later admission, safe scheduler
reporting, the existing confirmed-Update case, storage failure, and stale
discovery or newly uncertain-pause guards. The production interval scheduler,
manual retry and user-facing failure indication are not implemented by this
slice.

- `go test -race -count=1 ./internal/actions` with the eight related input-failure,
  scheduler and reservation test selectors: passed.
- `go vet ./...`, `go build ./...`, `make check-contracts` and
  `git diff --check`: passed.
- Full `make check` and hosted CI were not run for this slice.

## Queued Image Check Observations (2026-12-07)

The internal scheduler runs the read-only checker against current resolved
inputs with an Engine ID check before and after the operation. It records
per-copy observations and the job outcome in one FULL-synchronous transaction;
raw errors and configured image references are not stored in the observation
payload. Job-time observations are not proof that the current configuration,
container or Engine is unchanged. Before production wiring, evidence needs
current-context reconciliation, bounded retention and cleanup, shared
presentation and a startup ownership boundary. Job deletion is currently
restricted while observation records refer to it; no observation cleanup is
implemented.

- Focused action race tests passed for real queued checker integration, mixed
  replica outcomes, failure rollback, Engine ID mismatch, preservation of a
  prior observation after a failed check, migration and existing scheduler
  lane/failure safeguards. A target-fingerprint test covers image and platform
  changes versus unrelated environment edits and secret-free payloads.
- Selected auth migration tests passed. Image-check settings tests passed after
  correcting an upgrade fixture to remove the newer failure-reason column.
- `go vet ./...`, `go build ./...`, `make check-contracts` and
  `git diff --check` passed. A broader local action race run was stopped after
  more than six minutes without output; it is not a pass. Full `make check`
  and hosted CI were not run.

## Internal Compose Execution Boundary (2026-12-07)

Docker Compose SDK v5.8.1 is bound to the configured Unix socket without
loading the host CLI configuration. The internal native Up boundary uses a
copy of the saved selected project, preserves anonymous volumes on recreation,
and verifies the expected Engine identity before and after execution. It
refuses configurations requiring unsupported preparation or credential paths.
The scheduler adapter rejects Update rather than treating Up as selective-copy
application, and maps uncertain outcomes to Unknown. This is not production
scheduler wiring or an implemented Update action.

- `go test -race ./internal/runtime ./internal/actions -run '^TestCompose' -count=1`
  passed with bounded Go parallelism. A fake Unix-socket Engine exercised the
  real SDK's create/start requests for one selected service, a delayed mutation
  response longer than the read-only client's timeout, and failure handling.
  Other fixtures cover unsupported inputs, engine checks, snapshot copying,
  Up options and the scheduler adapter's outcome mapping.
- `go vet ./...`, `go build ./...`, `make docs`, `make check-contracts`,
  `make check-docs` and `git diff --check` passed.
- The first `make check-security` found GO-2026-6974 in the SDK dependency
  graph. OpenTelemetry was upgraded to v1.47.0; the repeated security check
  reported no vulnerabilities.
- A disposable image built from the production Dockerfile passed the repository
  image scan with zero findings; its dedicated validation tag was removed.
- Full `make check` was stopped during its Go race suite when the dependency
  vulnerability was found; it is not a pass. No live Docker mutation,
  native Windows/macOS execution, Update targeting or production UI was
  verified. Identity checks do not lock out external Docker clients or socket
  replacement.

## Internal Update Preparation And Targeting (2026-12-07)

The unwired preparation boundary consumes the saved project and job identity,
selects defined running copies, prepares supported images through the Docker
pull primitive, and revalidates the initial copies without expanding the target
set. Unsupported preparation and non-target failures remain visible in the
internal report; a failed remaining target blocks application. Shared image
references with conflicting policies or platforms are refused. No container
application, production scheduling, durable result reporting or UI is wired.

- `go test -race ./internal/actions -run '^TestPrepareUpdate' -count=1` passed
  with bounded Go parallelism. Fixtures cover inactive and stopped services,
  failure barriers, changed copy identity, engine changes, cancellation,
  unsupported policies, shared references and fake Docker HTTP boundaries.
- `go vet ./...`, `go build ./...`, `make docs`, `make check-contracts`,
  `make check-docs` and `git diff --check` passed.
- `GOFLAGS='-p=1' timeout 300s make check QUIET=1` passed vet but timed out
  during the Go race suite; the full check is not a pass. No live Docker pull
  or mutation, external-client exclusion, complete Compose policy support or
  native-platform behavior was verified.

## Internal Update Preparation Outcomes (2026-12-07)

An opt-in internal scheduler executor runs saved Update preparation and stores
its bounded, reference-free preparation report atomically with the outcome.
It refuses running-copy application, records incomplete preparation as failure,
and preserves uncertain pull outcomes as Unknown. A completed preparation with
no initial targets does not imply any container was updated. This does not wire
application startup, admission, status presentation, a safe copy-level executor
or production scheduling. Result cleanup and a total storage bound are absent.

- Focused action race tests passed for successful no-target preparation, refusal
  of eligible application targets, ordinary and uncertain pull failures,
  non-target preparation failure, outcome rollback, wrong-action rejection,
  existing queued check execution and migration.
- Selected auth and image-check settings migration tests passed. `go build
  ./...`, `make check-contracts`, `make check-docs` and `git diff --check`
  passed.
- `GOFLAGS='-p=1' timeout 300s make check QUIET=1` passed vet but timed out in
  the Go race suite; the full gate did not pass. No live pulls or container
  mutations, production UI, native-platform behavior or hosted CI were tested.

## Explicit Local Image Policies (2026-12-07)

Internal Update preparation now handles explicit `never`, `missing` and
`if_not_present` policies for supported image-only services. `never` does not
pull; `missing` uses verified local evidence or pulls an absent reference, with
the `latest` exception. Platform ambiguity, inspection failure and absent
`never` images are reported as failed preparation. Shared references with
conflicting policies remain unsupported; equivalent aliases share a result.
Application and production scheduling are still not wired.

- Focused runtime and action race tests passed for policy decisions, `latest`,
  platform normalization and ambiguity, missing images, sanitized failures,
  shared references, Engine changes, fake Docker HTTP calls and persisted
  scheduler results. A read-only local Docker probe returned HTTP 200 for an
  existing encoded image reference and 404 for a nonexistent reference.
- `go build ./...`, `go mod tidy -diff`, `make check-security`, `make docs`,
  `make check-contracts`, `make check-docs` and `git diff --check` passed.
  `containerd/platforms` was promoted from indirect to direct without changing
  its version or the dependency graph.
- `GOFLAGS='-p=1' timeout 300s make check QUIET=1` passed vet but timed out in
  Go race tests; the full gate did not pass. Live pulls, container mutations,
  production UI and hosted CI were not tested.

## Internal Compose Identity Labels (2026-12-07)

The internal native Up boundary now supplies the identity labels normally
added by the SDK's CLI project loader, without modifying the saved project.
It refuses inconsistent service names before contacting Docker. This does not
enable Up or Update in production or provide selective-copy targeting.

- `go test -race ./internal/runtime ./internal/actions -run '^TestCompose' -count=1`
  passed. The fake Engine verified identity and container-number labels on a
  real SDK create request after the project snapshot was restored.
- `go vet ./...`, `go build ./...`, `make docs`, `make check-docs`,
  `make check-contracts` and `git diff --check` passed.
- Full `make check` was not rerun for this slice after the prior repeated
  timeouts. Live Docker mutations, native-platform behavior and hosted CI were
  not tested.

## Image Check Default Platform (2026-12-07)

The read-only checker now uses the service's configured platform, then the
resolved Compose default platform, then the Engine platform. Stored observation
target hashes reflect the effective configured platform. Older observations
made with a nonempty default platform may therefore be treated as stale; they
are not reclassified as new checks.

- `go test -race ./internal/updates ./internal/actions -run
  '^(TestCheck|TestPrepareUpdate|TestUpdateExecutor)' -count=1` passed.
  Fixtures cover platform precedence, unsupported variants and observation
  target changes.
- `go vet ./...`, `go build ./...`, `make docs`, `make check-docs`,
  `make check-contracts` and `git diff --check` passed.
- Live Docker/registry pull parity, shared evidence reconciliation, production
  scheduling and the full `make check` were not verified.

## Confirmation Default Platform (2026-12-07)

Internal action confirmations now detect changes to the resolved Compose
default platform before admission. Already accepted snapshots using the older
fingerprint remain readable, though their original confirmations did not
compare that value. Accepted jobs still retain their saved environment rather
than rereading later source edits.

- Focused discovery and action race tests passed for changed-platform
  reconfirmation, saved snapshot restoration and legacy fingerprint handling.
- `go vet ./...`, `go build ./...`, `make docs`, `make check-docs`,
  `make check-contracts` and `git diff --check` passed.
- Public confirmation UI and execution, live Docker behavior, hosted CI and
  the full `make check` were not verified.

## Production Action Startup And Output Viewer (2026-12-08)

The working tree based on `2d90282` wires the action/output stores, completed
output expiration, and a production scheduler configured for Up, guarded
Update and image checks when Docker is configured. Stack details load the
latest retained progress by exact registered project path through an
authenticated endpoint. The container drawer remains output-free and links to
stack details only when its Compose project name resolves uniquely. Public
action submission controls are still absent.

- Focused non-SQLite web tests passed for progress parsing, output view state,
  unique stack association, drawer template boundaries and synthetic preview
  rendering. `go test -run '^$' ./internal/actions ./internal/web ./cmd/server`
  compiled the touched packages and test code; `go vet ./...` passed.
- `make test-js` passed 17 Node unit tests and 7 HTTP tests. Asset verification
  passed.
- `npx playwright test tests/e2e/resource-details.spec.js --project=chromium
  --workers=1 --reporter=line` passed all 10 resource-details tests. The new
  polling interaction used clearly labeled synthetic per-resource progress and
  checked desktop and compact layouts, light/dark themes, final-state polling
  stop, focus/disclosure preservation and overflow. This does not exercise
  production storage or Docker.
- SQLite-backed output-store/scheduler tests and the full `make check` were
  skipped per owner direction because those SQLite tests have stalled locally.
  Production startup/recovery was compile-checked, not run end-to-end. Live
  Docker actions, Firefox/WebKit/mobile-browser runs and hosted CI were not
  verified.

## Manual Update Confirmation Storage Foundation (2026-12-08)

The `feat/image-update-checks` worktree adds schema-v17 storage for opaque,
user/auth-version-bound Update confirmations. Configuration refresh preserves
the initial expiry; cancellation, admission and periodic expiry remove the
unaccepted snapshot. Pending confirmation payloads share the existing snapshot
budget with accepted action snapshots. Public routes and confirmation UI are
not part of this foundation yet.

- `go test -run '^$' ./internal/actions ./internal/auth ./internal/web ./cmd/server`
  passed, compiling the new focused store and migration regressions without
  executing the SQLite-backed tests.
- `git diff --check` passed.
- SQLite-backed store/migration tests and the full `make check` were not run,
  per owner direction. Runtime persistence, migration execution, browser
  behavior and Docker execution remain unverified.

## Manual Update UI In Progress (2026-12-08)

Worktree based on `695a3be`, branch `feat/image-update-checks`. The authenticated
Update preparation, confirmation, replacement and job-specific progress UI
are in progress. A review corrected lost polling URLs, stale-form confirmation
binding and Ace initialization/CSP worker errors. The owner subsequently
approved showing full values to the signed-in administrator for this diff,
without configuration logging or response caching. The earlier redaction tests
do not verify the revised policy. This work does not establish LIVE-010.

- Focused web tests for diff redaction, progress, confirmation template and
  synthetic resource details passed, as did compile-only tests for actions,
  web and server. An earlier command inadvertently included and passed the
  SQLite-backed authentication/CSRF route test despite the owner's skip request.
  Other SQLite-backed admission, persistence and migration tests were not run.
- A synthetic Chromium test passed for read-only Ace diff initialization under
  the production CSP, with desktop and compact screenshots. This is not a real
  authenticated route or Docker execution test. Other browsers, keyboard and
  touch interaction, and production end-to-end operation remain unverified.
- `go vet ./...`, `go build ./...`, `npm run assets:check`, `npm run test:unit`,
  `make check-contracts`, `make docs`, `make check-docs`, `make check-security`
  and `git diff --check` passed during this work. The full `make check` and live
  Docker checks were not run.

The revised full-value comparison and result presentation were then checked on
the same branch. Focused non-SQLite web tests passed for sensitive values,
escaped reconfirmation markup, progress parsing, output status and rendering
applied/skipped services and preparation results. Compile-only actions/web/server
tests, `go vet ./...`, `go build ./...`, `npm run assets:check`,
`npm run test:unit`, `make check-contracts`, `make check-docs` and
`make check-security` passed. A first Chromium run failed because the matching
Playwright browser was missing; after installing it, the synthetic diff and
output tests passed. Desktop and compact diff screenshots and compact output
screenshots in both themes were inspected. These are synthetic browser tests,
not authenticated route, SQLite persistence, live Docker, full accessibility
or cross-browser verification. The updated no-store route assertions were
compiled but not executed because they require SQLite. A stored-confirmation
regression for stale refresh and admission after a configuration reversion was
also compiled, not executed. The newly bundled Ace
assets retain upstream whitespace; staged whitespace checks excluded those
byte-preserved vendor files, whose contents were verified by `npm run assets:check`.

## Image-Check Storage Reservation And Per-Copy Results (2026-12-10)

The storage reservation follow-up moves payload reservation and eviction from
queue admission to check start. The `c514c54` hosted run (`48620981625`) failed
all four Go platform jobs. Ubuntu, Windows and Apple Silicon logs identified
three storage tests still expecting admission-time eviction/refusal; the Intel
macOS job also failed, but its log archive could not be decoded by the CLI.
The browser, container, contracts, docs, JavaScript, security and workflow checks
passed. Commits `d2bcb31` and `b20051b` update those regressions to verify that
pending admission preserves evidence, capacity-blocked checks remain pending,
and eviction occurs only when a check starts. The corrections were verified on
`ecc9c0c` by hosted CI run `48626314369`. Every required check passed, including
Go/SQLite tests on Linux, Windows, Apple Silicon macOS and Intel macOS, plus
browser, container, contracts, docs, JavaScript, security and workflow checks.

The working per-copy reconciliation changes replay bounded history, preserve
original checked times for stale positives, infer removal only from successful
check-time inventory, and expire removed-copy evidence at its approved 24-hour
deadline. On 2026-12-10 the owner approved UPD-033: Compose project-name changes
form a separate evidence identity, and prior-name observations are hidden from
current results. A SQLite regression now verifies that a new-name inventory
does not carry forward old-name positives or start their removal timer. Focused
pure reconciliation tests and focused presentation tests
passed locally, as did compile-only `internal/actions` and `internal/web`
checks, `make check-contracts`, `make docs` and `git diff --check`. The
SQLite-backed reconciliation and storage tests were intentionally not run
locally; hosted CI run `48626314369` on `ecc9c0c` executed them successfully.

The follow-up review fix on `94ffa55` resolves the current Compose project name
for every status render/poll, scopes completed-job lookup and observation
replay to that name, and includes it in the polling revision. Its SQLite-backed
regressions verify prior-name hiding, current-name selection, preservation of
shared pending status, and a poll after a Compose rename. They passed in hosted
CI run `48634781079`, including all four Go platform jobs. Locally, compile-only
checks for `internal/actions`, `internal/discovery` and `internal/web`, the pure
reconciliation and polling-revision tests, the review-cited observation and
configuration tests, `go vet` for the affected packages, and contract/docs
checks passed. The SQLite-backed lookup and web-polling regressions were
intentionally not run locally.

Eight focused browser cases for storage refusal and queued-result presentation
passed across Chromium, Firefox, WebKit and mobile Chromium. A separate local
12-case run had one reproducible Firefox timeout in the pre-existing synthetic
multi-drawer synchronization case; the edited browser script and that test were
unchanged. The hosted browser check passed, but this local Firefox result remains
unresolved. Authenticated live-Docker verification was not performed.
## Dynamic stack activation (LIVE-014)

The activation slice updates the selected drawer and project inventory without
document navigation, retaining the selected tab and reporting uncertain
interrupted requests. Synthetic browser fixtures exercised success, refusal,
keyboard/touch, focus restoration and drawer closure/refresh races on desktop
and mobile Chromium; Firefox and WebKit exercised the success/refusal flow and
both interruption races. Screenshots
were reviewed on desktop and mobile in light and dark themes. These fixtures
do not verify the SQLite-backed handler or live Docker. The authenticated Go
integration regression and full affected PR CI passed in hosted run
`49396985424` on `5300980`, including native Windows and macOS Go checks and
browser tests. Local SQLite-backed tests and `make check` were not run.
Ordinary signed-in page navigation still reloads, so this is not app-wide
LIVE-014 verification.
