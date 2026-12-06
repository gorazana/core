package appupgrade

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/apppackages"
	"github.com/gorazana/core/internal/packageownership"
	"github.com/gorazana/core/internal/upgradepkg"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

type plannedPackage struct {
	key, modulePath, name, goVersion string
	manifest                         manifest.Manifest
}

type packageUpgradePlan struct {
	installed    []plannedPackage
	replacements []apppackages.Package
	publications *apppackages.UpgradePublications
}

func packageBlocker(key, current, target string, cause error) error {
	return fmt.Errorf("%s %s cannot upgrade to Core %s: %w; remove the package or run gorazana upgrade-package in its repository and release a compatible version", key, current, target, cause)
}

func allowsCore(m manifest.Manifest, target module.Version) bool {
	constraint, err := module.ParseRange(m.Core)
	return err == nil && constraint.Allows(target)
}

// Plan the target graph without changing a module, the app's go.mod, or any
// managed publication. The old schema is read solely for its identity.
func planPackageUpgrade(ctx context.Context, root string, lock catalogue.Lock, core manifest.Manifest, s services, out io.Writer) (packageUpgradePlan, error) {
	var plan packageUpgradePlan
	version, err := module.ParseVersion(core.Version)
	if err != nil {
		return plan, err
	}
	state, err := packageownership.Read(root)
	if err != nil {
		return plan, err
	}
	manifests := []manifest.Manifest{core}
	var blockers []error
	var inventory *catalogue.Inventory
	for _, key := range slices.Sorted(maps.Keys(lock.Modules)) {
		item := lock.Modules[key]
		if item.Origin == "linked" {
			if inventory == nil {
				value, err := catalogue.ReadInventory(root)
				if err != nil {
					return plan, err
				}
				inventory = &value
			}
			declaration, err := linkedUpgradeManifest(*inventory, lock, key)
			if err != nil || !allowsCore(declaration, version) {
				if err == nil {
					err = fmt.Errorf("linked checkout requires %s", declaration.Core)
				}
				blockers = append(blockers, packageBlocker(key, item.Version, core.Version, fmt.Errorf("linked checkout must already have a compatible schema-2 manifest: %w", err)))
				continue
			}
			plan.installed = append(plan.installed, plannedPackage{key: key, modulePath: declaration.Package, manifest: declaration})
			manifests = append(manifests, declaration)
			continue
		}
		name := path.Join("modules", item.Group, key, "module.json")
		f, err := read(root, name)
		if err != nil {
			blockers = append(blockers, err)
			continue
		}
		record, owned := state.Packages[key]
		declaration, decodeErr := manifest.Decode(bytes.NewReader(f.data))
		var schema struct {
			Schema int `json:"schema"`
		}
		legacy := json.Unmarshal(f.data, &schema) == nil && schema.Schema == 1
		if decodeErr != nil && !legacy {
			blockers = append(blockers, fmt.Errorf("read %s: %w", name, decodeErr))
			continue
		}
		identity, oldVersion := declaration.Key, declaration.Version
		if legacy {
			if !owned {
				blockers = append(blockers, packageBlocker(key, item.Version, core.Version, fmt.Errorf("%s: %w; no verified package ownership", name, decodeErr)))
				continue
			}
			identity, oldVersion, err = upgradepkg.HistoricalIdentity(f.data, record.ModulePath)
			if err != nil {
				blockers = append(blockers, fmt.Errorf("read %s: %w", name, err))
				continue
			}
		}
		if identity != key || item.Version != "" && item.Version != oldVersion || legacy && item.Version == "" {
			blockers = append(blockers, fmt.Errorf("%s: installed identity %s %s does not match lock %s %s", name, identity, oldVersion, key, item.Version))
			continue
		}
		packagePath := declaration.Package
		if owned {
			if !legacy && declaration.Package != record.ModulePath {
				blockers = append(blockers, fmt.Errorf("%s: published module path differs from recorded source %s", name, record.ModulePath))
				continue
			}
			packagePath = record.ModulePath
			if err := apppackages.RequireInstalledIdentity(root, key, item, record); err != nil {
				blockers = append(blockers, err)
				continue
			}
		}
		if legacy || !allowsCore(declaration, version) {
			if !owned {
				blockers = append(blockers, packageBlocker(key, oldVersion, core.Version, fmt.Errorf("no verified package ownership for %s (requires %s)", packagePath, declaration.Core)))
				continue
			}
			candidate, err := choosePackageRelease(ctx, record, identity, oldVersion, version, s)
			if err != nil {
				blockers = append(blockers, packageBlocker(key, oldVersion, core.Version, err))
				continue
			}
			transition := ""
			if legacy {
				transition = " (schema 1 → 2)"
			}
			fmt.Fprintf(out, "  %s %s → %s%s\n", key, oldVersion, candidate.Manifest.Version, transition)
			declaration = candidate.Manifest
			plan.replacements = append(plan.replacements, candidate)
			record.Name = candidate.Name
			record.Version = candidate.Version
		}
		plan.installed = append(plan.installed, plannedPackage{key: key, modulePath: packagePath, name: record.Name, goVersion: record.Version, manifest: declaration})
		manifests = append(manifests, declaration)
	}
	if len(blockers) != 0 {
		return packageUpgradePlan{}, errors.Join(blockers...)
	}
	var selection map[string]string
	if s.selection != nil && len(lock.Modules) > 0 {
		selection, err = s.selection(ctx, root, lock.ModulePath)
		if err != nil {
			return packageUpgradePlan{}, err
		}
	}
	if err := module.CheckManifests(manifests, selection); err != nil {
		return packageUpgradePlan{}, err
	}
	plan.publications, err = apppackages.PrepareUpgradePublications(root, lock, plan.replacements)
	if err != nil {
		return packageUpgradePlan{}, err
	}
	return plan, nil
}

func choosePackageRelease(ctx context.Context, installed packageownership.Record, key, oldVersion string, target module.Version, s services) (apppackages.Package, error) {
	if s.versions == nil || s.packageRelease == nil {
		return apppackages.Package{}, fmt.Errorf("no compatible release lookup available")
	}
	versions, err := s.versions(ctx, installed.ModulePath)
	if err != nil {
		return apppackages.Package{}, err
	}
	major := semver.Major(installed.Version)
	if major == "" {
		return apppackages.Package{}, fmt.Errorf("invalid installed release %q", installed.Version)
	}
	slices.SortFunc(versions, func(a, b string) int { return semver.Compare(b, a) })
	for _, v := range versions {
		if semver.Canonical(v) != v || !semver.IsValid(v) || semver.Prerelease(v) != "" || semver.Major(v) != major {
			continue
		}
		if semver.Compare(v, installed.Version) < 0 {
			continue
		}
		rel, err := s.packageRelease(ctx, installed.ModulePath, v)
		if err != nil {
			return apppackages.Package{}, fmt.Errorf("cannot inspect published %s@%s: %w", installed.ModulePath, v, err)
		}
		pkg, err := apppackages.ReadPublishedPackage(rel.path, rel.version, rel.dir)
		if err != nil {
			continue
		}
		if pkg.Manifest.Key != key || !allowsCore(pkg.Manifest, target) || semver.Compare("v"+pkg.Manifest.Version, "v"+oldVersion) < 0 {
			continue
		}
		if rel.path != installed.ModulePath || rel.version != v || semver.Major("v"+pkg.Manifest.Version) != major {
			continue
		}
		return pkg, nil
	}
	return apppackages.Package{}, fmt.Errorf("no compatible schema-2 release of %s in %s", installed.ModulePath, major)
}

func (p packageUpgradePlan) goRequirements() []string {
	result := make([]string, 0, len(p.replacements))
	for _, pkg := range p.replacements {
		result = append(result, pkg.ModulePath+"@"+pkg.Version)
	}
	return result
}

// Module versions are independent from transport versions; exact chosen Go
// requirements must survive MVS rather than silently selecting other sources.
func (p packageUpgradePlan) verifyRequirements(root string) error {
	if len(p.installed) == 0 {
		return nil
	}
	raw, err := read(root, "go.mod")
	if err != nil {
		return err
	}
	for _, pkg := range p.installed {
		// Linked checkouts are verified by the inventory; an unowned local
		// descriptor has no independently recorded Go release.
		if pkg.goVersion == "" {
			continue
		}
		if err := verifyPackageRequirement(raw.data, pkg.modulePath, pkg.goVersion); err != nil {
			return err
		}
	}
	return nil
}

func verifyPackageRequirement(raw []byte, modulePath, version string) error {
	gm, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		return err
	}
	for _, r := range gm.Replace {
		if r.Old.Path == modulePath && (r.Old.Version == "" || r.Old.Version == version) {
			return fmt.Errorf("chosen %s is replaced", modulePath)
		}
	}
	for _, r := range gm.Require {
		if r.Mod.Path == modulePath && r.Mod.Version == version {
			return nil
		}
	}
	return fmt.Errorf("chosen Go requirement %s@%s was not retained", modulePath, version)
}
