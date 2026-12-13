//go:build darwin || linux

package toolkit

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestPreflightRejectsFIFO(t *testing.T) {
	path := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(path, "input"), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := readPreflightFile(root, "input"); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("FIFO was not rejected: %v", err)
	}
}
