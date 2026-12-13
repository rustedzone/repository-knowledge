package toolkit

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func TestPreflightRejectsOutOfRootKnowledge(t *testing.T) {
	tests := []struct {
		name, path, profile string
	}{
		{name: "manifest", path: preflightManifestPath},
		{name: "configuration in compact profile", path: preflightConfigPath, profile: PreflightContextCompact},
		{name: "contract", path: preflightContractPath},
		{name: "index", path: "docs/index.md"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := newGitRepository(t)
			if _, err := Install(InstallOptions{Target: root, PreflightContext: test.profile}); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, test.path)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			outside := filepath.Join(t.TempDir(), "fixture")
			if err := os.WriteFile(outside, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			relative, err := filepath.Rel(filepath.Dir(path), outside)
			if err != nil {
				t.Fatal(err)
			}
			preflightTestSymlink(t, relative, path)
			if result, err := HookContext(root, agentCodex, nil); err == nil || result.Output != "" {
				t.Fatalf("hook accepted out-of-root input %s: output=%q err=%v", test.path, result.Output, err)
			}
			if _, err := MeasureHookContext(root, agentCodex); err == nil {
				t.Fatalf("metrics accepted out-of-root input %s", test.path)
			}
		})
	}
}

func TestPreflightSupportsNestedTargetsAndRelativeLinks(t *testing.T) {
	root := newGitRepository(t)
	if _, err := Install(InstallOptions{Target: root}); err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(root, "docs", "index.md")
	if err := os.Rename(original, filepath.Join(root, "docs", "actual-index.md")); err != nil {
		t.Fatal(err)
	}
	preflightTestSymlink(t, "actual-index.md", original)
	result, err := HookContext(original, agentCodex, nil)
	if err != nil || result.Root != root || !strings.Contains(result.Output, "status: success") {
		t.Fatalf("nested target = %q, err = %v", result.Root, err)
	}

	if err := os.Remove(original); err != nil {
		t.Fatal(err)
	}
	preflightTestSymlink(t, filepath.Join(root, "docs", "actual-index.md"), original)
	if result, err := HookContext(root, agentCodex, nil); err == nil || result.Output != "" {
		t.Fatalf("absolute index link was accepted: output=%q err=%v", result.Output, err)
	}
}

func TestPreflightDoesNotFallBackAcrossCheckoutBoundaries(t *testing.T) {
	root := newGitRepository(t)
	if _, err := Install(InstallOptions{Target: root}); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(root, "child")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(child, true, "init", "-q"); err != nil {
		t.Fatal(err)
	}
	if _, err := HookContext(child, agentCodex, nil); err == nil {
		t.Fatal("uninstalled nested checkout inherited the parent installation")
	}
	if _, err := Install(InstallOptions{Target: child}); err != nil {
		t.Fatal(err)
	}
	if result, err := HookContext(child, agentCodex, nil); err != nil || result.Root != child {
		t.Fatalf("installed nested checkout resolved to %q, err = %v", result.Root, err)
	}

	incomplete := filepath.Join(root, "incomplete")
	if err := os.MkdirAll(filepath.Join(incomplete, ".repo-knowledge"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := HookContext(incomplete, agentCodex, nil); err == nil || !strings.Contains(err.Error(), "is missing") {
		t.Fatalf("expected an incomplete installation error, got %v", err)
	}
}

func TestPreflightSupportsStandaloneInstallation(t *testing.T) {
	root := t.TempDir()
	if _, err := Install(InstallOptions{Target: root}); err != nil {
		t.Fatal(err)
	}
	result, err := HookContext(filepath.Join(root, "docs"), agentCodex, nil)
	if err != nil || result.Root != root {
		t.Fatalf("standalone installation resolved to %q, err = %v", result.Root, err)
	}
}

func TestPreflightRejectsTargetLinkedToAnotherCheckout(t *testing.T) {
	root := newGitRepository(t)
	outside := newGitRepository(t)
	if _, err := Install(InstallOptions{Target: outside}); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "linked-checkout")
	relative, err := filepath.Rel(root, outside)
	if err != nil {
		t.Fatal(err)
	}
	preflightTestSymlink(t, relative, link)
	if result, err := HookContext(link, agentCodex, nil); err == nil || result.Output != "" {
		t.Fatalf("hook accepted a linked checkout: output=%q err=%v", result.Output, err)
	}
}

func TestPreflightBoundsRegularFiles(t *testing.T) {
	path := t.TempDir()
	root, err := os.OpenRoot(path)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.Mkdir("directory", 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := readPreflightFile(root, "directory"); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("nonregular input: %v", err)
	}
	data := make([]byte, preflightFileLimit+1)
	if err := os.WriteFile(filepath.Join(path, "index.md"), data[:preflightFileLimit], 0o600); err != nil {
		t.Fatal(err)
	}
	if contents, err := readPreflightFile(root, "index.md"); err != nil || len(contents) != preflightFileLimit {
		t.Fatalf("input at limit: bytes=%d err=%v", len(contents), err)
	}
	if err := os.WriteFile(filepath.Join(path, "index.md"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if contents, err := readPreflightFile(root, "index.md"); err == nil || !strings.Contains(err.Error(), "exceeds") || len(contents) != 0 {
		t.Fatalf("oversized input: bytes=%d err=%v", len(contents), err)
	}
}

func TestStrictPreflightReturnsNativeDenialForInvalidKnowledge(t *testing.T) {
	modes := make(map[string]string, len(supportedAgentAdapters))
	for _, agent := range supportedAgentAdapters {
		modes[agent] = AntigravityPreflightStrict
	}
	root := newGitRepository(t)
	if _, err := Install(InstallOptions{Target: root, AllAgentAdapters: true, PreflightModes: modes}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, preflightConfigPath), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	denialMarkers := map[string]string{
		agentCodex: `"permissionDecision":"deny"`, agentClaudeCode: `"permissionDecision":"deny"`,
		agentAntigravityIDE: `"decision":"deny"`, agentCursor: `"permission":"deny"`,
	}
	for _, agent := range supportedAgentAdapters {
		t.Run(agent, func(t *testing.T) {
			result, err := PreflightGate(root, agent, strictPreflightSelfTestInput(agent, "invalid-knowledge"))
			if err != nil || result.Decision != "deny" || !strings.Contains(result.Output, denialMarkers[agent]) ||
				!strings.Contains(result.Reason, "repository configuration") {
				t.Fatalf("native gate result = %+v, err = %v", result, err)
			}
		})
	}
	if err := os.WriteFile(filepath.Join(root, preflightManifestPath), []byte("null"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := PreflightGate(root, agentCodex, strictPreflightSelfTestInput(agentCodex, "invalid-manifest"))
	if err != nil || result.Decision != "deny" || !strings.Contains(result.Output, "manifest") {
		t.Fatalf("invalid manifest result = %+v, err = %v", result, err)
	}
}

func TestStrictPreflightManifestChangeRequiresReactivation(t *testing.T) {
	root := newGitRepository(t)
	if _, err := Install(InstallOptions{Target: root, PreflightModes: map[string]string{agentCodex: AntigravityPreflightStrict}}); err != nil {
		t.Fatal(err)
	}
	const conversation = "changed-manifest"
	context, err := HookContext(root, agentCodex, strictPreflightSelfTestInput(agentCodex, conversation))
	if err != nil {
		t.Fatal(err)
	}
	token := activationTokenFromContext(t, agentCodex, context.Output)
	if _, err := PreflightActivate(root, token, []string{"docs/index.md"}); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(root, preflightManifestPath)
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	gate, err := PreflightGate(root, agentCodex, strictPreflightSelfTestInput(agentCodex, conversation))
	if err != nil || gate.Decision != "deny" {
		t.Fatalf("changed manifest gate = %+v, err = %v", gate, err)
	}
	if _, err := PreflightActivate(root, token, []string{"docs/index.md"}); err == nil || !strings.Contains(err.Error(), "knowledge changed") {
		t.Fatalf("old activation token: %v", err)
	}
	if _, _, _, err := activePreflightSession(root, token); err == nil || !strings.Contains(err.Error(), "active preflight session") {
		t.Fatalf("old evidence session: %v", err)
	}
	context, err = HookContext(root, agentCodex, strictPreflightSelfTestInput(agentCodex, conversation))
	if err != nil {
		t.Fatal(err)
	}
	if refreshed := activationTokenFromContext(t, agentCodex, context.Output); refreshed == token {
		t.Fatal("resumed an out-of-date strict session")
	}
}

func TestStrictPreflightHashesTheRenderedSnapshot(t *testing.T) {
	root := newGitRepository(t)
	if _, err := Install(InstallOptions{Target: root, PreflightModes: map[string]string{agentCodex: AntigravityPreflightStrict}}); err != nil {
		t.Fatal(err)
	}
	indexPath := filepath.Join(root, "docs", "index.md")
	mustWrite(t, indexPath, "# Original snapshot\n")
	event := strictPreflightSelfTestInput(agentCodex, "snapshot")
	context, err := HookContext(root, agentCodex, preflightEventReader(func(buffer []byte) (int, error) {
		mustWrite(t, indexPath, "# Revised snapshot\n")
		return event.Read(buffer)
	}))
	if err != nil || !strings.Contains(context.Output, "# Original snapshot") {
		t.Fatalf("hook did not render the original input: err=%v", err)
	}
	token := activationTokenFromContext(t, agentCodex, context.Output)
	if _, err := PreflightActivate(root, token, []string{"docs/index.md"}); err == nil || !strings.Contains(err.Error(), "knowledge changed") {
		t.Fatalf("activation must reject a change after rendering: %v", err)
	}
}

type preflightEventReader func([]byte) (int, error)

func (read preflightEventReader) Read(buffer []byte) (int, error) {
	return read(buffer)
}

func preflightTestSymlink(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		if runtime.GOOS == "windows" && (errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.Errno(1314))) {
			t.Skip("Windows runner does not permit symbolic links")
		}
		t.Fatal(err)
	}
}
