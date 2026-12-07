package actions

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

var (
	ErrUpdateContext   = errors.New("update engine or runtime context could not be verified")
	ErrUpdateUncertain = errors.New("image preparation outcome is uncertain; no application was attempted")
)

type UpdateRuntime interface {
	EngineID(context.Context) (string, error)
	Snapshot(context.Context) (*runtime.Snapshot, error)
	PullImage(context.Context, string, string) error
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
}

type UpdateCopy struct {
	Service     string
	ContainerID string
}

// UpdatePreparation is a transient report, not evidence that an update was
// applied. Targets must be revalidated again by a future application owner.
type UpdatePreparation struct {
	Services           []UpdateServicePreparation
	InitialTargets     []UpdateCopy
	EligibleTargets    []UpdateCopy
	ExcludedTargets    []UpdateCopy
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

func updateRunningCopies(project string, services types.Services, snapshot *runtime.Snapshot) (map[string]runtime.Container, error) {
	if snapshot == nil || len(snapshot.ByProject[project]) > 4096 {
		return nil, ErrUpdateContext
	}
	copies := make(map[string]runtime.Container)
	for _, c := range snapshot.ByProject[project] {
		if c.State != "running" {
			continue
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
		if c.ID == "" || c.Project != project || c.ImageID == "" {
			return nil, ErrUpdateContext
		}
		if _, exists := copies[c.ID]; exists {
			return nil, ErrUpdateContext
		}
		copies[c.ID] = c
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
	// Explicit policies other than always need local-image or build semantics
	// that this preparation boundary cannot yet establish.
	return service.PullPolicy == "" || service.PullPolicy == types.PullPolicyAlways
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
	running, err := updateRunningCopies(project.Name, services, initial)
	if err != nil {
		return report, err
	}
	for _, c := range running {
		report.InitialTargets = append(report.InitialTargets, UpdateCopy{Service: c.Service, ContainerID: c.ID})
	}
	sortUpdateCopies(report.InitialTargets)

	names := make([]string, 0, len(services))
	for name := range services {
		names = append(names, name)
	}
	sort.Strings(names)
	statuses := make(map[string]PreparationStatus, len(names))
	type imageTarget struct {
		platform string
		blocked  bool
	}
	targets := make(map[string]imageTarget)
	refs := make(map[string]string, len(names))
	platforms := make(map[string]string, len(names))
	for _, serviceName := range names {
		service := services[serviceName]
		ref, err := name.ParseReference(service.Image)
		if err != nil {
			continue
		}
		key := ref.Name()
		platform := service.Platform
		if platform == "" {
			platform = project.Environment["DOCKER_DEFAULT_PLATFORM"]
		}
		refs[serviceName], platforms[serviceName] = key, platform
		target, exists := targets[key]
		if !exists {
			target.platform = platform
		}
		target.blocked = target.blocked || !updatePreparationSupported(service) || target.platform != platform
		targets[key] = target
	}
	prepared := make(map[string]PreparationStatus)
	for _, serviceName := range names {
		service := services[serviceName]
		status := ImageUnsupported
		key := refs[serviceName]
		if key != "" && !targets[key].blocked {
			if previous, ok := prepared[key]; ok {
				statuses[serviceName] = previous
				report.Services = append(report.Services, UpdateServicePreparation{Service: serviceName, Status: previous})
				continue
			}
			if err := verifiedUpdateEngine(ctx, docker, job.EngineID); err != nil {
				return report, err
			}
			err := docker.PullImage(ctx, service.Image, platforms[serviceName])
			if identityErr := verifiedUpdateEngine(ctx, docker, job.EngineID); identityErr != nil {
				report.Services = append(report.Services, UpdateServicePreparation{Service: serviceName, Status: ImageUncertain})
				return report, ErrUpdateUncertain
			}
			switch {
			case err == nil:
				status = ImagePrepared
			case errors.Is(err, runtime.ErrImagePullFailed):
				status = ImageFailed
			default:
				report.Services = append(report.Services, UpdateServicePreparation{Service: serviceName, Status: ImageUncertain})
				return report, ErrUpdateUncertain
			}
			prepared[key] = status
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
	now, err := updateRunningCopies(project.Name, services, current)
	if err != nil {
		return report, err
	}
	report.ApplicationBlocked = false
	for _, target := range report.InitialTargets {
		before := running[target.ContainerID]
		after, ok := now[target.ContainerID]
		if !ok || after.Service != before.Service || after.ImageID != before.ImageID || after.Replica != before.Replica {
			report.ExcludedTargets = append(report.ExcludedTargets, target)
			continue
		}
		report.EligibleTargets = append(report.EligibleTargets, target)
		if statuses[target.Service] != ImagePrepared {
			report.ApplicationBlocked = true
		}
	}
	return report, nil
}

func sortUpdateCopies(copies []UpdateCopy) {
	sort.Slice(copies, func(i, j int) bool {
		if copies[i].Service != copies[j].Service {
			return copies[i].Service < copies[j].Service
		}
		return copies[i].ContainerID < copies[j].ContainerID
	})
}
