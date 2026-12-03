package catalogue

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/gorazana/core/module/manifest"
)

// Diagnostic describes a problem without exposing deployment values or source
// file contents. Path is relative to the inspected repository.
type Diagnostic struct {
	Code    string `json:"code"`
	Module  string `json:"module,omitempty"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
}

// ManifestCheckOptions supplies source facts without reading configuration or
// executing providers. Include the selected Core descriptor among the manifests;
// no framework prefix or binding-name table supplies a capability version.
type ManifestCheckOptions struct {
	NPMPackages []string // Package names, including scopes, from package.json.
}

// CheckManifests checks strict declarations, ownership and declared capability
// availability. It preserves caller-owned inputs and sorts all diagnostics.
// Package identity and Core compatibility additionally need the selected Go
// source and version; callers check those independently.
//
// Provider selection, omission, integration fixpoints and dependency ordering
// belong to Registry.Providers. Duplicate declarations are reported with each
// config choice; this function never chooses one. Capability range evaluation
// remains an explicit diagnostic until tooling can use the registry's exact
// predicate through an approved shared package.
func CheckManifests(manifests []manifest.Manifest, options ManifestCheckOptions) []Diagnostic {
	diagnostics := []Diagnostic{}
	report := func(code, owner, message string) {
		diagnostics = append(diagnostics, Diagnostic{Code: "manifest." + code, Module: owner, Path: "module.json", Message: message})
	}
	counts := map[string]int{}
	for _, declaration := range manifests {
		counts[declaration.Key]++
	}
	ordered := slices.Clone(manifests)
	slices.SortFunc(ordered, func(a, b manifest.Manifest) int { return strings.Compare(a.Key, b.Key) })
	valid := make([]manifest.Manifest, 0, len(ordered))
	for _, declaration := range ordered {
		if count := counts[declaration.Key]; count > 1 {
			report("duplicate", declaration.Key, fmt.Sprintf("module key %q appears in %d manifests", declaration.Key, count))
			continue
		}
		if err := manifest.Validate(declaration); err != nil {
			report("invalid", declaration.Key, err.Error())
			continue
		}
		valid = append(valid, declaration)
	}

	type provider struct {
		owner   string
		version manifest.APIVersion
	}
	providers := map[string][]provider{}
	type claim struct{ owner, field string }
	claims := map[string]map[string]claim{"table": {}, "environment name": {}}
	claimName := func(owner, kind, field, name string) {
		if previous, exists := claims[kind][name]; exists {
			report("collision", owner, fmt.Sprintf("%s %q in %s is claimed by both %s (%s) and %s (%s)", kind, name, field, previous.owner, previous.field, owner, field))
			return
		}
		claims[kind][name] = claim{owner: owner, field: field}
	}
	for _, declaration := range valid {
		for _, capability := range declaration.Provides {
			providers[capability.Capability] = append(providers[capability.Capability], provider{declaration.Key, capability.Version})
		}
		for _, field := range []struct {
			name   string
			values []string
		}{{"storage.installation", declaration.Storage.Installation}, {"storage.scoped", declaration.Storage.Scoped}} {
			for _, name := range field.values {
				// Core's installation descriptor carries its reviewed shared tables.
				// Package registrations retain P-3's module-key namespace.
				if declaration.Key != "core" && !strings.HasPrefix(name, declaration.Key+"_") {
					report("namespace", declaration.Key, fmt.Sprintf("table %q in %s must use module %q's namespace", name, field.name, declaration.Key))
				}
				claimName(declaration.Key, "table", field.name, name)
			}
		}
		for _, variable := range declaration.Env {
			claimName(declaration.Key, "environment name", "env", variable.Name)
		}
		for _, name := range options.NPMPackages {
			alias := "@" + declaration.Key
			if name == alias || strings.HasPrefix(name, alias+"/") {
				report("npm_scope", declaration.Key, fmt.Sprintf("frontend alias %s shadows npm scope used by %q", alias, name))
			}
		}
	}
	for capability, candidates := range providers {
		if len(candidates) < 2 {
			continue
		}
		owners, choices := []string{}, []string{}
		for _, candidate := range candidates {
			owners = append(owners, candidate.owner)
			choices = append(choices, fmt.Sprintf("%q: %q,", capability, candidate.owner))
		}
		report("ambiguous", "", fmt.Sprintf("capability %q is provided by %s; in config/core.go choose one entry under core.capabilities: %s; boot Registry.Providers applies the application's selection", capability, strings.Join(owners, ", "), strings.Join(choices, " or ")))
	}
	for _, declaration := range valid {
		for index, requirement := range declaration.Requires {
			candidates := providers[requirement.Capability]
			if len(candidates) == 0 {
				if !requirement.Optional {
					report("dependency", declaration.Key, fmt.Sprintf("requires[%d] names unavailable capability %q", index, requirement.Capability))
				}
				continue
			}
			versions := []string{}
			for _, candidate := range candidates {
				versions = append(versions, fmt.Sprintf("%s %d.%d", candidate.owner, candidate.version.Major, candidate.version.Minor))
			}
			report("range_unchecked", declaration.Key, fmt.Sprintf("requires[%d] capability %q range %q has declared providers %s; range evaluation is pending access to the module registry's authoritative API-version predicate", index, requirement.Capability, requirement.Range, strings.Join(versions, ", ")))
		}
		for index, conflict := range declaration.Conflicts {
			if candidates := providers[conflict.Capability]; len(candidates) != 0 {
				owners := []string{}
				for _, candidate := range candidates {
					owners = append(owners, candidate.owner)
				}
				report("conflict", declaration.Key, fmt.Sprintf("conflicts[%d] names capability %q declared by %s", index, conflict.Capability, strings.Join(owners, ", ")))
			}
		}
	}
	sortDiagnostics(diagnostics)
	return slices.Compact(diagnostics)
}

func compareInventoryDiagnostics(a, b Diagnostic) int {
	for _, pair := range [][2]string{{a.Module, b.Module}, {a.Path, b.Path}, {a.Code, b.Code}, {a.Message, b.Message}} {
		if order := cmp.Compare(pair[0], pair[1]); order != 0 {
			return order
		}
	}
	return 0
}

func sortDiagnostics(problems []Diagnostic) {
	slices.SortStableFunc(problems, compareInventoryDiagnostics)
}
