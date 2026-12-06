package apppackages

import (
	"bytes"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"

	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
)

// decodePackageManifest reads the current published contract without changing
// its bytes. Historical schema conversion belongs to the release upgrader.
// A replacement changes the source directory, never the selected Go identity.
func decodePackageManifest(raw []byte, modulePath string) (manifest.Manifest, error) {
	metadata, err := manifest.Decode(bytes.NewReader(raw))
	if err != nil {
		return manifest.Manifest{}, err
	}
	if metadata.Package != modulePath {
		return manifest.Manifest{}, fmt.Errorf("manifest.package %q does not match selected Go module %q", metadata.Package, modulePath)
	}
	return metadata, nil
}

// Package is the selected Go module and its portable application metadata.
// Dir is always the effective source directory, including a local replacement.
type Package struct {
	ModulePath string
	Version    string
	Dir        string
	Name       string
	Manifest   manifest.Manifest
}

type goModule struct {
	Path    string
	Version string
	Dir     string
	Replace *goModule
	Error   *struct{ Err string }
}

func (m goModule) sourceDirectory() string {
	if m.Replace != nil && m.Replace.Dir != "" {
		return m.Replace.Dir
	}
	return m.Dir
}
func (m goModule) sourceIdentity() string {
	if m.Replace != nil {
		if m.Replace.Version == "" {
			return filepath.Clean(m.Replace.Dir)
		}
		return m.Replace.Path + "@" + m.Replace.Version
	}
	return m.Path + "@" + m.Version
}

func readPackage(selected goModule) (Package, error) {
	dir := selected.sourceDirectory()
	if dir == "" {
		return Package{}, fmt.Errorf("%s has no source directory in go list -m", selected.Path)
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return Package{}, err
	}
	dir, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return Package{}, err
	}
	read := func(name string) ([]byte, error) {
		path := filepath.Join(dir, name)
		info, err := os.Lstat(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s must be a regular file", path)
		}
		return os.ReadFile(path)
	}
	raw, err := read("module.json")
	if err != nil {
		return Package{}, err
	}
	metadata, err := decodePackageManifest(raw, selected.Path)
	if err != nil {
		return Package{}, fmt.Errorf("%s/module.json: %w", selected.Path, err)
	}
	raw, err = read("go.mod")
	if err != nil {
		return Package{}, err
	}
	goFile, err := modfile.Parse(filepath.Join(dir, "go.mod"), raw, nil)
	if err != nil {
		return Package{}, err
	}
	if goFile.Module == nil || goFile.Module.Mod.Path != selected.Path {
		return Package{}, fmt.Errorf("%s source go.mod must declare the selected module path", selected.Path)
	}
	raw, err = read("module.go")
	if err != nil {
		return Package{}, err
	}
	source, err := parser.ParseFile(token.NewFileSet(), "module.go", raw, parser.PackageClauseOnly)
	if err != nil {
		return Package{}, err
	}
	if source.Name.Name == "main" {
		return Package{}, fmt.Errorf("%s is an executable, not an application package", selected.Path)
	}
	return Package{ModulePath: selected.Path, Version: selected.Version, Dir: dir, Name: source.Name.Name, Manifest: metadata}, nil
}
