package catalogue

import (
	"fmt"
	"slices"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/gorazana/core/authz"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/module"
)

// ManifestCheckOptions supplies facts external to module manifests without
// reading deployment values, booting an application or inspecting files.
type ManifestCheckOptions struct {
	StarterVersion  string
	EnvironmentKeys map[string]bool // True means an input name is present; values are never needed.
	NPMPackages     []string        // Package names, including their scopes, from package.json.
	CoreBindings    map[string]bool // Exact available bindings; no prefix grants availability.
}

// CheckManifests validates a complete installed or proposed module selection.
// It preserves caller-owned inputs and returns nonnil diagnostics sorted by
// module, path, code and message. Paths are "module.json"; the inventory layer
// can resolve actual placement by Module without assuming DefaultGroup.
//
// The manifest holds exact route patterns, not route names, methods, static
// roots or signed endpoints. Their live ownership and provider/manifest parity
// remain separate runtime checks. Optional partners never become prerequisites.
//
// Starter ranges support whitespace-separated AND comparisons using =, <, <=,
// > or >= immediately before a version; a bare version means equality. Versions
// follow x/mod/semver, with an optional v and shorthand such as 2026.12 meaning
// 2026.12.0. Prereleases use semver ordering. OR, wildcard, caret, tilde, comma
// and hyphen-range syntax is rejected rather than approximated.
func CheckManifests(manifests []Manifest, options ManifestCheckOptions) []Diagnostic {
	diagnostics := []Diagnostic{}
	report := func(code, owner, message string) {
		diagnostics = append(diagnostics, Diagnostic{Code: "manifest." + code, Module: owner, Path: "module.json", Message: message})
	}
	counts := map[string]int{}
	for _, manifest := range manifests {
		counts[manifest.Key]++
	}
	ordered := slices.Clone(manifests)
	slices.SortFunc(ordered, func(a, b Manifest) int { return strings.Compare(a.Key, b.Key) })
	installed := map[string]Manifest{}
	for _, manifest := range ordered {
		if count := counts[manifest.Key]; count > 1 {
			report("duplicate", manifest.Key, fmt.Sprintf("module key %q appears in %d manifests", manifest.Key, count))
			continue
		}
		if err := manifest.Validate(); err != nil {
			report("invalid", manifest.Key, err.Error())
			continue
		}
		installed[manifest.Key] = manifest
	}

	type claim struct{ owner, field string }
	claims := map[string]map[string]claim{"binding": {}, "table": {}}
	for name, available := range options.CoreBindings {
		if available {
			claims["binding"][name] = claim{owner: "core", field: "core bindings"}
		}
	}
	for _, name := range module.CoreLandlordTableNames() {
		claims["table"][name] = claim{owner: "core", field: "core landlord tables"}
	}
	for _, name := range module.CoreTenantTableNames() {
		claims["table"][name] = claim{owner: "core", field: "core tenant tables"}
	}
	claimName := func(owner, kind, field, name string) {
		if claims[kind] == nil {
			claims[kind] = map[string]claim{}
		}
		if previous, exists := claims[kind][name]; exists {
			report("collision", owner, fmt.Sprintf("%s %q in %s is claimed by both %s (%s) and %s (%s)", kind, name, field, previous.owner, previous.field, owner, field))
			return
		}
		claims[kind][name] = claim{owner: owner, field: field}
	}

	for _, manifest := range ordered {
		if _, valid := installed[manifest.Key]; !valid {
			continue
		}
		checkName := func(kind, field, name, separator string) {
			if kind == "setting" && strings.HasPrefix(name, "core.") {
				report("namespace", manifest.Key, fmt.Sprintf("setting %q is reserved to core; legacyNames cannot transfer the core settings namespace", name))
			} else if !(kind == "binding" && contracts.IsSecurityBinding(name)) && !manifestOwnsName(manifest, name, separator) {
				report("namespace", manifest.Key, fmt.Sprintf("%s %q in %s must use module %q's namespace or an exact legacy exception", kind, name, field, manifest.Key))
			}
			claimName(manifest.Key, kind, field, name)
		}
		for _, field := range []struct {
			kind, name, separator string
			values                []string
		}{
			{"binding", "provides.bindings", ".", manifest.Provides.Bindings},
			{"setting", "settings", ".", manifest.Settings},
			{"catalogue", "catalogue", "", []string{manifest.Catalogue}},
			{"table", "tables.landlord", "_", manifest.Tables.Landlord},
			{"table", "tables.tenant", "_", manifest.Tables.Tenant},
			{"job type", "registries.jobTypes", ".", manifest.Registries.JobTypes},
			{"audit type", "registries.auditTypes", ".", manifest.Registries.AuditTypes},
			{"feature", "registries.features", ".", manifest.Registries.Features},
			{"scheduled task", "registries.scheduledTasks", ".", manifest.Registries.ScheduledTasks},
			{"sequence", "registries.sequences", ".", manifest.Registries.Sequences},
		} {
			for _, name := range field.values {
				checkName(field.kind, field.name, name, field.separator)
			}
		}
		for _, name := range manifest.Launcher {
			if name != manifest.Key && !manifestOwnsName(manifest, name, "-") {
				report("namespace", manifest.Key, fmt.Sprintf("launcher %q must equal %q or use its hyphen namespace, unless exactly listed in legacyNames", name, manifest.Key))
			}
			claimName(manifest.Key, "launcher", "launcher", name)
		}
		for _, name := range manifest.Permissions {
			if !authz.ValidPermissionName(name, manifest.Key) {
				report("permission", manifest.Key, fmt.Sprintf("permission %q must have three valid segments owned by %q; legacyNames cannot change permission ownership", name, manifest.Key))
			}
			claimName(manifest.Key, "permission", "permissions", name)
		}
		for _, field := range []namedList{{"routes.web", manifest.Routes.Web}, {"routes.api", manifest.Routes.API}, {"routes.admin", manifest.Routes.Admin}} {
			for _, route := range field.values {
				if err := module.ValidateOwnedRoutePath(manifest.Key, route, manifest.LegacyNames); err != nil {
					report("namespace", manifest.Key, field.name+": "+err.Error())
				}
				claimName(manifest.Key, "route", field.name, route)
			}
		}
		for _, variable := range manifest.Env {
			if !manifestOwnsEnvironment(manifest, variable.Name) {
				report("namespace", manifest.Key, fmt.Sprintf("environment name %q must use %s_ and avoid reserved prefixes, unless listed in an exact legacy name or environment family", variable.Name, strings.ToUpper(manifest.Key)))
			}
			claimName(manifest.Key, "environment name", "env", variable.Name)
			if variable.Required && len(variable.Default) == 0 && !options.EnvironmentKeys[variable.Name] {
				report("required_env", manifest.Key, fmt.Sprintf("required environment name %q has neither a supplied input nor a declared default", variable.Name))
			}
		}
		for _, name := range options.NPMPackages {
			alias := "@" + manifest.Key
			if name == alias || strings.HasPrefix(name, alias+"/") {
				report("npm_scope", manifest.Key, fmt.Sprintf("frontend alias %s shadows npm scope used by %q", alias, name))
			}
		}
		if err := checkStarterRange(options.StarterVersion, manifest.Starter); err != nil {
			report("starter", manifest.Key, err.Error())
		}
	}

	bindings := map[string]string{}
	for name, claim := range claims["binding"] {
		bindings[name] = claim.owner
	}
	for _, manifest := range ordered {
		if _, valid := installed[manifest.Key]; !valid {
			continue
		}
		checkManifestDependencies(manifest, installed, bindings, report)
	}
	checkManifestCycles(installed, report)
	sortDiagnostics(diagnostics)
	return slices.Compact(diagnostics)
}

func manifestOwnsName(manifest Manifest, name, separator string) bool {
	if slices.Contains(manifest.LegacyNames, name) {
		return true
	}
	if separator == "" {
		return name == manifest.Key
	}
	return strings.HasPrefix(name, manifest.Key+separator)
}

func manifestOwnsEnvironment(manifest Manifest, name string) bool {
	for _, legacy := range manifest.LegacyNames {
		if legacy == name {
			return true
		}
		// Only a single '*' in an uppercase environment family is a pattern.
		// It stands for at least one character, never another registration kind.
		prefix, suffix, wildcard := strings.Cut(legacy, "*")
		if wildcard && strings.HasSuffix(prefix, "_") && !strings.Contains(suffix, "*") && envNamePattern.MatchString(prefix+"X"+suffix) &&
			len(name) > len(prefix)+len(suffix) && strings.HasPrefix(name, prefix) && strings.HasSuffix(name, suffix) {
			return true
		}
	}
	for _, prefix := range []string{"APP_", "DB_", "TENANT_", "SESSION_", "HTTP_", "MAIL_", "REDIS_", "CACHE_", "QUEUE_", "LOG_", "AUTH_", "VITE_", "STARTER_"} {
		if strings.HasPrefix(name, prefix) {
			return false
		}
	}
	return strings.HasPrefix(name, strings.ToUpper(manifest.Key)+"_")
}

func checkManifestDependencies(manifest Manifest, installed map[string]Manifest, bindings map[string]string, report func(string, string, string)) {
	for _, name := range manifest.Requires.Bindings {
		if _, available := bindings[name]; !available {
			report("dependency", manifest.Key, fmt.Sprintf("requires.bindings names unavailable binding %q", name))
		}
	}
	for _, name := range manifest.RuntimeRequires {
		if !slices.Contains(manifest.Requires.Bindings, name) {
			report("runtime", manifest.Key, fmt.Sprintf("runtimeRequires binding %q must also appear in requires.bindings", name))
		}
	}
	// Reuse the dependency projection used by the exporter and Licensing.
	// Own and core bindings remain binding requirements, not module edges.
	projected := module.DescribeModuleBindings(module.ModuleSnapshot{
		Key: manifest.Key,
		Metadata: module.CatalogueMetadata{
			RuntimeRequires: manifest.RuntimeRequires,
		},
		Providers: []module.ProviderSnapshot{{Bindings: manifest.Provides.Bindings, Dependencies: manifest.Requires.Bindings}},
	}, portableBindingOwners(bindings))
	for _, key := range manifest.Requires.Modules {
		if _, available := installed[key]; !available {
			report("dependency", manifest.Key, fmt.Sprintf("requires.modules names %q, which is not installed or in the proposed selection", key))
		} else if !slices.Contains(projected.Requires, key) {
			report("dependency", manifest.Key, fmt.Sprintf("requires.modules names %q without a required binding supplied by another module with that key", key))
		}
	}
	for _, key := range projected.Requires {
		if !slices.Contains(manifest.Requires.Modules, key) {
			report("dependency", manifest.Key, fmt.Sprintf("required bindings are supplied by %q, which is missing from requires.modules", key))
		}
	}
	for _, key := range manifest.Conflicts {
		if _, available := installed[key]; available {
			report("conflict", manifest.Key, fmt.Sprintf("module %q conflicts with selected module %q", manifest.Key, key))
		}
	}
}

func checkManifestCycles(installed map[string]Manifest, report func(string, string, string)) {
	owners := map[string]string{}
	for key, manifest := range installed {
		for _, name := range manifest.Provides.Bindings {
			owners[name] = key
		}
	}
	keys := make([]string, 0, len(installed))
	for key := range installed {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	state := map[string]uint8{}
	var stack []string
	var visit func(string)
	visit = func(key string) {
		state[key] = 1
		stack = append(stack, key)
		dependencies := slices.Clone(installed[key].Requires.Modules)
		for _, name := range installed[key].Requires.Bindings {
			if owner := owners[name]; owner != "" && owner != key {
				dependencies = append(dependencies, owner)
			}
		}
		slices.Sort(dependencies)
		dependencies = slices.Compact(dependencies)
		for _, dependency := range dependencies {
			if _, available := installed[dependency]; !available {
				continue
			}
			switch state[dependency] {
			case 0:
				visit(dependency)
			case 1:
				start := slices.Index(stack, dependency)
				cycle := append(slices.Clone(stack[start:]), dependency)
				report("cycle", dependency, "requires cycle: "+strings.Join(cycle, " -> "))
			}
		}
		stack = stack[:len(stack)-1]
		state[key] = 2
	}
	for _, key := range keys {
		if state[key] == 0 {
			visit(key)
		}
	}
}

func checkStarterRange(version, constraint string) error {
	product := starterSemanticVersion(version)
	if product == "" {
		return fmt.Errorf("starter range %q cannot be checked against invalid product version %q", constraint, version)
	}
	tokens := strings.Fields(constraint)
	if len(tokens) == 0 {
		return fmt.Errorf("starter range %q needs at least one version comparison", constraint)
	}
	compatible := true
	for _, token := range tokens {
		operator, version := "=", token
		for _, prefix := range []string{"<=", ">=", "=", "<", ">"} {
			if strings.HasPrefix(token, prefix) {
				operator, version = prefix, strings.TrimPrefix(token, prefix)
				break
			}
		}
		required := starterSemanticVersion(version)
		if required == "" {
			return fmt.Errorf("unsupported starter range %q: %q must be an optional comparison operator immediately followed by a semantic version", constraint, token)
		}
		comparison := semver.Compare(product, required)
		matches := false
		switch operator {
		case "=":
			matches = comparison == 0
		case "<":
			matches = comparison < 0
		case "<=":
			matches = comparison <= 0
		case ">":
			matches = comparison > 0
		case ">=":
			matches = comparison >= 0
		}
		compatible = compatible && matches
	}
	if !compatible {
		return fmt.Errorf("starter range %q does not include product version %q", constraint, version)
	}
	return nil
}

func starterSemanticVersion(version string) string {
	if !strings.HasPrefix(version, "v") {
		version = "v" + version
	}
	if !semver.IsValid(version) {
		return ""
	}
	return semver.Canonical(version)
}
