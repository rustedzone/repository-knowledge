package toolkit

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func coverageImpactFixture(t *testing.T) (string, string) {
	t.Helper()
	root := coverageFixture(t)
	if _, err := StampCoverage(root); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(root, ".repo-knowledge", "repository.json")
	config, err := readJSON[RepositoryConfig](configPath, true)
	if err != nil {
		t.Fatal(err)
	}
	config.CI.CoverageEnforcement = "changed"
	if err := writeJSON(configPath, config); err != nil {
		t.Fatal(err)
	}
	return root, commitAll(t, root, "coverage baseline")
}

func TestCoverageImpactRequiresCurrentChangedEvidence(t *testing.T) {
	root, base := coverageImpactFixture(t)
	source := filepath.Join(root, "internal", "approval.go")
	mustWrite(t, source, "package internal\nfunc Approve() { println(\"changed\") }\n")
	mustWrite(t, filepath.Join(root, "docs", "approval.md"), "# Approval\n\n## Request trace\n\nChanged behavior.\n")
	staleHead := commitAll(t, root, "change source and guide only")
	stale, err := CoverageImpact(root, base, staleHead)
	if err != nil || stale.Status != "fail" || !coverageImpactFinding(stale, "stale-changed-evidence", "internal/approval.go") {
		t.Fatalf("stale coverage = %+v, err=%v", stale, err)
	}
	reportPath := filepath.Join(root, semanticCoveragePath)
	report, err := readJSON[SemanticCoverage](reportPath, true)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := sha256File(source)
	if err != nil {
		t.Fatal(err)
	}
	report.Units[0].Evidence[0].SHA256 = digest
	if err := writeJSON(reportPath, report); err != nil {
		t.Fatal(err)
	}
	currentHead := commitAll(t, root, "review coverage evidence")
	current, err := CoverageImpact(root, base, currentHead)
	if err != nil || current.Status != "pass" {
		t.Fatalf("current coverage = %+v, err=%v", current, err)
	}
}

func TestCoverageImpactWorktreeChecksBeforeCommit(t *testing.T) {
	root, _ := coverageImpactFixture(t)
	configPath := filepath.Join(root, ".repo-knowledge", "repository.json")
	config, err := readJSON[RepositoryConfig](configPath, true)
	if err != nil {
		t.Fatal(err)
	}
	config.CI.CoverageEnforcement = "off"
	if err := writeJSON(configPath, config); err != nil {
		t.Fatal(err)
	}
	base := commitAll(t, root, "disable CI coverage enforcement")
	source := filepath.Join(root, "internal", "approval.go")
	mustWrite(t, source, "package internal\nfunc Approve() { println(\"staged\") }\n")
	if _, err := runGit(root, true, "add", "--", "internal/approval.go"); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, source, "package internal\nfunc Approve() { println(\"working tree\") }\n")
	newPath := "internal/new evidence.go"
	newFile := filepath.Join(root, filepath.FromSlash(newPath))
	mustWrite(t, newFile, "package internal\nfunc NewEvidence() {}\n")
	result, err := CoverageImpactWorktree(root, "")
	if err != nil || result.Status != "fail" || result.Base != base || !coverageImpactFinding(result, "stale-changed-evidence", "internal/approval.go") || !coverageImpactFinding(result, "uncited-added-file", newPath) {
		t.Fatalf("stale working-tree coverage = %+v, err=%v", result, err)
	}
	reportPath := filepath.Join(root, semanticCoveragePath)
	report, err := readJSON[SemanticCoverage](reportPath, true)
	if err != nil {
		t.Fatal(err)
	}
	report.Units[0].Evidence[0].SHA256, err = sha256File(source)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := sha256File(newFile)
	if err != nil {
		t.Fatal(err)
	}
	report.Units[0].Evidence = append(report.Units[0].Evidence, CoverageEvidence{Path: newPath, Symbol: "NewEvidence", SHA256: digest})
	if err := writeJSON(reportPath, report); err != nil {
		t.Fatal(err)
	}
	result, err = CoverageImpactWorktree(root, "")
	if err != nil || result.Status != "pass" {
		t.Fatalf("current working-tree coverage = %+v, err=%v", result, err)
	}
	if err := os.Remove(reportPath); err != nil {
		t.Fatal(err)
	}
	result, err = CoverageImpactWorktree(root, base)
	if err != nil || result.Status != "fail" || !coverageImpactFinding(result, "missing-report", "") {
		t.Fatalf("removed working-tree coverage = %+v, err=%v", result, err)
	}
	commitAll(t, root, "remove coverage baseline")
	result, err = CoverageImpactWorktree(root, "")
	if err != nil || result.Status != "not_assessed" {
		t.Fatalf("absent working-tree coverage = %+v, err=%v", result, err)
	}
}

func TestCoverageImpactIgnoresUnchangedBaselineDrift(t *testing.T) {
	root, _ := coverageImpactFixture(t)
	legacy := filepath.Join(root, "internal", "legacy.go")
	mustWrite(t, legacy, "package internal\nfunc Legacy() {}\n")
	reportPath := filepath.Join(root, semanticCoveragePath)
	report, err := readJSON[SemanticCoverage](reportPath, true)
	if err != nil {
		t.Fatal(err)
	}
	report.Units[0].Evidence = append(report.Units[0].Evidence, CoverageEvidence{Path: "internal/legacy.go", Symbol: "Legacy", SHA256: strings.Repeat("0", 64)})
	if err := writeJSON(reportPath, report); err != nil {
		t.Fatal(err)
	}
	base := commitAll(t, root, "existing unrelated stale evidence")
	source := filepath.Join(root, "internal", "approval.go")
	mustWrite(t, source, "package internal\nfunc Approve() { println(\"reviewed\") }\n")
	digest, err := sha256File(source)
	if err != nil {
		t.Fatal(err)
	}
	report.Units[0].Evidence[0].SHA256 = digest
	if err := writeJSON(reportPath, report); err != nil {
		t.Fatal(err)
	}
	head := commitAll(t, root, "review changed evidence only")
	result, err := CoverageImpact(root, base, head)
	if err != nil || result.Status != "pass" {
		t.Fatalf("baseline drift blocked changed evidence: %+v, err=%v", result, err)
	}
}

func TestCoverageImpactRenameAndUncitedAddition(t *testing.T) {
	root, base := coverageImpactFixture(t)
	if err := os.Rename(filepath.Join(root, "internal", "approval.go"), filepath.Join(root, "internal", "approved.go")); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(root, "internal", "new.go"), "package internal\nfunc New() {}\n")
	head := commitAll(t, root, "rename source and add a file")
	result, err := CoverageImpact(root, base, head)
	if err != nil || result.Status != "fail" || !coverageImpactFinding(result, "missing-cited-file", "internal/approval.go") || !coverageImpactFinding(result, "uncited-added-file", "internal/new.go") {
		t.Fatalf("rename coverage = %+v, err=%v", result, err)
	}
	reportPath := filepath.Join(root, semanticCoveragePath)
	report, err := readJSON[SemanticCoverage](reportPath, true)
	if err != nil {
		t.Fatal(err)
	}
	report.Units[0].Evidence[0].Path = "internal/approved.go"
	report.Units[0].Evidence[0].SHA256, err = sha256File(filepath.Join(root, "internal", "approved.go"))
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(reportPath, report); err != nil {
		t.Fatal(err)
	}
	head = commitAll(t, root, "route renamed evidence")
	result, err = CoverageImpact(root, base, head)
	if err != nil || result.Status != "advisory" || !coverageImpactFinding(result, "uncited-added-file", "internal/new.go") {
		t.Fatalf("renamed coverage = %+v, err=%v", result, err)
	}
}

func TestCoverageImpactModesAndMissingReport(t *testing.T) {
	root := coverageFixture(t)
	base := commitAll(t, root, "coverage without enforcement")
	result, err := CoverageImpact(root, base, base)
	if err != nil || result.Status != "skipped" {
		t.Fatalf("default coverage = %+v, err=%v", result, err)
	}
	configPath := filepath.Join(root, ".repo-knowledge", "repository.json")
	config, err := readJSON[RepositoryConfig](configPath, true)
	if err != nil {
		t.Fatal(err)
	}
	config.CI.CoverageEnforcement = "changed"
	if err := writeJSON(configPath, config); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, semanticCoveragePath)); err != nil {
		t.Fatal(err)
	}
	head := commitAll(t, root, "enable enforcement without a report")
	result, err = CoverageImpact(root, base, head)
	if err != nil || result.Status != "fail" || !coverageImpactFinding(result, "missing-report", "") {
		t.Fatalf("missing report = %+v, err=%v", result, err)
	}
}

func TestCoverageImpactNewCitationAndCommittedHead(t *testing.T) {
	root, _ := coverageImpactFixture(t)
	legacy := filepath.Join(root, "internal", "legacy.go")
	mustWrite(t, legacy, "package internal\nfunc Legacy() {}\n")
	base := commitAll(t, root, "add uncited source")
	reportPath := filepath.Join(root, semanticCoveragePath)
	report, err := readJSON[SemanticCoverage](reportPath, true)
	if err != nil {
		t.Fatal(err)
	}
	report.Units[0].Evidence = append(report.Units[0].Evidence, CoverageEvidence{Path: "internal/legacy.go", Symbol: "Legacy", SHA256: strings.Repeat("0", 64)})
	if err := writeJSON(reportPath, report); err != nil {
		t.Fatal(err)
	}
	head := commitAll(t, root, "cite existing source with stale digest")
	result, err := CoverageImpact(root, base, head)
	if err != nil || result.Status != "fail" || !coverageImpactFinding(result, "stale-changed-evidence", "internal/legacy.go") {
		t.Fatalf("new citation = %+v, err=%v", result, err)
	}
	configPath := filepath.Join(root, ".repo-knowledge", "repository.json")
	config, err := readJSON[RepositoryConfig](configPath, true)
	if err != nil {
		t.Fatal(err)
	}
	config.CI.CoverageEnforcement = "advisory"
	if err := writeJSON(configPath, config); err != nil {
		t.Fatal(err)
	}
	head = commitAll(t, root, "make coverage advisory")
	mustWrite(t, legacy, "package internal\nfunc Legacy() { println(\"uncommitted\") }\n")
	result, err = CoverageImpact(root, base, head)
	if err != nil || result.Status != "advisory" || !coverageImpactFinding(result, "stale-changed-evidence", "internal/legacy.go") {
		t.Fatalf("advisory committed head = %+v, err=%v", result, err)
	}
}

func TestCoverageImpactMalformedReportIsAdvisoryWhenConfigured(t *testing.T) {
	root, base := coverageImpactFixture(t)
	configPath := filepath.Join(root, ".repo-knowledge", "repository.json")
	config, err := readJSON[RepositoryConfig](configPath, true)
	if err != nil {
		t.Fatal(err)
	}
	config.CI.CoverageEnforcement = "advisory"
	if err := writeJSON(configPath, config); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(root, semanticCoveragePath), "not json\n")
	head := commitAll(t, root, "malformed advisory report")
	result, err := CoverageImpact(root, base, head)
	if err != nil || result.Status != "advisory" || !coverageImpactFinding(result, "invalid-report", "") {
		t.Fatalf("malformed advisory coverage = %+v, err=%v", result, err)
	}
}

func TestCoverageHashHelperIsReadOnlyAndBatchSafe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX helper runs on macOS and Linux")
	}
	root := newGitRepository(t)
	if _, err := Install(InstallOptions{Target: root, Source: "test", Ref: "v0.1.0"}); err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(root, ".repo-knowledge", "tools", "coverage-hashes.sh")
	assertFile(t, helper)
	assertFile(t, filepath.Join(root, ".repo-knowledge", "tools", "coverage-hashes.ps1"))
	mustWrite(t, filepath.Join(root, "internal", "one file.go"), "package internal\n")
	mustWrite(t, filepath.Join(root, "internal", "two.go"), "package internal\nfunc Two() {}\n")
	command := exec.Command("sh", helper, "internal/one file.go", "internal/two.go")
	command.Dir = root
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("hash helper: %v: %s", err, output)
	}
	for _, name := range []string{"one file.go", "two.go"} {
		content := mustRead(t, filepath.Join(root, "internal", name))
		hash := sha256.Sum256([]byte(content))
		if !strings.Contains(string(output), "internal/"+name+"\t"+hex.EncodeToString(hash[:])) {
			t.Fatalf("hash helper omitted %s: %q", name, output)
		}
	}
	command = exec.Command("sh", helper, "internal/one file.go", "../outside")
	command.Dir = root
	output, err = command.Output()
	if err == nil || len(output) > 0 {
		t.Fatalf("unsafe path produced success or partial output: %q, err=%v", output, err)
	}
	assertNoFile(t, filepath.Join(root, semanticCoveragePath))
}

func coverageImpactFinding(result CoverageImpactResult, id, path string) bool {
	for _, finding := range result.Findings {
		if finding.ID == id && finding.Path == path {
			return true
		}
	}
	return false
}
