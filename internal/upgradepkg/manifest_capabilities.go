package upgradepkg

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/gorazana/core/module/manifest"
)

type capabilityTable struct {
	Schema       int                `json:"schema"`
	Release      string             `json:"release"`
	Capabilities []capabilityRecord `json:"capabilities"`
}

type capabilityRecord struct {
	Name     string   `json:"name"`
	Version  string   `json:"version,omitempty"`
	Previous []string `json:"previous_names,omitempty"`
	Removed  bool     `json:"removed,omitempty"`
	Guide    string   `json:"guide,omitempty"`
}

type capabilityAuthority struct {
	core      map[string]capabilityRecord
	providers map[string]manifest.Capability
}

var capabilityName = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
var capabilityVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var capabilityAnchor = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func loadCapabilityAuthority(opts ManifestOptions) (capabilityAuthority, error) {
	authority := capabilityAuthority{core: map[string]capabilityRecord{}, providers: map[string]manifest.Capability{}}
	if len(opts.CoreTable.Data) != 0 {
		if err := authority.readCoreTable(opts.CoreTable, opts.Release); err != nil {
			return authority, err
		}
	}
	packages := map[string]bool{}
	for _, provider := range opts.Providers {
		if packages[provider.Package] {
			return authority, fmt.Errorf("installed provider repeats package %q", provider.Package)
		}
		packages[provider.Package] = true
		m, err := decodeCurrentManifest(provider.Source.Data, provider.Package)
		if err != nil {
			return authority, fmt.Errorf("provider %s: %w", provider.Source.File, err)
		}
		for _, capability := range m.Provides {
			if _, exists := authority.providers[capability.Capability]; exists {
				return authority, fmt.Errorf("installed providers have ambiguous capability %q", capability.Capability)
			}
			authority.providers[capability.Capability] = capability
		}
	}
	return authority, nil
}

func (authority capabilityAuthority) readCoreTable(source Source, release string) error {
	root, err := parseManifestJSON(source.Data)
	if err != nil {
		return fmt.Errorf("capability table %s: %w", source.File, err)
	}
	if err := validateHistoricalShape(root, reflect.TypeFor[capabilityTable](), "capability table"); err != nil {
		return err
	}
	var table capabilityTable
	if err := json.Unmarshal(source.Data, &table); err != nil {
		return err
	}
	if table.Schema != 1 || table.Release != release {
		return fmt.Errorf("capability table must use schema 1 and release %s", release)
	}
	for index, entry := range table.Capabilities {
		if !capabilityName.MatchString(entry.Name) {
			return fmt.Errorf("capability table has invalid name %q", entry.Name)
		}
		wire := root.at("capabilities").items[index]
		if entry.Removed {
			file, anchor, found := strings.Cut(entry.Guide, "#")
			if wire.at("version") != nil || !found || !historicalRelativePath(file) || !strings.HasPrefix(file, "docs/") || !capabilityAnchor.MatchString(anchor) {
				return fmt.Errorf("removed capability %q requires a local guide anchor and no version", entry.Name)
			}
		} else if !capabilityVersion.MatchString(entry.Version) {
			return fmt.Errorf("capability %q requires an explicit major.minor interface version", entry.Name)
		}
		for _, name := range append([]string{entry.Name}, entry.Previous...) {
			if !capabilityName.MatchString(name) {
				return fmt.Errorf("capability table has invalid previous name %q", name)
			}
			if _, exists := authority.core[name]; exists {
				return fmt.Errorf("capability table repeats name or previous name %q", name)
			}
			authority.core[name] = entry
		}
	}
	return nil
}

func reservedCapability(name string) bool {
	owner, _, found := strings.Cut(name, ".")
	if !found {
		return false
	}
	switch owner {
	case "core", "security", "tenancy", "units", "settings", "entitlement", "audit", "notify", "search", "files", "target", "ui", "goravel":
		return true
	}
	return false
}

func (authority capabilityAuthority) resolve(name string) (manifest.Requirement, bool, string) {
	entry, known := authority.core[name]
	if reservedCapability(name) {
		if known && !entry.Removed {
			return capabilityRequirement(entry.Name, entry.Version), true, ""
		}
		if known {
			return manifest.Requirement{}, false, entry.Guide
		}
		return manifest.Requirement{}, false, ""
	}
	if provider, ok := authority.providers[name]; ok {
		return manifest.Requirement{Capability: provider.Capability, Range: fmt.Sprintf("^%d", provider.Version.Major)}, true, ""
	}
	// An installed owner can establish a supported replacement for an old
	// non-reserved contract. Otherwise the exact historical removal supplies
	// a manual guide, never an invented replacement binding.
	if known && entry.Removed {
		return manifest.Requirement{}, false, entry.Guide
	}
	return manifest.Requirement{}, false, ""
}

func capabilityRequirement(name, version string) manifest.Requirement {
	major, _, _ := strings.Cut(version, ".")
	return manifest.Requirement{Capability: name, Range: "^" + major}
}

func convertManifestCapabilities(source Source, root *jsonValue, old historicalManifest, opts ManifestOptions, authority capabilityAuthority) ([]manifest.Capability, []manifest.Requirement, []Diagnostic) {
	var provided []manifest.Capability
	var required []manifest.Requirement
	var diagnostics []Diagnostic
	canonical := map[string]manifest.Requirement{}
	addRequirement := func(node *jsonValue, requirement manifest.Requirement) {
		if previous, exists := canonical[requirement.Capability]; exists {
			if previous.Range != requirement.Range {
				diagnostics = append(diagnostics, manifestDiagnostic(source, opts.Release, node, "manifest-conflicting-capability",
					fmt.Sprintf("capability %q resolves to conflicting requirements %q and %q; reconcile the Core capability table and installed provider manifests before upgrading", requirement.Capability, previous.Range, requirement.Range),
					"docs/guide/upgrade-v0.8.0.md#capabilities"))
			}
			return
		}
		canonical[requirement.Capability] = requirement
		required = append(required, requirement)
	}
	own := map[string]bool{}
	for _, binding := range old.Provides.Bindings {
		if strings.HasPrefix(binding, old.Key+".") {
			own[binding] = true
		}
	}
	for _, list := range []struct {
		node     *jsonValue
		provided bool
	}{
		{root.at("provides", "bindings"), true},
		{root.at("requires", "bindings"), false},
	} {
		for _, node := range list.node.items {
			name := node.value.(string)
			if list.provided && own[name] {
				provided = append(provided, manifest.Capability{Capability: name, Version: manifest.APIVersion{Major: 1}})
				continue
			}
			if own[name] {
				addRequirement(node, capabilityRequirement(name, "1.0"))
				continue
			}
			requirement, resolved, guide := authority.resolve(name)
			if resolved {
				addRequirement(node, requirement)
				continue
			}
			id, message := "manifest-unresolved-capability", fmt.Sprintf("capability %q has no authoritative interface version; install a schema-2 provider or update the package manually", name)
			if guide != "" {
				id, message = "manifest-removed-capability", fmt.Sprintf("capability %q was removed; follow its manual migration guide", name)
			} else {
				guide = "docs/guide/upgrade-v0.8.0.md#capabilities"
			}
			diagnostics = append(diagnostics, manifestDiagnostic(source, opts.Release, node, id, message, guide))
		}
	}
	slices.SortFunc(provided, func(a, b manifest.Capability) int { return strings.Compare(a.Capability, b.Capability) })
	slices.SortFunc(required, func(a, b manifest.Requirement) int { return strings.Compare(a.Capability, b.Capability) })
	return provided, required, diagnostics
}

func manifestDiagnostic(source Source, release string, node *jsonValue, id, message, guide string) Diagnostic {
	start := 0
	if node != nil {
		start = node.start
	}
	before := source.Data[:start]
	return Diagnostic{
		Release: release, RuleID: release + "-" + id, File: source.File,
		Line: bytes.Count(before, []byte("\n")) + 1, Column: start - bytes.LastIndexByte(before, '\n'),
		Message: message, Guide: guide,
	}
}
