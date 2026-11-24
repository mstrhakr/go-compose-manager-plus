+++
title = 'Image Updates'
weight = 7
+++
# UPD: Image Update Checks

**Status:** Draft / bounded default check behavior and pull-target accuracy
approved; preparation, update execution and settings details awaiting review

**Baseline:** Owner refinement on 2026-11-24, informed by the local source
plugin and Compose Specification revisions in the
[source register](../planning/sources.md#image-update-check-evidence).

## Purpose And Scope

Separate checking image-update evidence from preparing images and applying
updates to containers. This draft initially records the owner's default-check
direction, not a complete update checker, build policy or automatic-update
contract.

## Ownership

UPD owns the meaning and evidence of image-update checking. Compose input and
runtime identity belong to RES; operation coordination belongs to OPS; LIVE
consumes results without inferring a container update from a download or a
check. Configuration inheritance, check scheduling, persistence and update
execution require further review.

## Requirements

### UPD-001: Check-Only Default And Accurate Pull Target

By default, checking for updates inspects evidence without pulling or building
images, changing containers or editing project files. Registry metadata access
may be needed. Checking is distinct from applying an update.

For a published image, the intended comparison must correspond to the image
target the applicable Docker/Compose pull would select, rather than a guessed
platform or unrelated image. If that target cannot be established accurately,
the check must report an explicit inconclusive result rather than claim a
verified current or available result. This is a requirement, not evidence that
the current product or source plugin can determine every target.

**Approval:** On 2026-11-24 the owner selected check-only as the default and
requested accurate correspondence with Docker pull logic. The owner also raised
optional pull-on-check, rebuild-on-update and base-image preparation settings,
potentially with global defaults and stack overrides; their detailed effects and
precedence remain to be decided.

**Source provenance:** Source UPD-CHECK-11/13 individually approve pull-target
correspondence and explicit unknown on uncertain selection. Other source
UPD-CHECK rows remain separately qualified; source approvals are not wholesale
adoption. The Compose Specification defines build and pull-policy behavior, not
a manager's update checker.

**Enforcement:** Not implemented or verified. The exact pull invocation and
policy context, supported platforms, build-only detection and check scope remain
open; no universal accuracy or SDK/CLI compatibility is claimed.

## Dependencies

- Depends on [RES](project-resolution.md) for accepted identity and Compose
  inputs; target selection and environment details still need review.
- Consumed by [LIVE](live-state.md) for eventual presentation of update evidence.
  Checking and downloaded-image readiness must not be presented as an applied
  container update.
- Shares a boundary with [OPS](operation-coordination.md) when optional
  preparation or application mutates images or containers. Check concurrency
  and evidence invalidation remain open.

## Acceptance Cases

- With default settings, a check may query registry metadata but does not pull,
  build, change containers or edit Compose project files.
- If the pull target cannot be determined accurately, the affected comparison
  is inconclusive rather than falsely current or update-available.
- Detecting or downloading a different image is not, by itself, evidence that
  an existing container was updated.

## Decisions

- 2026-11-24: Owner selected check-only by default and accurate Docker pull
  target correspondence. Optional image preparation and per-stack/global
  settings require connected refinement.

## Verification

No update checker, preparation setting or update executor is implemented or
verified in this product. Source documentation and bounded source paths were
inspected, not executed or independently verified.
