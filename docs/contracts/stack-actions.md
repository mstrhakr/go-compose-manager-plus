+++
title = 'Stack Actions'
weight = 8
+++
# ACT: Stack Actions

**Status:** Draft / bounded Pull & Up deployment scope and basic action
direction approved; action details, preparation and presentation otherwise
awaiting review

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

## Dependencies

- Depends on [RES](project-resolution.md) for accepted Compose inputs and
  RES-007's explicit Compose-option precedence.
- Depends on [PROJ](project-membership.md) for activation eligibility and
  [OPS](operation-coordination.md) for operation coordination and manual-job
  viewer independence.
- Shares a boundary with [UPD-007/009](image-updates.md) for the distinction
  between deployment scope, bounded Update scope and targeted service actions.
- Consumed by [LIVE](live-state.md) for action presentation and applicable
  manual quick-action confirmation.
- Consumed by [PROJ-012](project-membership.md#proj-012-confirmed-stack-and-folder-deletion)
  for Down as a prerequisite to the bounded Delete workflow. Down's own effects
  still require separate definition.

## Acceptance Cases

- For an eligible stack with running web and a never-deployed worker in the
  selected profile, the explicitly requested Pull & Up may create and start
  worker. The UPD-007 manual Update scenario does not.
- Stop leaves the selected existing containers in place; Start starts existing
  stopped containers rather than deploying missing ones as an Up operation.

## Decisions

- 2026-11-24: Owner selected deployment scope for stack Pull & Up in the
  reviewed selected-profile scenario. Preparation and profile selection remain
  separate decisions.
- 2026-11-24: Owner selected Up, Down, Restart and Update as the initial focus
  and agreed to include Stop and Start. Delete is deferred.

## Verification

No stack action executor is implemented or verified. Contract checks establish
document structure, not action behavior or Compose compatibility.
