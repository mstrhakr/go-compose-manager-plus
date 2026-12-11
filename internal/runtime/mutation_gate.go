package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	ErrDockerMutationsDisabled = errors.New("Docker mutations are disabled until the discovery-root mount is verified")
	ErrDockerPathUnverified    = errors.New("Docker host path mapping could not be verified")
)

type ContainerMount struct {
	Type        string
	Source      string
	Destination string
}

const maxContainerMounts = 4096

type MutationGate struct {
	mu      sync.RWMutex
	enabled bool
	root    string
	mounts  []ContainerMount
	warning string
}

func NewMutationGate() *MutationGate {
	return &MutationGate{warning: unverifiedMountWarning}
}

const (
	unverifiedMountWarning = "Read-only mode: the manager could not verify that the discovery root maps to the same path on the Docker host. Fix the bind mount and restart."
	changedRootWarning     = "Read-only mode: the discovery root changed. Restart the manager after confirming the host/container path mapping."
)

func (g *MutationGate) Verify(root string, mounts []ContainerMount) error {
	if g == nil {
		return ErrDockerMutationsDisabled
	}
	if !filepath.IsAbs(root) || filepath.Clean(root) != root {
		g.Disable()
		return errors.New("discovery root must be a clean absolute path")
	}
	if err := validateContainerMounts(mounts); err != nil {
		g.Disable()
		return err
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		g.Disable()
		return errors.New("discovery root is not an accessible directory")
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil || resolvedRoot != root {
		g.Disable()
		return ErrDockerPathUnverified
	}
	if !identityMappedPath(mounts, root) {
		g.Disable()
		return ErrDockerPathUnverified
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.root = root
	g.mounts = append([]ContainerMount(nil), mounts...)
	g.enabled = true
	g.warning = ""
	return nil
}

func (g *MutationGate) Disable() {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.enabled = false
	g.root = ""
	g.mounts = nil
	g.warning = unverifiedMountWarning
}

func (g *MutationGate) Status() (bool, string) {
	if g == nil {
		return false, unverifiedMountWarning
	}
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.enabled, g.warning
}

func (g *MutationGate) Warning() string {
	_, warning := g.Status()
	return warning
}

func (g *MutationGate) ChangeRoot(change func() (bool, error)) error {
	if g == nil {
		return ErrDockerMutationsDisabled
	}
	if change == nil {
		return errors.New("discovery root change is unavailable")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	changed, err := change()
	if err != nil {
		return err
	}
	if !changed {
		return nil
	}
	g.enabled = false
	g.root = ""
	g.mounts = nil
	g.warning = changedRootWarning
	return nil
}

func (g *MutationGate) WithMutation(
	projectRoot string,
	paths []string,
	mutate func(string, []ContainerMount) error,
) error {
	if g == nil || mutate == nil {
		return ErrDockerMutationsDisabled
	}
	g.mu.RLock()
	defer g.mu.RUnlock()
	if !g.enabled {
		return ErrDockerMutationsDisabled
	}
	resolvedRoot, err := filepath.EvalSymlinks(g.root)
	if err != nil || resolvedRoot != g.root {
		return ErrDockerPathUnverified
	}
	if projectRoot != "" && (!filepath.IsAbs(projectRoot) ||
		filepath.Clean(projectRoot) != projectRoot || !isWithinPath(g.root, projectRoot) ||
		!identityMappedPath(g.mounts, projectRoot)) {
		return ErrDockerPathUnverified
	}
	for _, path := range paths {
		if !isWithinPath(g.root, path) || !identityMappedPath(g.mounts, path) {
			return ErrDockerPathUnverified
		}
	}
	return mutate(g.root, g.mounts)
}

func identityMappedFilePath(mounts []ContainerMount, root, path string) bool {
	if !filepath.IsAbs(root) || !filepath.IsAbs(path) || filepath.Clean(path) != path || !isWithinPath(root, path) {
		return false
	}
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	current := root
	if !identityMappedPath(mounts, current) {
		return false
	}
	for _, component := range strings.Split(relative, string(filepath.Separator)) {
		if component == "." {
			continue
		}
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if err != nil || info.Mode()&os.ModeSymlink != 0 || !identityMappedPath(mounts, current) {
			return false
		}
	}
	return true
}

func identityMappedPath(mounts []ContainerMount, path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	path = filepath.Clean(path)
	best := -1
	for index, mount := range mounts {
		if !filepath.IsAbs(mount.Destination) || filepath.Clean(mount.Destination) != mount.Destination ||
			!isWithinPath(mount.Destination, path) {
			continue
		}
		if best >= 0 && mount.Destination == mounts[best].Destination {
			return false
		}
		if best < 0 || len(mount.Destination) > len(mounts[best].Destination) {
			best = index
		}
	}
	if best < 0 {
		return false
	}
	mount := mounts[best]
	if mount.Type != "bind" || !filepath.IsAbs(mount.Source) || filepath.Clean(mount.Source) != mount.Source {
		return false
	}
	relative, err := filepath.Rel(mount.Destination, path)
	if err != nil {
		return false
	}
	return filepath.Clean(filepath.Join(mount.Source, relative)) == path
}

func validateContainerMounts(mounts []ContainerMount) error {
	if mounts == nil {
		return errors.New("Docker inspection did not return container mounts")
	}
	if len(mounts) > maxContainerMounts {
		return errors.New("Docker inspection returned too many container mounts")
	}
	for _, mount := range mounts {
		if !filepath.IsAbs(mount.Destination) || filepath.Clean(mount.Destination) != mount.Destination {
			return fmt.Errorf("Docker inspection returned an invalid container mount")
		}
		switch mount.Type {
		case "bind", "volume":
			if !filepath.IsAbs(mount.Source) || filepath.Clean(mount.Source) != mount.Source {
				return errors.New("Docker inspection returned an invalid host mount source")
			}
		case "tmpfs":
			if mount.Source != "" {
				return errors.New("Docker inspection returned an invalid tmpfs source")
			}
		default:
			return errors.New("Docker inspection returned an unsupported mount type")
		}
	}
	return nil
}
