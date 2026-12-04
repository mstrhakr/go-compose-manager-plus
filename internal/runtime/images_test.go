package runtime

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestImageCheckMetadataUsesReadOnlyImmutableIdentity(t *testing.T) {
	id := "sha256:" + strings.Repeat("a", 64)
	client := &Client{http: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.Method != http.MethodGet {
			t.Fatalf("image check mutated Docker: %s", request.Method)
		}
		body := ""
		switch request.URL.Path {
		case "/v1.40/info":
			body = `{"OSType":"linux","Architecture":"x86_64"}`
		case "/v1.40/images/" + id + "/json":
			body = `{"Id":"` + id + `","Os":"linux","Architecture":"amd64"}`
		default:
			t.Fatalf("unexpected Docker request: %s", request.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	platform, err := client.EnginePlatform(t.Context())
	if err != nil || platform.OS != "linux" || platform.Architecture != "amd64" {
		t.Fatalf("engine platform = %#v, %v", platform, err)
	}
	image, err := client.InspectImage(t.Context(), id)
	if err != nil || image.ID != id || image.ImagePlatform != platform {
		t.Fatalf("image identity = %#v, %v", image, err)
	}
	if _, err := client.InspectImage(t.Context(), "example/app:latest"); err == nil {
		t.Fatal("mutable reference accepted as immutable baseline")
	}
}

func TestImageCheckMetadataRefusesMissingAndDifferentEvidence(t *testing.T) {
	id := "sha256:" + strings.Repeat("a", 64)
	for _, body := range []string{`{}`, `null`, `{`, `{"Id":"sha256:wrong","Os":"linux","Architecture":"amd64"}`} {
		client := &Client{http: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}}
		if _, err := client.InspectImage(t.Context(), id); err == nil {
			t.Fatalf("invalid image evidence accepted: %s", body)
		}
		if _, err := client.EnginePlatform(t.Context()); err == nil {
			t.Fatalf("missing engine platform accepted: %s", body)
		}
	}
}
