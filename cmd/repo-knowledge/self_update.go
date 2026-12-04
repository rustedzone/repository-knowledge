package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	repositoryknowledge "github.com/rustedzone/repository-knowledge"
	"github.com/rustedzone/repository-knowledge/internal/toolkit"
)

const latestReleaseURL = "https://api.github.com/repos/rustedzone/repository-knowledge/releases/latest"

var stableReleaseTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// selfUpdate runs the release's embedded, verified installer against this executable.
func selfUpdate(ref string, latest, dryRun, yes bool) (string, error) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return "", fmt.Errorf("self-update is supported on macOS and Linux; use the verified install-binary.ps1 helper on Windows")
	}
	if !dryRun && !yes {
		return "", fmt.Errorf("self-update requires --yes after reviewing --dry-run")
	}
	ref, alreadyCurrent, err := resolveSelfUpdateRef(ref, latest, &http.Client{Timeout: 10 * time.Second}, latestReleaseURL)
	if err != nil {
		return "", err
	}
	if alreadyCurrent {
		return fmt.Sprintf("repo-knowledge %s is already the latest published release\n", ref), nil
	}
	executable, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate running executable: %w", err)
	}
	if filepath.Base(executable) != "repo-knowledge" {
		return "", fmt.Errorf("running executable is %q, expected repo-knowledge", executable)
	}
	info, err := os.Lstat(executable)
	if err != nil {
		return "", fmt.Errorf("inspect running executable: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("running executable must be a regular file: %s", executable)
	}
	resolved, err := exec.LookPath("repo-knowledge")
	if err != nil {
		return "", fmt.Errorf("repo-knowledge must resolve on PATH: %w", err)
	}
	pathInfo, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("inspect repo-knowledge on PATH: %w", err)
	}
	if !os.SameFile(info, pathInfo) {
		return "", fmt.Errorf("running executable differs from repo-knowledge on PATH")
	}

	script, err := repositoryknowledge.Content.ReadFile("skills/repository-knowledge/scripts/install-binary.sh")
	if err != nil {
		return "", fmt.Errorf("load embedded binary installer: %w", err)
	}
	args := []string{"-s", "--", "--version", ref, "--repository", "rustedzone/repository-knowledge", "--bin-dir", filepath.Dir(executable)}
	if dryRun {
		args = append(args, "--dry-run")
	} else {
		args = append(args, "--yes")
	}
	command := exec.Command("sh", args...)
	command.Stdin = strings.NewReader(string(script))
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("self-update failed: %s: %w", strings.TrimSpace(string(output)), err)
	}
	return string(output), nil
}

func resolveSelfUpdateRef(ref string, latest bool, client *http.Client, endpoint string) (string, bool, error) {
	if !latest {
		return ref, false, nil
	}
	ref, err := resolveLatestRelease(client, endpoint)
	if err != nil {
		return "", false, err
	}
	current := "v" + repositoryknowledge.Version()
	switch toolkit.CompareVersions(ref, current) {
	case -1:
		return "", false, fmt.Errorf("latest published release %s is older than running version %s; use --ref for an intentional downgrade", ref, current)
	case 0:
		return ref, true, nil
	default:
		return ref, false, nil
	}
}

func resolveLatestRelease(client *http.Client, endpoint string) (string, error) {
	request, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("prepare latest release request: %w", err)
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "repo-knowledge")
	response, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("fetch latest release: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch latest release: GitHub returned %s", response.Status)
	}
	var release struct {
		TagName    string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(&release); err != nil {
		return "", fmt.Errorf("decode latest release: %w", err)
	}
	if release.Draft || release.Prerelease || !stableReleaseTag.MatchString(release.TagName) {
		return "", fmt.Errorf("latest release has no valid stable semantic tag: %q", release.TagName)
	}
	return release.TagName, nil
}
