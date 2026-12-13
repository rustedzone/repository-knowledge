package toolkit

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPreflightRejectsOutOfRootWindowsJunction(t *testing.T) {
	root := newGitRepository(t)
	if _, err := Install(InstallOptions{Target: root}); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	mustWrite(t, filepath.Join(outside, "index.md"), "# Outside fixture")
	link := filepath.Join(root, "docs", "junction")
	command := exec.Command("pwsh", "-NoProfile", "-NonInteractive", "-Command",
		"New-Item -ErrorAction Stop -ItemType Junction -Path $env:RK_JUNCTION_PATH -Target $env:RK_JUNCTION_TARGET")
	command.Env = append(os.Environ(), "RK_JUNCTION_PATH="+link, "RK_JUNCTION_TARGET="+outside)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("create fixture junction: %v\n%s", err, output)
	}
	configPath := filepath.Join(root, preflightConfigPath)
	config, err := readJSON[RepositoryConfig](configPath, true)
	if err != nil {
		t.Fatal(err)
	}
	config.Documentation.Index = "docs/junction/index.md"
	if err := writeJSON(configPath, config); err != nil {
		t.Fatal(err)
	}
	if result, err := HookContext(root, agentCodex, nil); err == nil || result.Output != "" {
		t.Fatalf("hook accepted a junction outside the repository: output=%q err=%v", result.Output, err)
	}
}
