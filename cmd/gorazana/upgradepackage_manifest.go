package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/upgradepkg"
	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

func planPackageManifest(root string, source upgradepkg.Source, packagePath, release, flags, baselineDir string) (upgradepkg.ManifestPlan, error) {
	opts := upgradepkg.ManifestOptions{Release: release, Package: packagePath}
	if semver.Compare(release, "v0.8.0") >= 0 && packageManifestSchema(source.Data, 1) {
		if baselineDir == "" {
			baselineDir = "testing/archtest/baseline"
		}
		if !filepath.IsAbs(baselineDir) {
			baselineDir = filepath.Join(root, baselineDir)
		}
		opts.TableBaseline.File = filepath.Join(baselineDir, "P-3.json")
		raw, _, err := readPackageEditFile(opts.TableBaseline.File)
		if err != nil {
			return upgradepkg.ManifestPlan{}, err
		}
		opts.TableBaseline.Data = raw
	}
	plan, err := upgradepkg.PlanManifest(source, opts)
	if err != nil || !packageManifestNeedsAuthority(plan) || semver.Compare(release, "v0.8.0") < 0 || !packageManifestSchema(source.Data, 1) {
		return plan, err
	}
	// Resolve only after the source has passed the pure planner's validation.
	// Go metadata commands may update sums, so they use private module copies.
	opts.CoreTable, opts.Providers, err = packageManifestAuthorities(root, packagePath, release, flags)
	if err != nil {
		return upgradepkg.ManifestPlan{}, errors.Join(packageManifestDiagnostics(plan.Diagnostics), err)
	}
	return upgradepkg.PlanManifest(source, opts)
}

func packageManifestNeedsAuthority(plan upgradepkg.ManifestPlan) bool {
	for _, report := range plan.Diagnostics {
		if strings.HasSuffix(report.RuleID, "-manifest-unresolved-capability") {
			return true
		}
	}
	return false
}

// This is only a lookup decision. PlanManifest remains the strict decoder and
// is always called first; this peek never authorizes a manifest or an edit.
func packageManifestSchema(raw []byte, want float64) bool {
	var header struct{ Schema float64 }
	return json.Unmarshal(raw, &header) == nil && header.Schema == want
}

func packageManifestDiagnostics(reports []upgradepkg.Diagnostic) error {
	var failures []error
	for _, report := range reports {
		failures = append(failures, fmt.Errorf("%s:%d:%d [%s/%s] %s; guide: %s", report.File, report.Line, report.Column, report.Release, report.RuleID, report.Message, report.Guide))
	}
	return errors.Join(failures...)
}

type packageAuthorityModule struct {
	Path, Version, Dir string
	Main               bool
	Replace            *packageAuthorityModule
	Error              *struct{ Err string }
}

func packageManifestAuthorities(root, packagePath, release, flags string) (upgradepkg.Source, []upgradepkg.ManifestProvider, error) {
	temporary, err := os.MkdirTemp("", "gorazana-upgrade-manifest-")
	if err != nil {
		return upgradepkg.Source{}, nil, err
	}
	defer os.RemoveAll(temporary)
	modPath := filepath.Join(temporary, "stage.mod")
	for _, file := range []struct{ source, destination string }{{"go.mod", modPath}, {"go.sum", filepath.Join(temporary, "stage.sum")}} {
		raw, err := readPackageAuthorityFile(root, file.source)
		if errors.Is(err, os.ErrNotExist) && file.source == "go.sum" {
			continue
		}
		if err != nil {
			return upgradepkg.Source{}, nil, err
		}
		if err := os.WriteFile(file.destination, raw, 0600); err != nil {
			return upgradepkg.Source{}, nil, err
		}
	}
	output, err := packageAuthorityCommand(root, flags, "mod", "download", "-json", "-modfile="+modPath, manifest.CorePackage+"@"+release)
	if err != nil {
		return upgradepkg.Source{}, nil, fmt.Errorf("resolve capability table for %s: %w", release, err)
	}
	var downloaded struct{ Path, Version, Dir, Error string }
	if err := json.Unmarshal(output, &downloaded); err != nil {
		return upgradepkg.Source{}, nil, fmt.Errorf("decode target core source: %w", err)
	}
	if downloaded.Error != "" || downloaded.Path != manifest.CorePackage || downloaded.Version != release || downloaded.Dir == "" {
		return upgradepkg.Source{}, nil, fmt.Errorf("target capability authority must resolve exactly %s@%s: %s", manifest.CorePackage, release, downloaded.Error)
	}
	if err := checkPackageAuthorityIdentity(downloaded.Dir, downloaded.Path); err != nil {
		return upgradepkg.Source{}, nil, err
	}
	tablePath := filepath.Join(downloaded.Dir, "module", "manifest", "capabilities.json")
	raw, err := readPackageAuthorityFile(downloaded.Dir, "module/manifest/capabilities.json")
	if err != nil {
		return upgradepkg.Source{}, nil, fmt.Errorf("read target release capability table: %w", err)
	}
	table := upgradepkg.Source{File: tablePath, Data: raw}
	output, err = packageAuthorityCommand(root, flags, "list", "-m", "-json", "-mod=mod", "-modfile="+modPath, "all")
	if err != nil {
		return upgradepkg.Source{}, nil, fmt.Errorf("resolve installed capability providers: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(output))
	var providers []upgradepkg.ManifestProvider
	seen, sawMain := map[string]bool{}, false
	for {
		var selected packageAuthorityModule
		if err := decoder.Decode(&selected); err != nil {
			if err == io.EOF {
				break
			}
			return upgradepkg.Source{}, nil, fmt.Errorf("decode installed module source: %w", err)
		}
		if selected.Path == "" || seen[selected.Path] {
			return upgradepkg.Source{}, nil, fmt.Errorf("installed module inventory has a missing or repeated identity: %q", selected.Path)
		}
		seen[selected.Path] = true
		if selected.Error != nil {
			return upgradepkg.Source{}, nil, fmt.Errorf("resolve installed module %s: %s", selected.Path, selected.Error.Err)
		}
		if selected.Main {
			if selected.Path != packagePath || sawMain {
				return upgradepkg.Source{}, nil, fmt.Errorf("installed module inventory has a different main package: %s", selected.Path)
			}
			sawMain = true
			continue
		}
		if selected.Path == manifest.CorePackage {
			continue
		}
		dir := selected.Dir
		if selected.Replace != nil {
			dir = selected.Replace.Dir
		}
		if dir == "" {
			// An uncached dependency has no installed manifest from which to
			// resolve an interface version. The planner reports that absence.
			continue
		}
		providerRaw, err := readPackageAuthorityFile(dir, "module.json")
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return upgradepkg.Source{}, nil, err
		}
		if err := checkPackageAuthorityIdentity(dir, selected.Path); err != nil {
			return upgradepkg.Source{}, nil, err
		}
		if !packageManifestSchema(providerRaw, 2) {
			// Historical or unsupported provider manifests supply no interface
			// version authority. Never substitute their package version.
			continue
		}
		providers = append(providers, upgradepkg.ManifestProvider{Package: selected.Path, Source: upgradepkg.Source{File: filepath.Join(dir, "module.json"), Data: providerRaw}})
	}
	if !sawMain {
		return upgradepkg.Source{}, nil, fmt.Errorf("installed module inventory does not identify the upgrading package %s", packagePath)
	}
	return table, providers, nil
}

func packageAuthorityCommand(root, flags string, args ...string) ([]byte, error) {
	ctx := clioutput.Context()
	cmd := clioutput.CommandContext(ctx, "go", args...)
	cmd.Dir = root
	cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOFLAGS="+flags)
	var output bytes.Buffer
	if err := clioutput.RunCapture(cmd, &output); err != nil {
		return nil, errors.Join(err, ctx.Err())
	}
	return output.Bytes(), nil
}

func checkPackageAuthorityIdentity(dir, want string) error {
	raw, err := readPackageAuthorityFile(dir, "go.mod")
	if err != nil {
		return err
	}
	parsed, err := modfile.Parse(filepath.Join(dir, "go.mod"), raw, nil)
	if err != nil {
		return err
	}
	if parsed.Module == nil || parsed.Module.Mod.Path != want {
		return fmt.Errorf("%s source go.mod must declare selected module %q", dir, want)
	}
	return nil
}

func readPackageAuthorityFile(dir, name string) ([]byte, error) {
	base, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	current := base
	parts := strings.Split(name, "/")
	var expected os.FileInfo
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 || (i < len(parts)-1 && !info.IsDir()) || (i == len(parts)-1 && !info.Mode().IsRegular()) {
			return nil, fmt.Errorf("%s must be a regular metadata path without symlinks", current)
		}
		expected = info
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || !os.SameFile(expected, info) {
		return nil, fmt.Errorf("%s changed while reading metadata", current)
	}
	const limit = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, fmt.Errorf("%s exceeds the metadata size limit", current)
	}
	return raw, nil
}
