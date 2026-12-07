package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/compose-spec/compose-go/v2/types"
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

// ComposeExecutor exposes native Up, not the running-copy-only Update action.
// The caller owns confirmation, scheduling and the saved project snapshot.
type ComposeExecutor struct {
	up       composeUpAPI
	identity composeEngineIdentity
	client   *client.Client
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
func NewComposeExecutor(socket string) (*ComposeExecutor, error) {
	if !filepath.IsAbs(socket) || filepath.Clean(socket) != socket {
		return nil, errors.New("Compose execution requires a clean absolute Docker socket path")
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
	service, err := compose.NewComposeService(&composeCLI{
		DockerCli: cli, engine: engine, config: configfile.New(""),
	}, compose.WithProxyConfig(map[string]string{}), compose.WithPrompt(func(string, bool) (bool, error) {
		return false, errors.New("interactive Compose prompts are unavailable")
	}))
	if err != nil {
		return nil, errors.Join(errors.New("could not initialize Compose execution"), engine.Close())
	}
	return &ComposeExecutor{up: service, identity: NewClient(socket), client: engine}, nil
}

func (c *ComposeExecutor) Close() error {
	if identity, ok := c.identity.(*Client); ok {
		identity.http.CloseIdleConnections()
		identity.stream.CloseIdleConnections()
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
		service.CustomLabels = types.Labels{
			api.ProjectLabel:     copy.Name,
			api.ServiceLabel:     name,
			api.VersionLabel:     api.ComposeVersion,
			api.WorkingDirLabel:  copy.WorkingDir,
			api.ConfigFilesLabel: strings.Join(copy.ComposeFiles, ","),
			api.OneoffLabel:      "False",
		}
		copy.Services[name] = service
	}
	options := api.UpOptions{
		Create: api.CreateOptions{Inherit: true, IgnoreOrphans: true},
		Start:  api.StartOptions{Wait: wait},
	}
	if forceRecreate {
		options.Create.Recreate = api.RecreateForce
	}
	if err := c.up.Up(ctx, copy, options); err != nil {
		return ErrComposeOutcomeUncertain
	}
	actual, err = c.identity.EngineID(ctx)
	if err != nil || actual != engineID || ctx.Err() != nil {
		return ErrComposeOutcomeUncertain
	}
	return nil
}
