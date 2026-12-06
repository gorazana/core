package upgradepkg

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"io/fs"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/gorazana/core/module"
	gomodule "golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

var historicalName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
var historicalVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:[-+]|$)`)
var historicalEnvironment = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
var historicalVocabulary = regexp.MustCompile(`^(neutral|industry:[a-z][a-z0-9_-]*)$`)
var historicalKit = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
var historicalPage = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*(/[A-Za-z][A-Za-z0-9_-]*)*$`)
var historicalEntityKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
var historicalField = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func decodeHistorical(raw []byte, root *jsonValue, packagePath string) (historicalManifest, error) {
	var m historicalManifest
	if err := validateHistoricalShape(root, reflect.TypeFor[historicalManifest](), "manifest"); err != nil {
		return m, err
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("decode historical manifest: %w", err)
	}
	if m.Schema != 1 {
		return m, fmt.Errorf("historical manifest schema must be 1")
	}
	if m.Package != "" && m.Package != packagePath {
		return m, fmt.Errorf("manifest.package %q does not match selected Go module %q", m.Package, packagePath)
	}
	if err := validatePackageIdentity(packagePath); err != nil {
		return m, err
	}
	if err := historicalModuleName(m.Key, true); err != nil {
		return m, fmt.Errorf("manifest.key: %w", err)
	}
	if err := historicalModuleName(m.Group, false); err != nil {
		return m, fmt.Errorf("manifest.defaultGroup: %w", err)
	}
	if m.Group == m.Key {
		return m, fmt.Errorf("manifest.defaultGroup must differ from key %q", m.Key)
	}
	if m.Config != m.Key {
		return m, fmt.Errorf("manifest.configRoot must equal key %q", m.Key)
	}
	if !historicalVersion.MatchString(m.Version) || !semver.IsValid("v"+m.Version) {
		return m, fmt.Errorf("manifest.version must be a semantic version with major, minor and patch numbers")
	}
	// Schema 1 allowed an absent core range. Any declared historical range
	// follows the same grammar as current manifests.
	if m.Core != "" {
		if _, err := module.ParseRange(m.Core); err != nil {
			return m, fmt.Errorf("manifest.core: %w", err)
		}
	}
	for name, binding := range m.Facades {
		if !token.IsIdentifier(name) || !ast.IsExported(name) || !slices.Contains(m.Provides.Bindings, binding) {
			return m, fmt.Errorf("manifest.facades.%s must name an exported accessor and a provided binding", name)
		}
	}
	if !historicalVocabulary.MatchString(m.Vocabulary) {
		return m, fmt.Errorf("manifest.vocabulary must be neutral or industry:<name>")
	}
	if m.Kind != "" && m.Kind != "glue" && m.Kind != "target" {
		return m, fmt.Errorf("manifest.kind must be glue or target when present")
	}
	if m.Kind == "glue" && len(m.Automatic) < 2 || m.Kind != "glue" && len(m.Automatic) != 0 {
		return m, fmt.Errorf("manifest.autoWith requires kind glue and at least two modules")
	}
	for _, names := range [][]string{m.Requires.Modules, m.Enhances.Modules, m.Conflicts, m.Automatic} {
		for _, name := range names {
			if err := historicalModuleName(name, true); err != nil {
				return m, fmt.Errorf("manifest module dependency: %w", err)
			}
		}
	}
	seen := map[string]bool{}
	for _, item := range m.Env {
		if !historicalEnvironment.MatchString(item.Name) || seen[item.Name] {
			return m, fmt.Errorf("manifest.env has invalid or repeated name %q", item.Name)
		}
		seen[item.Name] = true
	}
	for _, name := range m.Licences {
		if !historicalRelativePath(name) {
			return m, fmt.Errorf("manifest.licences path %q must be a relative file path", name)
		}
	}
	for kit, pages := range m.UI {
		if !historicalKit.MatchString(kit) {
			return m, fmt.Errorf("manifest.ui kit %q is invalid", kit)
		}
		for _, page := range pages {
			if !historicalPage.MatchString(page) {
				return m, fmt.Errorf("manifest.ui page %q is invalid", page)
			}
		}
	}
	if err := validateHistoricalTarget(m.Kind, m.Target); err != nil {
		return m, err
	}
	return m, validateHistoricalSync(m.Sync)
}

func validatePackageIdentity(packagePath string) error {
	if err := gomodule.CheckImportPath(packagePath); err != nil {
		return fmt.Errorf("selected Go module identity is invalid: %w", err)
	}
	return nil
}

func historicalModuleName(name string, key bool) error {
	if !historicalName.MatchString(name) || historicalReservedNames[name] || token.Lookup(name).IsKeyword() || key && name == "platform" {
		return fmt.Errorf("module name %q is invalid or reserved", name)
	}
	return nil
}

func historicalRelativePath(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, `\:`) && strings.IndexFunc(name, unicode.IsControl) < 0
}

func validateHistoricalTarget(kind string, target historicalTarget) error {
	if target.Files != nil && kind != "target" {
		return fmt.Errorf("manifest.target requires kind target")
	}
	if len(target.Files) > 512 {
		return fmt.Errorf("manifest.target has too many files")
	}
	seen := map[string]bool{}
	for _, file := range target.Files {
		if !historicalRelativePath(file.Source) || !historicalTargetDestination(file.Destination) {
			return fmt.Errorf("manifest.target requires safe relative source and additive destination paths")
		}
		name := strings.ToLower(file.Destination)
		for previous := range seen {
			if previous == name || strings.HasPrefix(previous, name+"/") || strings.HasPrefix(name, previous+"/") {
				return fmt.Errorf("manifest.target has overlapping destinations %q and %q", previous, file.Destination)
			}
		}
		seen[name] = true
	}
	return nil
}

func historicalTargetDestination(name string) bool {
	if !historicalRelativePath(name) {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	first, _, nested := strings.Cut(name, "/")
	if nested {
		switch first {
		case "cmd", "config", "internal", "build", "docs":
			return true
		}
		return false
	}
	return name == "NATIVE.md" || name == "wails.json" || strings.HasPrefix(name, "Taskfile.") && strings.HasSuffix(name, ".yml")
}

func validateHistoricalSync(sync historicalSync) error {
	seen := map[string]bool{}
	for _, entity := range sync.Entities {
		if !historicalEntityKey.MatchString(entity.Key) || seen[entity.Key] {
			return fmt.Errorf("manifest.sync has invalid or repeated entity %q", entity.Key)
		}
		seen[entity.Key] = true
		if !historicalField.MatchString(entity.ID) || !historicalField.MatchString(entity.Revision) || entity.ID == entity.Revision {
			return fmt.Errorf("manifest.sync entity %q requires distinct valid ID and revision fields", entity.Key)
		}
		switch entity.Policy {
		case "server_wins", "last_write_wins", "manual":
		default:
			return fmt.Errorf("manifest.sync entity %q has invalid conflict policy", entity.Key)
		}
	}
	return nil
}
