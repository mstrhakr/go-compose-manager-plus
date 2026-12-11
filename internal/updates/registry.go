package updates

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

const maxMetadataBytes = 1 << 20

var (
	ErrPlatformUncertain   = errors.New("the Docker pull platform cannot be established safely")
	ErrRegistryUnavailable = errors.New("public registry metadata unavailable; authentication, rate limits or network access may be required")
)

type Registry struct {
	transport http.RoundTripper
}

func NewRegistry() *Registry {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 5 * time.Second
	return &Registry{transport: transport}
}

type metadataTransport struct {
	next http.RoundTripper
}

func (t metadataTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method != http.MethodGet || request.URL.Scheme != "https" {
		return nil, errors.New("registry checks require read-only HTTPS metadata requests")
	}
	response, err := t.next.RoundTrip(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxMetadataBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxMetadataBytes {
		return nil, errors.New("registry metadata exceeds size limit")
	}
	response.Body = io.NopCloser(bytes.NewReader(body))
	return response, nil
}

func simplePlatform(platform v1.Platform) bool {
	return platform.OS == "linux" && platform.Architecture == "amd64" &&
		platform.Variant == "" && platform.OSVersion == "" &&
		len(platform.OSFeatures) == 0 && len(platform.Features) == 0
}

// ConfigDigest reads manifests and image configuration only. It never downloads
// layers, writes to Docker, uses a credential keychain, or guesses variant fallback.
func (r *Registry) ConfigDigest(ctx context.Context, image string, platform v1.Platform) (string, error) {
	if !simplePlatform(platform) {
		return "", ErrPlatformUncertain
	}
	ref, err := name.ParseReference(image)
	if err != nil {
		return "", errors.New("published image reference is invalid")
	}
	if ref.Context().Registry.Scheme() != "https" {
		return "", errors.New("insecure registries are unsupported by the public checker")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	options := []remote.Option{
		remote.WithContext(ctx), remote.WithAuth(authn.Anonymous),
		remote.WithTransport(metadataTransport{next: r.transport}),
		remote.WithRetryBackoff(remote.Backoff{Steps: 1}),
	}
	descriptor, err := remote.Get(ref, options...)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", ErrRegistryUnavailable
	}
	if descriptor.MediaType == types.OCIImageIndex || descriptor.MediaType == types.DockerManifestList {
		var index v1.IndexManifest
		if err := json.Unmarshal(descriptor.Manifest, &index); err != nil {
			return "", errors.New("registry image index is invalid")
		}
		var selected *v1.Descriptor
		for i := range index.Manifests {
			entry := &index.Manifests[i]
			if entry.Platform == nil {
				return "", ErrPlatformUncertain
			}
			if entry.Platform.OS != platform.OS || entry.Platform.Architecture != platform.Architecture {
				continue
			}
			if !entry.Platform.Equals(platform) || selected != nil ||
				(entry.MediaType != types.OCIManifestSchema1 && entry.MediaType != types.DockerManifestSchema2) {
				return "", ErrPlatformUncertain
			}
			selected = entry
		}
		if selected == nil {
			return "", ErrPlatformUncertain
		}
		descriptor, err = remote.Get(ref.Context().Digest(selected.Digest.String()), options...)
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return "", ErrRegistryUnavailable
		}
	}
	if descriptor.MediaType != types.OCIManifestSchema1 && descriptor.MediaType != types.DockerManifestSchema2 {
		return "", errors.New("registry artifact is not a supported image manifest")
	}
	imageMetadata, err := descriptor.Image()
	if err != nil {
		return "", errors.New("registry image metadata is invalid")
	}
	config, err := imageMetadata.ConfigFile()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", ErrRegistryUnavailable
	}
	if actual := config.Platform(); actual == nil || !actual.Equals(platform) {
		return "", ErrPlatformUncertain
	}
	digest, err := imageMetadata.ConfigName()
	if err != nil || digest.Algorithm != "sha256" {
		return "", errors.New("registry image configuration digest is invalid")
	}
	return digest.String(), nil
}
