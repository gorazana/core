package catalogue

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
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
	core        *manifest.Manifest // Core source verified by SourceCheckOptions.
	NPMPackages []string           // Package names, including scopes, from package.json.
	// Available declarations are local catalogue evidence for provider hints.
	// They never join the selected manifests or satisfy a requirement.
	Available []manifest.Manifest
}

// CheckManifests delegates declaration and capability validation to the same
// engine as NewRegistry. Static tooling supplies no runtime provider selection;
// only core.capability.ambiguous is advice. Host ownership checks remain here.
func CheckManifests(manifests []manifest.Manifest, options ManifestCheckOptions) []Diagnostic {
	ordered := slices.Clone(manifests)
	if options.core != nil {
		ordered = append(ordered, *options.core)
	}
	slices.SortFunc(ordered, func(a, b manifest.Manifest) int { return strings.Compare(a.Key, b.Key) })
	diagnostics := manifestDiagnostics(module.CheckManifests(ordered, nil), options.Available)
	report := func(code, owner, message string) {
		diagnostics = append(diagnostics, Diagnostic{Code: "manifest." + code, Module: owner, Path: "module.json", Message: message})
	}
	counts := map[string]int{}
	for _, declaration := range ordered {
		counts[declaration.Key]++
	}

	type claim struct{ owner, field string }
	claims := map[string]map[string]claim{"table": {}, "environment name": {}}
	claimName := func(owner, kind, field, name string) {
		if previous, exists := claims[kind][name]; exists {
			report("collision", owner, fmt.Sprintf("%s %q in %s is claimed by both %s (%s) and %s (%s)", kind, name, field, previous.owner, previous.field, owner, field))
			return
		}
		claims[kind][name] = claim{owner: owner, field: field}
	}
	for _, declaration := range ordered {
		// The shared engine already reports duplicate identities. Such entries
		// cannot supply an unambiguous host ownership claim.
		if counts[declaration.Key] != 1 {
			continue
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
	sortDiagnostics(diagnostics)
	return slices.Compact(diagnostics)
}

// Joined engine errors keep their original codes and wrapped context. In
// particular, typed capability parameters supply hints without parsing text or
// running a second range or provider-selection algorithm.
func manifestDiagnostics(err error, available []manifest.Manifest) []Diagnostic {
	diagnostics := []Diagnostic{}
	var appendError func(error)
	appendError = func(problem error) {
		if problem == nil {
			return
		}
		if joined, ok := problem.(interface{ Unwrap() []error }); ok {
			for _, child := range joined.Unwrap() {
				appendError(child)
			}
			return
		}
		diagnostic := Diagnostic{Code: "manifest.check", Path: "module.json", Message: problem.Error()}
		var typed *errs.Error
		if errors.As(problem, &typed) {
			diagnostic.Code, diagnostic.Module = typed.Code, typed.Params["module"]
			switch typed.Code {
			case "core.capability.ambiguous":
				diagnostic.Message = fmt.Sprintf("capability %q is provided by %s; in config/core.go choose one module under core.capabilities: %s", typed.Params["capability"], typed.Params["modules"], typed.Params["config"])
			case "core.capability.missing", "core.capability.version":
				var candidates []string
				for _, candidate := range available {
					for _, provided := range candidate.Provides {
						if provided.Capability == typed.Params["capability"] {
							candidates = append(candidates, fmt.Sprintf("%s (%s, API %d.%d)", candidate.Key, candidate.Package, provided.Version.Major, provided.Version.Minor))
						}
					}
				}
				slices.Sort(candidates)
				if len(candidates) != 0 {
					diagnostic.Message += "; local catalogue providers: " + strings.Join(slices.Compact(candidates), ", ") + "; review compatibility and add the chosen package explicitly"
				}
			}
		}
		diagnostics = append(diagnostics, diagnostic)
	}
	appendError(err)
	return diagnostics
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
