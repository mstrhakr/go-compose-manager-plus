package runtime

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ContainerInspection is a discrete Docker observation, not a continuous
// assertion about the container's state between inspections.
type ContainerInspection struct {
	ID        string
	State     string
	Health    string
	StartedAt time.Time
	TTY       *bool
}

// InspectContainer queries the read-only Docker container inspection endpoint.
func (c *Client) InspectContainer(ctx context.Context, id string) (ContainerInspection, error) {
	if len(id) != 64 {
		return ContainerInspection{}, errors.New("Docker container ID must be 64 hexadecimal characters")
	}
	if _, err := hex.DecodeString(id); err != nil {
		return ContainerInspection{}, fmt.Errorf("invalid Docker container ID: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://docker/v1.40/containers/"+id+"/json", nil)
	if err != nil {
		return ContainerInspection{}, fmt.Errorf("create Docker inspect request: %w", err)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return ContainerInspection{}, fmt.Errorf("inspect Docker container: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return ContainerInspection{}, fmt.Errorf("Docker inspect returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return ContainerInspection{}, fmt.Errorf("read Docker inspect: %w", err)
	}
	if len(body) > maxResponseBytes {
		return ContainerInspection{}, errors.New("Docker inspect exceeds size limit")
	}
	var raw struct {
		ID     string `json:"Id"`
		Config *struct {
			TTY         *bool `json:"Tty"`
			Healthcheck *struct {
				Test []string `json:"Test"`
			} `json:"Healthcheck"`
		} `json:"Config"`
		State *struct {
			Status    string `json:"Status"`
			StartedAt string `json:"StartedAt"`
			Health    *struct {
				Status string `json:"Status"`
			} `json:"Health"`
		} `json:"State"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return ContainerInspection{}, fmt.Errorf("decode Docker inspect: %w", err)
	}
	if raw.ID != id || raw.State == nil {
		return ContainerInspection{}, errors.New("Docker inspect returned a different container or missing state")
	}
	state := raw.State.Status
	switch state {
	case "created", "running", "paused", "restarting", "removing", "exited", "dead":
	default:
		state = "unknown"
	}
	health := "unknown"
	if raw.Config != nil && (raw.Config.Healthcheck == nil ||
		(len(raw.Config.Healthcheck.Test) > 0 && raw.Config.Healthcheck.Test[0] == "NONE")) {
		health = "none"
	}
	if raw.State.Health != nil {
		switch raw.State.Health.Status {
		case "starting", "healthy", "unhealthy":
			health = raw.State.Health.Status
		default:
			health = "unknown"
		}
	}
	var started time.Time
	if raw.State.StartedAt != "" {
		started, err = time.Parse(time.RFC3339Nano, raw.State.StartedAt)
		if err != nil {
			return ContainerInspection{}, fmt.Errorf("invalid Docker start time: %w", err)
		}
	}
	result := ContainerInspection{ID: id, State: state, Health: health, StartedAt: started}
	if raw.Config != nil {
		result.TTY = raw.Config.TTY
	}
	return result, nil
}

func (c *Client) InspectSelfContainerMounts(ctx context.Context) ([]ContainerMount, error) {
	hostname, err := os.Hostname()
	if err != nil {
		return nil, errors.New("manager container identity is unavailable")
	}
	if len(hostname) != 12 && len(hostname) != 64 {
		return nil, errors.New("manager hostname is not a Docker container ID")
	}
	if _, err := hex.DecodeString(hostname); err != nil {
		return nil, errors.New("manager hostname is not a Docker container ID")
	}
	return c.inspectContainerMounts(ctx, strings.ToLower(hostname))
}

func (c *Client) inspectContainerMounts(ctx context.Context, hostname string) ([]ContainerMount, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://docker/v1.40/containers/"+hostname+"/json", nil)
	if err != nil {
		return nil, fmt.Errorf("create manager container inspect request: %w", err)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("inspect manager container mounts: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("manager container inspect returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read manager container inspection: %w", err)
	}
	if len(body) > maxResponseBytes {
		return nil, errors.New("manager container inspection exceeds size limit")
	}
	var raw struct {
		ID     string `json:"Id"`
		Config *struct {
			Hostname string `json:"Hostname"`
		} `json:"Config"`
		State *struct {
			Status string `json:"Status"`
		} `json:"State"`
		Mounts []struct {
			Type        string `json:"Type"`
			Source      string `json:"Source"`
			Destination string `json:"Destination"`
		} `json:"Mounts"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode manager container inspection: %w", err)
	}
	_, idErr := hex.DecodeString(raw.ID)
	if len(raw.ID) != 64 || idErr != nil || !strings.HasPrefix(strings.ToLower(raw.ID), hostname) ||
		raw.Config == nil || raw.Config.Hostname != hostname ||
		raw.State == nil || raw.State.Status != "running" || raw.Mounts == nil {
		return nil, errors.New("Docker did not verify the running manager container identity and mounts")
	}
	mounts := make([]ContainerMount, 0, len(raw.Mounts))
	for _, mount := range raw.Mounts {
		source, destination := mount.Source, mount.Destination
		if filepath.IsAbs(source) {
			source = filepath.Clean(source)
		}
		if filepath.IsAbs(destination) {
			destination = filepath.Clean(destination)
		}
		mounts = append(mounts, ContainerMount{
			Type: mount.Type, Source: source, Destination: destination,
		})
	}
	if err := validateContainerMounts(mounts); err != nil {
		return nil, err
	}
	return mounts, nil
}
