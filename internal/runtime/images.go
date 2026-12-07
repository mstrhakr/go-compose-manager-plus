package runtime

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/containerd/platforms"
	"github.com/google/go-containerregistry/pkg/name"
)

var errLocalImageNotFound = errors.New("Docker image is not available locally")

type ImagePlatform struct {
	OS           string
	Architecture string
	Variant      string
}

type ImageIdentity struct {
	ID string
	ImagePlatform
}

func (c *Client) readImageMetadata(ctx context.Context, path string, target any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/v1.40/"+path, nil)
	if err != nil {
		return fmt.Errorf("create Docker image metadata request: %w", err)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("read Docker image metadata: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return errLocalImageNotFound
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Docker image metadata returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("read Docker image metadata body: %w", err)
	}
	if len(body) > maxResponseBytes {
		return errors.New("Docker image metadata exceeds size limit")
	}
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("decode Docker image metadata: %w", err)
	}
	return nil
}

// LocalImageAvailable checks the mutable reference and requested platform at
// this instant. It does not assert that the image cannot later be removed.
func (c *Client) LocalImageAvailable(ctx context.Context, image, platform string) (bool, error) {
	ref, err := name.ParseReference(image)
	if err != nil {
		return false, errors.New("invalid Docker image reference")
	}
	wantedString := platform
	if platform == "" {
		wanted, err := c.EnginePlatform(ctx)
		if err != nil {
			return false, errors.New("Docker engine platform is unavailable")
		}
		wantedString = wanted.OS + "/" + wanted.Architecture
	} else {
		parts := strings.Split(platform, "/")
		if len(parts) < 2 || len(parts) > 3 || !pullPlatformPattern.MatchString(platform) {
			return false, errors.New("unsupported Docker image platform")
		}
	}
	wanted, err := platforms.Parse(wantedString)
	if err != nil {
		return false, errors.New("unsupported Docker image platform")
	}
	var local struct {
		ID           string `json:"Id"`
		OS           string `json:"Os"`
		Architecture string `json:"Architecture"`
		Variant      string `json:"Variant"`
	}
	if err := c.readImageMetadata(ctx, "images/"+url.PathEscape(ref.Name())+"/json", &local); err != nil {
		if errors.Is(err, errLocalImageNotFound) {
			return false, nil
		}
		return false, errors.New("could not inspect local Docker image")
	}
	digest := strings.TrimPrefix(local.ID, "sha256:")
	if !strings.HasPrefix(local.ID, "sha256:") || len(digest) != 64 || local.OS == "" || local.Architecture == "" {
		return false, errors.New("local Docker image identity or platform is unavailable")
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return false, errors.New("local Docker image identity is invalid")
	}
	localString := local.OS + "/" + local.Architecture
	if local.Variant != "" {
		localString += "/" + local.Variant
	}
	localPlatform, err := platforms.Parse(localString)
	if err != nil {
		return false, errors.New("local Docker image platform is invalid")
	}
	wanted = platforms.Normalize(wanted)
	localPlatform = platforms.Normalize(localPlatform)
	if wanted.OS != localPlatform.OS || wanted.Architecture != localPlatform.Architecture ||
		wanted.Variant != localPlatform.Variant {
		return false, errors.New("local Docker image platform cannot be verified")
	}
	return true, nil
}

func (c *Client) EnginePlatform(ctx context.Context) (ImagePlatform, error) {
	var info struct {
		OS           string `json:"OSType"`
		Architecture string `json:"Architecture"`
	}
	if err := c.readImageMetadata(ctx, "info", &info); err != nil {
		return ImagePlatform{}, err
	}
	switch info.Architecture {
	case "x86_64":
		info.Architecture = "amd64"
	case "aarch64":
		info.Architecture = "arm64"
	}
	if info.OS == "" || info.Architecture == "" {
		return ImagePlatform{}, errors.New("Docker engine platform is unavailable")
	}
	return ImagePlatform{OS: info.OS, Architecture: info.Architecture}, nil
}

// InspectImage uses an immutable image ID, not a mutable tag or container name.
func (c *Client) InspectImage(ctx context.Context, id string) (ImageIdentity, error) {
	digest := strings.TrimPrefix(id, "sha256:")
	if !strings.HasPrefix(id, "sha256:") || len(digest) != 64 {
		return ImageIdentity{}, errors.New("Docker image ID must be a sha256 digest")
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return ImageIdentity{}, errors.New("Docker image ID must be a sha256 digest")
	}
	var image struct {
		ID           string `json:"Id"`
		OS           string `json:"Os"`
		Architecture string `json:"Architecture"`
		Variant      string `json:"Variant"`
	}
	if err := c.readImageMetadata(ctx, "images/"+id+"/json", &image); err != nil {
		return ImageIdentity{}, err
	}
	if image.ID != id || image.OS == "" || image.Architecture == "" {
		return ImageIdentity{}, errors.New("Docker returned a different image or missing platform")
	}
	return ImageIdentity{ID: image.ID, ImagePlatform: ImagePlatform{
		OS: image.OS, Architecture: image.Architecture, Variant: image.Variant,
	}}, nil
}
