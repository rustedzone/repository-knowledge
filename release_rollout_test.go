package repositoryknowledge

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestReleaseBuildChecksTaggedMainCommit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("GitHub release builds run on Ubuntu")
	}
	dir := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		runGitHubAdapterCommand(t, dir, nil, "git", args...)
	}
	git("init", "-qb", "main")
	git("config", "user.email", "release-fixture@example.invalid")
	git("config", "user.name", "Release Fixture")
	writeReleaseFixture(t, filepath.Join(dir, "VERSION"), "0.15.1\n", 0o600)
	writeReleaseFixture(t, filepath.Join(dir, "make"), "#!/bin/sh\nprintf 'fixture checks ran\\n'\n", 0o700)
	git("add", "VERSION")
	git("commit", "-qm", "prepare version")
	git("update-ref", "refs/remotes/origin/main", "HEAD")
	git("tag", "-am", "candidate fixture", "v0.15.1")

	run := func(tag string) (string, error) {
		command := exec.Command("bash", "-c", releaseWorkflowScript(t, "Verify tag and source"))
		command.Dir = dir
		command.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"), "RELEASE_TAG="+tag)
		output, err := command.CombinedOutput()
		return string(output), err
	}
	if output, err := run("v0.15.1"); err != nil || !strings.Contains(output, "fixture checks ran") {
		t.Fatalf("tagged main commit: err=%v output=%s", err, output)
	}
	if output, err := run("v0.15.0"); err == nil || strings.Contains(output, "fixture checks ran") {
		t.Fatalf("unexpected version accepted: err=%v output=%s", err, output)
	}
	git("switch", "-qc", "unmerged")
	git("commit", "--allow-empty", "-qm", "unmerged candidate")
	git("tag", "-fam", "unmerged fixture", "v0.15.1")
	if output, err := run("v0.15.1"); err == nil || !strings.Contains(output, "must identify a commit on main") ||
		strings.Contains(output, "fixture checks ran") {
		t.Fatalf("unmerged tag was accepted: err=%v output=%s", err, output)
	}
}

func TestReleaseWorkflowStagesVerifiedDraft(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("GitHub release staging runs on Ubuntu")
	}
	for _, tool := range []string{"jq", "sha256sum"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("release staging fixture requires %s", tool)
		}
	}
	script := releaseWorkflowScript(t, "Create and verify prerelease draft")
	for _, test := range []struct {
		name       string
		draft      bool
		prerelease bool
		badDigest  bool
		state      string
		wantOK     bool
	}{
		{name: "matching-draft", draft: true, prerelease: true, state: "uploaded", wantOK: true},
		{name: "different-digest", draft: true, prerelease: true, badDigest: true, state: "uploaded"},
		{name: "unfinished-upload", draft: true, prerelease: true, state: "starter"},
		{name: "already-published", prerelease: true, state: "uploaded"},
		{name: "stable-draft", draft: true, state: "uploaded"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			dist := filepath.Join(dir, "dist")
			if err := os.Mkdir(dist, 0o755); err != nil {
				t.Fatal(err)
			}
			const manifest = "fixture manifest"
			writeReleaseFixture(t, filepath.Join(dist, "SHA256SUMS"), manifest, 0o600)
			digest := sha256.Sum256([]byte(manifest))
			if test.badDigest {
				digest = sha256.Sum256([]byte("other manifest"))
			}
			response, err := json.Marshal(map[string]any{
				"tagName": "v0.15.1", "isDraft": test.draft, "isPrerelease": test.prerelease,
				"assets": []map[string]string{{"name": "SHA256SUMS", "state": test.state, "digest": fmt.Sprintf("sha256:%x", digest)}},
			})
			if err != nil {
				t.Fatal(err)
			}
			writeReleaseFixture(t, filepath.Join(dir, "gh"), `#!/bin/sh
set -eu
case "$1 $2" in
  'release create')
    test "$*" = 'release create v0.15.1 dist/SHA256SUMS --verify-tag --generate-notes --draft --prerelease --latest=false'
    printf 'draft\n' >> "$RELEASE_TRACE"
    ;;
  'release view')
    test "$3" = v0.15.1
    printf '%s\n' "$RELEASE_RESPONSE"
    ;;
  *) exit 2 ;;
esac
`, 0o700)
			trace := filepath.Join(dir, "trace")
			command := exec.Command("bash", "-c", script)
			command.Dir = dir
			command.Env = append(os.Environ(),
				"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"RELEASE_TAG=v0.15.1", "RELEASE_RESPONSE="+string(response), "RELEASE_TRACE="+trace,
			)
			output, err := command.CombinedOutput()
			if (err == nil) != test.wantOK || strings.Contains(string(output), "Verified the uploaded assets") != test.wantOK {
				t.Fatalf("draft verification: err=%v output=%s", err, output)
			}
			if got, err := os.ReadFile(trace); err != nil || string(got) != "draft\n" {
				t.Fatalf("publication trace = %q, err = %v", got, err)
			}
		})
	}
}

func TestReleaseCandidateRequiresVerifiedBytesBeforePilot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("candidate verification runs in a POSIX shell")
	}
	assets := []string{
		"repo-knowledge-linux-amd64", "repo-knowledge-linux-arm64",
		"repo-knowledge-darwin-amd64", "repo-knowledge-darwin-arm64",
		"repo-knowledge-windows-amd64.exe", "repo-knowledge-github-adapter.sh", "LICENSE",
	}
	for _, test := range []struct {
		name, candidate, latest, rejected, wantError string
		changed                                      bool
	}{
		{name: "valid-candidate", candidate: "true", latest: "v0.15.0"},
		{name: "mutable-or-unpublished", candidate: "false", latest: "v0.15.0", wantError: "published immutable prerelease"},
		{name: "exposed-as-latest", candidate: "true", latest: "v0.15.1", wantError: "excluded from the stable latest endpoint"},
		{name: "invalid-release-attestation", candidate: "true", latest: "v0.15.0", rejected: "release", wantError: "mock rejected release attestation"},
		{name: "different-bytes", candidate: "true", latest: "v0.15.0", changed: true, wantError: "checksum mismatch"},
		{name: "wrong-build-provenance", candidate: "true", latest: "v0.15.0", rejected: "repo-knowledge-linux-amd64", wantError: "could not verify candidate provenance"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			var manifest strings.Builder
			for _, asset := range assets {
				content := "#!/bin/sh\nprintf 'unexpected artifact execution\\n' >&2\nexit 9\n"
				fmt.Fprintf(&manifest, "%x  %s\n", sha256.Sum256([]byte(content)), asset)
				writeReleaseFixture(t, filepath.Join(dir, asset), content, 0o700)
			}
			writeReleaseFixture(t, filepath.Join(dir, "SHA256SUMS"), manifest.String(), 0o600)
			if test.changed {
				writeReleaseFixture(t, filepath.Join(dir, assets[0]), "modified fixture", 0o700)
			}
			writeReleaseFixture(t, filepath.Join(dir, "gh"), `#!/bin/sh
set -eu
case "$1 $2" in
  'release view') printf '%s\n' "$MOCK_CANDIDATE" ;;
  'api repos/rustedzone/repository-knowledge/releases/latest') printf '%s\n' "$MOCK_LATEST" ;;
  'release verify-asset')
    test "$*" = 'release verify-asset v0.15.1 ./SHA256SUMS --repo rustedzone/repository-knowledge'
    if [ "$MOCK_REJECTED" = release ]; then
      printf 'mock rejected release attestation\n' >&2
      exit 1
    fi
    ;;
  'attestation verify')
    name=${3##*/}
    shift 3
    test "$*" = "--repo rustedzone/repository-knowledge --source-ref refs/tags/v0.15.1 --source-digest $MOCK_COMMIT --signer-workflow rustedzone/repository-knowledge/.github/workflows/release.yml"
    printf '%s\n' "$name" >> "$MOCK_TRACE"
    test "$name" != "$MOCK_REJECTED"
    ;;
  *) exit 2 ;;
esac
`, 0o700)
			commit := strings.Repeat("a", 40)
			trace := filepath.Join(dir, "trace")
			command := exec.Command("sh", ".github/scripts/verify-release-candidate.sh", "v0.15.1", commit, dir)
			command.Env = append(os.Environ(),
				"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
				"MOCK_COMMIT="+commit, "MOCK_CANDIDATE="+test.candidate, "MOCK_LATEST="+test.latest,
				"MOCK_REJECTED="+test.rejected, "MOCK_TRACE="+trace,
			)
			raw, err := command.CombinedOutput()
			output := string(raw)
			if strings.Contains(output, "unexpected artifact execution") {
				t.Fatal("verification executed an asset")
			}
			if test.wantError != "" {
				if err == nil || !strings.Contains(output, test.wantError) || strings.Contains(output, "ready for smoke testing") {
					t.Fatalf("unknown candidate status: err=%v output=%s", err, output)
				}
				return
			}
			if err != nil || !strings.Contains(output, "ready for smoke testing") {
				t.Fatalf("candidate verification: err=%v output=%s", err, output)
			}
			wantTrace := "SHA256SUMS\n" + strings.Join(assets, "\n") + "\n"
			if got, err := os.ReadFile(trace); err != nil || string(got) != wantTrace {
				t.Fatalf("verified assets = %q, want %q (err=%v)", got, wantTrace, err)
			}
		})
	}
}

func releaseWorkflowScript(t *testing.T, stepName string) string {
	t.Helper()
	workflow := readWorkflow(t, ".github/workflows/release.yml")
	_, step, ok := strings.Cut(workflow, "- name: "+stepName+"\n")
	if !ok {
		t.Fatalf("missing release workflow step %q", stepName)
	}
	_, block, ok := strings.Cut(step, "        run: |\n")
	if !ok {
		t.Fatalf("missing shell block for %q", stepName)
	}
	var script strings.Builder
	for _, line := range strings.Split(block, "\n") {
		unindented, ok := strings.CutPrefix(line, "          ")
		if !ok {
			break
		}
		script.WriteString(unindented + "\n")
	}
	return script.String()
}

func writeReleaseFixture(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}
