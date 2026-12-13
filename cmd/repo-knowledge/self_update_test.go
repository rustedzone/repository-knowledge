package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	repositoryknowledge "github.com/rustedzone/repository-knowledge"
)

func TestResolveLatestRelease(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		want    string
		wantErr string
	}{
		{name: "stable release", status: http.StatusOK, body: `{"tag_name":"v999.0.0","draft":false,"prerelease":false}`, want: "v999.0.0"},
		{name: "invalid tag", status: http.StatusOK, body: `{"tag_name":"latest"}`, wantErr: "valid stable semantic tag"},
		{name: "draft", status: http.StatusOK, body: `{"tag_name":"v999.0.0","draft":true}`, wantErr: "valid stable semantic tag"},
		{name: "prerelease", status: http.StatusOK, body: `{"tag_name":"v999.0.0-rc.1","prerelease":true}`, wantErr: "valid stable semantic tag"},
		{name: "prerelease tag", status: http.StatusOK, body: `{"tag_name":"v999.0.0-rc.1"}`, wantErr: "valid stable semantic tag"},
		{name: "not found", status: http.StatusNotFound, body: `{}`, wantErr: "404"},
		{name: "malformed JSON", status: http.StatusOK, body: `{`, wantErr: "decode latest release"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Accept") != "application/vnd.github+json" {
					t.Errorf("Accept = %q", r.Header.Get("Accept"))
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()
			got, err := resolveLatestRelease(server.Client(), server.URL)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("resolveLatestRelease() = %q, %v; want error containing %q", got, err, tt.wantErr)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("resolveLatestRelease() = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestResolveSelfUpdateRef(t *testing.T) {
	for _, tt := range []struct {
		name    string
		tag     string
		current bool
		wantErr string
	}{
		{name: "newer", tag: "v999.0.0"},
		{name: "current", tag: "v" + repositoryknowledge.Version(), current: true},
		{name: "older", tag: "v0.0.0", wantErr: "older than running version"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = fmt.Fprintf(w, `{"tag_name":%q}`, tt.tag)
			}))
			defer server.Close()
			tag, current, err := resolveSelfUpdateRef("", true, server.Client(), server.URL)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("resolveSelfUpdateRef() = %q, %v, %v; want %q", tag, current, err, tt.wantErr)
				}
				return
			}
			if err != nil || tag != tt.tag || current != tt.current {
				t.Fatalf("resolveSelfUpdateRef() = %q, %v, %v", tag, current, err)
			}
		})
	}
}

func TestSelfUpdateRequiresOneReleaseSelector(t *testing.T) {
	for _, args := range [][]string{
		{"self-update", "--dry-run"},
		{"self-update", "--dry-run", "--latest", "--ref", "v0.15.0"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "exactly one") {
			t.Fatalf("run(%v) = %d, stderr=%q", args, code, stderr.String())
		}
	}
}

func TestSelfUpdateDryRunAndVerifiedReplacement(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("self-update is supported on macOS and Linux")
	}
	binDir := t.TempDir()
	binary := filepath.Join(binDir, "repo-knowledge")
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	original, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	version := "v" + repositoryknowledge.Version()
	path := binDir + string(os.PathListSeparator) + os.Getenv("PATH")
	runBinary := func(args ...string) (string, error) {
		t.Helper()
		command := exec.Command(binary, args...)
		command.Env = append(os.Environ(), "PATH="+path)
		output, err := command.CombinedOutput()
		return string(output), err
	}

	output, err := runBinary("self-update", "--ref", version, "--dry-run")
	if err != nil || !strings.Contains(output, "Destination:    "+binary) || !strings.Contains(output, "Pinned release: "+version) {
		t.Fatalf("dry-run: err=%v output=%q", err, output)
	}
	if _, err := runBinary("self-update", "--ref", version); err == nil {
		t.Fatal("self-update without --yes succeeded")
	}
	if _, err := runBinary("self-update", "--ref", "latest", "--dry-run"); err == nil {
		t.Fatal("self-update accepted an unpinned release")
	}

	artifact := "repo-knowledge-" + runtime.GOOS + "-" + runtime.GOARCH
	checksum := fmt.Sprintf("%x  %s\n", sha256.Sum256(original), artifact)
	if err := os.WriteFile(filepath.Join(binDir, "SHA256SUMS"), []byte(checksum), 0o600); err != nil {
		t.Fatal(err)
	}
	// The fake transport supplies the locally built binary and checksum manifest.
	curl := `#!/bin/sh
while [ "$#" -gt 0 ]; do
  if [ "$1" = "--output" ]; then
    output=$2
    shift 2
    continue
  fi
  url=$1
  shift
done
case "$url" in
  */SHA256SUMS) cp "$REPO_TEST_BIN_DIR/SHA256SUMS" "$output" ;;
  *) cp "$REPO_TEST_BIN_DIR/repo-knowledge" "$output" ;;
esac
`
	if err := os.WriteFile(filepath.Join(binDir, "curl"), []byte(curl), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "gh"), []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(binary, "self-update", "--ref", version, "--yes")
	command.Env = append(os.Environ(), "PATH="+path, "REPO_TEST_BIN_DIR="+binDir)
	if output, err := command.CombinedOutput(); err == nil || !strings.Contains(string(output), "attestation for SHA256SUMS") {
		t.Fatalf("unverified update: err=%v output=%q", err, output)
	}
	unchanged, err := os.ReadFile(binary)
	if err != nil || !bytes.Equal(unchanged, original) {
		t.Fatalf("failed verification changed binary: %v", err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "gh"), []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	command = exec.Command(binary, "self-update", "--ref", version, "--yes")
	command.Env = append(os.Environ(), "PATH="+path, "REPO_TEST_BIN_DIR="+binDir)
	outputBytes, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("verified replacement: %v\n%s", err, outputBytes)
	}
	updated, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(updated) != sha256.Sum256(original) {
		t.Fatal("replacement binary differs from verified artifact")
	}
	if output, err := runBinary("--version"); err != nil || !strings.Contains(output, repositoryknowledge.Version()) {
		t.Fatalf("replaced binary: err=%v output=%q", err, output)
	}
	if err := os.WriteFile(filepath.Join(binDir, "SHA256SUMS"), []byte(strings.Repeat("0", 64)+"  "+artifact+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	command = exec.Command(binary, "self-update", "--ref", version, "--yes")
	command.Env = append(os.Environ(), "PATH="+path, "REPO_TEST_BIN_DIR="+binDir)
	if output, err := command.CombinedOutput(); err == nil || !strings.Contains(string(output), "checksum mismatch") {
		t.Fatalf("bad checksum: err=%v output=%q", err, output)
	}
	unchanged, err = os.ReadFile(binary)
	if err != nil || sha256.Sum256(unchanged) != sha256.Sum256(updated) {
		t.Fatalf("failed update changed binary: %v", err)
	}
}
