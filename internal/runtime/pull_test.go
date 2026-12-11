package runtime

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/docker/compose/v5/pkg/api"
)

func TestPullImageRequestsOnlyTheSelectedReference(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	for _, tt := range []struct {
		image, repository, tag, platform, status string
	}{
		{"alpine", "index.docker.io/library/alpine", "latest", "", "Status: Downloaded newer image for alpine:latest"},
		{"registry.example:5000/app:stable", "registry.example:5000/app", "stable", "linux/arm64/v8", "Status: Image is up to date for registry.example:5000/app:stable"},
		{"registry.example/app:old@" + digest, "registry.example/app", digest, "linux/amd64", "Status: Downloaded newer image for registry.example/app@" + digest},
	} {
		t.Run(tt.image, func(t *testing.T) {
			client := &Client{stream: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				query := request.URL.Query()
				if request.Method != http.MethodPost || request.URL.Path != "/v1.40/images/create" ||
					query.Get("fromImage") != tt.repository || query.Get("tag") != tt.tag ||
					query.Get("platform") != tt.platform || request.Header.Get("X-Registry-Auth") != "" {
					t.Fatalf("unexpected Docker pull request: %s %s", request.Method, request.URL)
				}
				body := `{"status":"Pulling"}` + "\n" + `{"status":"` + tt.status + `"}` + "\n"
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}, mutationGate: testMutationGate(t)}
			if err := client.PullImage(t.Context(), tt.image, tt.platform); err != nil {
				t.Fatalf("pull failed: %v", err)
			}
		})
	}
}

func TestPullImageIsBlockedBeforeDockerWhenMutationGateIsClosed(t *testing.T) {
	client := &Client{stream: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("blocked image pull contacted Docker")
		return nil, nil
	})}}
	if err := client.PullImage(t.Context(), "example/app:stable", ""); !errors.Is(err, ErrDockerMutationsDisabled) {
		t.Fatalf("blocked image pull error = %v", err)
	}
}

func TestPullImagePublishesPerLayerProgress(t *testing.T) {
	body := strings.Join([]string{
		`{"status":"Pulling fs layer","id":"layer-a"}`,
		`{"status":"Downloading","progressDetail":{"current":25,"total":100},"progress":"[==> ] 25%","id":"layer-a"}`,
		`{"status":"Pull complete","id":"layer-a"}`,
		`{"status":"Status: Downloaded newer image for example/app:stable"}`,
	}, "\n") + "\n"
	client := &Client{stream: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}, mutationGate: testMutationGate(t)}
	processor := &testComposeProgress{}
	ctx, err := WithPullProgress(t.Context(), processor)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.PullImage(ctx, "example/app:stable", ""); err != nil {
		t.Fatal(err)
	}
	processor.mu.Lock()
	defer processor.mu.Unlock()
	var download *api.Resource
	for i := range processor.resources {
		if processor.resources[i].ID == "layer-a" && processor.resources[i].Text == "Downloading" {
			download = &processor.resources[i]
		}
	}
	if download == nil || download.Current != 25 || download.Total != 100 || download.Percent != 25 {
		t.Fatalf("download progress was not reported: %+v", processor.resources)
	}
	if len(processor.starts) != 1 || len(processor.finished) != 1 || !processor.finished[0] {
		t.Fatalf("pull lifecycle events were not reported: starts=%v finished=%v", processor.starts, processor.finished)
	}
}

func TestPullImageDoesNotReportUncertainOrFailedStreamsAsSuccess(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"http failure", http.StatusInternalServerError, `private fixture`, ErrImagePullUncertain},
		{"error message", http.StatusOK, `{"error":"private fixture"}`, ErrImagePullFailed},
		{"error detail", http.StatusOK, `{"errorDetail":{"message":"private fixture"}}`, ErrImagePullFailed},
		{"empty error detail", http.StatusOK, "{\"status\":\"Status: Image is up to date for example/app:stable\"}\n{\"errorDetail\":{}}\n", ErrImagePullUncertain},
		{"error after completion", http.StatusOK, "{\"status\":\"Status: Image is up to date for example/app:stable\"}\n{\"error\":\"private fixture\"}\n", ErrImagePullFailed},
		{"different target", http.StatusOK, `{"status":"Status: Downloaded newer image for example/app:other"}`, ErrImagePullUncertain},
		{"empty stream", http.StatusOK, "", ErrImagePullUncertain},
		{"incomplete stream", http.StatusOK, `{"status":"Downloading"}`, ErrImagePullUncertain},
		{"truncated stream", http.StatusOK, `{"status":"Status: Downloaded`, ErrImagePullUncertain},
		{"oversized message", http.StatusOK, strings.Repeat("x", maxPullMessageBytes+1), ErrImagePullUncertain},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &Client{stream: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: tt.status, Body: io.NopCloser(strings.NewReader(tt.body))}, nil
			})}, mutationGate: testMutationGate(t)}
			err := client.PullImage(t.Context(), "example/app:stable", "")
			if !errors.Is(err, tt.want) || strings.Contains(err.Error(), "private fixture") {
				t.Fatalf("pull error = %v, want %v", err, tt.want)
			}
		})
	}
}

type failedPullReader struct{}

func (failedPullReader) Read([]byte) (int, error) { return 0, errors.New("private fixture") }
func (failedPullReader) Close() error             { return nil }

func TestPullImageTreatsTransportAndStreamLossAsUncertain(t *testing.T) {
	for _, tt := range []struct {
		name string
		call func(*http.Request) (*http.Response, error)
	}{
		{"transport", func(*http.Request) (*http.Response, error) { return nil, errors.New("private fixture") }},
		{"stream", func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: failedPullReader{}}, nil
		}},
		{"stream lost after status", func(*http.Request) (*http.Response, error) {
			body := io.MultiReader(strings.NewReader("{\"status\":\"Status: Image is up to date for example/app:stable\"}\n"), failedPullReader{})
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body)}, nil
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &Client{stream: &http.Client{Transport: roundTripFunc(tt.call)}, mutationGate: testMutationGate(t)}
			err := client.PullImage(context.Background(), "example/app:stable", "")
			if !errors.Is(err, ErrImagePullUncertain) || strings.Contains(err.Error(), "private fixture") {
				t.Fatalf("pull error = %v", err)
			}
		})
	}
}

func TestPullImageRejectsInvalidInputsBeforeContactingDocker(t *testing.T) {
	client := &Client{stream: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid request contacted Docker")
		return nil, nil
	})}, mutationGate: testMutationGate(t)}
	for _, tt := range []struct{ image, platform string }{
		{"", ""},
		{"https://example/app", ""},
		{"example/app", "../amd64"},
		{"example/app", "linux/amd64/variant/extra"},
	} {
		if err := client.PullImage(t.Context(), tt.image, tt.platform); err == nil {
			t.Fatalf("invalid pull accepted: %+v", tt)
		}
	}
}
