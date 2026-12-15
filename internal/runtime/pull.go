package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/docker/compose/v5/pkg/api"
	"github.com/google/go-containerregistry/pkg/name"
)

const maxPullMessageBytes = 1 << 20
const maxPullOutputBytes = 64 << 20

type pullProgressKey struct{}

// WithPullProgress associates an event processor with one image-pull operation.
func WithPullProgress(ctx context.Context, processor api.EventProcessor) (context.Context, error) {
	if ctx == nil || processor == nil {
		return nil, errors.New("image pull progress requires a context and event processor")
	}
	return context.WithValue(ctx, pullProgressKey{}, processor), nil
}

var (
	ErrImagePullFailed    = errors.New("Docker reported that image preparation failed")
	ErrImagePullUncertain = errors.New("Docker image preparation outcome is uncertain")
	pullPlatformPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*(/[a-z0-9][a-z0-9_.-]*(/[a-z0-9][a-z0-9_.-]*)?)?$`)
)

// PullImage prepares one public image without changing containers. The caller
// must enforce Compose policies, engine binding, and any required verification.
// An uncertain outcome must not be reported as a successful preparation.
func (c *Client) PullImage(ctx context.Context, image, platform string) error {
	if c == nil {
		return ErrDockerMutationsDisabled
	}
	return c.mutationGate.WithMutation("", nil, func(string, []ContainerMount) error {
		return c.pullImage(ctx, image, platform)
	})
}

func (c *Client) pullImage(ctx context.Context, image, platform string) error {
	ref, err := name.ParseReference(image)
	if err != nil {
		return errors.New("invalid Docker image reference")
	}
	if platform != "" && !pullPlatformPattern.MatchString(platform) {
		return errors.New("unsupported Docker image platform")
	}
	if c.stream == nil {
		return errors.New("Docker image pull client is not configured")
	}
	query := url.Values{"fromImage": {ref.Context().Name()}, "tag": {ref.Identifier()}}
	if platform != "" {
		query.Set("platform", platform)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://docker/v1.40/images/create?"+query.Encode(), nil)
	if err != nil {
		return errors.New("could not create Docker image pull request")
	}
	processor, _ := ctx.Value(pullProgressKey{}).(api.EventProcessor)
	if processor != nil {
		processor.Start(ctx, "pull image")
	}
	success := false
	outcomeReported := false
	report := func(resource api.Resource) {
		if processor == nil {
			return
		}
		processor.On(resource)
		if resource.Status == api.Warning || resource.Status == api.Error {
			outcomeReported = true
		}
	}
	uncertain := func(detail string) error {
		report(api.Resource{ID: ref.Name(), Text: "Image pull outcome uncertain", Details: detail, Status: api.Warning})
		return ErrImagePullUncertain
	}
	defer func() {
		if processor != nil {
			if !success && !outcomeReported {
				report(api.Resource{ID: ref.Name(), Text: "Image pull outcome uncertain", Status: api.Warning})
			}
			processor.Done("pull image", success)
		}
	}()
	response, err := c.stream.Do(request)
	if err != nil {
		var timeout net.Error
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			return uncertain("The request was canceled before Docker returned response headers.")
		case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
			return uncertain("The request timed out before Docker returned response headers.")
		default:
			return uncertain("Communication with Docker failed before response headers were received.")
		}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		report(api.Resource{
			ID: ref.Name(), Text: "Image pull outcome uncertain",
			Details: fmt.Sprintf("Docker returned HTTP %d", response.StatusCode), Status: api.Warning,
		})
		return fmt.Errorf("%w: Docker returned HTTP %d", ErrImagePullUncertain, response.StatusCode)
	}
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 4096), maxPullMessageBytes)
	total := 0
	completed := false
	for scanner.Scan() {
		total += len(scanner.Bytes()) + 1
		if total > maxPullOutputBytes {
			return uncertain("Docker's pull output exceeded the total size limit.")
		}
		var message struct {
			ID             string `json:"id"`
			Status         string `json:"status"`
			Progress       string `json:"progress"`
			ProgressDetail struct {
				Current int64 `json:"current"`
				Total   int64 `json:"total"`
			} `json:"progressDetail"`
			Error       string `json:"error"`
			ErrorDetail *struct {
				Message string `json:"message"`
			} `json:"errorDetail"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &message); err != nil {
			return uncertain("A pull progress message could not be decoded; Docker's output may be incomplete.")
		}
		if message.Error != "" || message.ErrorDetail != nil && message.ErrorDetail.Message != "" {
			detail := message.Error
			if detail == "" {
				detail = message.ErrorDetail.Message
			}
			report(api.Resource{ID: ref.Name(), Text: "Image pull failed", Details: detail, Status: api.Error})
			return ErrImagePullFailed
		}
		if message.ErrorDetail != nil {
			return uncertain("Docker returned an error indication without an error message.")
		}
		if processor != nil && message.Status != "" {
			resourceID := message.ID
			if resourceID == "" {
				resourceID = ref.Name()
			}
			status := api.Working
			if message.Status == "Pull complete" || message.Status == "Already exists" {
				status = api.Done
			}
			percent := 0
			if message.ProgressDetail.Total > 0 && message.ProgressDetail.Current >= 0 {
				if message.ProgressDetail.Current >= message.ProgressDetail.Total {
					percent = 100
				} else {
					percent = int(float64(message.ProgressDetail.Current) * 100 / float64(message.ProgressDetail.Total))
				}
			}
			report(api.Resource{
				ID: resourceID, ParentID: ref.Name(), Text: message.Status, Details: message.Progress,
				Status: status, Current: message.ProgressDetail.Current,
				Total: message.ProgressDetail.Total, Percent: percent,
			})
		}
		target, downloaded := strings.CutPrefix(message.Status, "Status: Downloaded newer image for ")
		if !downloaded {
			target, downloaded = strings.CutPrefix(message.Status, "Status: Image is up to date for ")
		}
		if downloaded {
			reported, err := name.ParseReference(target)
			if err != nil || reported.Name() != ref.Name() {
				return uncertain("Docker's completion message did not match the requested image.")
			}
			completed = true
		}
	}
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return uncertain("The request was canceled while reading Docker's pull output.")
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return uncertain("The request deadline expired while reading Docker's pull output.")
	case ctx.Err() != nil:
		return uncertain("The request ended while reading Docker's pull output.")
	case scanner.Err() != nil:
		return uncertain("Docker's pull output could not be read or a message exceeded the size limit.")
	case !completed:
		return uncertain("Docker's pull output ended without a matching completion message.")
	}
	success = true
	report(api.Resource{ID: ref.Name(), Text: "Image ready", Status: api.Done})
	return nil
}
