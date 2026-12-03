package toolkit

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	repositoryknowledge "github.com/rustedzone/repository-knowledge"
)

// CoverageImpactResult describes only coverage affected by a Git change range.
// It does not certify that a cited trace explains the behavior correctly.
type CoverageImpactResult struct {
	SchemaVersion string                  `json:"schema_version"`
	Base          string                  `json:"base"`
	Head          string                  `json:"head"`
	Enforcement   string                  `json:"enforcement"`
	Status        string                  `json:"status"`
	Findings      []CoverageImpactFinding `json:"findings"`
}

type CoverageImpactFinding struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Unit     string `json:"unit,omitempty"`
	Path     string `json:"path,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Recorded string `json:"recorded_sha256,omitempty"`
	Expected string `json:"expected_sha256,omitempty"`
	Message  string `json:"message"`
}

type coverageChange struct {
	status  string
	path    string
	oldPath string
}

type coverageCitation struct {
	unit   string
	path   string
	kind   string
	key    string
	digest string
}

// CoverageImpact checks the content at head, not the checkout, so PR merge
// checkouts cannot accidentally validate a different tree.
func CoverageImpact(root, base, head string) (CoverageImpactResult, error) {
	result := CoverageImpactResult{SchemaVersion: "1.0", Base: base, Head: head, Findings: []CoverageImpactFinding{}}
	if !gitObjectID(base) || !gitObjectID(head) {
		return result, fmt.Errorf("coverage impact requires base and head Git object IDs")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return result, fmt.Errorf("resolve repository root: %w", err)
	}
	for _, revision := range []string{base, head} {
		if _, err := runGit(root, true, "cat-file", "-e", revision+"^{tree}"); err != nil {
			return result, fmt.Errorf("coverage impact Git tree %s is unavailable: %w", revision, err)
		}
	}
	configBytes, exists, err := coverageGitFile(root, head, ".repo-knowledge/repository.json")
	if err != nil {
		return result, err
	}
	if !exists {
		return result, fmt.Errorf("coverage impact requires .repo-knowledge/repository.json at head")
	}
	var config RepositoryConfig
	if err := json.Unmarshal(configBytes, &config); err != nil {
		return result, fmt.Errorf("parse repository configuration at head: %w", err)
	}
	mode := config.CI.CoverageEnforcement
	if mode == "" {
		mode = "off"
	}
	if mode != "off" && mode != "advisory" && mode != "changed" {
		return result, fmt.Errorf("unsupported ci.coverage_enforcement %q", mode)
	}
	result.Enforcement = mode
	if mode == "off" {
		result.Status = "skipped"
		return result, nil
	}
	addInvalidReport := func(message string) {
		severity := "advisory"
		result.Status = "advisory"
		if mode == "changed" {
			severity = "error"
			result.Status = "fail"
		}
		result.Findings = append(result.Findings, CoverageImpactFinding{ID: "invalid-report", Severity: severity, Message: message})
	}

	changes, err := coverageGitChanges(root, base, head)
	if err != nil {
		return result, err
	}
	changed := make(map[string]bool)
	for _, change := range changes {
		changed[change.path] = true
		if change.oldPath != "" {
			changed[change.oldPath] = true
		}
	}
	reportBytes, exists, err := coverageGitFile(root, head, semanticCoveragePath)
	if err != nil {
		return result, err
	}
	if !exists {
		result.Status = "not_assessed"
		if mode == "changed" {
			result.Status = "fail"
			result.Findings = append(result.Findings, CoverageImpactFinding{ID: "missing-report", Severity: "error", Message: "coverage enforcement requires .repo-knowledge/semantic-coverage.json at head"})
		}
		return result, nil
	}
	var report SemanticCoverage
	if err := json.Unmarshal(reportBytes, &report); err != nil {
		addInvalidReport("parse semantic coverage at head: " + err.Error())
		return result, nil
	}
	if err := validateCoverageImpactReport(report); err != nil {
		addInvalidReport(err.Error())
		return result, nil
	}
	baseBytes, baseExists, err := coverageGitFile(root, base, semanticCoveragePath)
	if err != nil {
		return result, err
	}
	var baseReport SemanticCoverage
	if baseExists {
		if err := json.Unmarshal(baseBytes, &baseReport); err != nil {
			return result, fmt.Errorf("parse semantic coverage at base: %w", err)
		}
	}
	baseCitations := make(map[string]string)
	for _, citation := range coverageCitations(baseReport) {
		baseCitations[citation.key] = citation.digest
	}
	citations := coverageCitations(report)
	citedPaths := make(map[string]bool)
	hashes := make(map[string]string)
	missing := make(map[string]bool)
	blocking := false
	for _, citation := range citations {
		citedPaths[citation.path] = true
		previous, existed := baseCitations[citation.key]
		if !changed[citation.path] && existed && previous == citation.digest {
			continue
		}
		digest, known := hashes[citation.path]
		if !known && !missing[citation.path] {
			content, found, readErr := coverageGitFile(root, head, citation.path)
			if readErr != nil {
				severity := "advisory"
				if mode == "changed" {
					severity = "error"
					blocking = true
				}
				result.Findings = append(result.Findings, CoverageImpactFinding{ID: "invalid-cited-path", Severity: severity, Unit: citation.unit, Path: citation.path, Kind: citation.kind, Message: readErr.Error()})
				continue
			}
			if found {
				value := sha256.Sum256(content)
				digest = hex.EncodeToString(value[:])
				hashes[citation.path] = digest
			} else {
				missing[citation.path] = true
			}
		}
		if missing[citation.path] || citation.digest != digest {
			severity := "advisory"
			if mode == "changed" {
				severity = "error"
				blocking = true
			}
			id := "stale-changed-evidence"
			message := "coverage citation needs review and a current SHA-256 digest"
			if missing[citation.path] {
				id, message = "missing-cited-file", "coverage citation points to a missing head file"
			}
			result.Findings = append(result.Findings, CoverageImpactFinding{
				ID: id, Severity: severity, Unit: citation.unit, Path: citation.path, Kind: citation.kind,
				Recorded: citation.digest, Expected: digest, Message: message,
			})
		}
	}
	rules, err := coverageRulesAtHead(root, head)
	if err != nil {
		return result, err
	}
	for _, change := range changes {
		if !strings.HasPrefix(change.status, "A") && !strings.HasPrefix(change.status, "C") && !strings.HasPrefix(change.status, "R") {
			continue
		}
		if citedPaths[change.path] || matchesAny(change.path, rules.DocumentationGlobs) || matchesAny(change.path, rules.IgnoredGlobs) {
			continue
		}
		result.Findings = append(result.Findings, CoverageImpactFinding{ID: "uncited-added-file", Severity: "advisory", Path: change.path, Message: "review whether this added material file belongs in a coverage unit"})
	}
	sortedCoverageFindings(result.Findings)
	if blocking {
		result.Status = "fail"
	} else if len(result.Findings) > 0 {
		result.Status = "advisory"
	} else {
		result.Status = "pass"
	}
	return result, nil
}

func gitObjectID(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	for _, char := range value {
		if !strings.ContainsRune("0123456789abcdefABCDEF", char) {
			return false
		}
	}
	return true
}

func coverageGitFile(root, revision, path string) ([]byte, bool, error) {
	if path == "" || strings.HasPrefix(path, "/") || path == ".." || strings.HasPrefix(path, "../") || strings.Contains(path, "/../") || strings.ContainsRune(path, '\x00') {
		return nil, false, fmt.Errorf("unsafe coverage Git path %q", path)
	}
	listing, err := exec.Command("git", "-C", root, "ls-tree", "-z", revision, "--", path).Output()
	if err != nil {
		return nil, false, fmt.Errorf("inspect Git path %s at %s: %w", path, revision, err)
	}
	if len(listing) == 0 {
		return nil, false, nil
	}
	entry := strings.SplitN(string(listing), "\t", 2)
	if len(entry) != 2 || (!strings.HasPrefix(entry[0], "100644 ") && !strings.HasPrefix(entry[0], "100755 ")) {
		return nil, false, fmt.Errorf("coverage Git path must be a regular file: %s", path)
	}
	if strings.TrimSuffix(entry[1], "\x00") != path {
		return nil, false, fmt.Errorf("coverage Git path did not resolve exactly: %s", path)
	}
	content, err := exec.Command("git", "-C", root, "show", revision+":"+path).Output()
	if err != nil {
		return nil, false, fmt.Errorf("read Git path %s at %s: %w", path, revision, err)
	}
	return content, true, nil
}

func coverageGitChanges(root, base, head string) ([]coverageChange, error) {
	output, err := exec.Command("git", "-C", root, "diff", "--name-status", "-z", "--find-renames", base, head).Output()
	if err != nil {
		return nil, fmt.Errorf("read coverage Git diff: %w", err)
	}
	parts := bytes.Split(output, []byte{0})
	changes := make([]coverageChange, 0)
	for index := 0; index < len(parts) && len(parts[index]) > 0; {
		status := string(parts[index])
		index++
		if index >= len(parts) || len(parts[index]) == 0 {
			return nil, fmt.Errorf("malformed coverage Git diff")
		}
		change := coverageChange{status: status, path: string(parts[index])}
		index++
		if strings.HasPrefix(status, "R") || strings.HasPrefix(status, "C") {
			change.oldPath = change.path
			if index >= len(parts) || len(parts[index]) == 0 {
				return nil, fmt.Errorf("malformed rename in coverage Git diff")
			}
			change.path = string(parts[index])
			index++
		}
		changes = append(changes, change)
	}
	return changes, nil
}

func coverageCitations(report SemanticCoverage) []coverageCitation {
	items := make([]coverageCitation, 0)
	for _, unit := range report.Units {
		for _, evidence := range unit.Evidence {
			items = append(items, coverageCitation{unit: unit.ID, path: evidence.Path, kind: "evidence", digest: evidence.SHA256,
				key: strings.Join([]string{unit.ID, "evidence", evidence.Path, evidence.Symbol}, "\x00")})
		}
		for _, gap := range unit.Gaps {
			for _, inspected := range gap.Inspected {
				items = append(items, coverageCitation{unit: unit.ID, path: inspected.Path, kind: "gap", digest: inspected.SHA256,
					key: strings.Join([]string{unit.ID, "gap", gap.Question, inspected.Path}, "\x00")})
			}
		}
	}
	return items
}

func validateCoverageImpactReport(report SemanticCoverage) error {
	if report.SchemaVersion != "1.0" || (report.Scope != "full" && report.Scope != "partial") || report.Units == nil {
		return fmt.Errorf("semantic coverage report at head has invalid version, scope, or units")
	}
	seen := make(map[string]bool)
	for _, unit := range report.Units {
		if unit.ID == "" || seen[unit.ID] {
			return fmt.Errorf("semantic coverage report at head has a missing or duplicate unit id")
		}
		seen[unit.ID] = true
		for _, citation := range coverageCitations(SemanticCoverage{Units: []CoverageUnit{unit}}) {
			if citation.path == "" {
				return fmt.Errorf("semantic coverage unit %s has an empty evidence path", unit.ID)
			}
		}
	}
	return nil
}

func coverageRulesAtHead(root, head string) (ImpactRules, error) {
	var rules ImpactRules
	content, exists, err := coverageGitFile(root, head, ".repo-knowledge/policy/default-impact-rules.json")
	if err != nil {
		return rules, err
	}
	if !exists {
		content, err = repositoryknowledge.Content.ReadFile("policy/default-impact-rules.json")
		if err != nil {
			return rules, err
		}
	}
	if err := json.Unmarshal(content, &rules); err != nil {
		return rules, fmt.Errorf("parse default impact rules at head: %w", err)
	}
	content, exists, err = coverageGitFile(root, head, ".repo-knowledge/local-impact-rules.json")
	if err != nil {
		return rules, err
	}
	if exists {
		var local ImpactRules
		if err := json.Unmarshal(content, &local); err != nil {
			return rules, fmt.Errorf("parse local impact rules at head: %w", err)
		}
		rules.DocumentationGlobs = append(rules.DocumentationGlobs, local.DocumentationGlobs...)
		rules.IgnoredGlobs = append(rules.IgnoredGlobs, local.IgnoredGlobs...)
	}
	return rules, nil
}

func sortedCoverageFindings(findings []CoverageImpactFinding) {
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].Path != findings[j].Path {
			return findings[i].Path < findings[j].Path
		}
		return findings[i].Unit < findings[j].Unit
	})
}
