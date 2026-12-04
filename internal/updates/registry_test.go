package updates

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func hashBytes(body []byte) v1.Hash {
	sum := sha256.Sum256(body)
	return v1.Hash{Algorithm: "sha256", Hex: hex.EncodeToString(sum[:])}
}

func TestRegistryChecksOnlySelectedManifestAndConfig(t *testing.T) {
	platform := v1.Platform{OS: "linux", Architecture: "amd64"}
	for _, scenario := range []string{"single", "pinned", "index", "anonymous token", "variant fallback", "duplicate", "unknown platform", "wrong config platform", "wrong config digest", "private", "oversized"} {
		t.Run(scenario, func(t *testing.T) {
			config := []byte(`{"os":"linux","architecture":"amd64","rootfs":{"type":"layers","diff_ids":[]}}`)
			if scenario == "wrong config platform" {
				config = []byte(`{"os":"linux","architecture":"arm64"}`)
			}
			configHash := hashBytes(config)
			manifest, err := json.Marshal(v1.Manifest{
				SchemaVersion: 2, MediaType: types.OCIManifestSchema1,
				Config: v1.Descriptor{MediaType: types.OCIConfigJSON, Digest: configHash, Size: int64(len(config))},
				Layers: []v1.Descriptor{},
			})
			if err != nil {
				t.Fatal(err)
			}
			manifestHash := hashBytes(manifest)
			root := manifest
			rootType := types.OCIManifestSchema1
			if scenario == "index" || scenario == "variant fallback" || scenario == "duplicate" || scenario == "unknown platform" {
				entries := []v1.Descriptor{
					{MediaType: types.OCIManifestSchema1, Digest: manifestHash, Size: int64(len(manifest)), Platform: &platform},
					{MediaType: types.OCIManifestSchema1, Digest: manifestHash, Platform: &v1.Platform{OS: "linux", Architecture: "arm64"}},
				}
				switch scenario {
				case "variant fallback":
					entries[1].Platform = &v1.Platform{OS: "linux", Architecture: "amd64", Variant: "v3"}
				case "duplicate":
					entries[1].Platform = &platform
				case "unknown platform":
					entries[1].Platform = nil
				}
				root, err = json.Marshal(v1.IndexManifest{SchemaVersion: 2, MediaType: types.OCIImageIndex, Manifests: entries})
				if err != nil {
					t.Fatal(err)
				}
				rootType = types.OCIImageIndex
			}
			blobReads := 0
			registry := &Registry{transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				authorization := request.Header.Get("Authorization")
				if request.Method != http.MethodGet || request.URL.Scheme != "https" ||
					(authorization != "" && (scenario != "anonymous token" || authorization != "Bearer public-test-token" || request.URL.Host != "registry.example")) {
					t.Fatalf("check made a write, insecure or authenticated request: %s %s", request.Method, request.URL)
				}
				status := http.StatusOK
				headers := http.Header{}
				body := []byte(`{}`)
				mediaType := types.MediaType("application/json")
				switch request.URL.Path {
				case "/v2/":
					if scenario == "anonymous token" {
						status = http.StatusUnauthorized
						headers.Set("WWW-Authenticate", `Bearer realm="https://auth.registry.example/token",service="registry.example"`)
					}
				case "/token":
					if scenario != "anonymous token" || request.URL.Host != "auth.registry.example" || authorization != "" {
						t.Fatalf("unexpected credential request: %s", request.URL)
					}
					body = []byte(`{"token":"public-test-token","expires_in":300}`)
				case "/v2/demo/app/manifests/latest":
					if scenario == "pinned" {
						t.Fatal("digest-pinned image was changed to a tag")
					}
					body, mediaType = root, rootType
					if scenario == "private" {
						status, body = http.StatusUnauthorized, []byte(`{"errors":[{"code":"UNAUTHORIZED","message":"denied"}]}`)
					}
					if scenario == "oversized" {
						body = bytes.Repeat([]byte(" "), maxMetadataBytes+1)
					}
				case "/v2/demo/app/manifests/" + manifestHash.String():
					body, mediaType = manifest, types.OCIManifestSchema1
				case "/v2/demo/app/blobs/" + configHash.String():
					blobReads++
					body = config
					if scenario == "wrong config digest" {
						body = bytes.ReplaceAll(config, []byte("amd64"), []byte("bad64"))
					}
				default:
					t.Fatalf("unexpected request, possibly an image-layer download: %s", request.URL)
				}
				headers.Set("Content-Type", string(mediaType))
				return &http.Response{StatusCode: status, Header: headers, ContentLength: int64(len(body)), Body: io.NopCloser(bytes.NewReader(body))}, nil
			})}
			reference := "registry.example/demo/app:latest"
			if scenario == "pinned" {
				reference = "registry.example/demo/app@" + manifestHash.String()
			}
			got, err := registry.ConfigDigest(t.Context(), reference, platform)
			if scenario == "single" || scenario == "pinned" || scenario == "index" || scenario == "anonymous token" {
				if err != nil || got != configHash.String() || blobReads != 1 {
					t.Fatalf("selected image = %s, config reads = %d, error = %v", got, blobReads, err)
				}
			} else if err == nil || got != "" {
				t.Fatalf("uncertain/failed image reported as known: %q, %v", got, err)
			}
			if scenario == "variant fallback" || scenario == "duplicate" || scenario == "unknown platform" {
				if !errors.Is(err, ErrPlatformUncertain) || blobReads != 0 {
					t.Fatalf("ambiguous index was resolved: %s, %v", got, err)
				}
			}
		})
	}
}

func TestRegistryRefusesUnsupportedPlatformsAndPropagatesCancellation(t *testing.T) {
	registry := &Registry{transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		return nil, request.Context().Err()
	})}
	for _, platform := range []v1.Platform{
		{OS: "linux", Architecture: "amd64", Variant: "v3"},
		{OS: "windows", Architecture: "amd64"},
		{OS: "linux", Architecture: "arm64"},
	} {
		if _, err := registry.ConfigDigest(t.Context(), "example/app:latest", platform); !errors.Is(err, ErrPlatformUncertain) {
			t.Fatalf("unsupported platform not explicit: %v", err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := registry.ConfigDigest(ctx, "registry.example/demo/app:latest", v1.Platform{OS: "linux", Architecture: "amd64"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation hidden: %v", err)
	}
}

func TestMetadataTransportRejectsWritesInsecureAndOversizedRequests(t *testing.T) {
	calls := 0
	transport := metadataTransport{next: roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", maxMetadataBytes+1)))}, nil
	})}
	for _, request := range []struct{ method, url string }{
		{http.MethodPost, "https://registry.example/token"},
		{http.MethodGet, "http://registry.example/v2/"},
		{http.MethodGet, "https://registry.example/v2/"},
	} {
		req, err := http.NewRequest(request.method, request.url, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := transport.RoundTrip(req); err == nil {
			t.Fatal("unsafe or oversized metadata request accepted")
		}
	}
	if calls != 1 {
		t.Fatalf("unsafe requests reached the network: %d", calls)
	}
}
