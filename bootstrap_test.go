package repositoryknowledge

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUnixBootstrapScriptSyntax(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell test")
	}
	command := exec.Command("sh", "-n", "skills/repository-knowledge/scripts/install-binary.sh")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("sh -n: %v\n%s", err, output)
	}
}

func TestReleaseVerificationBeforeExecution(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("POSIX release verification test")
	}
	if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
		t.Skipf("unsupported test architecture %s", runtime.GOARCH)
	}

	for _, useWorkflow := range []bool{false, true} {
		name, platform := "unix-installer", runtime.GOOS
		if useWorkflow {
			name, platform = "github-workflow", "linux"
		}
		t.Run(name, func(t *testing.T) {
			artifact := fmt.Sprintf("repo-knowledge-%s-%s", platform, runtime.GOARCH)
			adapter := "repo-knowledge-github-adapter.sh"
			verified := "verify SHA256SUMS\nverify " + artifact + "\n"
			if useWorkflow {
				verified += "verify " + adapter + "\n"
			}
			type verificationCase struct {
				name, reject, wantError, wantTrace             string
				noVerifier, badDigest, duplicate, wrongVersion bool
			}
			tests := []verificationCase{
				{name: "verified", wantTrace: verified + "version\n"},
				{name: "missing-verifier", noVerifier: true, wantError: "gh"},
				{name: "rejected-manifest", reject: "SHA256SUMS", wantError: "attestation for SHA256SUMS", wantTrace: "verify SHA256SUMS\n"},
				{name: "different-signed-asset", badDigest: true, wantError: "checksum mismatch", wantTrace: "verify SHA256SUMS\n"},
				{name: "duplicate-entry", duplicate: true, wantError: "one valid SHA-256 entry", wantTrace: "verify SHA256SUMS\n"},
				{name: "rejected-binary", reject: artifact, wantError: "attestation for " + artifact, wantTrace: "verify SHA256SUMS\nverify " + artifact + "\n"},
				{name: "wrong-version", wrongVersion: true, wantError: "version", wantTrace: verified + "version\n"},
			}
			if useWorkflow {
				tests = append(tests, verificationCase{name: "rejected-adapter", reject: adapter, wantError: "attestation for " + adapter, wantTrace: verified})
			}

			for _, test := range tests {
				t.Run(test.name, func(t *testing.T) {
					root := t.TempDir()
					releaseDir, toolsDir, binDir := filepath.Join(root, "release"), filepath.Join(root, "tools"), filepath.Join(root, "bin")
					for _, dir := range []string{releaseDir, toolsDir, binDir} {
						if err := os.Mkdir(dir, 0o755); err != nil {
							t.Fatal(err)
						}
					}
					write := func(path, content string, mode os.FileMode) {
						t.Helper()
						if err := os.WriteFile(path, []byte(content), mode); err != nil {
							t.Fatal(err)
						}
					}
					for _, tool := range []string{"awk", "chmod", "cp", "grep", "install", "mkdir", "mktemp", "mv", "rm", "uname"} {
						source, err := exec.LookPath(tool)
						if err != nil {
							t.Fatal(err)
						}
						if err := os.Symlink(source, filepath.Join(toolsDir, tool)); err != nil {
							t.Fatal(err)
						}
					}
					if source, err := exec.LookPath("sha256sum"); err == nil {
						if err := os.Symlink(source, filepath.Join(toolsDir, "sha256sum")); err != nil {
							t.Fatal(err)
						}
					} else {
						shasum, err := exec.LookPath("shasum")
						if err != nil {
							t.Fatal(err)
						}
						write(filepath.Join(toolsDir, "sha256sum"), fmt.Sprintf("#!/bin/sh\nexec %q -a 256 \"$@\"\n", shasum), 0o755)
					}

					version := "0.9.0"
					if test.wrongVersion {
						version = "0.8.0"
					}
					payload := "#!/bin/sh\nprintf 'version\\n' >> \"$FIXTURE_TRACE\"\nprintf 'repo-knowledge " + version + "\\n'\n"
					const adapterPayload = "#!/bin/sh\nprintf 'adapter ran\\n' >> \"$FIXTURE_TRACE\"\n"
					checksum := fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(payload)), artifact)
					download := payload
					if test.badDigest {
						download = adapterPayload
					}
					if test.duplicate {
						checksum += checksum
					}
					checksum += fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(adapterPayload)), adapter)
					write(filepath.Join(releaseDir, artifact), download, 0o644)
					write(filepath.Join(releaseDir, adapter), adapterPayload, 0o644)
					write(filepath.Join(releaseDir, "SHA256SUMS"), checksum, 0o644)
					write(filepath.Join(toolsDir, "curl"), `#!/bin/sh
while [ "$#" -gt 1 ]; do
  case "$1" in
    --output) output=$2; shift 2 ;;
    *) shift ;;
  esac
done
cp "$FIXTURE_RELEASE/${1##*/}" "$output"
`, 0o755)
					if !test.noVerifier {
						write(filepath.Join(toolsDir, "gh"), `#!/bin/sh
set -eu
[ "$#" -eq 9 ]
[ "$1 $2 $4 $5 $6 $7 $8 $9" = 'attestation verify --repo rustedzone/repository-knowledge --source-ref refs/tags/v0.9.0 --signer-workflow rustedzone/repository-knowledge/.github/workflows/release.yml' ]
name=${3##*/}
printf 'verify %s\n' "$name" >> "$FIXTURE_TRACE"
[ "$name" != "$FIXTURE_REJECT" ]
`, 0o755)
					}

					trace := filepath.Join(root, "trace")
					outputFile := filepath.Join(root, "github-output")
					write(trace, "", 0o644)
					write(outputFile, "", 0o644)
					destination := filepath.Join(binDir, "repo-knowledge")
					write(destination, "existing binary", 0o755)
					command := exec.Command("sh", "skills/repository-knowledge/scripts/install-binary.sh",
						"--version", "v0.9.0", "--bin-dir", binDir, "--yes")
					if useWorkflow {
						command = exec.Command("bash", "-c", githubReleaseVerificationStep(t))
					}
					runnerArch := map[string]string{"amd64": "X64", "arm64": "ARM64"}[runtime.GOARCH]
					command.Env = append(os.Environ(),
						"PATH="+toolsDir+string(os.PathListSeparator)+binDir,
						"FIXTURE_RELEASE="+releaseDir, "FIXTURE_TRACE="+trace, "FIXTURE_REJECT="+test.reject,
						"GITHUB_OUTPUT="+outputFile, "RUNNER_TEMP="+root, "RUNNER_ARCH="+runnerArch,
						"TOOLKIT_VERSION=v0.9.0", "TOOLKIT_REPOSITORY=rustedzone/repository-knowledge",
					)
					output, err := command.CombinedOutput()
					if test.wantError == "" && err != nil || test.wantError != "" && (err == nil || !strings.Contains(string(output), test.wantError)) {
						t.Fatalf("release verification: err=%v output=%s", err, output)
					}
					if got, err := os.ReadFile(trace); err != nil || string(got) != test.wantTrace {
						t.Fatalf("verification trace = %q, want %q (err=%v)", got, test.wantTrace, err)
					}
					if useWorkflow {
						outputs, err := os.ReadFile(outputFile)
						if err != nil {
							t.Fatal(err)
						}
						if test.wantError == "" {
							if !strings.Contains(string(outputs), "/"+artifact+"\n") || !strings.Contains(string(outputs), "/"+adapter+"\n") {
								t.Fatalf("workflow outputs = %q", outputs)
							}
						} else if len(outputs) != 0 {
							t.Fatalf("rejected release published workflow outputs: %s", outputs)
						}
					} else {
						expected := "existing binary"
						if test.wantError == "" {
							expected = payload
						}
						if got, err := os.ReadFile(destination); err != nil || string(got) != expected {
							t.Fatalf("installed content = %q, want %q (err=%v)", got, expected, err)
						}
						info, err := os.Stat(destination)
						if err != nil || info.Mode().Perm() != 0o755 {
							t.Fatalf("installed file mode: info=%v err=%v", info, err)
						}
					}
				})
			}
		})
	}
}

func githubReleaseVerificationStep(t *testing.T) string {
	t.Helper()
	workflow := readWorkflow(t, ".github/workflows/documentation-check.yml")
	_, step, found := strings.Cut(workflow, "id: toolkit\n")
	if !found {
		t.Fatal("missing toolkit verification step")
	}
	_, script, found := strings.Cut(step, "        run: |\n")
	if !found {
		t.Fatal("missing toolkit verification script")
	}
	var shell strings.Builder
	for _, line := range strings.Split(script, "\n") {
		command, ok := strings.CutPrefix(line, "          ")
		if !ok {
			break
		}
		shell.WriteString(command + "\n")
	}
	return shell.String()
}

func TestUnixBootstrapRequiresConfirmationBeforeDownload(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell test")
	}
	root := t.TempDir()
	binDir := filepath.Join(root, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("sh", "skills/repository-knowledge/scripts/install-binary.sh",
		"--version", "v0.9.0", "--bin-dir", binDir)
	command.Env = append(os.Environ(), "PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	output, err := command.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "confirmation required") {
		t.Fatalf("bootstrap error = %v, output = %q", err, output)
	}
	if _, err := os.Stat(filepath.Join(binDir, "repo-knowledge")); !os.IsNotExist(err) {
		t.Fatalf("unconfirmed bootstrap wrote destination; stat error = %v", err)
	}
}

func TestUnixBootstrapRejectsUnpinnedVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell test")
	}
	command := exec.Command("sh", "skills/repository-knowledge/scripts/install-binary.sh",
		"--version", "latest", "--dry-run")
	output, err := command.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "pinned semantic release tag") {
		t.Fatalf("bootstrap error = %v, output = %q", err, output)
	}
}
