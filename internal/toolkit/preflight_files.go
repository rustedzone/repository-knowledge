package toolkit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	preflightManifestPath = ".repo-knowledge/toolkit.json"
	preflightConfigPath   = ".repo-knowledge/repository.json"
	preflightContractPath = ".repo-knowledge/policy/contract.json"
	preflightFileLimit    = 1 << 20
)

type preflightRepository struct {
	path         string
	root         *os.Root
	manifest     ToolkitManifest
	manifestData []byte
}

type preflightKnowledge struct {
	config     RepositoryConfig
	configData []byte
	contract   []byte
	index      []byte
}

func openPreflightRepository(target string) (*preflightRepository, error) {
	current, err := filepath.Abs(target)
	if err != nil {
		return nil, fmt.Errorf("resolve hook target: %w", err)
	}
	info, err := os.Stat(current)
	if err != nil {
		return nil, fmt.Errorf("inspect hook target %s: %w", current, err)
	}
	if !info.IsDir() {
		current = filepath.Dir(current)
	}

	boundary, anchor, err := preflightCheckoutBoundary(current)
	if err != nil {
		return nil, err
	}
	var checkout *os.Root
	if anchor != "" {
		checkout, err = os.OpenRoot(anchor)
		if err != nil {
			return nil, fmt.Errorf("open preflight checkout %s: %w", anchor, err)
		}
		defer checkout.Close()
	}

	for {
		var root *os.Root
		if checkout == nil {
			root, err = os.OpenRoot(current)
		} else {
			relative, relErr := filepath.Rel(anchor, current)
			if relErr != nil {
				return nil, fmt.Errorf("resolve preflight directory %s: %w", current, relErr)
			}
			root, err = checkout.OpenRoot(relative)
		}
		if err != nil {
			return nil, fmt.Errorf("open preflight directory %s: %w", current, err)
		}
		// Inspect the marker itself so a broken link cannot silently select a
		// different installation in an ancestor directory.
		_, markerErr := root.Lstat(preflightManifestPath)
		if markerErr == nil {
			data, err := readPreflightFile(root, preflightManifestPath)
			if err != nil {
				root.Close()
				return nil, err
			}
			var manifest ToolkitManifest
			if err := json.Unmarshal(data, &manifest); err != nil {
				root.Close()
				return nil, fmt.Errorf("parse preflight manifest: %w", err)
			}
			if manifest.SchemaVersion == "" {
				root.Close()
				return nil, fmt.Errorf("preflight manifest has no schema version")
			}
			return &preflightRepository{path: current, root: root, manifest: manifest, manifestData: data}, nil
		}
		if !errors.Is(markerErr, fs.ErrNotExist) {
			root.Close()
			return nil, fmt.Errorf("inspect preflight manifest: %w", markerErr)
		}
		_, directoryErr := root.Lstat(".repo-knowledge")
		root.Close()
		if directoryErr == nil {
			return nil, fmt.Errorf("preflight installation at %s is missing %s", current, preflightManifestPath)
		}
		if !errors.Is(directoryErr, fs.ErrNotExist) {
			return nil, fmt.Errorf("inspect preflight installation: %w", directoryErr)
		}
		parent := filepath.Dir(current)
		if current == boundary || parent == current {
			return nil, fmt.Errorf("no installed repository-knowledge root found from %s", target)
		}
		current = parent
	}
}

// Stop discovery at the nearest .git directory or worktree marker. When the
// target reaches it through a link inside another checkout, anchor the opens at
// the enclosing checkout so the link cannot redirect them outside that checkout.
func preflightCheckoutBoundary(directory string) (string, string, error) {
	var boundary, anchor string
	crossedLink := false
	for {
		_, markerErr := os.Lstat(filepath.Join(directory, ".git"))
		if markerErr == nil {
			if boundary == "" {
				boundary, anchor = directory, directory
			} else if crossedLink {
				anchor = directory
			}
			crossedLink = false
		} else if !errors.Is(markerErr, fs.ErrNotExist) {
			return "", "", fmt.Errorf("inspect preflight checkout %s: %w", directory, markerErr)
		}
		info, err := os.Lstat(directory)
		if err != nil {
			return "", "", fmt.Errorf("inspect preflight target directory %s: %w", directory, err)
		}
		crossedLink = crossedLink || info.Mode()&os.ModeSymlink != 0
		parent := filepath.Dir(directory)
		if parent == directory {
			return boundary, anchor, nil
		}
		directory = parent
	}
}

func (repository *preflightRepository) profile() string {
	if repository.manifest.PreflightContext == "" {
		return PreflightContextFull
	}
	return repository.manifest.PreflightContext
}

func (repository *preflightRepository) readKnowledge(includeContract bool) (preflightKnowledge, error) {
	var knowledge preflightKnowledge
	data, err := readPreflightFile(repository.root, preflightConfigPath)
	if err != nil {
		return preflightKnowledge{}, err
	}
	if err := json.Unmarshal(data, &knowledge.config); err != nil {
		return preflightKnowledge{}, fmt.Errorf("parse preflight repository configuration: %w", err)
	}
	knowledge.configData = data
	indexPath := filepath.Clean(knowledge.config.Documentation.Index)
	if !filepath.IsLocal(indexPath) || indexPath == "." {
		return preflightKnowledge{}, fmt.Errorf("preflight documentation index must be a repository-relative file")
	}
	knowledge.index, err = readPreflightFile(repository.root, indexPath)
	if err != nil {
		return preflightKnowledge{}, err
	}
	if includeContract {
		knowledge.contract, err = readPreflightFile(repository.root, preflightContractPath)
		if err != nil {
			return preflightKnowledge{}, err
		}
	}
	return knowledge, nil
}

func (repository *preflightRepository) digests(knowledge preflightKnowledge) map[string]string {
	digests := make(map[string]string, 4)
	for name, data := range map[string][]byte{
		"manifest": repository.manifestData, "repository": knowledge.configData,
		"contract": knowledge.contract, "index": knowledge.index,
	} {
		digest := sha256.Sum256(data)
		digests[name] = hex.EncodeToString(digest[:])
	}
	return digests
}

func readPreflightFile(root *os.Root, path string) ([]byte, error) {
	info, err := root.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("inspect preflight input %s: %w", path, err)
	}
	if err := validatePreflightFile(path, info); err != nil {
		return nil, err
	}
	file, err := root.OpenFile(path, preflightReadFlags, 0)
	if err != nil {
		return nil, fmt.Errorf("open preflight input %s: %w", path, err)
	}
	defer file.Close()

	info, err = file.Stat()
	if err != nil {
		return nil, fmt.Errorf("inspect opened preflight input %s: %w", path, err)
	}
	if err := validatePreflightFile(path, info); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, preflightFileLimit+1))
	if err != nil {
		return nil, fmt.Errorf("read preflight input %s: %w", path, err)
	}
	if len(data) > preflightFileLimit {
		return nil, fmt.Errorf("preflight input %s exceeds %d bytes", path, preflightFileLimit)
	}
	return data, nil
}

func validatePreflightFile(path string, info fs.FileInfo) error {
	if !info.Mode().IsRegular() {
		return fmt.Errorf("preflight input %s must be a regular file", path)
	}
	if info.Size() > preflightFileLimit {
		return fmt.Errorf("preflight input %s exceeds %d bytes", path, preflightFileLimit)
	}
	return nil
}
