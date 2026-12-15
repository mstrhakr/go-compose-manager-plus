package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
	"github.com/containerd/errdefs"
	"github.com/docker/cli/cli/command"
	"github.com/docker/cli/cli/config/configfile"
	"github.com/docker/compose/v5/pkg/api"
	"github.com/docker/compose/v5/pkg/compose"
	"github.com/moby/moby/client"
)

var (
	ErrComposeUnsupported      = errors.New("Compose execution does not support this configuration")
	ErrComposeEngineUnverified = errors.New("Compose execution engine identity could not be verified")
	ErrComposeOutcomeUncertain = errors.New("Compose execution outcome is uncertain; changes may have occurred")
)

type composeUpAPI interface {
	Up(context.Context, *types.Project, api.UpOptions) error
}

type composeEngineIdentity interface {
	EngineID(context.Context) (string, error)
}

type composeVolumeInspector interface {
	VolumeInspect(context.Context, string, client.VolumeInspectOptions) (client.VolumeInspectResult, error)
}

type composeContainerLister interface {
	ContainerList(context.Context, client.ContainerListOptions) (client.ContainerListResult, error)
}

type UpdateService struct {
	Name     string
	Replicas int
}

// ComposeExecutor exposes native Up and a narrowed SDK boundary for Update.
// The caller owns confirmation, eligibility, scheduling and the saved snapshot.
type ComposeExecutor struct {
	up           composeUpAPI
	newUp        func(api.EventProcessor) (composeUpAPI, error)
	identity     composeEngineIdentity
	volumes      composeVolumeInspector
	containers   composeContainerLister
	client       *client.Client
	mutationGate *MutationGate
}

type composeProgressKey struct{}

// WithComposeProgress associates a concurrency-safe SDK event processor with
// one invocation. The processor must not block Compose on output storage.
func WithComposeProgress(ctx context.Context, processor api.EventProcessor) (context.Context, error) {
	if ctx == nil || processor == nil {
		return nil, errors.New("Compose progress requires a context and event processor")
	}
	return context.WithValue(ctx, composeProgressKey{}, processor), nil
}

func (c *ComposeExecutor) upForContext(ctx context.Context) (composeUpAPI, error) {
	processor, ok := ctx.Value(composeProgressKey{}).(api.EventProcessor)
	if !ok {
		return c.up, nil
	}
	if c.newUp == nil {
		return nil, fmt.Errorf("%w: Compose progress is unavailable", ErrComposeUnsupported)
	}
	up, err := c.newUp(processor)
	if err != nil {
		return nil, fmt.Errorf("%w: could not initialize Compose progress", ErrComposeUnsupported)
	}
	return up, nil
}

// composeCLI prevents the Compose SDK from loading the host Docker CLI config
// or resolving a different Docker context.
type composeCLI struct {
	*command.DockerCli
	engine *client.Client
	config *configfile.ConfigFile
}

func (c *composeCLI) Client() client.APIClient           { return c.engine }
func (c *composeCLI) ConfigFile() *configfile.ConfigFile { return c.config }
func (c *composeCLI) CurrentContext() string             { return command.DefaultContextName }

// NewComposeExecutor binds both SDK calls and identity checks to one Unix socket.
func NewComposeExecutor(socket string, mutationGate *MutationGate) (*ComposeExecutor, error) {
	if !filepath.IsAbs(socket) || filepath.Clean(socket) != socket {
		return nil, errors.New("Compose execution requires a clean absolute Docker socket path")
	}
	if mutationGate == nil {
		return nil, errors.New("Compose execution requires a Docker mutation gate")
	}
	// Compose mutations can take longer than the read-only client's header timeout.
	httpClient := &http.Client{
		Transport: &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("Docker API redirect refused")
		},
	}
	engine, err := client.NewClientWithOpts(
		client.WithHTTPClient(httpClient),
		client.WithHost("unix://"+socket),
		client.WithScheme("http"),
		client.WithAPIVersionNegotiation(),
	)
	if err != nil {
		return nil, errors.New("could not configure Compose Docker client")
	}
	cli, err := command.NewDockerCli(
		command.WithCombinedStreams(io.Discard),
		command.WithInputStream(io.NopCloser(strings.NewReader(""))),
	)
	if err != nil {
		return nil, errors.Join(errors.New("could not configure Compose streams"), engine.Close())
	}
	boundCLI := &composeCLI{
		DockerCli: cli, engine: engine, config: configfile.New(""),
	}
	newUp := func(events api.EventProcessor) (composeUpAPI, error) {
		return compose.NewComposeService(boundCLI,
			compose.WithProxyConfig(map[string]string{}),
			compose.WithPrompt(func(string, bool) (bool, error) {
				return false, errors.New("interactive Compose prompts are unavailable")
			}),
			compose.WithEventProcessor(events))
	}
	service, err := newUp(nil)
	if err != nil {
		return nil, errors.Join(errors.New("could not initialize Compose execution"), engine.Close())
	}
	return &ComposeExecutor{
		up: service, newUp: newUp, identity: NewClient(socket), volumes: engine, containers: engine, client: engine,
		mutationGate: mutationGate,
	}, nil
}

func (c *ComposeExecutor) Close() error {
	if identity, ok := c.identity.(*Client); ok {
		identity.http.CloseIdleConnections()
		identity.stream.CloseIdleConnections()
		identity.pull.CloseIdleConnections()
	}
	if c.client == nil {
		return nil
	}
	return c.client.Close()
}

// Up reconciles the saved selected project. It can start or create containers
// and must never be used to implement Update's selective-copy application.
// Initial support is limited to already-local images with explicit pull_policy:
// never. Docker Compose's SDK may otherwise consult Docker Desktop credentials.
func (c *ComposeExecutor) Up(ctx context.Context, engineID string, project *types.Project, forceRecreate, wait bool) error {
	if c == nil || project == nil {
		return ErrComposeEngineUnverified
	}
	return c.mutationGate.WithMutation(project.WorkingDir, nil, func(_ string, _ []ContainerMount) error {
		return c.runUp(ctx, engineID, project, forceRecreate, wait)
	})
}

func (c *ComposeExecutor) runUp(ctx context.Context, engineID string, project *types.Project, forceRecreate, wait bool) error {
	if c == nil || c.up == nil || c.identity == nil || strings.TrimSpace(engineID) == "" {
		return ErrComposeEngineUnverified
	}
	if project == nil || project.Name == "" || len(project.Services) == 0 {
		return fmt.Errorf("%w: a named project with selected services is required", ErrComposeUnsupported)
	}
	if len(project.Jobs) != 0 || len(project.Models) != 0 {
		return fmt.Errorf("%w: jobs and models are not supported", ErrComposeUnsupported)
	}
	for name, service := range project.Services {
		if name == "" || service.Name != name {
			return fmt.Errorf("%w: service identity is inconsistent", ErrComposeUnsupported)
		}
		if service.Build != nil || service.Provider != nil || service.UseAPISocket {
			return fmt.Errorf("%w: builds, providers and API-socket injection are not supported", ErrComposeUnsupported)
		}
		if service.Image == "" || service.PullPolicy != types.PullPolicyNever {
			return fmt.Errorf("%w: each service requires an image and explicit pull_policy: never", ErrComposeUnsupported)
		}
		for _, volume := range service.Volumes {
			if volume.Type == types.VolumeTypeImage {
				return fmt.Errorf("%w: image volumes are not supported", ErrComposeUnsupported)
			}
		}
	}
	actual, err := c.identity.EngineID(ctx)
	if err != nil || actual != engineID {
		return ErrComposeEngineUnverified
	}
	copy, err := project.WithServicesEnabled()
	if err != nil {
		return ErrComposeUnsupported
	}
	for name, service := range copy.Services {
		copy.Services[name] = composeIdentityLabels(copy, name, service)
	}
	options := api.UpOptions{
		Create: api.CreateOptions{Inherit: true, IgnoreOrphans: true},
		Start:  api.StartOptions{Wait: wait},
	}
	if forceRecreate {
		options.Create.Recreate = api.RecreateForce
	}
	up, err := c.upForContext(ctx)
	if err != nil {
		return err
	}
	if err := up.Up(ctx, copy, options); err != nil {
		return ErrComposeOutcomeUncertain
	}
	actual, err = c.identity.EngineID(ctx)
	if err != nil || actual != engineID || ctx.Err() != nil {
		return ErrComposeOutcomeUncertain
	}
	return nil
}

// ApplyUpdate reconciles only services whose complete running replica set was
// verified by the caller immediately before this call.
func (c *ComposeExecutor) ApplyUpdate(ctx context.Context, engineID string, project *types.Project, targets []UpdateService) error {
	if c == nil || project == nil {
		return ErrComposeEngineUnverified
	}
	return c.mutationGate.WithMutation(project.WorkingDir, nil, func(root string, mounts []ContainerMount) error {
		return c.applyUpdate(ctx, engineID, project, targets, root, mounts)
	})
}

func (c *ComposeExecutor) applyUpdate(
	ctx context.Context,
	engineID string,
	project *types.Project,
	targets []UpdateService,
	discoveryRoot string,
	mounts []ContainerMount,
) error {
	if c == nil || c.up == nil || c.identity == nil || strings.TrimSpace(engineID) == "" {
		return ErrComposeEngineUnverified
	}
	if project == nil || project.Name == "" || len(targets) == 0 {
		return fmt.Errorf("%w: a named project and at least one selected service are required", ErrComposeUnsupported)
	}

	selectedNames := make([]string, 0, len(targets))
	replicas := make(map[string]int, len(targets))
	services := project.AllServices()
	for _, target := range targets {
		service, exists := services[target.Name]
		if target.Name == "" || !exists || target.Replicas < 1 || replicas[target.Name] != 0 ||
			service.Name != target.Name || service.Image == "" || service.Build != nil ||
			service.Provider != nil || service.UseAPISocket || len(service.Models) != 0 || len(service.VolumesFrom) != 0 {
			return fmt.Errorf("%w: selected service identity or configuration is unsupported", ErrComposeUnsupported)
		}
		for _, volume := range service.Volumes {
			if volume.Type == types.VolumeTypeImage {
				return fmt.Errorf("%w: image volumes are not supported", ErrComposeUnsupported)
			}
		}
		replicas[target.Name] = target.Replicas
		selectedNames = append(selectedNames, target.Name)
	}
	selectedServices := make(types.Services, len(selectedNames))
	for _, name := range selectedNames {
		selectedServices[name] = services[name]
	}
	if err := validateUpdateFileBackedPaths(project, selectedServices, discoveryRoot, mounts); err != nil {
		return err
	}
	sort.Strings(selectedNames)

	actual, err := c.identity.EngineID(ctx)
	if err != nil || actual != engineID {
		return ErrComposeEngineUnverified
	}
	if err := c.validateUpdateVolumes(ctx, project, selectedServices); err != nil {
		return err
	}
	if err := c.validateInheritedMounts(ctx, project, selectedServices, discoveryRoot, mounts); err != nil {
		return err
	}
	enabled, err := project.WithServicesEnabled(selectedNames...)
	if err != nil {
		return fmt.Errorf("%w: selected service could not be enabled", ErrComposeUnsupported)
	}
	selected, err := enabled.WithSelectedServices(selectedNames, types.IgnoreDependencies)
	if err != nil {
		return fmt.Errorf("%w: selected service model could not be narrowed", ErrComposeUnsupported)
	}
	selected = selected.WithoutUnnecessaryResources()
	selected.DisabledServices = nil
	selected.Jobs = nil
	selected.DisabledJobs = nil
	selected.Models = nil
	for name, service := range selected.Services {
		scale := replicas[name]
		if scale < 1 {
			return fmt.Errorf("%w: selected service scale is inconsistent", ErrComposeUnsupported)
		}
		service.Scale = &scale
		service.PullPolicy = types.PullPolicyNever
		selected.Services[name] = composeIdentityLabels(selected, name, service)
	}
	options := api.UpOptions{
		Create: api.CreateOptions{
			Inherit: true, IgnoreOrphans: true, Services: append([]string(nil), selectedNames...),
		},
	}
	up, err := c.upForContext(ctx)
	if err != nil {
		return err
	}
	if err := up.Up(ctx, selected, options); err != nil {
		return ErrComposeOutcomeUncertain
	}
	actual, err = c.identity.EngineID(ctx)
	if err != nil || actual != engineID || ctx.Err() != nil {
		return ErrComposeOutcomeUncertain
	}
	return nil
}

func (c *ComposeExecutor) validateInheritedMounts(ctx context.Context, project *types.Project, services types.Services, discoveryRoot string, mounts []ContainerMount) error {
	if c.containers == nil {
		return ErrDockerPathUnverified
	}
	result, err := c.containers.ContainerList(ctx, client.ContainerListOptions{
		All: true, Filters: make(client.Filters).Add("label", api.ProjectLabel+"="+project.Name),
	})
	if err != nil || result.Items == nil || len(result.Items) > 4096 {
		return ErrDockerPathUnverified
	}
	verifyPath := updateFilePathVerifier(project.WorkingDir, discoveryRoot, mounts)
	checkedVolumes := make(map[string]struct{})
	for _, current := range result.Items {
		if current.Labels[api.ProjectLabel] != project.Name {
			return ErrDockerPathUnverified
		}
		if _, selected := services[current.Labels[api.ServiceLabel]]; !selected {
			continue
		}
		if len(current.Mounts) > maxContainerMounts {
			return ErrDockerPathUnverified
		}
		for _, mount := range current.Mounts {
			switch string(mount.Type) {
			case "tmpfs":
				continue
			case "bind":
				if err := verifyPath(mount.Source); err != nil {
					return err
				}
			case "volume":
				if c.volumes == nil || mount.Name == "" {
					return ErrDockerPathUnverified
				}
				if _, checked := checkedVolumes[mount.Name]; checked {
					continue
				}
				observed, err := c.volumes.VolumeInspect(ctx, mount.Name, client.VolumeInspectOptions{})
				if err != nil || observed.Volume.Name != mount.Name || observed.Volume.Driver != "local" || len(observed.Volume.Options) != 0 {
					return ErrDockerPathUnverified
				}
				checkedVolumes[mount.Name] = struct{}{}
			default:
				return ErrDockerPathUnverified
			}
		}
	}
	return nil
}

func (c *ComposeExecutor) validateUpdateVolumes(ctx context.Context, project *types.Project, services types.Services) error {
	checked := make(map[string]bool)
	for _, service := range services {
		for _, reference := range service.Volumes {
			if reference.Type != types.VolumeTypeVolume || reference.Source == "" || checked[reference.Source] {
				continue
			}
			volume, exists := project.Volumes[reference.Source]
			if !exists || volume.Name == "" || (volume.Driver != "" && volume.Driver != "local") || len(volume.DriverOpts) != 0 {
				return fmt.Errorf("%w: selected named volume uses unverified driver options", ErrComposeUnsupported)
			}
			if c.volumes == nil {
				return ErrDockerPathUnverified
			}
			observed, err := c.volumes.VolumeInspect(ctx, volume.Name, client.VolumeInspectOptions{})
			if errdefs.IsNotFound(err) && !bool(volume.External) {
				checked[reference.Source] = true
				continue
			}
			if err != nil || observed.Volume.Name != volume.Name || observed.Volume.Driver != "local" || len(observed.Volume.Options) != 0 {
				return ErrDockerPathUnverified
			}
			checked[reference.Source] = true
		}
	}
	return nil
}

func validateUpdateFileBackedPaths(project *types.Project, services types.Services, discoveryRoot string, mounts []ContainerMount) error {
	verifyPath := updateFilePathVerifier(project.WorkingDir, discoveryRoot, mounts)
	unsupportedPath := func() error {
		return fmt.Errorf("%w: selected service has a file-backed path outside or not verifiably within the resolved project root", ErrComposeUnsupported)
	}
	for _, service := range services {
		for _, volume := range service.Volumes {
			if volume.Type == types.VolumeTypeBind {
				if err := verifyPath(volume.Source); err != nil {
					return err
				}
			}
		}
		for _, reference := range service.Configs {
			config, exists := project.Configs[reference.Source]
			if !exists {
				return unsupportedPath()
			}
			if file := types.FileObjectConfig(config).File; file != "" {
				if err := verifyPath(file); err != nil {
					return err
				}
			}
		}
		for _, reference := range service.Secrets {
			secret, exists := project.Secrets[reference.Source]
			if !exists {
				return unsupportedPath()
			}
			if file := types.FileObjectConfig(secret).File; file != "" {
				if err := verifyPath(file); err != nil {
					return err
				}
			}
		}
		if service.CredentialSpec != nil && service.CredentialSpec.File != "" {
			if err := verifyPath(service.CredentialSpec.File); err != nil {
				return err
			}
		}
	}
	return nil
}

func updateFilePathVerifier(root, discoveryRoot string, mounts []ContainerMount) func(string) error {
	var resolvedRoot string
	rootResolved := false
	pathWithinRoot := func(source string) bool {
		if !filepath.IsAbs(root) || !filepath.IsAbs(source) {
			return false
		}
		if !rootResolved {
			var err error
			resolvedRoot, err = filepath.EvalSymlinks(root)
			if err != nil {
				return false
			}
			rootResolved = true
		}
		resolvedSource, err := filepath.EvalSymlinks(source)
		if err != nil || !isWithinPath(root, source) || !isWithinPath(resolvedRoot, resolvedSource) {
			return false
		}
		return true
	}
	unsupportedPath := func() error {
		return fmt.Errorf("%w: selected service has a file-backed path outside or not verifiably within the resolved project root", ErrComposeUnsupported)
	}
	return func(source string) error {
		if !pathWithinRoot(source) {
			return unsupportedPath()
		}
		if !identityMappedFilePath(mounts, discoveryRoot, source) {
			return ErrDockerPathUnverified
		}
		return nil
	}
}

func isWithinPath(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == ".." {
		return false
	}
	return !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func composeIdentityLabels(project *types.Project, name string, service types.ServiceConfig) types.ServiceConfig {
	service.CustomLabels = types.Labels{
		api.ProjectLabel:     project.Name,
		api.ServiceLabel:     name,
		api.VersionLabel:     api.ComposeVersion,
		api.WorkingDirLabel:  project.WorkingDir,
		api.ConfigFilesLabel: strings.Join(project.ComposeFiles, ","),
		api.OneoffLabel:      "False",
	}
	return service
}
