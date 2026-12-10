package updates

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/compose-spec/compose-go/v2/types"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/mstrhakr/go-compose-manager-plus/internal/runtime"
)

type Status string

const (
	Current      Status = "current"
	Available    Status = "available"
	Inconclusive Status = "inconclusive"
	Unsupported  Status = "unsupported"
)

type Result struct {
	Service       string
	Image         string
	ContainerID   string
	ObservedImage string
	RegistryImage string
	Platform      string
	Status        Status
	Problem       error
}

type InventoryCopy struct {
	Service     string `json:"service"`
	ContainerID string `json:"container_id"`
}

type CheckInventory struct {
	ObservedAt time.Time       `json:"observed_at"`
	Copies     []InventoryCopy `json:"copies"`
}

type Runtime interface {
	Snapshot(context.Context) (*runtime.Snapshot, error)
	EnginePlatform(context.Context) (runtime.ImagePlatform, error)
	InspectImage(context.Context, string) (runtime.ImageIdentity, error)
}

type ImageRegistry interface {
	ConfigDigest(context.Context, string, v1.Platform) (string, error)
}

// ConfiguredPlatform follows Compose's service-over-default pull precedence.
func ConfiguredPlatform(service types.ServiceConfig, environment types.Mapping) string {
	if service.Platform != "" {
		return service.Platform
	}
	return environment["DOCKER_DEFAULT_PLATFORM"]
}

// Check compares each observed physical copy with the configured published image.
// Results are ephemeral evidence, not pull readiness or an applied update.
func Check(ctx context.Context, project *types.Project, docker Runtime, registry ImageRegistry) ([]Result, error) {
	results, _, err := CheckWithInventory(ctx, project, docker, registry)
	return results, err
}

// CheckWithInventory also captures the project copies in the successful Docker
// snapshot, even if a later service or registry check cannot finish.
func CheckWithInventory(ctx context.Context, project *types.Project, docker Runtime, registry ImageRegistry) ([]Result, *CheckInventory, error) {
	if project == nil || project.Name == "" || docker == nil || registry == nil {
		return nil, nil, errors.New("image check requires a resolved project, Docker and a registry")
	}
	services := make(map[string]types.ServiceConfig, len(project.Services)+len(project.DisabledServices))
	for name, service := range project.DisabledServices {
		services[name] = service
	}
	for name, service := range project.Services {
		services[name] = service
	}
	if len(services) > 128 {
		return nil, nil, errors.New("image check exceeds 128 services")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	snapshot, err := docker.Snapshot(ctx)
	if err != nil {
		return nil, nil, err
	}
	if snapshot == nil {
		return nil, nil, errors.New("Docker snapshot is unavailable")
	}
	byService := make(map[string][]runtime.Container)
	copies := snapshot.ByProject[project.Name]
	if len(copies) > 4096 {
		return nil, nil, errors.New("image check exceeds 4096 container copies")
	}
	inventory := &CheckInventory{ObservedAt: time.Now().UTC()}
	seenCopies := make(map[string]bool, len(copies))
	for _, container := range copies {
		if container.OneOff == "False" {
			byService[container.Service] = append(byService[container.Service], container)
		}
		if inventory != nil {
			if container.ID == "" || seenCopies[container.ID] {
				inventory = nil
			} else {
				seenCopies[container.ID] = true
				inventory.Copies = append(inventory.Copies, InventoryCopy{Service: container.Service, ContainerID: container.ID})
			}
		}
	}
	engine, err := docker.EnginePlatform(ctx)
	if err != nil {
		return nil, inventory, err
	}
	names := make([]string, 0, len(services))
	for name := range services {
		names = append(names, name)
	}
	sort.Strings(names)
	type registryEvidence struct {
		digest string
		err    error
	}
	type localEvidence struct {
		image runtime.ImageIdentity
		err   error
	}
	registryCache := make(map[string]registryEvidence)
	localCache := make(map[string]localEvidence)
	var results []Result
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return results, inventory, err
		}
		service := services[name]
		base := Result{Service: name, Image: service.Image, Status: Inconclusive}
		if service.Image == "" || service.Build != nil || service.PullPolicy == "build" || service.PullPolicy == "never" {
			base.Status = Unsupported
			base.Problem = errors.New("build-based or non-pullable service is outside published-image check support")
			results = append(results, base)
			continue
		}
		platform := v1.Platform{OS: engine.OS, Architecture: engine.Architecture, Variant: engine.Variant}
		if configured := ConfiguredPlatform(service, project.Environment); configured != "" {
			parts := strings.Split(configured, "/")
			if len(parts) != 2 {
				base.Problem = ErrPlatformUncertain
				results = append(results, base)
				continue
			}
			platform = v1.Platform{OS: parts[0], Architecture: parts[1]}
		}
		base.Platform = platform.String()
		key := service.Image + "\n" + platform.String()
		remote, checked := registryCache[key]
		if !checked {
			remote.digest, remote.err = registry.ConfigDigest(ctx, service.Image, platform)
			registryCache[key] = remote
		}
		digest, registryErr := remote.digest, remote.err
		copies := byService[name]
		sort.Slice(copies, func(i, j int) bool { return copies[i].ID < copies[j].ID })
		if len(copies) == 0 {
			base.Problem = errors.New("no observed container image baseline; preparation and deployment are separate actions")
			if registryErr != nil {
				base.Problem = registryErr
			}
			base.RegistryImage = digest
			results = append(results, base)
			continue
		}
		for _, container := range copies {
			row := base
			row.ContainerID = container.ID
			row.ObservedImage = container.ImageID
			row.RegistryImage = digest
			if registryErr != nil {
				row.Problem = registryErr
			} else {
				local, checked := localCache[container.ImageID]
				if !checked {
					local.image, local.err = docker.InspectImage(ctx, container.ImageID)
					localCache[container.ImageID] = local
				}
				if local.err != nil {
					row.Problem = local.err
				} else if local.image.OS != platform.OS || local.image.Architecture != platform.Architecture || local.image.Variant != platform.Variant {
					row.Problem = ErrPlatformUncertain
				} else if local.image.ID == digest {
					row.Status = Current
				} else {
					row.Status = Available
				}
			}
			results = append(results, row)
		}
	}
	return results, inventory, ctx.Err()
}
