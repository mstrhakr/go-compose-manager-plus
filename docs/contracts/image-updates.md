+++
title = 'Image Updates'
weight = 7
+++
# UPD: Image Update Checks

**Status:** Draft / bounded default check behavior, pull-target accuracy,
pull-on-check scenarios and setting inheritance, rebuild-on-update default and
inheritance, bounded manual Update scenarios, regular-check project scope and
initial interval/settings-home, enablement, first-dispatch, restart,
same-stack check-overlap, failed-check presentation and stale-evidence action
decisions approved;
other update execution, scheduling and settings details awaiting review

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

## Initial Delivery Scope (2026-12-04)

The owner selected published-image checks followed by safe manual Update as
the next usable feature slice, ahead of general Up/Down controls. This authorizes
bounded implementation of the applicable approved requirements below, not the
entire contract or automatic updates.

- On-demand checks are read-only: no image pull, build, container mutation or
  project-file changes. Inaccurate or unsupported target selection must be
  inconclusive under UPD-001.
- Manual Update prepares eligible images, then applies only to eligible running
  service copies. Stopped and missing containers remain protected; a service
  with mixed running/stopped replicas is skipped as a whole; the preparation
  barriers and narrowing-only revalidation remain under UPD-007/008/011 through
  UPD-018.
- Build-only/unsupported cases require explicit reporting rather than a guessed
  update status or unsafe application. Automatic updates and build-base checking
  are deferred from this first slice.
- The first checker accesses public registries. Private-registry/authentication
  failures are explicit, not current-image results. A credential manager is a
  planned deferred feature, not excluded from the product. No host Docker login
  file access or credential-storage mechanism is approved by this choice.

Future registry authentication, exact supported image/platform arrangements, executor
support and end-to-end verification remain separate gates. Approval of this
delivery scope does not establish that any checker or update executor exists.

## Requirements

### UPD-001: Check-Only Default And Accurate Pull Target

By default, checking for updates inspects evidence without pulling or building
images, changing containers or editing project files. Registry metadata access
may be needed. Checking is distinct from applying an update.

For a published image, the intended comparison must correspond to the image
target the applicable Docker/Compose pull would select, rather than a guessed
platform or unrelated image. Selection must account for the actual Engine,
image store and effective pull request, including omitted versus explicit
platforms and architecture variants such as amd64 v2/v3. Follow an established
Docker-selected fallback rather than a guessed or universal variant rule.
If that target cannot be established accurately,
the check must report an explicit inconclusive result rather than claim a
verified current or available result. This is a requirement, not evidence that
the current product or source plugin can determine every target.

**Approval:** On 2026-11-24 the owner selected check-only as the default and
requested accurate correspondence with Docker pull logic. The owner also raised
optional pull-on-check, rebuild-on-update and base-image preparation settings,
potentially with global defaults and stack overrides; their detailed effects and
precedence remain to be decided except for the bounded pull-on-check scenario
in UPD-002. The owner reiterated that architecture variants must match actual
Docker selection, specifically to avoid the source plugin's reported issue.

**Source provenance:** Source UPD-CHECK-11/12/13 individually approve pull-target
correspondence and explicit unknown on uncertain selection. Other source
UPD-CHECK rows remain separately qualified; source approvals are not wholesale
adoption. The Compose Specification defines build and pull-policy behavior, not
a manager's update checker.

**Enforcement:** An internal read-only checker has focused fixture coverage for
configured published-image references and each observed physical container's
immutable Docker image ID. It fetches public registry manifests/configuration
without downloading layers or invoking Docker writes. Initial platform support
is Linux/amd64 without variant or OS-feature selection; ambiguous indexes,
variant alternatives, other platforms and registry failures are inconclusive.
The checker uses the service platform or, when absent, the resolved
`DOCKER_DEFAULT_PLATFORM`, before falling back to the Engine platform.
Build-based and non-pullable services are explicitly unsupported.
An authenticated, CSRF-protected manual check is admitted to the shared action
queue from the stack drawer's Updates tab. The worker resolves a registered,
available project in the current root at execution time, including
inactive-profile definitions without deploying them. Protected job-time
observations and outcomes drive shared queued/running status and the latest
completed result. Incomplete checks are identified as failures/partial results.
Raw Compose/Docker errors and resolved environment values are not rendered.
Automatic regular scheduling and result reconciliation are not implemented.
Anonymous metadata retrieval from a public Alpine image was exercised; live
registry/Docker pull parity, exact future pull invocation and broader platform
support remain unverified. No universal SDK/CLI compatibility is claimed.

### UPD-002: Pull-On-Check Prepares Without Applying

When pull-on-check is enabled for a check and an existing container uses image A
while that check accurately identifies newer published image B, download B
without recreating or starting that container. Report B as ready to apply only
after a successful pull establishes that B was obtained. A failed, uncertain or
different pull must not be reported as B ready to apply; preparing an image is
not the same as applying it to the container.

**Approval:** On 2026-11-24 the owner selected this preparation-only outcome
for the stated existing-container scenario. Pull-policy precedence, check
scheduling, base-image preparation, and other target and failure cases remain
to be refined. UPD-003 separately records setting inheritance.

**Source provenance:** Direct standalone owner decision. Source UPD-CHECK
distinguishes container, local and remote image evidence; this decision does
not adopt its whole contract or claim the plugin has a pull-on-check setting.

**Enforcement:** Not implemented or verified.

### UPD-003: Pull-On-Check Setting Inheritance

Pull-on-check has a global default, initially Off, and a per-stack choice of
Use global default, On or Off. An explicit stack choice remains explicit when
the global default changes; a stack using the default follows the current
global setting. This preference applies to the bounded UPD-002 behavior.

**Approval:** On 2026-11-24 the owner selected global-default plus per-stack
inherit/on/off for pull-on-check. This does not decide the corresponding
settings for rebuilds or base images, when a queued check captures settings,
or how preferences are stored and edited.

**Source provenance:** Direct standalone owner decision. Source BOU describes a
similar inheritance model for a different rebuild-on-update preference, not
an existing pull-on-check requirement.

**Enforcement:** Not implemented or verified.

### UPD-004: Rebuild-On-Update Default

The initial default for proactive rebuild-on-update is Off. With that default,
the manager does not request an extra proactive build solely because an
eligible service has a build recipe. The user can enable proactive rebuilding
when needed.

Off is not an absolute prohibition on building. Explicit Compose build policies,
fallback behavior, build scope and base-image freshness are separate decisions.
UPD-005 separately records setting inheritance.

**Approval:** On 2026-11-24 the owner selected Off as the initial default for
proactive rebuilding during Update.

**Source provenance:** Source BOU-01 records an Off global default and BOU-07
distinguishes proactive build requests from other build behavior. Source
decisions and fallback mechanisms are not wholesale standalone approval.

**Enforcement:** Not implemented or verified.

### UPD-005: Rebuild-On-Update Setting Inheritance

Rebuild-on-update has a global default and a per-stack choice of Use global
default, On or Off. An explicit stack choice remains explicit when the global
default changes; a stack using the default follows the current global setting.
Changing this preference does not itself run an update or build.

**Approval:** On 2026-11-24 the owner selected global-default plus per-stack
inherit/on/off for rebuild-on-update. When a queued update captures settings
and how preferences are stored and edited remain open.

**Source provenance:** Source BOU-02 describes the same three-state choice,
approved for the source plugin. This standalone decision does not adopt its
complete save, fallback or execution policies.

**Enforcement:** Not implemented or verified.

### UPD-006: Pull-On-Check For A Newer Build Base

When pull-on-check is On, an app was built from base image A, and the check
accurately identifies a newer base B without an explicit Compose policy
conflict, use the same setting to download B. Downloading B alone does not
rebuild the app or update its container; report that the base is downloaded
and a rebuild is required, not that an application update is ready to apply.

When `build.pull: false` is explicit, do not automatically download the newer
base during the check even if pull-on-check is On. The check may report the
newer base and explain why it was not downloaded. This is a conservative manager
policy; Compose's option governs pulling during a build and does not itself
prohibit a separate pull. Deliberate manual pulls remain a separate decision.

**Approval:** On 2026-11-24 the owner selected the shared pull-on-check setting
for this scenario, rather than a separate base-download setting. The owner
subsequently confirmed the conservative no-automatic-pull rule for explicit
`build.pull: false`.

**Source provenance:** Source UPD-CHECK-05 distinguishes base freshness from
application-image readiness. This standalone decision does not approve the
whole proposed source requirement or its build-base detection approach.

**Enforcement:** Not implemented or verified. Base identification, other
Compose policy conflicts, failures and unsupported build contexts remain to
be refined.

### UPD-007: Manual Update Does Not Deploy A New Profile Service

When a stack has an existing running web service and a worker in the same
selected profile has never been deployed, a manual Update may update the
existing web service but must not create or start the worker. Deploying the
additional service is a separate Up action; profile selection alone does not
authorize Update to create it.

**Approval:** On 2026-11-24 the owner selected this outcome after reviewing the
same-profile example. Existing stopped services, previously deployed services
whose containers were removed, Force Update, other profile choices and exact
execution-time eligibility remain separate decisions.

**Source provenance:** Source UPD-RUN-13 individually approves excluding
never-deployed services from Update and Force Update. Source STK-PROFILES-05
proposes existing-container scope rather than saved-profile targeting; that
broader source proposal is not adopted wholesale by this scenario.

**Enforcement:** Not implemented or verified.

### UPD-008: Manual Update Of A Separately Stopped Service

When a stack has a running web service and a separate existing importer
container that was deliberately stopped, ordinary manual Update may prepare
the importer's newer image but must leave that stopped container unchanged.
Successful image preparation is not an applied container update.

**Approval:** On 2026-11-24 the owner selected preparation without changing or
starting the stopped container for this scenario. An explicit opt-in to start
stopped containers, mixed-state replicas, image
preparation failures and exact eligibility remain separate decisions.
UPD-011 separately records the entirely stopped stack scenario.

**Source provenance:** Source UPD-RUN-27 individually approves preparation
without changing a separately stopped service by default, with separate
include-stopped consent. This standalone decision does not adopt that opt-in
or the rest of the source's Update policy.

**Enforcement:** Not implemented or verified.

### UPD-009: Separate Service And Stack Action Scope

A targeted update-and-start action is a service-level action, not an action
against an arbitrary individual container. A Pull & Up action is
stack-level and must not be presented as though it only targets that service.
The owner's suggestion to always show the stack action is tentative.

**Approval:** On 2026-11-24 the owner distinguished a targeted service action
from the stack-level Pull and Up action. Exact availability, naming, replica
effects, other confirmation details and first-slice inclusion remain to be
decided. UPD-010 separately records dependency behavior.

**Source provenance:** Source OPS-LIFE-04 proposes image-preparing Up with
deployment scope, potentially including undeployed services. Source OPS-LIFE-13
individually approves a bounded service-isolation guarantee; that complete
source requirement is not adopted by this scope distinction alone.

**Enforcement:** Neither action is implemented or verified.

### UPD-010: Native Dependencies For Service Up

The service-level update-and-start action follows native Compose Up dependency
behavior rather than suppressing dependencies solely to isolate the selected
service. Before confirmation, clearly warn that dependencies may also be
changed. This does not imply that every dependency is healthy: Compose's
configured dependency conditions determine the applicable wait behavior.

**Approval:** On 2026-11-24 the owner selected native dependency behavior for
the reviewed service action. The particular confirmation layout, replica scope,
errors, and exact outcomes for stopped or unhealthy dependencies remain open.

**Source provenance:** Compose Specification `workload_spec.md` distinguishes
started, healthy and successfully completed dependency conditions. Source
OPS-LIFE-13 approves service isolation for the plugin; this standalone decision
deliberately selects native dependency behavior instead for this action.

**Enforcement:** Not implemented or verified. The CLI's available `--no-deps`
option is not evidence that the chosen SDK or any current implementation
fulfills this requirement.

### UPD-011: Manual Update Of An Entirely Stopped Stack

When all existing containers in a stack are stopped, manual Update attempts
to prepare eligible images where applicable, respecting applicable Compose
policies and update preferences. It leaves the stopped containers unchanged
and does not create or start services. Report successful preparation as
prepared, not applied; do not report failed preparation as successful.
Starting or reconciling services remains a separate Up action.

**Approval:** On 2026-11-25 the owner selected preparation without starting
containers for an entirely stopped stack. Exact image eligibility, profiles,
build and pull policy precedence, and failure handling remain to be refined.

**Source provenance:** Direct standalone owner decision, extending the
stopped-container direction in UPD-008 without adopting the full source
UPD-RUN-27 policy.

**Enforcement:** Not implemented or verified.

### UPD-012: Stop Stack Update After Image Preparation Failure

When a manual Update of a running stack prepares images for two services,
and one image downloads successfully while the other fails, stop before
changing either service's containers. Report the preparation failure and
which image was already prepared; keep the successfully downloaded image.
Prepare before applying in this scenario so the failed preparation cannot
result in a partial container update. A later failure during container
application is not covered by this guarantee and does not imply rollback.

**Approval:** On 2026-11-25 the owner selected stopping before container changes
for this two-service image-download failure. Other preparation failures,
concurrency, cancellation and other application-phase failure handling remain
open; UPD-013 records a separate application failure scenario.

**Source provenance:** Direct standalone owner decision; no broader source
update-execution policy is adopted.

**Enforcement:** Not implemented or verified.

### UPD-013: Application Failure After Partial Update

When a manual stack Update has changed one service and another service fails
during application, do not terminate an in-progress Compose operation solely
because of that failure. Let it finish; it may make further changes while
doing so. After the operation finishes, stop further manager-initiated update
work, report the job as failed with partial changes, and refresh observable
stack state. Observed state is not proof of every effect or of rollback. Do not
automatically roll back the completed changes.

**Approval:** On 2026-11-25 the owner selected stopping further work and
reporting partial failure, with the explicit qualification that an in-process
Compose operation must be allowed to finish. Explicit user-requested Force
stop remains governed separately by OPS-010. Other application failures,
timeouts and recovery mechanics remain open.

**Source provenance:** Direct standalone owner decision; no broader source
update-execution policy is adopted.

**Enforcement:** Not implemented or verified.

### UPD-014: Select Runtime Targets At Start And Narrow Before Application

For ordinary manual Update, determine eligible existing running targets when
the job begins execution, using its OPS-017 saved resolved configuration rather
than freezing runtime eligibility at submission. A preceding queued Up can
therefore make a target eligible before Update starts, subject to the existing
scope and stopped/never-deployed protections.

After image preparation and before application, check runtime eligibility again
and only narrow the application targets. Leave a target that was stopped during
preparation unchanged and report that its update was not applied. Do not expand
application to targets that started only during preparation. Preparing eligible
images for stopped services remains allowed under UPD-008/011; preparation is
not an applied container update.

This does not re-resolve current Compose files or replace the confirmed
snapshot. Exact profile/dependency scope, mixed running/stopped replicas,
container replacement/identity checks and races during application remain to
settle or verify. Observing a running state is not a lock against external
Docker clients.

**Approval:** On 2026-11-26 the owner selected execution-start target selection
followed by narrowing-only revalidation before application. The reviewed
example allows a queued Up to start web before Update begins, but leaves web
stopped if someone stops it during image preparation. No expansion to targets
started during preparation was approved.

**Source provenance:** Direct standalone owner selection of the bounded runtime
timing proposal; source-plugin execution-time scope is not adopted wholesale.

**Enforcement:** The internal Update executor selects observed running copies
at execution start and revalidates the complete service replica set after image
preparation. It excludes stopped, replaced, added or otherwise changed service
sets before using the bounded service-level SDK application. Production wiring
and protection against concurrent external Docker clients are not implemented.

### UPD-015: Include Defined Running Services From Inactive Profiles

Ordinary manual stack Update includes an otherwise eligible existing running
service that remains defined in the confirmed configuration, even when its
profile is inactive in that snapshot. Use UPD-014's execution-start selection
and narrowing-only revalidation. Retain the inactive service definitions needed
for this selection in the saved snapshot.

This is an explicit Update-specific targeting rule, not permission to deploy
other members of the service's profile. Never-deployed and stopped services
remain protected by UPD-007/008/011. Up continues to follow its confirmed
profile selection. Services absent from the confirmed configuration are not
implicitly adopted by this rule. Dependency and mixed-replica handling remain
separate from this profile boundary.

**Approval:** On 2026-11-26 the owner selected including a running worker that
remains defined in Update's confirmed snapshot despite its inactive profile,
without creating or starting other inactive-profile services.

**Source provenance:** Direct standalone owner selection. Compose Specification
`15-profiles.md` permits explicit service targeting to activate its profile;
it does not require this manager Update policy or prove executor support.
Source STK-PROFILES-05's broader proposal is not adopted wholesale.

**Enforcement:** The internal executor explicitly enables only selected
inactive-profile services, then narrows the project model to those targets.
Focused SDK-model and fake-Engine tests cover this boundary. Application startup
now configures the guarded executor when Docker is available; public action
admission/UI and live Engine behavior remain unverified.

### UPD-016: Prepare Eligible Images Across All Defined Services

Ordinary manual stack Update prepares eligible images referenced by all
services defined in its saved confirmed configuration, including services in
inactive profiles, stopped services and never-deployed services. Preparation
respects explicit Compose policies under RES-007 and confirmed update
preferences, including applicable build/rebuild policy. This broadens
preparation scope, not container application scope.

Prepare the applicable image for the configured reference on the target Docker
engine, not merely save update-available metadata. Do not rewrite image
references, replace pinned tags/digests with `latest`, or claim an image is
ready when preparation failed or was ineligible. UPD-012's reviewed preparation
failure barrier remains applicable; UPD-017 distinguishes failures for services
outside application scope.

Leave stopped containers unchanged and do not deploy missing services. A later
Up/create can use prepared images according to its own confirmed configuration
and Compose policies. Native Start remains restart of existing containers, not
application of the prepared image. This is not automatic pending-update
application on Start, image pinning for future jobs, or a guarantee that images
survive external pruning. Build-only services and other exact preparation
eligibility still require policy/support verification; do not claim all
services became ready merely because the action succeeded for others.

**Approval:** On 2026-11-26 the owner requested preparing the latest applicable
images for all potential services so their next start can be up to date. After
the Up-versus-native-Start distinction was explained, the owner selected
preparing now for the next Up/create while leaving native Start unchanged,
respecting configured image references and existing build/pull policies.

**Source provenance:** Direct standalone owner direction and clarification,
extending preparation beyond the stopped-service scenarios without wholesale
source-plugin Update adoption.

**Enforcement:** An internal preparation boundary invokes the Docker
pull primitive for defined active and inactive services with an image and no
build or provider. Omitted or `always` policies pull; explicit `never` uses
only a verified local image, and `missing`/`if_not_present` uses a verified
local image or pulls when absent, including the `latest` exception. Ambiguous
local platform evidence fails rather than claiming readiness or pulling
speculatively. It uses the saved platform or saved default platform, checks
Engine identity and records per-service prepared, failed, unsupported or
uncertain results. Timed policies, builds, models and dependent-image
arrangements remain unsupported. Shared references with conflicting policies
or platforms are refused together. Focused fixtures cover targeting, failure and the Docker HTTP boundaries. An
opt-in internal scheduler executor persists preparation and application results
with the job outcome; production startup and presentation are not wired.
UPD-031 bounds result payloads under pressure; ordinary retention expiry and
public presentation remain unimplemented. Live pull, full Compose policy
fidelity, production application and UI integration remain unverified or
absent.

**Diagnostic follow-up (2026-12-15):** Future pull progress can report a
bounded reason for an uncertain Docker response without treating the image as
prepared or exposing raw transport errors. The classification is evidence
about the observed response, not a definitive diagnosis of Docker's final
image state. Existing output may lack this detail. This does not change the
preparation barrier, retry behavior or transport timeout; see
[verification](../verification.md#image-pull-uncertainty-diagnostics).

**Pull response timeout amendment (2026-12-15):** The owner selected a
two-minute response-header timeout for image pulls only, instead of the prior
five-second limit. This is not a whole-download timeout. A timeout remains an
uncertain preparation outcome, does not automatically retry, and preserves the
existing application barrier. Other Docker request and streaming timeouts are
unchanged. This choice does not establish the cause of the earlier uncertain pull.

### UPD-017: Non-Application Preparation Failures Do Not Block Ready Targets

After UPD-014's runtime revalidation, ordinary manual Update may apply its
remaining eligible targets only if every application target's required image
preparation succeeded. If preparation failed for any of those targets, preserve
UPD-012's barrier: do not change any application target's containers and report
the preparation failure. Successfully prepared images remain available.

A preparation failure for a service outside application scope, such as an
inactive never-deployed worker, does not by itself block applying the ready
running targets. Prominently report the failed preparation and distinguish
the applied target updates from incomplete preparation. Do not report the
entire job as wholly successful or all services as ready. The failed service
remains undeployed or unchanged; this does not authorize a retry that expands
application scope.

This settles the running-web/never-deployed-worker example, without changing
UPD-013's partial application-failure behavior or promising automatic rollback.

**Approval:** On 2026-11-26 the owner selected applying web after its preparation
succeeds despite a non-application worker's download failure, with prominent
failure and incomplete-preparation reporting. Preparation failure of an
application target continues to block all container application. On 2026-12-07
the owner selected a distinct `partial` terminal outcome when eligible services
apply but non-target preparation fails; this outcome records applied services
and does not pause the stack's action lane.

**Source provenance:** Direct standalone owner selection, extending the broader
UPD-016 preparation scope without superseding UPD-012's two-application-target
failure barrier.

**Enforcement:** The internal Update executor blocks application if a
revalidated target's image preparation did not succeed, but may apply eligible
services despite a non-target preparation failure. It records `partial` with
applied-service and preparation details; this terminal state does not pause the
action lane. User-facing reporting is not wired.

### UPD-018: Guarded Running-Copy And Dependency Application

Ordinary manual Update applies only eligible running container copies under
UPD-014, including eligible inactive-profile services under UPD-015. If any
existing non-one-off replicas of a service are running/stopped mixed when Update
begins, skip that entire service: do not recreate or start any of its replicas.
Continue independently with other eligible services. Prepare images as
specified by UPD-016, but do not report the mixed service as applied.

Recheck the service's complete existing replica set before application. If a
replica stops, starts, is replaced, is added or disappears during preparation,
skip that whole service rather than applying a service-scoped Compose Up to a
changed set. For an eligible all-running service, constrain Compose Up to its
observed replica count. Do not expand application through dependencies into
stopped, missing or otherwise excluded services.

If the selected executor cannot safely preserve that application boundary,
explicitly decline the affected application rather than starting protected
containers or claiming success. Report what was prepared, applied or not
applied. This does not weaken UPD-012/017's preparation barrier or UPD-013's
partial-failure reporting.

Preparation follows confirmed build/pull preferences and explicit Compose
policies; do not silently fall back in a way that bypasses them. Unsupported
preparation/targeting is reported, not treated as ready. Native service Up
dependency behavior under UPD-010 remains a distinct action scope, not a reason
to turn ordinary Update into Up. Automatic updating is deferred.

**Approval:** On 2026-11-26 the owner approved guarded running-copy-only Update,
no dependency scope expansion and explicit refusal where safe execution is
unsupported, as part of the remaining prototype policy package. On 2026-12-07
the owner amended the mixed-replica case to skip the entire mixed service while
allowing other eligible services to proceed. This bounded decision adopts only
the observed mixed-service skip rule, not the source plugin's include-stopped
option or other execution policies.

**Source provenance:** Direct standalone approval and amendment. The local
Compose plugin at `495e46b5839c962a28cdea4675c400de4616c56f` independently skips
mixed running/stopped services by default; that observation motivated the
amendment but does not transfer its broader contract or implementation.

**Enforcement:** Internal preparation excludes mixed services and any service
whose complete replica set changes during image preparation. An internal SDK
boundary narrows application to explicit services, discards unneeded project
resources, disables dependency expansion, pins observed scale and uses
`pull_policy: never`. Production wiring and external-client safety remain
unverified.

**Verification (2026-12-07):** Focused runtime, action and migration tests,
including race tests for those packages, passed. `make docs`,
`make check-contracts`, `make check-docs`, `make check-security` and
`make check-container` passed. `make check` passed its Go, unit and HTTP stages
but two unrelated WebKit timeline-layering browser cases timed out; they also
timed out when run in isolation. The other 181 browser cases passed and 9 were
skipped. No UI or browser-test files changed in this slice.

**Live verification (2026-12-07):** On Linux/amd64, Docker Engine 29.5.3
and Compose SDK v5.8.1, the opt-in guarded Update test used a unique fixture
project and locally built image. Two running replicas converged to the new
image; mixed replicas, a stopped dependency and a never-deployed service stayed
unchanged. Stopping a replica between the two preparation snapshots caused the
entire service to be skipped. `make check` timed out in the unrelated metrics
race suite while blocked in SQLite fsync; a separate full metrics race-suite
rerun passed. The separately run browser suite had 181 passes, 9 skips and the
same two WebKit timeline timeouts recorded above. The live test does not verify
registry pulls, every Compose configuration, production scheduling or
external-client races after the final snapshot.

### UPD-019: Regular Read-Only Checks Cover Available In-Root Stacks

Regular read-only image checks cover all available registered stacks within the
current discovery root, including inactive stacks. Activation is not required
for inspection under PROJ-002, and a check does not activate a stack. Projects
outside the current root or marked unavailable are outside this regular-check
scope.

Inclusion does not establish that every image can be checked successfully.
Invalid Compose inputs, unsupported services/platforms and registry failures
remain explicit rather than becoming current-image results. UPD-001's check-only
and accurate-target boundaries remain applicable. Regular checking does not
authorize image preparation, container application or automatic updates; manual
Update retains its independent activation, eligibility and safety requirements.

UPD-020 records the initial interval and its Settings home; UPD-021 records
new-install enablement, UPD-022 existing-install enablement and UPD-023 first
dispatch, UPD-024 restart timing, UPD-025 same-stack overlap, UPD-026
failed-check presentation and UPD-027 stale-evidence action availability.
OPS-022 places image checks in the shared action queue and worker limit. Other concurrency, evidence retention and
freshness/invalidation and exact inline presentation remain to refine. This
scope decision does not authorize scheduler implementation.

**Approval:** On 2026-12-04 the owner selected all available stacks in the current
discovery root rather than activated-only or per-stack opt-in checking, after
requesting regular checks and an inline Update affordance on the main stacks
list. Only the stated checking scope was settled; the proposed row layout and
other scheduling policies were not approved by that selection.

**Source provenance:** Direct standalone owner selection. The source plugin was
mentioned as workflow inspiration, not as approval of its scheduling defaults
or implementation.

**Enforcement:** Not implemented or verified. Existing checks remain on-demand
and request-local; no regular-check scheduler or retained list evidence exists.

### UPD-020: Initial Six-Hour Check Interval Managed In Settings

The initial configured interval for regular checks is six hours. The interval
is configurable through the application's Settings pages rather than adding a
configuration form to the dashboard. A manual check remains available between
regular runs. [LIVE-012](live-state.md#live-012-categorized-settings-own-discovery-configuration-and-scan)
owns the shared categorized Settings presentation.

This is a starting default, not a fixed permanent cadence. UPD-019 owns project
scope and UPD-001 owns check-only effects. Selecting or saving the interval does
not authorize image preparation, container application or automatic updates.
UPD-021 and UPD-022 record initial enablement; UPD-023 and UPD-024 record
first dispatch and restart timing. Interval bounds, concurrency,
retained evidence and exact Settings navigation/controls remain to refine.

**Approval:** On 2026-12-04 the owner accepted six hours as a starting interval,
required a Settings page for this configuration, and requested expanding
Settings so new configuration does not accumulate in unrelated UI locations.
This does not approve unspecified scheduling lifecycle or execution behavior.

**Source provenance:** Direct standalone owner response. No plugin schedule,
defaults or Settings implementation is adopted by this decision.

**Enforcement:** The internal preference store initializes a six-hour interval
for new and upgraded databases and persists changes. It is not connected to
Settings or a scheduler; regular checks are not implemented.

### UPD-021: Regular Checks Enabled By Default On New Installations

On a new installation, regular read-only image checks are enabled by default
once a discovery root and available registered stacks exist. UPD-019 owns the
in-root project scope, including inactive stacks; UPD-020 sets the initial
six-hour interval and its Settings home. Settings must offer an Off control
for regular checking.

This does not request a discovery scan, activate projects or apply updates.
Check-only effects and explicit unsupported/inconclusive results remain under
UPD-001. Automatic application is not enabled by this preference.

UPD-022 separately records existing-install behavior, UPD-023 first dispatch and
UPD-024 restart timing. Concurrency and the effect of setting changes on
in-flight checks remain to refine except for UPD-025's same-stack duplicate
request boundary. Enablement does not imply a
background-scanning policy.

**Approval:** On 2026-12-04 the owner selected On for regular image checks on new
installations, with a six-hour default and an Off control in Settings, after
the new-install scope and separate upgrade/first-run timing decisions were
explicitly stated.

**Source provenance:** Direct standalone owner selection; no plugin default or
automatic-update policy is adopted.

**Enforcement:** The internal preference store defaults to On and persists the
preference. It is not wired to Settings or a scheduler, and does not start
checks.

### UPD-022: Existing Prototype Installations Default Regular Checks On

When an existing installation upgrades without a regular-check preference, it
defaults to On, like a new installation under UPD-021. The Settings Off control,
six-hour initial interval and read-only scope remain the same. This does not
authorize discovery scans, image application or automatic updates.

**Approval:** On 2026-12-04 the owner chose On rather than Off or a prompt for
existing installations without a setting, noting that this is a pre-0.1.0
prototype with no stable release and only one current user. This does not settle
concurrency or evidence freshness.

**Source provenance:** Direct standalone owner selection, not an adoption of
plugin upgrade behavior.

**Enforcement:** Database migration initializes the internal preference to On
for installations without it. It is not wired to Settings or a scheduler.

### UPD-023: Check When Stacks First Become Eligible

When regular checks are enabled and available registered stacks first become
eligible under UPD-019, initiate their first regular check immediately rather
than waiting the configured interval. Newly found eligible stacks are also
checked right away and then join the other stacks in the bulk scheduled check.
This does not scan for projects, activate stacks or apply updates. Check failures
and unsupported targets remain explicit.

**Approval:** On 2026-12-04 the owner chose an immediate first check when stacks
first become eligible, rather than waiting six hours, to make evidence available
sooner. The owner clarified that newly found stacks are checked immediately and
then join the bulk schedule. UPD-024 records restart timing; concurrency and
evidence freshness remain separate decisions.

**Source provenance:** Direct standalone owner selection; no plugin scheduler
or lifecycle implementation is adopted.

**Enforcement:** Not implemented or verified. No regular-check scheduler exists.

### UPD-024: Preserve The Regular Check Schedule Across Restart

Preserve the regular-check schedule across app restarts. If the next check is not
yet due, wait the remaining time; if it is overdue, check promptly rather than
waiting a fresh interval. Restart alone does not require an immediate check
when the scheduled time has not arrived.

**Approval:** On 2026-12-04 the owner chose preserving the schedule and checking
promptly if overdue over checking on every restart or restarting the interval.
The decision does not specify concurrency, missed-run replay, evidence freshness
or behavior when schedule state cannot be recovered.

**Source provenance:** Direct standalone owner selection, not an adoption of
plugin restart behavior.

**Enforcement:** Not implemented or verified. No regular-check scheduler exists.

### UPD-025: Show Shared Checking Status And Refuse Stale Duplicate Requests

While a regular check is running for a stack, its manual Check control shows a
non-actionable checking status in all open browsers and stays synchronized with
the shared check state. If a stale page nevertheless sends a manual request for
that same stack, the server refuses the duplicate, warns that a check is
already running and synchronizes that browser to the running status. The
original check continues; the duplicate does not start another check.

**Approval:** On 2026-12-04 the owner clarified that the Check button should
become a checking indicator across browsers, and accepted refusal and warning
for a stale duplicate request rather than joining it silently. This does not
settle transport, result retention, other concurrency or scheduler policy.

**Source provenance:** Direct standalone owner decision, not an adoption of
plugin coordination behavior.

**Enforcement:** The Updates tab reads shared pending/running check jobs,
disables the manual control while a check is active and polls every five seconds
while its drawer is open, including when idle. A matching status revision
returns HTTP 204 so unchanged results and expanded details are not replaced.
Visible status is scoped to the current discovery root and Docker engine. A
stale manual request is refused when a regular check is already running; the
store returns that job for synchronization rather than adding another check.
Check completion revalidates the discovery revision and project membership in
the same transaction that records the outcome and observations. Regression
tests were added; SQLite-backed tests and browser checks were not run for this
follow-up. Regular scheduling is not implemented, so its overlap scenario and
full cross-browser behavior remain unverified.

### UPD-026: Retain Earlier Evidence When A Regular Check Fails

If a regular check fails after an earlier check reported that a stack's
published image differs, retain the earlier result in the list with its original
checked time and a clear stale and failure indication. Do not present the
earlier result as a fresh successful check.

**Approval:** On 2026-12-04 the owner chose retaining the earlier result as
stale rather than clearing it when the subsequent automatic check fails.
UPD-027 records the availability of Update in this scenario, and UPD-029
addresses mixed service results. Other invalidation cases and retention limits
remain undecided.

**Source provenance:** Direct standalone owner selection, not an adoption of
plugin result-retention policy.

**Enforcement:** Completed per-copy checks now retain an earlier positive result
as stale when a later result cannot reverify that copy. The result view preserves
the original check time and labels the latest result as incomplete where
applicable. Regular-check scheduling remains unimplemented.

### UPD-027: Allow Update From A Prior Positive Result After Check Failure

When a subsequent regular check fails and UPD-026 retains an earlier result
showing an available update, the inline Update action may remain available.
The earlier result must still show its original checked time and stale/failure
indication. A failed check without that prior positive result does not itself
establish update availability.

**Approval:** On 2026-12-04 the owner chose to allow Update when a previous check
found an available update, even after a later check fails, rather than disable it
until refreshed. The owner noted that an update may find nothing to change.
This does not override existing confirmation, targeting, eligibility, execution
safety or failure rules, or establish that arbitrary Compose operations are
always harmless.

**Source provenance:** Direct standalone owner decision, not an adoption of
plugin action or stale-evidence behavior.

**Enforcement:** Not implemented or verified. Inline Update and regular-check
evidence do not yet exist.

### UPD-028: Keep Earlier Evidence When The Configured Image Target Changes

When a prior check reports an available update and that service's configured
image reference or platform subsequently changes, retain the earlier result
with its original checked time and clearly mark it stale. Do not imply the
new image target has been checked. The inline Update action may remain
available, subject to its normal confirmation and safety rules. Unrelated
Compose edits do not by themselves invalidate the result.

**Approval:** On 2026-12-07 the owner chose to retain stale evidence and allow
Update rather than require a new check after a configured image-target change.
This does not decide other evidence invalidation, retry, or partial-result
policies, and does not change the confirmed Update configuration. UPD-029
subsequently addresses mixed service and copy results.
On 2026-12-10 the owner clarified that when a later check successfully verifies
the new target as current for that copy, the old target's stale result is
removed from current results while job outcomes remain. This does not establish
an outcome for an unverified copy or a failed new-target check.

**Source provenance:** Direct standalone owner decision, not an adoption of
source-plugin freshness policy.

**Enforcement:** Observation targets hash only the configured image and
platform. A later successful current result for the copy clears prior positives
for earlier targets; failed or inconclusive verification preserves the old
positive visibly stale. No Update action is offered from this result view.

### UPD-029: Preserve Successful Service Results In A Mixed Regular Check

When a regular check successfully checks some services but other services
cannot be checked, retain the successful service results from that run rather
than treating the entire run as failed. Show the affected services as
inconclusive, or retain an earlier positive result for an affected service
visibly stale with its original checked time and failure indication under
UPD-026. A service failure does not turn its result into a current-image
result. UPD-027 and UPD-028 continue to govern when prior positive evidence
may offer a normally confirmed Update.

The same principle applies when physical copies of one service have mixed
results: keep successful copy results, while showing a failed copy as
inconclusive or retaining its prior positive result visibly stale with its
original checked time and failure indication. Successful evidence for one copy
does not establish the image or update status of another.

UPD-030 covers the reviewed removed-or-replaced-copy boundary. This decision
does not settle unsupported services, interrupted checks, other invalidation,
retry timing or retention limits.

**Approval:** On 2026-12-07 the owner chose to keep successful service results
and mark failed services stale or inconclusive rather than discard the entire
mixed check.
After discussing replicas that can run different image IDs, the owner also
selected retaining successful copy results in a mixed service check.

**Source provenance:** Direct standalone owner decision; no source-plugin
partial-result behavior is adopted.

**Enforcement:** The internal queued checker records job-time per-service and
per-copy observations, including mixed results, atomically with its outcome.
The shared result view reconciles those observations by physical copy and shows
the original check time for retained stale positives. Regular scheduling
remains unimplemented.

### UPD-030: Treat A Removed Or Replaced Copy's Evidence As History

When a physical container copy that previously showed an available update has
been removed or replaced before the next check, retain its old result as
clearly stale historical evidence. That result alone must not enable Update
for the replacement or imply it has been checked. A successful current result
for another copy can still establish availability, subject to normal
confirmation and safety rules. Retain removed or replaced copy history for up
to 24 hours; this limit does not apply to the latest result for an existing
copy or to the stale positive result retained after a failed check.

This decision does not specify how replacement is detected, storage limits,
how unavailable runtime observations are handled, or other evidence
invalidation cases. UPD-028's configured-target-change scenario remains
separate.

**Approval:** On 2026-12-07 the owner chose stale history without enabling
Update for a replacement from the old copy's result alone, rather than
discarding the result or allowing Update based on it. The owner selected up
to 24 hours of removed or replaced copy history.
On 2026-12-10 the owner clarified that the 24-hour period starts when absence
is first observed in a successful Docker snapshot, not at the last successful
check. Docker unavailability alone does not establish removal or start the
removal-history clock. For this release, removal detection uses snapshots
taken during image checks rather than background Docker observations.

**Source provenance:** Direct standalone owner decision; no source-plugin
replacement or evidence-retention policy is adopted.

**Enforcement:** A successful check-time Docker inventory identifies copies
absent from the current snapshot; failed or missing inventories do not establish
removal. Prior positive evidence for an absent copy is labeled historical and
expires from presentation 24 hours after the first observed absence. Status
polling refreshes at the next evidence expiry without replaying history on every
unchanged poll. No Update action is offered from this result view.

### UPD-031: Update Result Storage Under Pressure

When storage pressure requires reclaiming detailed manual Update results,
discard the oldest completed Update details first. Retain the job's outcome
independently and indicate that its details are unavailable; do not imply that
the Update was wholly successful or that its details never existed. Protect
details for unacknowledged unknown outcomes. After acknowledgement, those
details may be evicted under pressure; the outcome remains unknown. If enough
space cannot be made available without discarding protected evidence, wait or
explicitly reject a new Update before execution rather than losing its result
after mutation.

Start with a total budget of 32 MiB for stored Update-result payloads and
reserve up to the existing 1 MiB per-result limit for each running Update
before execution. This is a payload budget, not a hard SQLite database, WAL
or filesystem quota. It is separate from the command-output budget.

This decision concerns Update preparation/application result details, not
command output or image-check evidence. OPS-012 separately owns completed-job
history, and OPS-005 owns command output. Ordinary expiry and the exact waiting
or rejection mechanism remain undecided.

**Approval:** On 2026-12-07 the owner selected discarding oldest completed
Update details under pressure, retaining the job outcome and indicating
unavailable details, with protection for unacknowledged unknown outcomes. The
owner then selected the proposed starting 32 MiB payload budget and per-running
Update reservation, and allowed acknowledged unknown details to be evicted
under pressure without changing the unknown outcome.

**Source provenance:** Direct standalone owner decision; no source-plugin
result-retention policy is adopted.

**Enforcement:** The internal queue atomically reserves result capacity before
starting Update. It marks and evicts oldest completed details first, followed by
acknowledged unknown details ordered by job creation time; existing unknown
records do not retain a completion timestamp. Unacknowledged unknown results are
protected. A capacity-blocked Update stays pending with an explicit queue notice
while independent jobs can proceed. Readers distinguish evicted details from
results that were never recorded. Oversized application reports are refused
before Compose application. The work-in-progress action-output view shows the
retained outcome and, when available, applied and skipped services and image
preparation status; evicted details are explicitly identified. Ordinary
expiry, regular-check scheduling and full result-detail presentation remain
unimplemented. Production startup wires the guarded Update executor and
accepted-job progress view.

**Verification (2026-12-07):** Focused action and migration tests cover exact
budget accounting, concurrent reservations, rollback, protected and acknowledged
unknown results, recovery, and oversized reports. The guarded Update live-Docker
fixture passed after the report-size preflight was added. `make check` passed
its Go, build, unit and HTTP stages but had four browser failures: two previously
reproduced WebKit timeline timeouts, one WebKit observability timeout and one
Chromium sidebar scrolling failure. The latter two passed in isolated reruns;
179 browser cases passed and 9 were skipped in the full run. These checks do
not verify production wiring, ordinary expiry or public presentation.

### UPD-032: Image Check Evidence Under Storage Pressure

Start with a 32 MiB aggregate budget for stored image-check observation
payloads, separate from Update results and command output. Reclaim the oldest
unneeded observation details first, preserving job outcomes and the evidence
required by UPD-026 through UPD-030. If protected evidence leaves insufficient
capacity, explicitly wait or refuse a new check rather than discard protected
evidence. The budget limits payloads, not SQLite, WAL or filesystem overhead.

**Approval:** On 2026-12-10 the owner selected this protected budget and chose
per-container reconciliation before release over limiting cleanup to exact
duplicates. The selection authorizes the connected reconciliation and bounded
cleanup slice, not unrelated scheduling or Update behavior. Exact
reconciliation and capacity-handling details must preserve the earlier scoped
decisions; uncovered invalidation and expiry policies remain open.

**Source provenance:** Direct standalone owner decision; no source-plugin
retention policy is adopted.

**Enforcement:** The queued checker can record an identifiable check-time
inventory with its observations; legacy observation arrays remain readable.
Running checks reserve observation capacity before execution, and the store can
evict unprotected observations without deleting job outcomes. When protected
history leaves insufficient room, a pending check waits rather than consuming
unreserved capacity. Reconciled per-copy results are connected to presentation.
Focused non-SQLite reconciliation and UI regressions passed locally; SQLite
storage-pressure and integration regressions passed in hosted CI run
`48626314369` on `ecc9c0c`. Those SQLite-backed tests were not run locally.

### UPD-033: Scope Image-Check History To The Compose Project Name

When a saved project keeps its folder but changes its Compose project name,
checks under the new name use a separate image-evidence identity. The Updates
view shows observations for the current name only; it does not carry prior-name
positives into the current results. A successful inventory for the new name
does not establish that old-name containers were removed and does not start
UPD-030's 24-hour removal-history period for them. This decision covers current
result presentation and reconciliation; it does not delete prior job outcomes
or change same-name per-copy history behavior.

**Approval:** On 2026-12-10 the owner chose to hide prior-name results from the
current Updates view rather than show them as stale, unverified history. This
keeps evidence from distinct Compose runtime identities from being attributed
to the current name.

**Source provenance:** Direct standalone owner decision; no source-plugin
identity or history policy is adopted.

**Enforcement:** Status rendering and polling resolve the current Compose name
before selecting completed check results. Completed lookup and observation
replay are scoped to that name, while pending/running shared jobs and unnamed
pre-start failures remain visible; the name is part of the polling revision so
a rename invalidates an existing result fragment. SQLite-backed regressions
cover completed lookup, active-job visibility, and polling after a rename. The
history regression passed in hosted CI run `48626314369` on `ecc9c0c`; the
lookup and polling regressions passed in hosted CI run `48634781079` on
`94ffa55`.

### UPD-034: Clear Manual Check And Update Entry Points

Offer Check for updates and Update as the two main update actions. Choosing
Update opens a clear confirmation rather than immediately executing it. After
confirmation, show the job's queued or running status and its actual final
outcome; accepting a job is not completion. Preserve the existing
configuration-change reconfirmation and other approved safety boundaries.

Before queueing, the confirmation identifies the stack and explains that
images will be prepared, eligible running services may be updated and stopped
services remain stopped. Actual eligible copies are determined when the job
starts; do not promise an exact target list in advance. Once confirmed and
queued, the job starts when eligible without another user confirmation.
Configuration changes during the initial confirmation still require the
existing comparison before queueing.

Show Update progress in Queue and in the stack drawer. Queue and the drawer's
Overview tab show an overall percentage; the drawer's Updates tab shows a
more detailed breakdown. Calculate overall progress from finished work items
versus known work items, not elapsed time or bytes. Show indeterminate progress
until the item count is known; if additional work becomes known, adjust the
total even if the percentage moves backward. Where simple to implement, use
actual available progress within an item to advance between completed-item
steps. Count each distinct image preparation once, plus one Compose
application item when eligible targets are known; safety checks are part of
the active phase rather than separate items. When an active item has no
reported progress, estimate its partial progress using up to the last 20
successful durations for its work type. For a type without history, use a
fallback appropriate to that type rather than one duration for all work.
Hold back the final 10% of that item's share until it finishes and identify
estimated progress as such. Actual reported progress takes precedence over the
estimate. If progress data becomes unavailable, report it as unavailable
rather than guessing. Specific fallback durations remain to be selected.
Do not equate 100% with a successful outcome.

When an Update finishes with some services updated and others skipped or
failed, retain a partial-result indicator in the stack Overview until the
result is opened rather than immediately returning to a neutral state. Also
retain distinct succeeded, failed or unknown outcome indicators until their
results are opened; an unknown outcome is not success or failure. Opening a
result does not itself resume a safety-paused queue or acknowledge an uncertain
outcome for recovery purposes. Selecting an Update progress or result indicator
in Overview opens the relevant job details in the stack's Updates tab.
Result-open tracking belongs to the signed-in account and survives restarts:
opening a result clears only that account's Overview indicator, not another
account's unread result. Loading results in a hidden tab does not count as opening.
When an Update is running and another is waiting for the same stack, Overview
shows the running Update's progress and a waiting count; Queue shows the jobs
separately. If a later Update starts while an earlier failure remains
unviewed, replace that failure indicator in Overview with the later Update's
status. This does not dismiss the earlier notification or remove its Activity
history.

The result shows detailed per-service outcomes and reasons, including image
preparation and services applied or skipped, based on evidence actually
available to the manager. Do not claim a container was recreated unless that
is known. Show unavailable or uncertain details as such rather than presenting
them as successful or silently omitting them.

Retain a safe per-service outcome summary in Activity after detailed job
results expire, subject to Activity's separately configured retention and
storage policy. Do not copy resolved configuration values or raw command
output into that summary. If details were not available, say so rather than
reconstructing them from unrelated observations.

When an Update finishes, notify the user in the app even if they have left the
stack drawer. The notification links to that job's result and distinguishes
success, partial failure, failure and unknown outcomes rather than guessing
success. Keep the notification across browser and app restarts until dismissed;
opening it marks it read without dismissing it under LIVE-013. The linked
job/result remains subject to its own retention and availability
limits. Dismissal effects on Activity history and the treatment of other
action types remain to be refined; external push and email are not selected
by this decision.

**Approval:** On 2026-12-11 the owner requested only Check for updates and
Update as the main choices, reported that completion and effects were unclear,
selected confirmation followed by status and outcome tracking, selected
an in-app completion notification linking to the Update's result, and chose
detailed per-service outcomes and reasons. The owner selected notification
persistence across browser and app restarts until dismissal, and selected
retaining a safe per-service Activity summary after detailed job expiry.
On 2026-12-14 the owner selected a scope summary in the pre-queue confirmation
and clarified that queued work must not wait for another confirmation when it
becomes eligible to run. The owner selected overall progress in Queue and the
stack Overview, with a detailed breakdown in Updates. The owner selected
finished versus known items for the aggregate and, if simple, using actual
item-level progress between steps. For items without reported progress, the
owner selected an estimate paced by recent timing history grouped by work type,
with a 5-10% item-share buffer until completion. The owner selected sharing
the approach across supported queued actions, not just Update, and selected
holding the last progress value with a Failed status when an action fails.
The owner selected one work item per distinct image preparation plus one
Compose application item when eligible targets are known.
The owner subsequently selected up to 20 successful durations per work type,
a 10% holdback, explicit unavailable progress, and type-specific fallback
durations rather than a single 60-second default. Pull and build work should
have different fallbacks; this does not approve build support in manual Update.
The owner selected retaining a stack Overview indicator for a partially
applied Update until its result is opened, and the same persistence for
distinct succeeded, failed and unknown outcomes. The owner selected opening
the relevant job in the stack's Updates tab from the Overview indicator, and
showing running progress plus a waiting count when Updates overlap in the queue.
The owner selected replacing an earlier unviewed failure indicator in Overview
when a later Update starts.
During Overview integration, the owner explicitly selected per-account
result-open tracking rather than clearing the indicator for everyone.

**Delivery direction:** On 2026-12-14 the owner selected the two-action Update
flow, progress/results and a viewable shared Queue as the first implementation
slice. Persistent notifications and Queue controls follow separately; this
ordering does not revoke their approvals.

**Source provenance:** Direct standalone owner decision. This refines the
presentation of the approved manual Update workflow, not its execution effects.

**Enforcement:** The drawer's Update entry opens a pre-queue confirmation with
the stack and intended scope. Update execution records bounded work-item
milestones through the existing asynchronous output processor when recording
is available; terminal job state remains authoritative. The Updates detail
and Overview views consume the shared aggregate, including explicit unavailable
data and last-served progress freezing after failure or interruption. Overview
records actual Update start order, shows a waiting count and links the exact
job into Updates. Per-account, durable result-open markers clear only that
account's terminal indicator after a visible result is opened; a hidden panel
load does not count. These markers do not acknowledge recovery uncertainty or
resume a queue. The shared Queue view shows the same job-specific Update
aggregate with waiting and terminal states, explicit unavailable data and
last-served freezing; other action types have no percentage yet. Browser
previews use synthetic jobs and are not evidence
of live Update execution. The owner's reported update outcome has not been
established.

## Dependencies

- Depends on [RES](project-resolution.md) for accepted identity and Compose
  inputs, including RES-007's explicit Compose-option precedence over manager
  preferences and RES-010's same-path gate for file-backed manual Update
  application; other target selection and environment details still need review.
- Consumed by [LIVE](live-state.md) for eventual presentation of update evidence.
  Checking and downloaded-image readiness must not be presented as an applied
  container update.
- Consumes [PROJ-002](project-membership.md#proj-002-activation-before-managing-a-discovery-added-stack)
  for UPD-019's permission to inspect inactive stacks without granting mutation
  eligibility.
- Shares a boundary with [OPS](operation-coordination.md) when optional
  preparation or application mutates images or containers. Check concurrency
  and evidence invalidation remain open. OPS-017 owns saved confirmed resolved
  configuration for initial manual Update jobs; UPD continues to own runtime
  eligibility and preparation/application effects, not a frozen Docker state.
- Consumes [OPS-022](operation-coordination.md#ops-022-image-checks-use-the-shared-action-queue)
  for shared queue and worker accounting for manual and scheduled checks, and
  OPS-023 for a scheduled check waiting behind a same-stack mutation and
  OPS-024 for manual Update waiting behind a running check. OPS-025 governs
  queue continuation after a known read-only check failure, and OPS-026
  prioritizes manual actions over pending bulk checks on other stacks.
  OPS-027 specifies current configuration resolution when a queued check starts.
- Shares a boundary with [ACT-001](stack-actions.md#act-001-selected-deployment-scope-for-pull-and-up)
  for stack Pull & Up deployment scope versus manual Update and service actions.

## Acceptance Cases

- A newly installed app, or an existing installation without a regular-check
  preference, defaults regular checking to On at the initial six-hour interval,
  configurable in Settings. This does not discover, activate or update projects.
- The initial regular-check interval is six hours and is adjustable from
  Settings. Manual checks remain possible between runs; saving configuration
  does not apply updates.
- When enabled stacks first become eligible for regular checking, their first
  check starts immediately without scanning, activating or updating them.
  Newly found eligible stacks then join the bulk schedule.
- Restart preserves the schedule: wait the remaining time if not due, and check
  promptly if overdue.
- While a stack's regular check is running, browsers show a non-actionable
  checking status. A stale manual duplicate is refused with a warning and
  synchronized to that status; the original check continues.
- A failed regular check after a published-image difference retains that
  earlier list result with its original checked time and clear stale/failure
  indications, not as a fresh success.
- In that scenario, Update may remain available based on the prior positive
  result; failure alone does not establish an available update.
- Regular-check scope includes available active and inactive registered stacks
  in the current root, excludes unavailable/old-root stacks, and does not change
  activation or apply updates. Uncheckable inputs remain explicit.
- With default settings, a check may query registry metadata but does not pull,
  build, change containers or edit Compose project files.
- If the pull target cannot be determined accurately, the affected comparison
  is inconclusive rather than falsely current or update-available.
- Controlled parity tests must compare checker-selected config identity with
  actual Docker pull selection for supported Engine/store and omitted/explicit
  platform contexts, including applicable amd64 variants and Docker-selected
  fallback. Source inspection alone does not establish parity.
- Detecting or downloading a different image is not, by itself, evidence that
  an existing container was updated.
- When UPD-002 applies, successful preparation of B leaves the container on A
  and reports B ready to apply. Failed or unverified preparation does not.
- With the global pull-on-check default Off, an explicitly On stack is enabled
  and an inheriting stack is disabled. After the global default changes to On,
  the inheriting stack becomes enabled and an explicit Off stack remains Off.
- With the default rebuild-on-update setting and no separately applicable
  build requirement, an Update does not request an extra build merely because
  the service has a build recipe.
- A stack inheriting rebuild-on-update follows changes to the global default;
  an explicitly On or Off stack retains its own choice. Saving the preference
  does not itself build or update the stack.
- Under UPD-006, downloading newer base B does not build the app or change its
  existing container and is reported as requiring a rebuild, not as a ready
  application update.
- With pull-on-check On and explicit `build.pull: false`, a check reports an
  accurately detected newer base but does not automatically download it and
  explains the policy.
- In the UPD-007 same-profile example, manual Update does not create or start
  the never-deployed worker while updating the existing web service.
- In the UPD-008 mixed-service example, image preparation leaves the stopped
  importer container unchanged and is not reported as applied to it.
- If web has two running replicas and one stopped replica when Update begins,
  all web replicas remain unchanged and web is reported as skipped; an
  independent eligible service may still update.
- If an independent service applies while another service is skipped for mixed
  replicas, the completed job reports the applied service and the skipped
  service; it is not paused as a failed action.
- If web applies while a non-target worker's preparation fails, the job is
  `partial`, records web as applied and the worker failure, and does not pause
  the stack's action lane.
- If an eligible service's replica set changes during preparation, no replica
  of that service is applied. Other eligible, unchanged services may proceed.
- A targeted update-and-start choice identifies its service scope and is not
  presented as the same action as stack-level Pull & Up.
- A service-level update-and-start request follows Compose dependency handling
  and warns before confirmation that dependencies may also change.
- A queued Up starts an eligible web target before ordinary Update begins;
  Update can select that running target using its saved configuration.
- If web is stopped during Update's image preparation, application leaves it
  unchanged and reports that it was not updated.
- A target that starts only during preparation is not added to that job's
  application targets.
- A running worker defined in the confirmed snapshot remains eligible for
  Update despite an inactive profile; other never-deployed profile members are
  not created or started.
- Eligible image preparation includes defined inactive-profile and
  never-deployed services without changing their deployment state.
- Preparation retains configured image references and explicit policies. A
  later Up/create may use prepared images; native Start of an existing stopped
  container still uses that container's image.
- Web's preparation succeeds and an inactive never-deployed worker's fails:
  web may update, the worker remains undeployed, and the job visibly reports
  the worker failure and incomplete preparation rather than wholly succeeding.
- If an application target's required preparation fails, no application
  target's containers change even when another target's image is ready.
- With two running copies and one stopped copy, Update changes only eligible
  running copies; if the executor cannot preserve the stopped copy, report
  the declined application rather than silently starting it.
- Update does not start an excluded dependency or bypass confirmed preparation
  policies through an implicit fallback.

## Decisions

- 2026-11-24: Owner selected check-only by default and accurate Docker pull
  target correspondence, including architecture variants. Pull-on-check may
  prepare a detected newer image without applying it under UPD-002; UPD-003
  selects global-default and per-stack inheritance for that preference.
- 2026-11-24: Owner selected Off by default for proactive rebuild-on-update;
  UPD-005 selects a global default and per-stack inheritance. Explicit Compose
  policies, fallback and remaining base-image behavior remain open.
- 2026-11-24: Owner selected the same pull-on-check setting to download an
  accurately detected newer build base in the bounded UPD-006 scenario.
  Explicit `build.pull: false` prevents that automatic base download; this is
  a manager policy rather than an assertion that Compose prohibits other pulls.
- 2026-11-24: Owner selected manual Update of the existing running service
  without deploying a never-deployed service in the same selected profile.
- 2026-11-24: Owner selected preparation without changing a separately stopped
  importer during ordinary manual Update of a stack with a running web service.
- 2026-11-24: Owner distinguished the targeted service action from stack-level
  Pull and Up; always showing the stack action was a tentative suggestion.
- 2026-11-24: Owner selected native Compose dependency behavior, with a warning
  about possible dependency changes, for the service update-and-start action.
- 2026-11-26: Owner selected UPD-014's execution-start runtime selection and
  narrowing-only check before application for ordinary manual Update; saved
  configuration remains fixed under OPS-017.
- 2026-11-26: Owner selected UPD-015's inclusion of defined running
  inactive-profile services and UPD-016's broader image preparation, without
  deploying other services or changing native Start semantics.
- 2026-11-26: Owner selected UPD-017's distinction between non-application
  preparation failures and the barrier for failed application-target preparation.

## Verification

No update checker, preparation setting or update executor is implemented or
verified in this product. Source documentation and bounded source paths were
inspected, not executed or independently verified.
