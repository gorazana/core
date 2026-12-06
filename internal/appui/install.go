package appui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"text/template"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/corepublication"
	"github.com/gorazana/core/internal/goenv"
	"github.com/gorazana/core/internal/packagemanager"
	coremodule "github.com/gorazana/core/module"
	modulemanifest "github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

type Options struct {
	Dir    string
	Kit    string
	Output io.Writer
	// Run is a process seam for deterministic tests. Production uses the CLI's
	// cancellation and bounded-diagnostic process runner.
	Run func(*exec.Cmd) error
}
type Result struct {
	Changed bool
	Commit  string
}

type preparation struct {
	options              Options
	root, manager, flags string
}

type probeOutput struct {
	bytes.Buffer
	overflow bool
}

func (b *probeOutput) Write(data []byte) (int, error) {
	n := len(data)
	const limit = 1 << 20
	remaining := limit - b.Len()
	if len(data) > remaining {
		data = data[:remaining]
		b.overflow = true
	}
	_, _ = b.Buffer.Write(data)
	return n, nil
}

func (p *preparation) command(ctx context.Context, name string, args ...string) ([]byte, error) {
	argv := append([]string{name}, args...)
	if name == "npm" || name == "pnpm" {
		argv = packagemanager.Argv(name, args...)
	}
	cmd := clioutput.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = p.root
	cmd.Env = append(os.Environ(), "GOWORK=off", goenv.Toolchain(ctx, p.root))
	if p.flags != "" {
		cmd.Env = append(cmd.Env, "GOFLAGS="+p.flags)
	}
	cmd.Stdout, cmd.Stderr = p.options.Output, p.options.Output
	var capture probeOutput
	var observer io.Writer
	if len(args) > 0 && (args[0] == "--version" || name == "go" && (args[0] == "env" || args[0] == "list") || name == "node" && args[0] == "--input-type=module") {
		observer = &capture
	}
	var err error
	if p.options.Run == nil {
		err = clioutput.RunCapture(cmd, observer)
	} else {
		clioutput.Child(cmd)
		cmd.Stdout = io.Discard
		if observer != nil {
			cmd.Stdout = observer
		}
		if cmd.Stderr == nil {
			cmd.Stderr = io.Discard
		}
		err = p.options.Run(cmd)
	}
	if err != nil {
		return nil, fmt.Errorf("prepare React kit: %s %s: %w", name, strings.Join(args, " "), err)
	}
	if capture.overflow {
		return nil, fmt.Errorf("prepare React kit: %s response exceeds the 1 MiB contract/probe limit", name)
	}
	return capture.Bytes(), nil
}

// Use prepares and verifies a complete candidate beside the application before
// publishing its source, lockfiles and exact installed dependency/build trees.
func Use(ctx context.Context, options Options) (Result, error) {
	selection, err := Select(options.Kit)
	if err != nil {
		return Result{}, err
	}
	result := Result{Commit: selection.Commit}
	root, err := filepath.Abs(options.Dir)
	if err != nil {
		return result, err
	}
	info, err := os.Lstat(root)
	if err != nil {
		return result, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return result, fmt.Errorf("UI installation needs a regular application directory: %s", root)
	}
	// Fail before any Go subprocess when the user's own Go selection cannot
	// build this application, naming the found and required versions.
	if _, err := goenv.Selection(ctx, root); err != nil {
		return result, err
	}
	guardPath := filepath.Join(root, ".gorazana-packages.lock")
	guard, err := os.OpenFile(guardPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return result, fmt.Errorf("another package or UI operation may be active (%s): %w", guardPath, err)
	}
	_ = guard.Close()
	defer os.Remove(guardPath)
	stage, err := os.MkdirTemp(filepath.Dir(root), ".gorazana-ui-stage-")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(stage)
	before, err := stageApplication(root, stage)
	if err != nil {
		return result, err
	}
	// All ownership decisions and transformations use these exact staged
	// bytes. Re-reading live source before the snapshot could lose an edit
	// made between rendering and staging even if publication checked hashes.
	manager, err := packagemanager.Name(stage)
	if err != nil {
		return result, err
	}
	module, err := readModule(stage)
	if err != nil {
		return result, err
	}
	if module.Module == nil || module.Module.Mod.Path == modulemanifest.CorePackage {
		return result, fmt.Errorf("run gorazana ui use in a generated application, not the Core source repository")
	}
	if err = checkPins(module); err != nil {
		return result, err
	}
	var base Manifest
	if err = json.Unmarshal(expectedBase, &base); err != nil {
		return result, err
	}
	coreRaw, _, err := readSource(stage, "modules.lock.json")
	if err != nil {
		return result, err
	}
	coreLock, err := catalogue.DecodeLock(bytes.NewReader(coreRaw))
	if err != nil {
		return result, fmt.Errorf("read active application modules: %w", err)
	}
	if coreLock.ModulePath != module.Module.Mod.Path || coreLock.Publication.Pending != "" || coreLock.Publication.Files == nil {
		return result, fmt.Errorf("UI installation requires a complete Core publication baseline for this application; finish gorazana install/upgrade first")
	}
	old, err := readLock(stage)
	if err != nil {
		return result, err
	}
	if err = verifyManaged(stage, old); err != nil {
		return result, err
	}
	if old != nil && old.PackageManager != manager {
		return result, fmt.Errorf("UI lock records %s but the application selects %s; migrate the package-manager locks before using the kit", old.PackageManager, manager)
	}
	if err = preflightDestinations(stage, base, coreLock, old); err != nil {
		return result, err
	}
	// Resolve the original application's copied module selection before staged
	// relative replacements are relocated. Compatibility comes from the source
	// descriptor, including a local replacement, never a tag or lock guess.
	selectedCore, err := goenv.LookupModule(ctx, root, modulemanifest.CorePackage, options.Run)
	if err != nil {
		return result, err
	}
	coreDeclaration, err := catalogue.ReadCoreManifest(selectedCore.Dir)
	if err != nil {
		return result, err
	}
	if err = checkUIRange(ReactPackage, base.Core, coreDeclaration.Version); err != nil {
		return result, err
	}
	coreVersion, err := installationCoreVersion(module, "v"+strings.TrimPrefix(coreDeclaration.Version, "v"))
	if err != nil {
		return result, err
	}
	if old != nil {
		if err = verifyInstalledIdentity(root, manager, module, old); err != nil {
			return result, err
		}
		current, err := sourceTree(root, nil)
		if err != nil {
			return result, err
		}
		if !maps.Equal(before, current) {
			return result, fmt.Errorf("application source changed while verifying the UI lock; retry after completing the other edit")
		}
		result.Commit = old.NPM.Commit
		return result, nil
	}
	host, err := renderHost(stage, module.Module.Mod.Path)
	if err != nil {
		return result, err
	}
	config, err := renderConfig(stage, manager, selection)
	if err != nil {
		return result, err
	}
	for name, data := range host {
		if err = writeSource(stage, name, data, 0644); err != nil {
			return result, err
		}
	}
	for name, data := range config {
		if err = writeSource(stage, name, data, 0644); err != nil {
			return result, err
		}
	}
	restoreReplaces, err := relocateReplaces(stage, root)
	if err != nil {
		return result, err
	}
	p := preparation{options: options, root: stage, manager: manager}
	if err = p.preflightTools(ctx); err != nil {
		return result, err
	}
	lockArgs := []string{"install", "--package-lock-only", "--no-audit", "--no-fund"}
	if manager == "pnpm" {
		lockArgs = []string{"install", "--lockfile-only", "--no-frozen-lockfile"}
	}
	if _, err = p.command(ctx, manager, lockArgs...); err != nil {
		return result, err
	}
	if promoted, err := promoteCoreImport(stage, manager); err != nil {
		return result, err
	} else if promoted {
		if _, err = p.command(ctx, manager, lockArgs...); err != nil {
			return result, err
		}
	}
	if err = verifyNPMLock(stage, manager, selection.Commit); err != nil {
		return result, err
	}
	if _, err = p.command(ctx, manager, packagemanager.InstallArgs(manager)...); err != nil {
		return result, err
	}
	if err = verifyNPMLock(stage, manager, selection.Commit); err != nil {
		return result, err
	}
	raw, err := p.command(ctx, "node", "--input-type=module", "--eval", validateInstalledScript)
	if err != nil {
		//lint:ignore ST1005 React is the kit name; preserve the established diagnostic.
		return result, fmt.Errorf("React package preparation or module binding validation failed; allow the pinned package's normal prepare script under your existing npm/pnpm policy, then retry: %w", err)
	}
	packageRoot, err := installedPackageRoot(stage, ReactPackage)
	if err != nil {
		return result, err
	}
	client, _, err := readSource(packageRoot, base.ClientManifest)
	if err != nil {
		return result, err
	}
	manifest, err := decodeManifest(raw, client)
	if err != nil {
		return result, err
	}
	if err = verifyPeers(stage, manifest); err != nil {
		return result, err
	}
	managed := map[string]bool{}
	for name := range host {
		managed[name] = true
	}
	for name := range config {
		// modules:sync owns the evolving TypeScript path map; retain its
		// required UI fields by validation rather than claiming the whole file.
		if name != "package.json" && name != "tsconfig.json" {
			managed[name] = true
		}
	}
	for _, item := range manifest.Templates {
		data, _, err := readSource(packageRoot, item.Source)
		if err != nil {
			return result, err
		}
		if data == nil {
			return result, fmt.Errorf("prepared React template %s is missing", item.Source)
		}
		if strings.HasSuffix(item.Source, ".tmpl") {
			t, err := template.New(item.Source).Option("missingkey=error").Parse(string(data))
			if err != nil {
				return result, err
			}
			var buffer bytes.Buffer
			if err = t.Execute(&buffer, struct{ ModulePath string }{module.Module.Mod.Path}); err != nil {
				return result, err
			}
			data = buffer.Bytes()
		}
		if err = writeSource(stage, item.Destination, data, 0644); err != nil {
			return result, err
		}
		managed[item.Destination] = true
	}
	uiSource, _, err := readSource(stage, "bootstrap/ui.go")
	if err != nil {
		return result, err
	}
	if err := validateKitConfiguration(uiSource); err != nil {
		return result, err
	}
	for _, asset := range manifest.Assets {
		data, _, err := readSource(packageRoot, asset.Source)
		if err != nil {
			return result, err
		}
		if data == nil {
			return result, fmt.Errorf("prepared React asset %s is missing", asset.Source)
		}
		if err = writeSource(stage, asset.Destination, data, 0644); err != nil {
			return result, err
		}
		managed[asset.Destination] = true
	}
	if err = writeSource(stage, manifest.ClientManifestDestination, client, 0644); err != nil {
		return result, err
	}
	managed[manifest.ClientManifestDestination] = true
	// Explicit roots retain the user's Core and Goravel pins while resolving the
	// kit's Go module to the same immutable commit used by the package manager.
	getArgs := []string{"get", ReactModule + "@" + selection.Commit, "github.com/goravel/framework@v1.18.0", modulemanifest.CorePackage + "@" + coreVersion}
	if wails := requiredVersion(module, "github.com/wailsapp/wails/v3"); wails != "" {
		getArgs = append(getArgs, "github.com/wailsapp/wails/v3@"+wails)
	}
	if _, err = p.command(ctx, "go", getArgs...); err != nil {
		return result, err
	}
	if _, err = p.command(ctx, "go", "mod", "tidy"); err != nil {
		return result, err
	}
	goVersion, err := p.verifyGoRevision(ctx)
	if err != nil {
		return result, err
	}
	for _, script := range []string{"types", "glyphs", "typecheck", "build"} {
		if _, err = p.command(ctx, manager, "run", script); err != nil {
			return result, err
		}
	}
	if _, err = p.command(ctx, "go", "build", "./..."); err != nil {
		return result, err
	}
	if err = restoreReplaces(); err != nil {
		return result, err
	}
	finalModule, err := readModule(stage)
	if err != nil {
		return result, err
	}
	if err = checkPins(finalModule); err != nil {
		return result, err
	}
	if finalModule.Module == nil || finalModule.Module.Mod.Path != module.Module.Mod.Path || !maps.Equal(replacementIdentity(module), replacementIdentity(finalModule)) {
		//lint:ignore ST1005 React is the kit name; preserve the established diagnostic.
		return result, fmt.Errorf("React preparation changed the application's module path or replacement configuration")
	}
	if requiredVersion(finalModule, modulemanifest.CorePackage) != coreVersion {
		//lint:ignore ST1005 React is the kit name; preserve the established diagnostic.
		return result, fmt.Errorf("React preparation changed the application's pinned Core version")
	}
	if requiredVersion(finalModule, ReactModule) != goVersion {
		//lint:ignore ST1005 React is the kit name; preserve the established diagnostic.
		return result, fmt.Errorf("React preparation changed the verified React module version during its build")
	}
	if err = verifyNPMLock(stage, manager, selection.Commit); err != nil {
		return result, err
	}
	for _, name := range generatedContractPaths {
		managed[name] = true
	}
	lock := Lock{Schema: 1, Kit: KitIdentity{manifest.ID, manifest.KitID, manifest.BuildID, manifest.Version, manifest.ClientContractDigest}, PackageManager: manager, NPM: NPMIdentity{selection.Package, selection.Repository, selection.Commit}, Go: GoIdentity{selection.GoModule, goVersion, selection.Commit}, Plugins: []PluginIdentity{}, ManagedFiles: map[string]string{}}
	for _, plugin := range manifest.Plugins {
		lock.Plugins = append(lock.Plugins, PluginIdentity{plugin.ID, plugin.Version, plugin.ContractDigest})
	}
	if err = verifyInstalledIdentity(stage, manager, finalModule, &lock); err != nil {
		return result, err
	}
	for name := range managed {
		data, _, err := readSource(stage, name)
		if err != nil {
			return result, err
		}
		if data == nil {
			return result, fmt.Errorf("UI preparation did not generate %s", name)
		}
		lock.ManagedFiles[name] = corepublication.Digest(data)
	}
	lockRaw, err := encodeJSON(lock)
	if err != nil {
		return result, err
	}
	if err = writeSource(stage, LockName, lockRaw, 0644); err != nil {
		return result, err
	}
	files, err := publicationChanges(stage, before, managed, manager)
	if err != nil {
		return result, err
	}
	if err = ctx.Err(); err != nil {
		return result, err
	}
	if err = publish(root, stage, before, files, []string{"node_modules", "public/build"}); err != nil {
		return result, err
	}
	result.Changed = true
	return result, nil
}

func readModule(root string) (*modfile.File, error) {
	raw, _, err := readSource(root, "go.mod")
	if err != nil {
		return nil, err
	}
	f, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		return nil, fmt.Errorf("read application go.mod: %w", err)
	}
	return f, nil
}
func requiredVersion(f *modfile.File, path string) string {
	for _, r := range f.Require {
		if r.Mod.Path == path {
			return r.Mod.Version
		}
	}
	return ""
}
func replacementIdentity(f *modfile.File) map[string]string {
	result := map[string]string{}
	for _, r := range f.Replace {
		result[r.Old.Path+"@"+r.Old.Version] = r.New.Path + "@" + r.New.Version
	}
	return result
}

func installationCoreVersion(f *modfile.File, sourceVersion string) (string, error) {
	version := requiredVersion(f, modulemanifest.CorePackage)
	if version != "v0.0.0" {
		return version, nil
	}
	var local *modfile.Replace
	for _, r := range f.Replace {
		if r.Old.Path != modulemanifest.CorePackage {
			continue
		}
		if r.Old.Version == version {
			local = r
			break
		}
		if r.Old.Version == "" {
			local = r
		}
	}
	if local == nil || local.New.Version != "" {
		//lint:ignore ST1005 Core is the product name; preserve the established diagnostic.
		return "", fmt.Errorf("Core v0.0.0 is only supported with a validated local source and local replacement")
	}
	if local.Old.Version != "" {
		return "", fmt.Errorf("local Core placeholder replacement is scoped to v0.0.0; use an unversioned local Core replacement before installing the UI kit so its selected source remains unchanged")
	}
	// The kit has a real minimum Core version. Normalize a local placeholder
	// to the selected source descriptor while retaining the same replacement.
	return sourceVersion, nil
}
func checkPins(f *modfile.File) error {
	if f.Go == nil || f.Go.Version != "1.26.11" {
		return fmt.Errorf("UI preparation requires the pinned Go 1.26.11 application directive")
	}
	if f.Toolchain != nil && f.Toolchain.Name != "go1.26.11" {
		return fmt.Errorf("UI preparation preserves the pinned go1.26.11 toolchain; go.mod selects %s", f.Toolchain.Name)
	}
	if requiredVersion(f, "github.com/goravel/framework") != "v1.18.0" {
		return fmt.Errorf("UI preparation requires Goravel v1.18.0; update the application before selecting the kit")
	}
	if w := requiredVersion(f, "github.com/wailsapp/wails/v3"); w != "" && w != "v3.0.0" {
		return fmt.Errorf("UI preparation requires the existing Wails pin to be v3.0.0, got %s", w)
	}
	for _, r := range f.Replace {
		if r.Old.Path == ReactModule {
			return fmt.Errorf("go.mod replaces %s; remove that override before installing the immutable kit candidate", ReactModule)
		}
		for path, version := range map[string]string{"github.com/goravel/framework": "v1.18.0", "github.com/wailsapp/wails/v3": "v3.0.0"} {
			if r.Old.Path == path && (r.New.Path != path || r.New.Version != version) {
				return fmt.Errorf("go.mod replacement bypasses pinned %s@%s; remove that override before UI preparation", path, version)
			}
		}
	}
	return nil
}

func preflightDestinations(root string, manifest Manifest, core catalogue.Lock, previous *Lock) error {
	owned := []string{manifest.ClientManifestDestination, "ui/generated/application.tsx", "ui/generated/host.ts", "tools/gorazana-ui/main.go", "scripts/gorazana-ui-modules.mjs", "scripts/gorazana-ui-modules.d.mts", "scripts/gorazana-ui-contracts.mjs"}
	owned = append(owned, generatedContractPaths...)
	for _, item := range manifest.Templates {
		owned = append(owned, item.Destination)
	}
	for _, item := range manifest.Assets {
		owned = append(owned, item.Destination)
	}
	for _, name := range owned {
		data, _, err := readSource(root, name)
		if err != nil {
			return err
		}
		if data == nil {
			continue
		}
		digest := corepublication.Digest(data)
		if previous != nil && previous.ManagedFiles[name] == digest {
			continue
		}
		if core.Publication.Files[name] == digest {
			continue
		}
		return fmt.Errorf("UI destination %s is app-owned or has local edits; preserve it and restore the recorded Core/UI version before selecting the kit", name)
	}
	return nil
}

func (p *preparation) preflightTools(ctx context.Context) error {
	raw, err := p.command(ctx, "go", "env", "GOVERSION")
	if err != nil {
		return err
	}
	if !goenv.SupportedGo(string(raw)) {
		//lint:ignore ST1005 React is the kit name; preserve the established diagnostic.
		return fmt.Errorf("React kit preparation requires Go 1.26.11 or newer on PATH, found %s", strings.TrimSpace(string(raw)))
	}
	raw, err = p.command(ctx, "go", "env", "GOFLAGS")
	if err != nil {
		return err
	}
	p.flags, err = goenv.ManagedFlags(string(raw), "UI installation")
	if err != nil {
		return err
	}
	raw, err = p.command(ctx, "node", "--version")
	if err != nil {
		return err
	}
	node := strings.TrimSpace(string(raw))
	if !semver.IsValid(node) || semver.Compare(node, "v22.12.0") < 0 {
		//lint:ignore ST1005 React is the kit name; preserve the established diagnostic.
		return fmt.Errorf("React kit requires Node >=22.12.0, found %q", node)
	}
	raw, err = p.command(ctx, p.manager, "--version")
	if err != nil {
		return err
	}
	actual := strings.TrimSpace(string(raw))
	if !semver.IsValid("v" + actual) {
		return fmt.Errorf("cannot determine %s version: %q", p.manager, actual)
	}
	data, _, err := readSource(p.root, "package.json")
	if err != nil {
		return err
	}
	pkg, err := jsonObject(data, "package.json")
	if err != nil {
		return err
	}
	if declaration, ok := pkg["packageManager"].(string); ok {
		// Corepack may append an integrity value as semver build metadata;
		// semver comparison ignores it.
		if err := packagemanager.Compatible(declaration, p.manager, actual); err != nil {
			return err
		}
	}
	scripts, err := objectField(pkg, "scripts")
	if err != nil {
		return err
	}
	for _, name := range []string{"types", "glyphs", "typecheck", "build"} {
		if value, ok := scripts[name].(string); !ok || strings.TrimSpace(value) == "" {
			//lint:ignore ST1005 React is the kit name; preserve the established diagnostic.
			return fmt.Errorf("React installation requires the application's %s script for verification", name)
		}
	}
	return nil
}

func installedPackageRoot(root, name string) (string, error) {
	modules := filepath.Join(root, "node_modules")
	info, err := os.Lstat(modules)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("prepared node_modules must be a regular directory")
	}
	// Resolve ancestor aliases on both sides of the containment check.
	modules, err = canonicalArtifactPath(modules)
	if err != nil {
		return "", fmt.Errorf("resolve prepared node_modules: %w", err)
	}
	resolved, err := canonicalArtifactPath(filepath.Join(modules, filepath.FromSlash(name)))
	if err != nil {
		return "", fmt.Errorf("prepared dependency %s is unavailable: %w", name, err)
	}
	rel, err := filepath.Rel(modules, resolved)
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("prepared dependency %s resolves outside staged node_modules", name)
	}
	return resolved, nil
}
func verifyPeers(root string, manifest Manifest) error {
	for name, requirement := range manifest.PeerDependencies {
		packageRoot, err := installedPackageRoot(root, name)
		if err != nil {
			return err
		}
		raw, _, err := readSource(packageRoot, "package.json")
		if err != nil {
			return err
		}
		var pkg struct {
			Version string `json:"version"`
		}
		if err = json.Unmarshal(raw, &pkg); err != nil {
			return err
		}
		if err = checkUIRange(name, requirement, pkg.Version); err != nil {
			//lint:ignore ST1005 React is the kit name; preserve the established diagnostic.
			return fmt.Errorf("React peer %s requires %s, installed %s; update its application dependency range before retrying", name, requirement, pkg.Version)
		}
	}
	return nil
}
func (p *preparation) verifyGoRevision(ctx context.Context) (string, error) {
	raw, err := p.command(ctx, "go", "list", "-m", "-json", ReactModule+"@"+ReactCommit)
	if err != nil {
		return "", err
	}
	var resolved struct {
		Path, Version string
		Replace       any
		Origin        struct{ VCS, URL, Hash string }
	}
	if err = json.Unmarshal(raw, &resolved); err != nil {
		return "", fmt.Errorf("read resolved React Go identity: %w", err)
	}
	if resolved.Path != ReactModule || !semver.IsValid(resolved.Version) || resolved.Replace != nil || resolved.Origin.VCS != "git" || strings.TrimSuffix(resolved.Origin.URL, ".git") != strings.TrimSuffix(ReactRepository, ".git") || resolved.Origin.Hash != ReactCommit {
		//lint:ignore ST1005 Go is the language and toolchain name; preserve the established diagnostic.
		return "", fmt.Errorf("Go did not verify the same full React commit %s used by npm/pnpm", ReactCommit)
	}
	f, err := readModule(p.root)
	if err != nil {
		return "", err
	}
	if requiredVersion(f, ReactModule) != resolved.Version {
		return "", fmt.Errorf("go.mod selects a different React module version from the verified commit")
	}
	return resolved.Version, nil
}
func verifyInstalledIdentity(root, manager string, f *modfile.File, lock *Lock) error {
	if requiredVersion(f, ReactModule) != lock.Go.Version {
		return fmt.Errorf("go.mod differs from the React UI lock; restore its recorded immutable module version before reusing the kit")
	}
	if err := verifyNPMLock(root, manager, lock.NPM.Commit); err != nil {
		return err
	}
	data, _, err := readSource(root, "package.json")
	if err != nil {
		return err
	}
	pkg, err := jsonObject(data, "package.json")
	if err != nil {
		return err
	}
	deps, err := objectField(pkg, "dependencies")
	if err != nil {
		return err
	}
	recorded := Selection{"react", ReactPackage, ReactModule, ReactRepository, lock.NPM.Commit}
	if deps[ReactPackage] != recorded.npmReference() {
		return fmt.Errorf("package.json differs from the immutable React UI lock")
	}
	if err = verifyConfiguration(root, pkg, manager); err != nil {
		return err
	}
	packageRoot, err := installedPackageRoot(root, ReactPackage)
	if err != nil {
		return fmt.Errorf("restore dependencies using the recorded %s frozen install before reusing the kit: %w", manager, err)
	}
	raw, _, err := readSource(packageRoot, "dist/install.json")
	if err != nil {
		return err
	}
	client, _, err := readSource(packageRoot, "dist/renderers/generated/manifest.json")
	if err != nil {
		return err
	}
	manifest, err := decodeRecordedManifest(raw, client, lock.NPM.Commit)
	if err != nil {
		return err
	}
	return verifyPeers(root, manifest)
}

func verifyConfiguration(root string, pkg map[string]any, manager string) error {
	scripts, err := objectField(pkg, "scripts")
	if err != nil {
		return err
	}
	types, _ := scripts["types"].(string)
	if scripts["ui:generate"] != "node scripts/gorazana-ui-contracts.mjs" || !strings.HasSuffix(types, " && "+manager+" run ui:generate") {
		return fmt.Errorf("package.json is missing its managed React contract-generation scripts; preserve other scripts and restore ui:generate/types wiring")
	}
	raw, _, err := readSource(root, "tsconfig.json")
	if err != nil {
		return err
	}
	config, err := jsonObject(raw, "tsconfig.json")
	if err != nil {
		return err
	}
	compiler, err := objectField(config, "compilerOptions")
	if err != nil {
		return err
	}
	contains := func(value any, required string) bool {
		items, ok := value.([]any)
		if !ok {
			return false
		}
		for _, item := range items {
			if item == required {
				return true
			}
		}
		return false
	}
	if !contains(compiler["types"], "@gorazana/ui-react/vite-client") || !contains(config["include"], "ui/generated/**/*") {
		return fmt.Errorf("tsconfig.json is missing React kit types or generated-contract inclusion; restore the required UI entries while preserving application path mappings")
	}
	return nil
}

// A staging sibling changes the base of relative local replacements. Resolve
// them only for the preparation and restore their exact spelling before commit.
func relocateReplaces(stage, root string) (func() error, error) {
	f, err := readModule(stage)
	if err != nil {
		return nil, err
	}
	type replacement struct{ path, version, target string }
	var changed []replacement
	for _, r := range f.Replace {
		if r.New.Version == "" && !filepath.IsAbs(r.New.Path) {
			changed = append(changed, replacement{r.Old.Path, r.Old.Version, r.New.Path})
		}
	}
	for _, r := range changed {
		if err = f.AddReplace(r.path, r.version, filepath.ToSlash(filepath.Join(root, filepath.FromSlash(r.target))), ""); err != nil {
			return nil, err
		}
	}
	write := func(f *modfile.File) error {
		data, err := f.Format()
		if err != nil {
			return err
		}
		return writeSource(stage, "go.mod", data, 0644)
	}
	if len(changed) > 0 {
		if err = write(f); err != nil {
			return nil, err
		}
	}
	return func() error {
		if len(changed) == 0 {
			return nil
		}
		current, err := readModule(stage)
		if err != nil {
			return err
		}
		for _, r := range changed {
			if err = current.AddReplace(r.path, r.version, r.target, ""); err != nil {
				return err
			}
		}
		return write(current)
	}, nil
}

func publicationChanges(stage string, before map[string]string, managed map[string]bool, manager string) ([]string, error) {
	after, err := sourceTree(stage, nil)
	if err != nil {
		return nil, err
	}
	all := maps.Clone(before)
	maps.Copy(all, after)
	files := []string{}
	for _, name := range slices.Sorted(maps.Keys(all)) {
		if before[name] == after[name] {
			continue
		}
		allowed := managed[name] || name == LockName || name == "package.json" || name == "go.mod" || name == "go.sum" || name == "tsconfig.json" || name == "tygo.yaml" || name == "package-lock.json" && manager == "npm" || name == "pnpm-lock.yaml" && manager == "pnpm"
		// These are the normal Core types/routes/glyph generation products, not
		// arbitrary source rewrites performed by a host lifecycle script.
		allowed = allowed || strings.HasSuffix(name, ".generated.ts") || strings.HasPrefix(name, "core/resources/js/types/") || strings.HasPrefix(name, "core/resources/js/generated/") || name == "core/resources/styles/glyphs.generated.css" || strings.HasPrefix(name, "modules/") && strings.HasSuffix(name, "/resources/js/types/generated.ts") || name == "tools/loadtest/catalogue/modules.generated.go"
		if !allowed {
			return nil, fmt.Errorf("UI preparation changed unexpected application source %s; no changes were published", name)
		}
		files = append(files, name)
	}
	return files, nil
}

func checkUIRange(name, expression, version string) error {
	requirement, err := coremodule.ParseRange(expression)
	if err != nil {
		return err
	}
	selected, err := coremodule.ParseVersion(version)
	if err != nil {
		return err
	}
	if !requirement.Allows(selected) {
		return fmt.Errorf("%s requires %s; selected version is %s", name, expression, version)
	}
	return nil
}
