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

func TestLocalImageAvailableChecksReferenceAndPlatform(t *testing.T) {
	id := "sha256:" + strings.Repeat("a", 64)
	for _, tt := range []struct {
		name      string
		status    int
		body      string
		platform  string
		available bool
		wantErr   bool
	}{
		{"cached", http.StatusOK, `{"Id":"` + id + `","Os":"linux","Architecture":"amd64"}`, "linux/x86_64", true, false},
		{"arm alias", http.StatusOK, `{"Id":"` + id + `","Os":"linux","Architecture":"arm64","Variant":"v8"}`, "linux/arm64", true, false},
		{"absent", http.StatusNotFound, "", "linux/amd64", false, false},
		{"different platform", http.StatusOK, `{"Id":"` + id + `","Os":"linux","Architecture":"arm64"}`, "linux/amd64", false, true},
		{"unverified variant", http.StatusOK, `{"Id":"` + id + `","Os":"linux","Architecture":"arm","Variant":"v6"}`, "linux/arm", false, true},
		{"invalid metadata", http.StatusOK, `{"Id":"private","Os":"linux","Architecture":"amd64"}`, "linux/amd64", false, true},
		{"daemon failure", http.StatusInternalServerError, `private daemon message`, "linux/amd64", false, true},
		{"invalid platform", http.StatusOK, `{}`, "amd64", false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &Client{http: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				if request.Method != http.MethodGet ||
					request.URL.Path != "/v1.40/images/registry.example/team/web:v1/json" {
					t.Fatalf("unexpected request %s %s", request.Method, request.URL)
				}
				return &http.Response{StatusCode: tt.status, Body: io.NopCloser(strings.NewReader(tt.body))}, nil
			})}}
			available, err := client.LocalImageAvailable(t.Context(), "registry.example/team/web:v1", tt.platform)
			if available != tt.available || (err != nil) != tt.wantErr || err != nil && strings.Contains(err.Error(), "private") {
				t.Fatalf("available=%v error=%v", available, err)
			}
		})
	}
}

func TestLocalImageAvailableUsesEnginePlatformWhenUnspecified(t *testing.T) {
	id := "sha256:" + strings.Repeat("a", 64)
	client := &Client{http: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		body := `{"Id":"` + id + `","Os":"linux","Architecture":"amd64"}`
		if request.URL.Path == "/v1.40/info" {
			body = `{"OSType":"linux","Architecture":"x86_64"}`
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	if available, err := client.LocalImageAvailable(t.Context(), "web:v1", ""); !available || err != nil {
		t.Fatalf("engine platform image available=%v error=%v", available, err)
	}
}
