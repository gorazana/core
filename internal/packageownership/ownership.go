package packageownership

import (
	"fmt"
	"go/token"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"unicode"

	"github.com/gorazana/core/internal/modulelayout"
	"github.com/gorazana/core/module/manifest"
	gomodule "golang.org/x/mod/module"
)

// Path is the application-relative ownership metadata file.
const Path = ".gorazana/packages.json"

// Record preserves the selected module identity, placement and both file baselines.
type Record struct {
	ModulePath  string            `json:"modulePath"`
	Version     string            `json:"version"`
	Name        string            `json:"name"`
	Group       string            `json:"group"`
	Files       map[string]string `json:"files"`
	SourceFiles map[string]string `json:"sourceFiles"`
	TargetFiles map[string]string `json:"targetFiles,omitempty"`
}

// State records the packages managed by the installer.
type State struct {
	Schema   int               `json:"schema"`
	Packages map[string]Record `json:"packages"`
}

var ownershipHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// Read reads committed package ownership without changing source or metadata.
// Missing metadata returns an empty schema-1 State. Duplicate or incorrectly
// cased JSON fields and symlinked root or metadata entries are rejected.
func Read(root string) (State, error) {
	raw, err := readMetadata(root)
	if os.IsNotExist(err) {
		return State{Schema: 1, Packages: map[string]Record{}}, nil
	}
	if err != nil {
		return State{}, err
	}
	state, err := decode(raw)
	if err != nil {
		return state, err
	}
	if state.Schema != 1 || state.Packages == nil {
		return state, fmt.Errorf("%s has an unsupported schema", Path)
	}
	paths := map[string]bool{}
	targetOwners := map[string]string{}
	for key, record := range state.Packages {
		if err := manifest.CheckKey(key); err != nil {
			return state, err
		}
		if record.Group != "" {
			if err := manifest.CheckGroup(record.Group); err != nil {
				return state, err
			}
			if _, installed := state.Packages[record.Group]; installed {
				return state, fmt.Errorf("%s group %s conflicts with an installed module key", key, record.Group)
			}
		}
		if err := gomodule.CheckPath(record.ModulePath); err != nil {
			return state, err
		}
		if paths[record.ModulePath] {
			return state, fmt.Errorf("%s repeats module path %s", Path, record.ModulePath)
		}
		paths[record.ModulePath] = true
		if !token.IsIdentifier(record.Name) || record.Name == "main" || record.Name == "_" || record.Version == "" || record.Files == nil || record.SourceFiles == nil {
			return state, fmt.Errorf("%s has invalid ownership metadata for %s", Path, key)
		}
		for _, files := range []map[string]string{record.Files, record.SourceFiles} {
			for path, hash := range files {
				// Ownership uses portable, slash-separated relative paths, not
				// host-dependent absolute-path rules.
				if path == "." || !fs.ValidPath(path) || strings.ContainsAny(path, `\:`) || strings.IndexFunc(path, unicode.IsControl) >= 0 || !ValidHash(hash) {
					return state, fmt.Errorf("%s has invalid owned file %q for %s", Path, path, key)
				}
			}
		}
		for name, hash := range record.TargetFiles {
			if err := manifest.CheckTargetDestination(name); err != nil {
				return state, err
			}
			if !ValidHash(hash) {
				return state, fmt.Errorf("%s has invalid target hash for %s", Path, name)
			}
			for previous, owner := range targetOwners {
				if modulelayout.TargetPathsOverlap(name, previous) {
					return state, fmt.Errorf("%s has overlapping target ownership for %s and %s", Path, key, owner)
				}
			}
			targetOwners[name] = key
		}
	}
	return state, nil
}

// ValidHash reports whether value is a canonical recorded SHA-256 digest.
func ValidHash(value string) bool { return ownershipHash.MatchString(value) }
