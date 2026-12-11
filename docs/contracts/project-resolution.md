+++
title = 'Project Identity And Inputs'
weight = 7
+++
# RES: Project Identity And Inputs

**Status:** Draft / RES-002 through RES-005 adopted as portable approved-source
outcomes; RES-001 native naming and RES-006 native prototype selection approved;
RES-010 requires verified identity-mount paths for Docker mutations; broader
identity/adoption and env/profile details await review

**Baseline:** 2026-11-19, product `68ab9d2`; source plugin
`10e9179cbb0331fb956a0b60ba671e477a74638e`. Source worktree has unrelated
documentation/e2e changes; the affected source contract was not locally modified.
Documentation-only adoption, not implementation or verification.

## Purpose And Scope

Resolve a local project's identity, location and inputs once for inspection and
actions. Reuse approved plugin outcomes without importing Unraid paths, legacy
migration, Basic/Advanced tiers or PHP/shell mechanisms.

## Ownership

RES owns the accepted project description, separate from PROJ membership, action
effects, OPS execution ownership and LIVE presentation. Native SDK loading should
implement Compose semantics, not a second manager-owned YAML engine. Actual SDK
support needs verification. The owner's reuse direction authorizes selected
portable approved rules, not whole source drafts or implementation defects.

## Requirements

### RES-001: Accepted Runtime Identity Is Not A Display Name

The UI name is display-only, independent of the runtime Compose project. Changing
it must not rename directories, rewrite Compose inputs or retarget Docker
operations. Do not apply a manager-specific Compose-name normalization scheme to
the display label.

Runtime naming follows native Compose resolution: use the Compose configuration's
top-level `name` where applicable, otherwise native defaults. The prototype has
no separate manager project-name setting, external project-name flag/override,
or manager-authored naming env override. Do not automatically rewrite the Compose
file to insert a name. Passing the natively resolved name to an SDK operation for
targeting is not a separate user-configured naming policy.

**Approval:** Owner approved display-only UI naming and clarified on 2026-11-19
that explicit naming belongs in Compose configuration, not a manager setting.
Support for independently supplied project-name flags is not required for the
prototype. This replaces the earlier optional-manager-override proposal, which
was not approved.

**Source provenance:** Source STK-ID-01/07/11 remain proposed source guarantees;
this naming decision is direct standalone approval, not adoption of legacy pins,
receipts or migration heuristics. Spec `04-version-and-name.md` defines native
top-level naming and default behavior, not manager identity-adoption policy.

**Still unresolved:** safe adoption of existing deployments launched under an
external custom name, collision handling beyond RES-008/009, changing native
identity after registration, and broader process-environment/SDK-resolution
policy. RES-009 and ACT-008 now settle retained configurations and an explicit
transition workflow for known deployments, not automatic guessing, aliases or
takeover of an externally named deployment.

### RES-002: Source Location And Input Selection Are Separate

A source directory is a location, not a separate Compose input-selection
algorithm. Keep location separate from native discovery versus deliberately
selected files. Selecting an exact Compose file is explicit input selection.

**Approval:** Portable outcome adopted under owner reuse authorization,
2026-11-19, from individually approved STK-FILES-14. Its separation principle
survives the reopened source exact-list design; no replacement UI is adopted.

### RES-003: Source Reference Changes Do Not Imply File Changes

Choosing or changing source location alone changes a reference, without copying,
moving, deleting or otherwise editing authored files. File operations require
explicit approval of intended operation/scope, which may be part of the same
workflow. Deliberate editor saves already authorize their disclosed target writes;
no extra confirmation for every low-level write is implied.

**Approval:** Portable outcome adopted under owner reuse authorization,
2026-11-19, from STK-FILES-18 (approved 2026-11-11, clarified 2026-11-13).
No source-transfer UI, overwrite policy or import mechanism is selected.

### RES-004: Missing Explicit Interpolation Env Blocks Execution

If an explicitly selected interpolation env file is missing, block affected
execution with an explicit error and preserve the selection for repair or a
deliberate change. Do not silently substitute a local `.env` file.

**Approval:** Portable outcome adopted under owner reuse authorization,
2026-11-19, from approved STK-FILES-13. This does not decide absent optional
defaults, missing extra YAML inputs or editor capabilities.

### RES-005: Interpolation Env Does Not Change File-Selection Mode

Interpolation env selection is independent of native versus explicit Compose-file
selection. Custom interpolation env must not silently disable native discovery.
Without explicit Compose files, honor applicable native `COMPOSE_FILE`; explicit
file selection retains native precedence instead of appending env-selected files.
Service-level `env_file` is a separate concern.

**Approval:** Portable outcome adopted under owner reuse authorization,
2026-11-19, from approved STK-FILES-19. Multiple env files, process-environment
sourcing and exact SDK options remain to review/verify; no Git-specific env
precedence is inherited. For the first read-only discovery slice, on 2026-11-21
the owner selected each project's local `.env` for interpolation without
inheriting the manager process environment. Other environment sources remain
unsupported or subject to later review; missing native variables and other
unsupported arrangements must not be presented as complete resolution.

### RES-006: Native Compose Inputs By Default

Resolve local projects using native discovery/filename precedence, merge/include
and interpolation semantics. Do not freeze native discovery into a generated
explicit list or silently append extra inputs. The prototype does not provide a
manager UI for selecting an ordered list of Compose files; those controls are
deferred rather than an implementation prerequisite.

Deferring those controls does not mean ignoring native input mechanisms such as
applicable `COMPOSE_FILE` selection under RES-005. Where an input arrangement is
not safely supported, report that limitation rather than guess another config.
Exact interpolation-env/profile controls and SDK option mapping remain separate.

**Approval:** Owner selected native-selection option A on 2026-11-19 over adding
explicit ordered-file controls immediately. This settles the prototype's default
and manager-control scope, not every env/profile behavior or compatibility case.

**Source provenance:** Source STK-FILES-15 approves native defaults with qualified
plugin tier/settings behavior; that entire feature set is not copied. Spec text,
CLI precedence and actual SDK support are distinct evidence; implementation
equivalence still requires executed checks.

### RES-007: Explicit Compose Options Take Precedence

When an explicitly configured Compose option conflicts with a manager
preference, honor the Compose option rather than silently overriding it with
that preference. If the manager cannot honor the explicit option for an
operation, report the limitation rather than claim the requested policy was
respected. Defaults for omitted options and the effects of individual actions
remain separate decisions.

**Approval:** On 2026-11-24 the owner stated that explicit Compose-file options
always take precedence over manager preferences. In the reviewed scenario, an
Update with proactive rebuilding enabled does not force a base refresh during
the build when `build.pull: false` is explicit and the base is available locally.
This does not decide what a separate check may download or guarantee an offline
build.

**Source provenance:** Source BOU-18 individually approves the reviewed
`build.pull: false` outcome for the plugin. The broader precedence direction
is a standalone owner decision, not a claim that every source-plugin path
already fulfills it.

**Enforcement:** Not implemented or verified for management operations.
Individual option conflicts and supported Compose implementations require
connected review and executed tests.

### RES-008: Intentional Shared Compose Project Names

When two distinct managed folders resolve to the same Compose project name on
the same Docker engine, do not deny an action solely because of that duplicate
name. It can be an intentional configuration. This does not establish that
the folders own separate runtime projects: Compose operations may affect the
same project, and other authorization and safety checks still apply.

**Approval:** On 2026-11-25 the owner said intentional same-name stacks should
not be blocked solely for that reason and accepted a prominent warning on
activated entries when any other known managed folder shares the name on the
same engine. LIVE-004 owns the warning. OPS-018 now owns shared-project
coordination; RES-009 and ACT-008 own retained configurations and explicit
transitions. External ownership/collision limits remain qualified.

**Source provenance:** Direct standalone owner decision; no broader source
collision or adoption policy is selected.

**Enforcement:** Not implemented or verified for management operations.

### RES-009: Retain Configurations For Potentially Unreclaimed Deployments

Retain resolved configurations and runtime identities that may still have
deployed resources, including partial or unknown manager executions. A newly
confirmed name/configuration does not erase earlier deployment history or
silently retarget existing jobs. Image preparation alone is not deployment.
Use actual operation/observation evidence and preserve uncertainty; a saved
model or matching Compose label is not proof of exclusive resource ownership.

When a configuration change risks leaving old resources, retain the old
configuration for the explicit ACT-008 Apply configuration workflow. Do not
automatically Down an old project, discard needed history on normal job expiry,
or infer that old resources disappeared because the current files changed.
OPS-020 bounds and protects this data; admission can be rejected rather than
silently orphaning its recovery information.

This does not approve automatic adoption of external custom project names,
general resource deletion or snapshot rollback. Rollback is deferred; no
automatic rollback is part of the initial transition workflow.

**Approval:** On 2026-11-26 the owner approved retained potentially-deployed
configurations and the explicit Down-old/Up-new workflow, then identified
snapshot rollback as future work that can be deferred.

**Source provenance:** Direct standalone approval, not plugin receipt adoption.

**Enforcement:** Not implemented or verified. Resource/history association and
reclamation evidence still require technical design and outcome tests.

### RES-010: Manual Update Uses Identity-Mounted Project Paths

Docker mutations are available only when the manager can establish that the
discovery root maps to the same absolute path in its container and on the
Docker daemon host. Inspect the running manager container's actual
daemon-reported mounts rather than relying on its Compose YAML. Do not
translate host/container paths. If the manager container cannot be uniquely
identified or inspected, the discovery root has no verified identity mapping,
or inspection fails, keep the application running in read-only mode with a
persistent warning. In that mode, disable all manager-initiated Docker
mutations, including image preparation pulls and service recreation; retain
authenticated pages, settings, inventory and other read-only views. Do not
fail application startup. Recheck at startup; correcting the deployment or
discovery root requires restarting the service before mutations are re-enabled.
A discovery-root change while running invalidates the check and enters
read-only mode until restart.

Even with an identity-mapped discovery root, manual Update must reject
host-file-backed paths outside or not verifiably within the selected project's
resolved working directory, including bind mount sources and file-backed
configs, secrets, or credential specifications. Check selected paths against
the actual daemon-reported mounts as well, so nested remapped mounts cannot
bypass the root check. Refuse application before calling Compose if a path
cannot be established as identity-mapped. Image preparation may already have
completed only if the global mutation gate was valid at execution time; it does
not authorize a container change. Explicit path translation and paths outside
the managed project root remain unsupported.

**Approval:** On 2026-12-11 the owner selected the same-absolute-path policy
for Docker mutation paths and approved actual container-mount inspection. If
the mapping is mismatched or cannot be verified, keep the app available in
read-only mode with a persistent warning and disable all Docker mutations
until the mapping is corrected and the service restarted. This does not approve
path translation or remote-daemon path mapping.

**Source evidence:** The Compose Specification's local bind-mount rules resolve
relative host paths from the Compose file's parent; Docker documents that bind
mounts are created on the daemon host, not the client. See the [source
register](../planning/sources.md#daemon-host-paths) for the consulted revisions
and external references.

**Enforcement:** The manager-visible path-containment guard is implemented and
has focused fake-Compose regressions. Daemon-reported self-mount inspection,
global Docker-mutation gating, the persistent warning and nested-mount checks
are implemented with focused synthetic runtime/web tests and responsive-browser
evidence. Live Docker inspection and mutation refusal on a misconfigured
running deployment remain unverified, so RES-010 is not fully verified. See
[verification](../verification.md#res-010-same-path-manual-update-gate).

## Dependencies

- Consumed by [PROJ](project-membership.md) for identifying selected projects;
  membership and active state stay PROJ-owned.
- Consumed by [OPS-001](operation-coordination.md) for target/input descriptions
  and execution eligibility. OPS-014/015/016 retain historical queued-source
  change and resolution-failure guards; for initial confirmed manual jobs,
  [OPS-017](operation-coordination.md#ops-017-confirmed-resolved-configuration-snapshots)
  now owns repeated confirmation comparison and saved resolved configuration
  execution. RES owns resolution semantics, not snapshot persistence or
  execution fidelity.
- Consumed by [OPS](operation-coordination.md) for global Docker-mutation
  availability and read-only fallback under RES-010.
- Depends on [OPS-020](operation-coordination.md#ops-020-bounded-protected-configuration-snapshots)
  for protected bounded retention; consumed by
  [ACT-008](stack-actions.md#act-008-explicit-apply-configuration)
  for deliberate configuration transitions.
- Consumed by proposed local actions and the [LIVE dashboard](live-state.md).
  Action/update effects are not owned by resolution.
- Consumed by [UPD](image-updates.md) for explicit Compose options overriding
  conflicting manager preferences under RES-007.
- Consumed by [UPD-018](image-updates.md#upd-018-guarded-running-copy-and-dependency-application)
  for path-gated manual Update application under RES-010.
- Also consumed by [GIT](git-stacks.md) for shared identity/input outcomes;
  future Git acquisition/revision/credential policy stays with GIT. No Git
  default, source ownership or plugin migration compatibility is adopted here.

## Acceptance Cases

Approved outcomes and their acceptance cases; see each requirement's enforcement
status and the verification record.

- RES-007: With rebuild-on-update enabled, explicit `build.pull: false` and an
  available local base, the build must not force a base refresh. A separate
  check's download behavior is not decided by this case.
- RES-001: UI display name is `Home Entertainment`, while Compose `name` is
  `media`; changing the UI label alone preserves runtime targeting and source
  bytes. No manager project-name override is offered or synthesized.
- RES-001: Without an applicable explicit native name, resolve Compose's native
  fallback rather than derive a runtime override from the UI label. Exact SDK
  equivalence still needs tests.
- RES-008: Two managed folders resolving to the same project name on one engine
  are not denied actions solely because their names coincide; other safety
  checks remain applicable.
- RES-002: Changing source location does not itself change selection algorithm.
- RES-003: Selecting an existing folder leaves authored bytes unchanged absent
  an explicitly requested file operation.
- RES-004: Missing selected interpolation env causes refusal, not `.env` fallback.
- RES-005: Custom env does not disable native selection; explicit Compose files
  do not acquire extra files from `COMPOSE_FILE`.
- RES-006: A standard Compose project resolves using native file-selection and
  merge behavior without a manager-authored file list. Its dashboard and actions
  use the same resolved inputs; exact SDK parity needs execution-based fixtures.
- RES-006: The prototype offers no ordered-file selector. Unsupported arrangements
  produce an explicit limitation, not fallback to a different project config or
  suppression of applicable native `COMPOSE_FILE` behavior.
- RES-010: A selected service with an existing bind source inside its resolved
  project root may reach Compose application only after actual daemon-reported
  mount inspection verifies identity mapping. A mismatched/unavailable mapping
  or unidentifiable manager container keeps the app up in read-only mode,
  preserves read-only pages, displays a persistent warning and disables Docker
  mutations until restart. A changed discovery root invalidates the startup
  verification.
- RES-010: With verified root mapping, a selected service's outside, relative,
  missing or symlink-escaping bind source, file-backed config/secret, or
  credential-spec path is rejected before Compose. A remapped nested mount
  cannot be used for a selected host-file-backed source. Unsupported paths on
  unselected services do not block the selected target.

Pending: other identity ambiguity/collision handling, native-name changes,
overrides/path anchors, include/environment resolution, profiles, changed
queued inputs and host-path behavior beyond the bounded manual Update scope.

## Decisions

- 2026-11-19: Owner authorized source-first reuse and requested review of material
  adaptations, not repeated interviews for portable approved clauses. RES-002
  through RES-005 retain those outcomes and their source qualifications.
- 2026-11-19: Owner approved native/file-based runtime naming and display-only UI
  labels, explicitly excluding a separate manager name override for the prototype
  (RES-001). Existing external-name adoption and native-name changes remain open.
- 2026-11-19: Owner selected native input selection first, deferring manager
  ordered-file controls (RES-006). Env sourcing, profiles, SDK support and identity
  adoption/retargeting edge cases remain open.
- 2026-11-21: For the first read-only discovery slice, the owner selected local
  project `.env` interpolation without inheriting the manager process environment.
  This bounded choice does not settle broader environment controls or establish
  equivalence with an external Compose invocation.
- 2026-12-11: Owner selected the same-absolute-path policy for file-backed
  paths in bounded manual Update (RES-010), then approved actual inspection of
  the manager container's mounts and a persistent read-only fallback with all
  Docker mutations disabled when identity mapping cannot be verified. Keep the
  app and read-only views available; require a restart after fixing the mount.
- No source runtime code or tests were imported. This record does not authorize
  implementation beyond individually approved standalone requirements.

## Verification

Source approval text and local Compose chapters were read. A separately approved
test-only proof of concept exercises selected resolution cases using the Compose
model loader, not product callers or Docker operations. These fixtures provide
partial evidence for RES-001 and RES-004 through RES-006, plus unchanged fixture
files, but do not establish any requirement's end-to-end compliance. RES-002 and
RES-003 source-reference workflows are not implemented or verified. See
[verification](../verification.md) for exact executed cases and limitations and
the [source register](../planning/sources.md) for provenance.