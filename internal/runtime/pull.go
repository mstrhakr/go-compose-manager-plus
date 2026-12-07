package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
)

const maxPullMessageBytes = 1 << 20
const maxPullOutputBytes = 64 << 20

var (
	ErrImagePullFailed    = errors.New("Docker reported that image preparation failed")
	ErrImagePullUncertain = errors.New("Docker image preparation outcome is uncertain")
	pullPlatformPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*(/[a-z0-9][a-z0-9_.-]*(/[a-z0-9][a-z0-9_.-]*)?)?$`)
)

// PullImage prepares one public image without changing containers. The caller
// must enforce Compose policies, engine binding, and any required verification.
// An uncertain outcome must not be reported as a successful preparation.
func (c *Client) PullImage(ctx context.Context, image, platform string) error {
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
	response, err := c.stream.Do(request)
	if err != nil {
		return ErrImagePullUncertain
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: Docker returned HTTP %d", ErrImagePullUncertain, response.StatusCode)
	}
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 4096), maxPullMessageBytes)
	total := 0
	completed := false
	for scanner.Scan() {
		total += len(scanner.Bytes()) + 1
		if total > maxPullOutputBytes {
			return ErrImagePullUncertain
		}
		var message struct {
			Status      string `json:"status"`
			Error       string `json:"error"`
			ErrorDetail *struct {
				Message string `json:"message"`
			} `json:"errorDetail"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &message); err != nil {
			return ErrImagePullUncertain
		}
		if message.Error != "" || message.ErrorDetail != nil && message.ErrorDetail.Message != "" {
			return ErrImagePullFailed
		}
		if message.ErrorDetail != nil {
			return ErrImagePullUncertain
		}
		target, downloaded := strings.CutPrefix(message.Status, "Status: Downloaded newer image for ")
		if !downloaded {
			target, downloaded = strings.CutPrefix(message.Status, "Status: Image is up to date for ")
		}
		if downloaded {
			reported, err := name.ParseReference(target)
			if err != nil || reported.Name() != ref.Name() {
				return ErrImagePullUncertain
			}
			completed = true
		}
	}
	if scanner.Err() != nil || ctx.Err() != nil || !completed {
		return ErrImagePullUncertain
	}
	return nil
}
