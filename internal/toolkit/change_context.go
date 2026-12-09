package toolkit

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path"
	"slices"
	"sort"
	"strings"
)

type ChangeContextOptions struct {
	Root         string
	Base         string
	Head         string
	Paths        []string
	Capabilities []string
}

type ChangeContextResult struct {
	SchemaVersion string        `json:"schema_version"`
	Base          string        `json:"base,omitempty"`
	Head          string        `json:"head,omitempty"`
	Coverage      string        `json:"coverage"`
	ChangedPaths  []string      `json:"changed_paths"`
	UnmappedPaths []string      `json:"unmapped_paths"`
	Routes        []ChangeRoute `json:"routes"`
}

type ChangeRoute struct {
	ID              string              `json:"id"`
	Guides          []ChangeContextFile `json:"guides"`
	Evidence        []ChangeContextFile `json:"evidence"`
	OmittedEvidence int                 `json:"omitted_evidence,omitempty"`
}

type ChangeContextFile struct {
	Path      string   `json:"path"`
	Symbols   []string `json:"symbols,omitempty"`
	SHA256    string   `json:"sha256,omitempty"`
	Freshness string   `json:"freshness"`
}

type changeContextSource struct {
	root string
	head string
}

type changeContextReference struct {
	symbols []string
	digests []string
}

const changeContextEvidenceLimit = 16

// ChangeContext shortlists declared routes and hashes the selected files for an
// agent to inspect. A matching digest establishes file identity, not behavior.
func ChangeContext(options ChangeContextOptions) (ChangeContextResult, error) {
	result := ChangeContextResult{SchemaVersion: "1.0", Base: options.Base, Head: options.Head,
		Coverage: "absent", ChangedPaths: []string{}, UnmappedPaths: []string{}, Routes: []ChangeRoute{}}
	source := changeContextSource{root: options.Root, head: options.Head}
	changed := make(map[string]bool)
	if options.Base != "" || options.Head != "" {
		if len(options.Paths) > 0 || !gitObjectID(options.Base) || !gitObjectID(options.Head) {
			return result, fmt.Errorf("use two Git object IDs for --base and --head, or use --path for working-tree files")
		}
		for _, ref := range []string{options.Base, options.Head} {
			if _, err := runGit(options.Root, true, "cat-file", "-e", ref+"^{tree}"); err != nil {
				return result, err
			}
		}
		changes, err := coverageGitChanges(options.Root, options.Base, options.Head)
		if err != nil {
			return result, err
		}
		for _, change := range changes {
			changed[change.path] = true
			if change.oldPath != "" {
				changed[change.oldPath] = true
			}
		}
	} else if len(options.Paths) == 0 && len(options.Capabilities) == 0 {
		return result, fmt.Errorf("provide a Git range, at least one --path, or at least one --capability")
	}
	for _, name := range options.Paths {
		if !validChangeContextPath(name) {
			return result, fmt.Errorf("invalid working-tree path %q", name)
		}
		changed[name] = true
	}

	var config RepositoryConfig
	configPath := ".repo-knowledge/repository.json"
	data, found, err := source.read(configPath)
	if err != nil {
		return result, err
	}
	if !found {
		return result, fmt.Errorf("change context requires %s", configPath)
	}
	if err := unmarshalJSON(data, &config, configPath); err != nil {
		return result, err
	}
	var coverage SemanticCoverage
	data, found, err = source.read(semanticCoveragePath)
	if err != nil {
		return result, err
	}
	if found {
		if err := unmarshalJSON(data, &coverage, semanticCoveragePath); err != nil {
			return result, err
		}
		if err := validateCoverageImpactReport(coverage); err != nil {
			return result, err
		}
		result.Coverage = coverage.Scope
	}
	units := make(map[string]CoverageUnit)
	for _, unit := range coverage.Units {
		units[unit.ID] = unit
	}
	routes := make(map[string]Capability)
	for _, capability := range config.Capabilities {
		routes[capability.ID] = capability
	}
	explicit := make(map[string]bool)
	for _, id := range options.Capabilities {
		if _, ok := routes[id]; !ok {
			if _, ok := units[id]; !ok {
				return result, fmt.Errorf("unknown capability %q", id)
			}
		}
		explicit[id] = true
	}
	for id := range units {
		if _, ok := routes[id]; !ok {
			routes[id] = Capability{ID: id}
		}
	}

	mapped := make(map[string]bool)
	for id, capability := range routes {
		unit := units[id]
		guides := append([]string{}, capability.Documentation...)
		if guide, _, _ := strings.Cut(unit.Guide, "#"); guide != "" {
			guides = append(guides, guide)
		}
		evidence := make(map[string]changeContextReference)
		for _, item := range unit.Evidence {
			ref := evidence[item.Path]
			ref.symbols = append(ref.symbols, item.Symbol)
			ref.digests = append(ref.digests, item.SHA256)
			evidence[item.Path] = ref
		}
		for _, name := range capability.Evidence {
			if _, ok := evidence[name]; !ok {
				evidence[name] = changeContextReference{}
			}
		}
		names := make([]string, 0, len(evidence))
		for name := range evidence {
			names = append(names, name)
		}
		selected := explicit[id]
		for _, name := range append(append([]string{}, guides...), names...) {
			if changed[name] {
				mapped[name] = true
				selected = true
			}
		}
		if !selected {
			continue
		}
		sort.Slice(names, func(i, j int) bool {
			if changed[names[i]] != changed[names[j]] {
				return changed[names[i]]
			}
			return names[i] < names[j]
		})
		// Always retain directly changed evidence, even when it exceeds the
		// limit for contextual suggestions.
		route := ChangeRoute{ID: id, Guides: []ChangeContextFile{}, Evidence: []ChangeContextFile{}}
		slices.Sort(guides)
		for _, guide := range slices.Compact(guides) {
			route.Guides = append(route.Guides, source.describe(guide, changeContextReference{}))
		}
		for _, name := range names {
			if !changed[name] && len(route.Evidence) >= changeContextEvidenceLimit {
				route.OmittedEvidence++
				continue
			}
			route.Evidence = append(route.Evidence, source.describe(name, evidence[name]))
		}
		result.Routes = append(result.Routes, route)
	}
	sort.Slice(result.Routes, func(i, j int) bool { return result.Routes[i].ID < result.Routes[j].ID })
	for name := range changed {
		result.ChangedPaths = append(result.ChangedPaths, name)
		if !mapped[name] {
			result.UnmappedPaths = append(result.UnmappedPaths, name)
		}
	}
	sort.Strings(result.ChangedPaths)
	sort.Strings(result.UnmappedPaths)
	return result, nil
}

func (source changeContextSource) describe(name string, reference changeContextReference) ChangeContextFile {
	slices.Sort(reference.symbols)
	result := ChangeContextFile{Path: name, Symbols: slices.Compact(reference.symbols), Freshness: "unrecorded"}
	content, found, err := source.read(name)
	switch {
	case err != nil:
		result.Freshness = "unavailable"
	case !found:
		result.Freshness = "missing"
	default:
		result.SHA256 = fmt.Sprintf("%x", sha256.Sum256(content))
		for _, expected := range reference.digests {
			if expected == "" {
				continue
			}
			if expected != result.SHA256 {
				result.Freshness = "stale"
				break
			}
			result.Freshness = "current"
		}
	}
	return result
}

func (source changeContextSource) read(name string) ([]byte, bool, error) {
	if !validChangeContextPath(name) {
		return nil, false, fmt.Errorf("invalid repository path %q", name)
	}
	if source.head != "" {
		return coverageGitFile(source.root, source.head, name)
	}
	filename, err := repositoryPath(source.root, name, "change context path")
	if err != nil {
		return nil, false, err
	}
	info, err := os.Stat(filename)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf("change context requires a regular file: %q", name)
	}
	content, err := os.ReadFile(filename)
	return content, err == nil, err
}

func validChangeContextPath(name string) bool {
	return name != "" && name != "." && name != ".." && name != ".git" &&
		!strings.HasPrefix(name, "/") && !strings.HasPrefix(name, "../") && !strings.HasPrefix(name, ".git/") &&
		!strings.ContainsAny(name, "\\\x00") && path.Clean(name) == name
}
