package toolkit

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestChangeContextUsesCommittedHead(t *testing.T) {
	root, base := coverageImpactFixture(t)
	source := filepath.Join(root, "internal", "approval.go")
	mustWrite(t, source, "package internal\nfunc Approve() { println(\"head\") }\n")
	mustWrite(t, filepath.Join(root, "internal", "unmapped.go"), "package internal\n")
	head := commitAll(t, root, "changed approval")
	digest, err := sha256File(source)
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, source, "package internal\nfunc Approve() { println(\"working tree\") }\n")

	result, err := ChangeContext(ChangeContextOptions{Root: root, Base: base, Head: head})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(result.UnmappedPaths, []string{"internal/unmapped.go"}) || len(result.Routes) != 1 {
		t.Fatalf("unexpected routes: %+v", result)
	}
	route := result.Routes[0]
	if route.ID != "approval" || len(route.Guides) != 1 || len(route.Evidence) != 1 {
		t.Fatalf("unexpected route: %+v", route)
	}
	file := route.Evidence[0]
	if file.Freshness != "stale" || file.SHA256 != digest || !slices.Equal(file.Symbols, []string{"Approve"}) {
		t.Fatalf("unexpected head evidence: %+v", file)
	}
}

func TestChangeContextWorkingTreeAndMissingCoverage(t *testing.T) {
	root, _ := coverageImpactFixture(t)
	selected, err := ChangeContext(ChangeContextOptions{Root: root, Capabilities: []string{"approval"}})
	if err != nil || len(selected.Routes) != 1 || len(selected.Routes[0].Evidence) != 1 ||
		selected.Routes[0].Evidence[0].Freshness != "current" {
		t.Fatalf("unexpected selected evidence: %+v, %v", selected, err)
	}

	source := filepath.Join(root, "internal", "approval.go")
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	missing, err := ChangeContext(ChangeContextOptions{Root: root, Paths: []string{"internal/approval.go"}})
	if err != nil || len(missing.Routes) != 1 || len(missing.Routes[0].Evidence) != 1 ||
		missing.Routes[0].Evidence[0].Freshness != "missing" || missing.Routes[0].Evidence[0].SHA256 != "" {
		t.Fatalf("unexpected missing evidence: %+v, %v", missing, err)
	}

	if err := os.Remove(filepath.Join(root, semanticCoveragePath)); err != nil {
		t.Fatal(err)
	}
	fallback, err := ChangeContext(ChangeContextOptions{Root: root, Paths: []string{"docs/approval.md"}})
	if err != nil || fallback.Coverage != "absent" || len(fallback.Routes) != 1 || len(fallback.Routes[0].Guides) != 1 {
		t.Fatalf("unexpected route without coverage: %+v, %v", fallback, err)
	}
	if _, err := ChangeContext(ChangeContextOptions{Root: root, Paths: []string{"../outside.go"}}); err == nil {
		t.Fatal("expected a path outside the repository to be rejected")
	}
}
