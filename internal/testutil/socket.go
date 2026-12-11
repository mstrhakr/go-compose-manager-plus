package testutil

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func SocketPath(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "darwin" {
		return filepath.Join(t.TempDir(), "docker.sock")
	}
	dir, err := os.MkdirTemp("/tmp", "cmp-socket-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Remove(dir); err != nil {
			t.Errorf("remove socket directory: %v", err)
		}
	})
	return filepath.Join(dir, "docker.sock")
}
