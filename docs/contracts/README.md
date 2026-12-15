+++
title = 'Contract Guide'
weight = 1
+++
# Behavioral Contracts

PROJ has twelve individually approved requirements; GIT has capability-scope,
enabled-CI unattended-deployment and exact CI-selected Git revision approval,
plus GitHub-first CI scope and explicit CI requests, with other policies awaiting
review. OPS records approved bounded same-stack queueing and manual-job viewer independence;
UPD records check-only defaults and pull-target accuracy. No management draft is wholly approved;
selected discovery and manual Update slices are implemented, while the RES-010
mount-safety gate is in progress. The inherited REPO document records
the template's delivery baseline and historical decisions;
EXAMPLE is only an example. See the [product plan](../planning/README.md) and
[reuse map](../planning/contract-reuse.md) before selecting standalone requirements.
Plugin requirements and their individual approvals do not transfer automatically.

Contracts describe intended observable behavior, ownership, acceptance cases,
and evidence. They help humans and AI keep changes aligned. They are not a
description of every implementation detail or a substitute for tests.

| Contract | Purpose | Status |
| --- | --- | --- |
| [REPO](repo.md) | Inherited repository/delivery baseline | Draft; template decisions, product setup not wholly verified |
| [EXAMPLE](example-feature.md) | Small example showing the format | Example, not an approved product promise |
| [PROJ](project-membership.md) | On-demand discovery, activation and retention of missing discovered projects | Draft; PROJ-001 through PROJ-012 owner-approved within stated scopes; bounded discovery/activation implemented, deletion deferred and unimplemented |
| [GIT](git-stacks.md) | Git-backed stacks, private-repository credentials and CI/webhook deployment | Draft; GIT-001 through GIT-005 approved within stated scope; remaining behavior/security unresolved, not implemented or verified |
| [OPS](operation-coordination.md) | Shared same-stack manual/CI mutation coordination | Draft; bounded OPS-001/002/005 through OPS-013 and OPS-017 through OPS-029 approved, including initial defaults, Force start bounds, execution domains, durability, protected snapshots, confirmation/retry protection and shared queue coordination for image checks; OPS-014 historical, OPS-015/016 superseded for initial confirmed manual jobs; OPS-003/004 Delete deferred; production scheduler and guarded Update execution are wired; authenticated manual Update prepare/confirm/cancel and queue replacement UI are implemented but end-to-end verification remains; manual image-check admission/status now uses the shared queue, with SQLite-backed verification skipped for this change; general action controls and external/future-job limits remain |
| [UPD](image-updates.md) | Image update checks and preparation boundaries | Draft; UPD-001 through UPD-033 approve bounded checking, preparation, setting, action-scope, runtime eligibility, inactive-profile, guarded-copy (including whole-service skip for mixed replicas), partial Update outcome, regular-check project-scope, interval/Settings-home, enablement, timing, same-stack overlap, stale-result, mixed-result, removed-copy evidence, storage-pressure decisions and separate history identity after Compose project-name changes; protected image-check cleanup and per-container reconciliation passed hosted CI run `48626314369` on `ecc9c0c`; authenticated on-demand public-registry checking is queue-backed with shared status and retained job results, while regular scheduling, broader target support and live Docker pull parity remain unverified |
| [ACT](stack-actions.md) | Stack-level action effects | Draft; ACT-001 through ACT-008 approve bounded basic effects, configurable Up options and explicit Apply configuration; full editor and snapshot rollback deferred; not implemented or verified |
| [RES](project-resolution.md) | Runtime identity and Compose inputs | Draft; RES-001/006 native naming/selection, RES-007 explicit-option precedence, RES-008 intentional shared names, RES-009 retained deployment configurations and RES-010 verified path identity/read-only fallback approved; RES-002 through RES-005 adopted portable source outcomes; bounded discovery resolution, path containment, daemon mount inspection and global mutation gating implemented; live-Docker verification remains |
| [LIVE](live-state.md) | Dashboard home and live delivery | Draft; bounded observability decisions implemented with local regression evidence; LIVE-001/003 resolution-aware following approved on 2026-12-02 and initial presentation amended on 2026-12-03 to require JavaScript and shell-first loading for signed-in pages; implementation/verification tracked separately; LIVE-005/006/007 on-demand logs, separate activity, LIVE-009 stack output viewer and unique associated-stack navigation implemented with current signed-in project access and exact manager-visible folder-path association approved 2026-12-08; manual Update progress and LIVE-010 diff are in progress, with full-value authenticated comparison approved on 2026-12-08; general action controls and real-Docker verification remain absent; LIVE-012 categorized Settings/discovery-control placement approved but unimplemented, LIVE-008 future cross-stack logs requested; other delivery and native-platform verification remain unresolved or unverified |
| [AUTH](authentication.md) | App login and shared authentication boundary | Draft; AUTH-001 through AUTH-006 approved within stated scope; local-auth/dashboard-shell slice partially implemented and verified on `feat/local-auth`; OIDC, recovery, detailed security cases and Compose operations remain deferred or unverified |

On 2026-12-11 the owner approved the bounded [UPD-034](image-updates.md#upd-034-clear-manual-check-and-update-entry-points)
two-action Update entry flow and [LIVE-013](live-state.md#live-013-activity-navigation-includes-a-queue-tab)
Activity queue-tab placement and shared-job/action-filter direction. The bounded
two-action confirmation flow, viewable shared Queue and stack Overview
progress/exact-result navigation are implemented, including per-account
result-open tracking. Local SQLite-backed and live-Docker verification remain
outstanding; Queue Update percentages are implemented and queue controls need
further refinement. See the [verification record](../verification.md).

The owner approved app-wide dynamic signed-in interactions and navigation under
[LIVE-014](live-state.md#live-014-dynamic-signed-in-interactions-and-navigation)
on 2026-12-14. This is not yet implemented app-wide.
On 2026-12-15 the owner requested a persistent, consistently sized secondary
sidebar with skeleton loading. The bounded shared shell and dynamic navigation
among the current signed-in pages are implemented; synthetic browser evidence
and remaining limits are recorded in [verification](../verification.md#persistent-sidebar-navigation).

The owner also authorized bounded [LIVE-011 replacement numeric history](live-state.md#live-011-numeric-history-across-proven-container-replacements)
and [granular Observability loading](live-state.md#granular-loading-amendment-2026-12-04)
on 2026-12-04. Implementation and verification remain separate from approval.

The owner-requested [LIVE-004](live-state.md#live-004-shared-resource-details-drawer)
adds a shared stack/container overlay-drawer direction. The owner subsequently
authorized the reusable base and relevant read-only resource information.
The shared tables and read-only drawer are implemented with bounded regression
evidence. The existing permission-only Activate form moves with stack details.
Lifecycle actions, editable settings and tags/groups remain deferred; see the
[verification record](../verification.md#resource-details-drawer-live-004).

## Shared Format

Use the sections shown in the example: Purpose And Scope, Ownership,
Requirements, Dependencies, Acceptance Cases, Decisions, Verification.
Give independently decidable requirements stable IDs such as REPO-001.
Do not silently reuse, remove, or change the meaning of an existing ID.

Distinguish observed behavior, documented intent, proposals, explicit owner
approvals, and executed verification. Approval and verification are separate.
A merged implementation or passing test does not approve the whole contract.
Record dates, exact scope, executed commands, environment, and verification gaps.
Use only as many documents and requirements as the behavior needs; full versus
partial approval is a review decision, not a document-count target.

## Change Workflow

Before a behavior change, identify affected requirements and consumers.
Discuss unsettled intent rather than silently making the contract match code.
Update behavior, acceptance cases, and tests together. Shared guarantees have
one owner; consumers link to its IDs and owners link back to consumers.
Record Depends on and Consumed by in both directions when real dependencies exist.
Examples do not impose new application features on projects using this template.

Run `make check-contracts` for document structure and stable-ID checks.
This check does not prove truth, approval, dependency completeness, or fulfillment.
Contract-only changes skip app jobs; shared tooling changes run affected checks.

## Publication

This folder is the canonical source and is excluded from Hugo by default.
Preview its inclusion with `make docs-contracts`. Set `PUBLISH_CONTRACTS=true`
only after reviewing the content for public publication. Do not copy contracts
into a second content folder. GitHub repository visibility is separate from
documentation-site publication.