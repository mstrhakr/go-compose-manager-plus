+++
title = 'Stack Actions'
weight = 8
+++
# ACT: Stack Actions

**Status:** Draft / bounded Pull & Up deployment scope, basic action direction,
ordinary Down effects, native Restart/Up and bounded Up options approved; other
action details, preparation and presentation awaiting review

**Baseline:** Owner refinement on 2026-11-24, informed by the source-plugin
contracts identified in the [source register](../planning/sources.md).

## Purpose And Scope

Define stack-level lifecycle action effects separately from service-targeted
actions, image update checks and operation coordination. This initial decision
does not approve a complete action matrix or implementation.

## Ownership

ACT owns stack-action effects and their boundaries. RES owns accepted Compose
inputs and explicit-option precedence; PROJ owns activation; OPS owns shared
operation coordination; LIVE owns action presentation. UPD owns update-check
and bounded manual Update behavior.

## Requirements

### ACT-001: Selected Deployment Scope For Pull And Up

Stack-level Pull & Up is a deployment action. Its Up phase may create and start
services in the selected Compose deployment model even if those services have
never been deployed. It is not limited to existing containers like the
bounded manual Update scenario in UPD-007.

**Approval:** On 2026-11-24 the owner selected this outcome for a running web
service and a never-deployed worker in the selected profile.

**Source provenance:** Source OPS-LIFE-04 proposes image-preparing Up over
deployment scope, including undeployed services. This standalone decision does
not adopt its preparation algorithm or whole source requirement.

**Enforcement:** Not implemented or verified. Profile selection, which images
are pulled or built, failure handling, action availability and confirmation
details remain open.

### ACT-002: Initial Basic Actions And Start/Stop Distinction

The initial basic-action direction includes Up, Down, Restart, Update, Stop
and Start; stack Delete is deferred. Stop stops existing selected containers
without removing them. Start starts existing stopped containers; it is distinct
from Up, which can create or reconcile containers.

**Approval:** On 2026-11-24 the owner selected Up, Down, Restart and Update as
the initial focus, then agreed to include Stop and Start with these basic
distinctions. This does not settle exact targets, profiles, error behavior,
action options, UI controls or implementation order.

**Source provenance:** Source OPS-LIFE-06 proposes distinct Stop and Down
effects; source OPS-BULK-20 approves distinct native Start and Up for bulk
operations, not this standalone action matrix. Local Compose CLI help was
consulted without running lifecycle operations.

**Enforcement:** Not implemented or verified.

### ACT-003: Ordinary Down Preserves Files, Volumes And Images

Ordinary stack Down follows the reviewed native Compose default: stop and
remove the stack's containers and Compose-created project networks. Before
confirmation, explain that containers will be removed. The action does not
delete the project folder or request Docker volume or image removal. This is
distinct from Stop, which leaves containers in place, and from deferred Delete.

Keeping an anonymous volume does not guarantee a later Up will automatically
reattach it. The exact project/profile scope, orphan handling, failures,
external/shared-resource effects and other Down options remain to be refined.

**Approval:** On 2026-11-24 the owner selected these ordinary Down effects
after reviewing the preservation and confirmation scenario.

**Source provenance:** Source OPS-LIFE-06 proposes distinct Stop and Down
effects without implicit volume or image removal. Local Compose CLI v2.24.1
help lists volume, image and orphan removal as separate options; no lifecycle
operation or parity test was run.

**Enforcement:** Not implemented or verified.

### ACT-004: Native Restart Of Existing Containers

Ordinary Restart uses native Compose restart semantics for existing containers,
not Up with forced recreation. Restart does not create missing containers,
replace them to apply a newer image or apply changed Compose configuration.
Use a separately defined Up or Update action to apply applicable changes.

**Approval:** On 2026-11-24 the owner selected native Restart rather than
recreation. Exact target/profile scope, stopped-container behavior, dependency
handling, timeout, failure and bookkeeping remain separate decisions.

**Source provenance:** Source OPS-LIFE-15 individually approves native
Restart for existing running and stopped targets; this standalone decision
does not settle the source's stopped-target or caller-scope details.
Local Compose CLI v2.24.1 `restart --help` was consulted without executing a
lifecycle operation.

**Enforcement:** Not implemented or verified.

### ACT-005: Ordinary Up Uses Compose Reconciliation

Ordinary Up follows native Compose behavior to reconcile the selected
deployment model. It can create or start services and recreate containers
when needed. Depending on the Compose configuration, policies and available
images, Up may also pull or build; it is not guaranteed to be offline.
Explicit Compose options retain their precedence under RES-007.

**Approval:** On 2026-11-24 the owner selected normal Compose behavior for
ordinary Up. Profile selection, preparation options and failure handling remain
separate decisions. ACT-006 separately records the force-recreate option.

**Source provenance:** Source OPS-LIFE-03 proposes ordinary Compose Up
reconciliation; source OPS-LIFE-16 individually approves a force-recreate
option in the plugin. That source UI and its defaults are not adopted by this
ordinary Up decision. Local Compose CLI v2.24.1 `up --help` was consulted
without executing a lifecycle operation.

**Enforcement:** An internal, unwired Docker Compose SDK Up boundary supports
only selected services with explicit `pull_policy: never` and local images;
it refuses builds, providers, models, jobs, image volumes and API-socket
injection. It is not a public action or a complete implementation of Up.
The internal scheduler adapter refuses Update and marks uncertain execution
outcomes Unknown. It supplies Compose project, service and one-off identity
labels from the saved model to the SDK; fixture tests verify those labels on
the create request after snapshot restoration. Live Engine behavior and
complete Compose policy support remain unverified.

### ACT-006: Optional Force Recreation In Manual Up

Offer a Force recreate option in the manual stack Up confirmation. Its global
default initially is Off and can be changed in global settings; each new
confirmation starts with the current global default and allows an override
for that invocation. When selected, Up forces recreation of selected containers
even if their configuration and image have not changed. Ordinary Up may still
recreate containers when Compose determines it is needed. Force recreation
does not itself request an extra pull or build; ordinary Compose policies
still apply. Do not offer a separate stack Recreate action.

**Approval:** On 2026-11-24 the owner initially chose an unchecked Up option,
then requested user-configurable global defaults for action-dialog options.
On 2026-11-25 the owner clarified that the earlier suggestion of a separate
Recreate action was a misspeak and confirmed the Up option only. Exact selected
scope, dependencies and failure handling remain separate decisions.

**Source provenance:** Source OPS-LIFE-16/17 individually approve placement
and an off-per-invocation default for the plugin. The standalone configurable
global default supersedes the earlier fixed off-per-invocation choice and
differs from source OPS-LIFE-17. This decision is limited to manual stack Up
and does not adopt source bulk or boot behavior.

**Enforcement:** Not implemented or verified.

### ACT-007: Optional Wait For Running Or Healthy In Manual Up

Offer a Wait for running/healthy option in the manual stack Up confirmation.
Its global default initially is Off and can be changed in global settings;
each new confirmation starts with the current global default and allows an
override for that invocation. When selected, Up waits for services to be
running or healthy as applicable. A running service without a health check
is not necessarily ready, and must not be presented as health-checked.

**Approval:** On 2026-11-24 the owner selected the initially Off wait option
and requested configurable global defaults for action-dialog options. OPS-013
owns capture of confirmed manual-job options. Timeout, failure reporting and
exact scope remain to refine.
This does not change OPS-002's independence from the output viewer.

**Source provenance:** Owner decision informed by local Compose CLI v2.24.1
`up --help`; no lifecycle operation or SDK parity test was run.

**Enforcement:** Not implemented or verified.

### ACT-008: Explicit Apply Configuration

Offer an explicit Apply configuration workflow when a changed configuration
risks leaving resources from a known prior deployment. Use RES-009's retained
old configuration for Down, followed by Up of the newly confirmed configuration
under OPS-017. Confirm downtime and the old/new runtime targets, including
shared-project effects: Down can affect the runtime project seen by other
folders, not merely resources uniquely owned by the selected folder.

Down must succeed before beginning Up. If Down fails or its outcome is unknown,
do not begin Up; report the result and use OPS recovery controls. If Up fails
after successful Down, clearly report the stopped/partial state and do not
automatically roll back. ACT-003's folder/volume/image preservation still
applies. Coordinate the folder and both runtime identities under OPS-018.

This is deliberate Down-old/Up-new, not automatic teardown on file edits or an
implicit retargeting of pending jobs. Full editing and editor-save hooks remain
deferred. Snapshot rollback is future work, not a hidden failure fallback or
authorization to implement a basic version now.

**Approval:** On 2026-11-26 the owner approved this workflow in the remaining
prototype policy package and explicitly allowed deferring snapshot rollback.

**Source provenance:** Direct standalone approval; no plugin migration or
rollback implementation is adopted.

**Enforcement:** Not implemented or verified.

## Dependencies

- Depends on [RES](project-resolution.md) for accepted Compose inputs and
  RES-007's explicit Compose-option precedence.
- Depends on [PROJ](project-membership.md) for activation eligibility and
  [OPS](operation-coordination.md) for operation coordination and manual-job
  viewer independence. OPS-017 owns confirmed resolved configuration snapshots
  for initial manual Up and Down; action effects remain ACT-owned.
- Depends on [RES-009](project-resolution.md#res-009-retain-configurations-for-potentially-unreclaimed-deployments)
  for ACT-008's old configurations and OPS-018/019/020 for transition execution,
  failure/recovery and protected retention.
- Shares a boundary with [UPD-007/009](image-updates.md) for the distinction
  between deployment scope, bounded Update scope and targeted service actions.
- Consumed by [LIVE](live-state.md) for action presentation and applicable
  manual quick-action confirmation.
- Consumed by [PROJ-012](project-membership.md#proj-012-confirmed-stack-and-folder-deletion)
  for Down as a prerequisite to the deferred Delete workflow. ACT-003 defines
  the reviewed ordinary Down effects; other Down details remain open.

## Acceptance Cases

- For an eligible stack with running web and a never-deployed worker in the
  selected profile, the explicitly requested Pull & Up may create and start
  worker. The UPD-007 manual Update scenario does not.
- Stop leaves the selected existing containers in place; Start starts existing
  stopped containers rather than deploying missing ones as an Up operation.
- Ordinary Down removes selected stack containers and Compose-created project
  networks, warns before confirmation, and does not delete the folder or request
  volume or image removal.
- Restart of an existing running container does not replace it or apply a
  changed Compose configuration or newer image.
- Ordinary Up can create or start selected services and recreate containers
  when Compose requires it; applicable policies may also cause pulls or builds.
- Each new manual stack Up confirmation initializes Force recreate and Wait
  for running/healthy from their global defaults, initially Off. A user can
  override either for that invocation; selecting Force recreate forces
  recreation even when configuration and image are unchanged. No separate
  stack Recreate action is offered.

## Decisions

- 2026-11-24: Owner selected deployment scope for stack Pull & Up in the
  reviewed selected-profile scenario. Preparation and profile selection remain
  separate decisions.
- 2026-11-24: Owner selected Up, Down, Restart and Update as the initial focus
  and agreed to include Stop and Start. Delete is deferred.
- 2026-11-24: Owner selected ordinary Down's reviewed container/network removal
  and folder/volume/image preservation, with a confirmation warning.
- 2026-11-24: Owner selected native Restart of existing containers rather
  than recreating them to apply changes.
- 2026-11-24: Owner selected native Compose reconciliation for ordinary Up and
  selected an initially unchecked force-recreate option in its confirmation.
  The owner later selected an initially Off wait option and configurable global
  defaults for both, superseding ACT-006's fixed unchecked-per-dialog default.
- 2026-11-25: Owner clarified that the earlier suggestion of a separate
  Recreate action was a misspeak; keep Force recreate as an Up option only.

## Verification

No stack action executor is implemented or verified. Contract checks establish
document structure, not action behavior or Compose compatibility.
