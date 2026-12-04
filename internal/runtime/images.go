package runtime

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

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
