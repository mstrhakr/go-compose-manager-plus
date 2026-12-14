package actions

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
	"github.com/mstrhakr/go-compose-manager-plus/internal/updates"
)

var (
	ErrUpdateContext          = errors.New("update engine or runtime context could not be verified")
	ErrUpdateUncertain        = errors.New("image preparation outcome is uncertain; no application was attempted")
	ErrUpdateOutcomeUncertain = errors.New("update outcome could not be verified; application may have occurred")
)

type UpdateRuntime interface {
	EngineID(context.Context) (string, error)
	Snapshot(context.Context) (*runtime.Snapshot, error)
	PullImage(context.Context, string, string) error
	LocalImageAvailable(context.Context, string, string) (bool, error)
}

type PreparationStatus string

const (
	ImagePrepared    PreparationStatus = "prepared"
	ImageFailed      PreparationStatus = "failed"
	ImageUnsupported PreparationStatus = "unsupported"
	ImageUncertain   PreparationStatus = "uncertain"
)

type UpdateServicePreparation struct {
	Service string
	Status  PreparationStatus
	Problem string `json:",omitempty"`
}

type UpdateCopy struct {
	Service     string
	ContainerID string
}

type UpdateServiceTarget struct {
	Service  string
	Replicas int
}

type UpdateServiceSkip struct {
	Service string
	Reason  string
}

// UpdatePreparation records preparation, service-level eligibility and any
// observed application result.
type UpdatePreparation struct {
	Services           []UpdateServicePreparation
	InitialTargets     []UpdateCopy
	EligibleTargets    []UpdateCopy
	ExcludedTargets    []UpdateCopy
	ApplicationTargets []UpdateServiceTarget
	SkippedServices    []UpdateServiceSkip
	AppliedServices    []string
	ApplicationBlocked bool
}

func verifiedUpdateEngine(ctx context.Context, docker UpdateRuntime, expected string) error {
	if ctx.Err() != nil {
		return ErrUpdateContext
	}
	id, err := docker.EngineID(ctx)
	if err != nil || id != expected || ctx.Err() != nil {
		return ErrUpdateContext
	}
	return nil
}

type updateServiceCopies struct {
	all     map[string]runtime.Container
	running map[string]runtime.Container
	mixed   bool
}

func updateServiceCopiesAt(project string, services types.Services, snapshot *runtime.Snapshot) (map[string]*updateServiceCopies, error) {
	if snapshot == nil || len(snapshot.ByProject[project]) > 4096 {
		return nil, ErrUpdateContext
	}
	copies := make(map[string]*updateServiceCopies)
	seenContainerIDs := make(map[string]struct{}, len(snapshot.ByProject[project]))
	for _, c := range snapshot.ByProject[project] {
		if c.Project != project || c.ID == "" || c.State == "" {
			return nil, ErrUpdateContext
		}
		if _, ok := services[c.Service]; !ok {
			continue
		}
		if c.OneOff == "True" {
			continue
		}
		if c.OneOff != "False" {
			return nil, ErrUpdateContext
		}
		if _, exists := seenContainerIDs[c.ID]; exists {
			return nil, ErrUpdateContext
		}
		seenContainerIDs[c.ID] = struct{}{}
		if c.ImageID == "" {
			return nil, ErrUpdateContext
		}
		entry := copies[c.Service]
		if entry == nil {
			entry = &updateServiceCopies{all: make(map[string]runtime.Container), running: make(map[string]runtime.Container)}
			copies[c.Service] = entry
		}
		if _, exists := entry.all[c.ID]; exists {
			return nil, ErrUpdateContext
		}
		entry.all[c.ID] = c
		if c.State == "running" {
			entry.running[c.ID] = c
		} else {
			entry.mixed = true
		}
	}
	for _, entry := range copies {
		entry.mixed = entry.mixed && len(entry.running) > 0
	}
	return copies, nil
}

func updatePreparationSupported(service types.ServiceConfig) bool {
	if service.Image == "" || service.Build != nil || service.Provider != nil ||
		len(service.PreStart) != 0 || len(service.Models) != 0 {
		return false
	}
	for _, volume := range service.Volumes {
		if volume.Type == types.VolumeTypeImage {
			return false
		}
	}
	switch service.PullPolicy {
	case "", types.PullPolicyAlways, types.PullPolicyNever, types.PullPolicyMissing, types.PullPolicyIfNotPresent:
		return true
	default:
		return false
	}
}

func updatePullPolicy(policy string) string {
	switch policy {
	case "":
		return types.PullPolicyAlways
	case types.PullPolicyIfNotPresent:
		return types.PullPolicyMissing
	default:
		return policy
	}
}

// PrepareUpdate performs image preparation and target revalidation only.
// The caller must own the queued job and must not apply targets based on this
// report without enforcing copy-level and external-client safety.
func PrepareUpdate(ctx context.Context, job Job, project *types.Project, docker UpdateRuntime) (UpdatePreparation, error) {
	report := UpdatePreparation{ApplicationBlocked: true}
	if docker == nil || job.Action != Update || strings.TrimSpace(job.EngineID) == "" ||
		project == nil || job.ProjectName == "" || project.Name != job.ProjectName {
		return report, ErrUpdateContext
	}
	services := project.AllServices()
	if len(services) > 128 {
		return report, ErrUpdateContext
	}
	if err := verifiedUpdateEngine(ctx, docker, job.EngineID); err != nil {
		return report, err
	}
	initial, err := docker.Snapshot(ctx)
	if err != nil {
		return report, ErrUpdateContext
	}
	if err := verifiedUpdateEngine(ctx, docker, job.EngineID); err != nil {
		return report, err
	}
	initialCopies, err := updateServiceCopiesAt(project.Name, services, initial)
	if err != nil {
		return report, err
	}
	for serviceName, entry := range initialCopies {
		if entry.mixed {
			report.SkippedServices = append(report.SkippedServices, UpdateServiceSkip{Service: serviceName, Reason: "mixed_replicas"})
			continue
		}
		for _, c := range entry.running {
			report.InitialTargets = append(report.InitialTargets, UpdateCopy{Service: c.Service, ContainerID: c.ID})
		}
	}
	sortUpdateCopies(report.InitialTargets)
	sortUpdateSkips(report.SkippedServices)

	names := make([]string, 0, len(services))
	for name := range services {
		names = append(names, name)
	}
	sort.Strings(names)
	statuses := make(map[string]PreparationStatus, len(names))
	type imageTarget struct {
		platform string
		policy   string
		blocked  bool
	}
	targets := make(map[string]imageTarget)
	refs := make(map[string]string, len(names))
	platforms := make(map[string]string, len(names))
	latest := make(map[string]bool, len(names))
	for _, serviceName := range names {
		service := services[serviceName]
		ref, err := name.ParseReference(service.Image)
		if err != nil {
			continue
		}
		key := ref.Name()
		platform := updates.ConfiguredPlatform(service, project.Environment)
		refs[serviceName], platforms[serviceName] = key, platform
		latest[serviceName] = ref.Identifier() == "latest"
		target, exists := targets[key]
		if !exists {
			target.platform = platform
			target.policy = updatePullPolicy(service.PullPolicy)
		}
		target.blocked = target.blocked || !updatePreparationSupported(service) || target.platform != platform ||
			target.policy != updatePullPolicy(service.PullPolicy)
		targets[key] = target
	}
	progress, tracking := progressFromContext(ctx)
	if tracking {
		known := 0
		for _, target := range targets {
			if !target.blocked {
				known++
			}
		}
		progress.workPlan(known)
	}
	prepared := make(map[string]UpdateServicePreparation)
	for _, serviceName := range names {
		service := services[serviceName]
		status := ImageUnsupported
		key := refs[serviceName]
		if key != "" && !targets[key].blocked {
			if previous, ok := prepared[key]; ok {
				statuses[serviceName] = previous.Status
				previous.Service = serviceName
				report.Services = append(report.Services, previous)
				continue
			}
			if err := verifiedUpdateEngine(ctx, docker, job.EngineID); err != nil {
				return report, err
			}
			policy := targets[key].policy
			if policy == types.PullPolicyNever || policy == types.PullPolicyMissing && !latest[serviceName] {
				if tracking {
					progress.workStart("image_local")
				}
				available, lookupErr := docker.LocalImageAvailable(ctx, service.Image, platforms[serviceName])
				if err := verifiedUpdateEngine(ctx, docker, job.EngineID); err != nil {
					if tracking {
						progress.workFinish(false, true)
					}
					report.Services = append(report.Services, UpdateServicePreparation{Service: serviceName, Status: ImageFailed})
					return report, err
				}
				if lookupErr != nil || policy == types.PullPolicyNever && !available {
					if tracking {
						progress.workFinish(false, true)
					}
					statuses[serviceName] = ImageFailed
					problem := "local_image_unavailable"
					if lookupErr != nil {
						problem = "local_image_unverified"
					}
					result := UpdateServicePreparation{Service: serviceName, Status: ImageFailed, Problem: problem}
					prepared[key] = result
					report.Services = append(report.Services, result)
					continue
				}
				if available {
					if tracking {
						progress.workFinish(true, true)
					}
					statuses[serviceName] = ImagePrepared
					prepared[key] = UpdateServicePreparation{Status: ImagePrepared}
					report.Services = append(report.Services, UpdateServicePreparation{Service: serviceName, Status: ImagePrepared})
					continue
				}
			}
			if tracking {
				progress.workStart("image_pull")
			}
			err := docker.PullImage(ctx, service.Image, platforms[serviceName])
			if identityErr := verifiedUpdateEngine(ctx, docker, job.EngineID); identityErr != nil {
				if tracking {
					progress.workFinish(false, false)
				}
				report.Services = append(report.Services, UpdateServicePreparation{Service: serviceName, Status: ImageUncertain})
				return report, ErrUpdateUncertain
			}
			if tracking {
				progress.workFinish(err == nil, err == nil || errors.Is(err, runtime.ErrImagePullFailed) ||
					errors.Is(err, runtime.ErrDockerMutationsDisabled) || errors.Is(err, runtime.ErrDockerPathUnverified))
			}
			switch {
			case err == nil:
				status = ImagePrepared
			case errors.Is(err, runtime.ErrDockerMutationsDisabled),
				errors.Is(err, runtime.ErrDockerPathUnverified):
				report.Services = append(report.Services, UpdateServicePreparation{
					Service: serviceName, Status: ImageFailed, Problem: "mutations_disabled",
				})
				return report, err
			case errors.Is(err, runtime.ErrImagePullFailed):
				status = ImageFailed
			default:
				report.Services = append(report.Services, UpdateServicePreparation{Service: serviceName, Status: ImageUncertain})
				return report, ErrUpdateUncertain
			}
			prepared[key] = UpdateServicePreparation{Status: status}
		}
		statuses[serviceName] = status
		report.Services = append(report.Services, UpdateServicePreparation{Service: serviceName, Status: status})
	}

	current, err := docker.Snapshot(ctx)
	if err != nil {
		return report, ErrUpdateContext
	}
	if err := verifiedUpdateEngine(ctx, docker, job.EngineID); err != nil {
		return report, err
	}
	currentCopies, err := updateServiceCopiesAt(project.Name, services, current)
	if err != nil {
		return report, err
	}
	report.ApplicationBlocked = false
	targetsByService := make(map[string][]UpdateCopy)
	for _, target := range report.InitialTargets {
		targetsByService[target.Service] = append(targetsByService[target.Service], target)
	}
	for serviceName, targets := range targetsByService {
		before := initialCopies[serviceName]
		after := currentCopies[serviceName]
		if after != nil && after.mixed {
			report.ExcludedTargets = append(report.ExcludedTargets, targets...)
			report.SkippedServices = append(report.SkippedServices, UpdateServiceSkip{Service: serviceName, Reason: "mixed_replicas"})
			continue
		}
		if !sameUpdateServiceCopies(before, after) {
			report.ExcludedTargets = append(report.ExcludedTargets, targets...)
			report.SkippedServices = append(report.SkippedServices, UpdateServiceSkip{Service: serviceName, Reason: "replica_set_changed"})
			continue
		}
		report.EligibleTargets = append(report.EligibleTargets, targets...)
		report.ApplicationTargets = append(report.ApplicationTargets, UpdateServiceTarget{Service: serviceName, Replicas: len(after.all)})
		if statuses[serviceName] != ImagePrepared {
			report.ApplicationBlocked = true
		}
	}
	sortUpdateCopies(report.EligibleTargets)
	sortUpdateCopies(report.ExcludedTargets)
	sortUpdateTargets(report.ApplicationTargets)
	sortUpdateSkips(report.SkippedServices)
	report.SkippedServices = uniqueUpdateSkips(report.SkippedServices)
	return report, nil
}

func sameUpdateServiceCopies(before, after *updateServiceCopies) bool {
	if before == nil || after == nil || before.mixed || after.mixed || len(before.all) == 0 || len(before.all) != len(after.all) {
		return false
	}
	for id, original := range before.all {
		current, ok := after.all[id]
		if !ok || original.Service != current.Service || original.ImageID != current.ImageID ||
			original.Replica != current.Replica || original.State != current.State {
			return false
		}
	}
	return true
}

func sortUpdateCopies(copies []UpdateCopy) {
	sort.Slice(copies, func(i, j int) bool {
		if copies[i].Service != copies[j].Service {
			return copies[i].Service < copies[j].Service
		}
		return copies[i].ContainerID < copies[j].ContainerID
	})
}

func sortUpdateTargets(targets []UpdateServiceTarget) {
	sort.Slice(targets, func(i, j int) bool { return targets[i].Service < targets[j].Service })
}

func sortUpdateSkips(skips []UpdateServiceSkip) {
	sort.Slice(skips, func(i, j int) bool {
		if skips[i].Service != skips[j].Service {
			return skips[i].Service < skips[j].Service
		}
		return skips[i].Reason < skips[j].Reason
	})
}

func uniqueUpdateSkips(skips []UpdateServiceSkip) []UpdateServiceSkip {
	if len(skips) < 2 {
		return skips
	}
	unique := skips[:1]
	for _, skip := range skips[1:] {
		if skip != unique[len(unique)-1] {
			unique = append(unique, skip)
		}
	}
	return unique
}
