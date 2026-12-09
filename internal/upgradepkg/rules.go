package upgradepkg

import (
	"embed"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"io/fs"
	"path"
	"sort"
	"strings"

	coremodule "github.com/gorazana/core/module"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

//go:embed rules
var ruleFiles embed.FS

type RuleSet struct {
	Release string `json:"release"`
	Rules   []Rule `json:"rules"`
}

type Rule struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Package     string `json:"package"`
	Symbol      string `json:"symbol"`
	Change      string `json:"change"`
	Replacement string `json:"replacement"`
	Guide       string `json:"guide"`
	Step        int    `json:"step"`
}

func Embedded() ([]RuleSet, error) { return Load(ruleFiles) }

// Load validates the same release envelope consumed by the architecture gate.
// Unknown transformations fail closed until this CLI implements their meaning.
func Load(files fs.FS) ([]RuleSet, error) {
	names, err := fs.Glob(files, "rules/*.json")
	if err != nil {
		return nil, err
	}
	var sets []RuleSet
	seen := map[string]bool{}
	for _, name := range names {
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		var set RuleSet
		if err := json.Unmarshal(raw, &set); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if !stableZeroVersion(set.Release) || !strings.HasSuffix(set.Release, ".0") || path.Base(name) != set.Release+".json" {
			return nil, fmt.Errorf("%s must name its canonical v0.MINOR.0 release", name)
		}
		for _, rule := range set.Rules {
			if err := rule.validate(); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if seen[rule.ID] {
				return nil, fmt.Errorf("%s: duplicate rule ID %q", name, rule.ID)
			}
			seen[rule.ID] = true
		}
		sets = append(sets, set)
	}
	sort.Slice(sets, func(i, j int) bool { return semver.Compare(sets[i].Release, sets[j].Release) < 0 })
	return sets, nil
}

func (r Rule) validate() error {
	for _, value := range []string{r.ID, r.Kind, r.Package, r.Symbol, r.Change, r.Replacement, r.Guide} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("incomplete upgrade rule %q", r.ID)
		}
	}
	if r.Step < 1 || r.Step > 24 {
		return fmt.Errorf("rule %q has invalid step", r.ID)
	}
	switch r.Kind {
	case "remove":
		if r.Symbol == "*" {
			if module.CheckImportPath(r.Package) != nil || strings.Contains(r.Package, "...") || r.Change != "package "+r.Package+": removed" {
				return fmt.Errorf("rule %q must describe removal of one exact import path", r.ID)
			}
		} else if strings.Contains(r.Symbol, "*") || strings.HasPrefix(r.Change, "package ") && strings.HasSuffix(r.Change, ": removed") {
			return fmt.Errorf("rule %q must use symbol * for a whole-package removal", r.ID)
		}
	case "call-rewrite":
		if r.Package != "github.com/gorazana/core/http" || r.Symbol != "CorrelationID" || r.Replacement != "scope.From(ctx).Correlation" {
			return fmt.Errorf("rule %q requires an unsupported call rewrite", r.ID)
		}
	case artisanRuleKind:
		if r.Package != artisanPackage || r.Symbol != "Commands" || r.Change != "./console.Artisan: added" || r.Replacement != "console.Artisan(registry)" {
			return fmt.Errorf("rule %q requires an unsupported Artisan rewrite", r.ID)
		}
	case "manual":
		if module.CheckImportPath(r.Package) != nil || strings.Contains(r.Package, "...") {
			return fmt.Errorf("rule %q must name one exact import path", r.ID)
		}
		parts := strings.Split(r.Symbol, ".")
		if len(parts) > 2 {
			return fmt.Errorf("rule %q must name an exported symbol or Type.Member", r.ID)
		}
		for _, part := range parts {
			if !token.IsIdentifier(part) || !ast.IsExported(part) {
				return fmt.Errorf("rule %q must name an exported symbol or Type.Member", r.ID)
			}
		}
		if strings.HasSuffix(strings.TrimSpace(r.Change), ": removed") {
			return fmt.Errorf("rule %q must use a removal rule for a removed API", r.ID)
		}
	case integrationRuleKind:
		if r.Package != integrationPackage || r.Symbol != integrationTypeBefore ||
			r.Change != "./module."+integrationTypeBefore+": removed" ||
			r.Replacement != integrationReplacement || r.Step != 5 {
			return fmt.Errorf("rule %q requires an unsupported interface rename", r.ID)
		}
	default:
		return fmt.Errorf("rule %q has unsupported kind %q; update the CLI", r.ID, r.Kind)
	}
	return nil
}

// artisanRuleKind rewrites the commands an application hands Goravel,
// WithCommands(func() []Command { return console.Commands.All(r) }), to
// console.Artisan(r), so every console.Commands command runs as System
// (ADR-23 R59.10). Other Commands.All reads (introspection) stay.
const (
	artisanRuleKind = "artisan-rewrite"
	artisanPackage  = "github.com/gorazana/core/console"
)

// These release-specific analysis shapes are historical migration data. They
// identify source bindings even when a retry already depends on the final API;
// they are never linked into a package being upgraded or exposed at runtime.
const (
	integrationRuleKind     = "interface-rename"
	integrationPackage      = "github.com/gorazana/core/module"
	integrationTypeBefore   = "OptionalProvider"
	integrationTypeAfter    = "Integration"
	integrationMethodBefore = "EnabledWithBindings"
	integrationMethodAfter  = "Integrates"
	integrationReplacement  = "Use module.Integration and Integrates() []string; declare every listed capability in the owning manifest requires with optional: true."
	providerPackage         = "github.com/goravel/framework/contracts/foundation"
)

func integrationAnalysisImports(pkg *types.Package, rules []Rule) {
	active := false
	for _, rule := range rules {
		active = active || rule.Kind == integrationRuleKind
	}
	if !active {
		return
	}
	add := func(name string, methods []*types.Func) {
		object := types.NewTypeName(token.NoPos, pkg, name, nil)
		types.NewNamed(object, types.NewInterfaceType(methods, nil).Complete(), nil)
		pkg.Scope().Insert(object)
	}
	switch pkg.Path() {
	case integrationPackage:
		for _, shape := range []struct{ name, method string }{
			{integrationTypeBefore, integrationMethodBefore},
			{integrationTypeAfter, integrationMethodAfter},
		} {
			result := types.NewTuple(types.NewVar(token.NoPos, pkg, "", types.NewSlice(types.Typ[types.String])))
			method := types.NewFunc(token.NoPos, pkg, shape.method, types.NewSignatureType(nil, nil, nil, nil, result, false))
			add(shape.name, []*types.Func{method})
		}
	case providerPackage:
		// The named Application identity suffices for exact method-signature
		// equality. This is not a complete model for assignability or bodies.
		add("Application", nil)
		app := pkg.Scope().Lookup("Application").Type()
		var methods []*types.Func
		for _, name := range []string{"Register", "Boot"} {
			param := types.NewTuple(types.NewVar(token.NoPos, pkg, "", app))
			methods = append(methods, types.NewFunc(token.NoPos, pkg, name, types.NewSignatureType(nil, nil, nil, param, nil, false)))
		}
		add("ServiceProvider", methods)
	}
}

func stableZeroVersion(version string) bool {
	return semver.IsValid(version) && semver.Canonical(version) == version && semver.Major(version) == "v0" && semver.Prerelease(version) == "" && semver.Build(version) == ""
}

// Select includes the current minor's rules so a previous failed build cannot
// skip unfinished changes just because go.mod already names the attempted release.
func Select(sets []RuleSet, current, target string) ([]RuleSet, error) {
	if !semver.IsValid(current) || semver.Major(current) != "v0" || !stableZeroVersion(target) || semver.Compare(target, current) < 0 {
		return nil, fmt.Errorf("--to must be a full, non-decreasing 0.x release such as v0.7.0")
	}
	// The current go.mod pin is not evidence that this CLI knows that release:
	// a failed attempt or a manual edit may already have advanced it.
	latest := "v" + coremodule.CoreVersion
	var selected []RuleSet
	for _, set := range sets {
		if semver.Compare(set.Release, latest) > 0 {
			latest = set.Release
		}
		if semver.Compare(set.Release, target) <= 0 && (semver.Compare(set.Release, current) > 0 || semver.MajorMinor(set.Release) == semver.MajorMinor(current)) {
			selected = append(selected, set)
		}
	}
	if semver.Compare(semver.MajorMinor(target), semver.MajorMinor(latest)) > 0 {
		return nil, fmt.Errorf("no upgrade rules cover %s; install a CLI that includes that release", target)
	}
	sort.Slice(selected, func(i, j int) bool { return semver.Compare(selected[i].Release, selected[j].Release) < 0 })
	return selected, nil
}

// Historical wire vocabulary belongs to release migration data, never to a
// runtime manifest decoder. Field names remain fixed to the published schema.
type historicalManifest struct {
	Schema       int                 `json:"schema"`
	Key          string              `json:"key"`
	Package      string              `json:"package,omitempty"`
	Area         string              `json:"area"`
	Version      string              `json:"version"`
	Title        string              `json:"title"`
	Summary      string              `json:"summary"`
	Group        string              `json:"defaultGroup"`
	Facades      map[string]string   `json:"facades,omitempty"`
	Core         string              `json:"core,omitempty"`
	Framework    string              `json:"starter"`
	Requires     historicalRelations `json:"requires"`
	Enhances     historicalRelations `json:"enhances,omitzero"`
	Conflicts    []string            `json:"conflicts"`
	Provides     historicalProvides  `json:"provides"`
	Runtime      []string            `json:"runtimeRequires"`
	Config       string              `json:"configRoot"`
	Env          []historicalEnv     `json:"env"`
	Settings     []string            `json:"settings"`
	Permissions  []string            `json:"permissions"`
	Tables       historicalScopes    `json:"tables"`
	Migrations   historicalScopes    `json:"migrations"`
	Seeders      historicalSeeders   `json:"seeders"`
	Routes       historicalRoutes    `json:"routes"`
	Launcher     []string            `json:"launcher"`
	Icons        []string            `json:"icons"`
	Catalogue    string              `json:"catalogue"`
	Registries   historicalEntries   `json:"registries"`
	Licences     []string            `json:"licences"`
	EarlierNames []string            `json:"legacyNames"`
	Vocabulary   string              `json:"vocabulary"`
	Data         historicalData      `json:"data"`
	Kind         string              `json:"kind,omitempty"`
	Automatic    []string            `json:"autoWith,omitempty"`
	UI           map[string][]string `json:"ui,omitzero"`
	Target       historicalTarget    `json:"target,omitzero"`
	Sync         historicalSync      `json:"sync,omitzero"`
}

type historicalRelations struct {
	Modules  []string `json:"modules"`
	Bindings []string `json:"bindings"`
}

type historicalProvides struct {
	Bindings []string `json:"bindings"`
	Ports    []string `json:"corePorts"`
}

type historicalEnv struct {
	Name     string          `json:"name"`
	Default  json.RawMessage `json:"default,omitempty"`
	Required bool            `json:"required"`
	Secret   bool            `json:"secret"`
}

type historicalScopes struct {
	Installation []string `json:"landlord"`
	Scoped       []string `json:"tenant"`
}

type historicalSeeders struct {
	Required []string `json:"required"`
	Demo     []string `json:"demo"`
}

type historicalRoutes struct {
	Web   []string `json:"web"`
	API   []string `json:"api"`
	Admin []string `json:"admin"`
}

type historicalEntries struct {
	Jobs      []string `json:"jobTypes"`
	Audit     []string `json:"auditTypes"`
	Features  []string `json:"features"`
	Tasks     []string `json:"scheduledTasks"`
	Sequences []string `json:"sequences"`
}

type historicalData struct {
	Retainable bool `json:"retainable"`
}

type historicalTarget struct {
	Files []historicalFile `json:"files"`
}

type historicalFile struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Template    bool   `json:"template,omitempty"`
	Executable  bool   `json:"executable,omitempty"`
}

type historicalSync struct {
	Entities []historicalEntity `json:"entities"`
}

type historicalEntity struct {
	Key      string `json:"key"`
	ID       string `json:"idField"`
	Revision string `json:"revisionField"`
	Policy   string `json:"conflictPolicy"`
}

var historicalReservedNames = map[string]bool{
	"core": true, "bootstrap": true, "config": true, "modules": true,
	"tests": true, "examples": true, "app": true, "auth": true,
	"database": true, "http": true, "session": true, "cache": true,
	"queue": true, "mail": true, "logging": true, "filesystems": true,
	"hashing": true, "cors": true, "inertia": true, "jwt": true,
	"grpc": true, "telemetry": true, "ai": true, "workspace": true,
	"security": true, "public": true, "tenant": true, "member": true,
	"ui": true, "target": true, "types": true, "vitejs": true,
	"testing_library": true, "inertiajs": true, "eslint": true,
}

var historicalDerivedFields = []string{
	"requires.modules", "enhances", "runtimeRequires", "provides.corePorts",
}
