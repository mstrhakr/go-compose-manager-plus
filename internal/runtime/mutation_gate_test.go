package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testMutationGate(t *testing.T) *MutationGate {
	t.Helper()
	gate := NewMutationGate()
	root := filepath.VolumeName(t.TempDir()) + string(os.PathSeparator)
	if err := gate.Verify(root, []ContainerMount{{Type: "bind", Source: root, Destination: root}}); err != nil {
		t.Fatal(err)
	}
	return gate
}

func TestMutationGateRequiresIdentityMappingAndBlocksNestedRemaps(t *testing.T) {
	root := t.TempDir()
	nested := filepath.Join(root, "nested")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	gate := NewMutationGate()
	mounts := []ContainerMount{
		{Type: "bind", Source: root, Destination: root},
		{Type: "bind", Source: t.TempDir(), Destination: nested},
		{Type: "tmpfs", Destination: filepath.Join(filepath.Dir(root), "tmpfs-mount")},
	}
	if err := gate.Verify(root, mounts); err != nil {
		t.Fatal(err)
	}
	if !identityMappedPath(mounts, root+string(filepath.Separator)) {
		t.Fatal("trailing separator changed an identity-mapped path")
	}
	called := false
	err := gate.WithMutation(nested, []string{filepath.Join(nested, "compose.yaml")}, func(string, []ContainerMount) error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrDockerPathUnverified) || called {
		t.Fatalf("nested remap allowed mutation: err=%v called=%t", err, called)
	}
}

func TestMutationGateFailsClosedAndRejectsMismatchedRootMount(t *testing.T) {
	root := t.TempDir()
	gate := NewMutationGate()
	if err := gate.Verify(root, []ContainerMount{{Type: "bind", Source: t.TempDir(), Destination: root}}); !errors.Is(err, ErrDockerPathUnverified) {
		t.Fatalf("mismatched mapping accepted: %v", err)
	}
	if allowed, warning := gate.Status(); allowed || warning == "" {
		t.Fatalf("failed verification status = %t, %q", allowed, warning)
	}
	called := false
	err := gate.WithMutation("", nil, func(string, []ContainerMount) error {
		called = true
		return nil
	})
	if !errors.Is(err, ErrDockerMutationsDisabled) || called {
		t.Fatalf("unverified mutation ran: err=%v called=%t", err, called)
	}
}

func TestMutationGateRootChangeWaitsForMutationAndInvalidates(t *testing.T) {
	gate := testMutationGate(t)
	root := gate.root
	started, release := make(chan struct{}), make(chan struct{})
	mutationDone := make(chan error, 1)
	go func() {
		mutationDone <- gate.WithMutation(root, nil, func(string, []ContainerMount) error {
			close(started)
			<-release
			return nil
		})
	}()
	<-started
	changeDone := make(chan error, 1)
	go func() {
		changeDone <- gate.ChangeRoot(func() (bool, error) { return true, nil })
	}()
	select {
	case err := <-changeDone:
		t.Fatalf("root change passed an active mutation: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	if err := <-mutationDone; err != nil {
		t.Fatal(err)
	}
	if err := <-changeDone; err != nil {
		t.Fatal(err)
	}
	if allowed, warning := gate.Status(); allowed || warning != changedRootWarning {
		t.Fatalf("changed-root status = %t, %q", allowed, warning)
	}
}

func TestMutationGateSameRootDoesNotInvalidate(t *testing.T) {
	gate := testMutationGate(t)
	if err := gate.ChangeRoot(func() (bool, error) { return false, nil }); err != nil {
		t.Fatal(err)
	}
	if allowed, warning := gate.Status(); !allowed || warning != "" {
		t.Fatalf("unchanged-root status = %t, %q", allowed, warning)
	}
}
