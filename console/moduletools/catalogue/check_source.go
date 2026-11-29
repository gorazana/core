package catalogue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/subosito/gotenv"
	"golang.org/x/mod/modfile"
)

func sourceCheckOptions(root string) (ManifestCheckOptions, []Diagnostic) {
	options := ManifestCheckOptions{EnvironmentKeys: map[string]bool{}, CoreBindings: map[string]bool{}, NPMPackages: []string{}}
	diagnostics := []Diagnostic{}
	var err error
	options.StarterVersion, err = ReadStarterVersion(root)
	if err != nil {
		diagnostics = append(diagnostics, inventoryIODiagnostic(root, "source.starter", "", "core/module/version.go", err))
	}
	options.CoreBindings, err = ReadCoreBindings(root)
	if err != nil {
		diagnostics = append(diagnostics, inventoryIODiagnostic(root, "source.bindings", "", "core/console/moduletools/catalogue/core-bindings.json", err))
	}
	values, environmentDiagnostics := readSourceEnvironment(root)
	diagnostics = append(diagnostics, environmentDiagnostics...)
	for name, value := range values {
		options.EnvironmentKeys[name] = value != ""
	}
	packageFile := "package.json"
	if raw, err := readInventoryFile(root, packageFile); err != nil {
		diagnostics = append(diagnostics, inventoryIODiagnostic(root, "source.npm", "", packageFile, err))
	} else {
		var metadata *struct {
			Dependencies    map[string]json.RawMessage `json:"dependencies"`
			DevDependencies map[string]json.RawMessage `json:"devDependencies"`
		}
		if err := json.Unmarshal(raw, &metadata); err != nil || metadata == nil {
			diagnostics = append(diagnostics, Diagnostic{Code: "source.npm", Path: packageFile, Message: "package.json must contain a JSON object with dependency maps"})
		} else {
			for name := range metadata.Dependencies {
				options.NPMPackages = append(options.NPMPackages, name)
			}
			for name := range metadata.DevDependencies {
				options.NPMPackages = append(options.NPMPackages, name)
			}
			slices.Sort(options.NPMPackages)
			options.NPMPackages = slices.Compact(options.NPMPackages)
		}
	}
	sortDiagnostics(diagnostics)
	return options, diagnostics
}

// readSourceEnvironment never mutates the process environment and never puts
// values or parser input into diagnostics. Process variables take precedence,
// including an explicitly empty value. These are inputs, not live settings.
func readSourceEnvironment(root string) (map[string]string, []Diagnostic) {
	values, diagnostics := map[string]string{}, []Diagnostic{}
	if raw, err := readInventoryFile(root, ".env"); err == nil {
		parsed, parseErr := gotenv.StrictParse(bytes.NewReader(raw))
		if parseErr != nil {
			diagnostics = append(diagnostics, Diagnostic{Code: "source.environment", Path: ".env", Message: "environment input cannot be parsed; values are omitted from diagnostics"})
		} else {
			for name, value := range parsed {
				values[name] = value
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		diagnostics = append(diagnostics, inventoryIODiagnostic(root, "source.environment", "", ".env", err))
	}
	for _, item := range os.Environ() {
		if name, value, found := strings.Cut(item, "="); found {
			values[name] = value
		}
	}
	return values, diagnostics
}

// CheckSourceFiles checks portable source evidence without importing, building
// or executing a module. Import parsing stops before Go bodies, so an unrelated
// syntax or type error does not hide metadata and language diagnostics.
func CheckSourceFiles(root string, entries []InventoryEntry) ([]Diagnostic, []string) {
	diagnostics := []Diagnostic{}
	coverage := []string{
		"Source checks read English/French catalogue keys and placeholders, declared role SVGs/licence files and Go import declarations.",
		"The generated glyph stylesheet and all static glyph references require the separate node scripts/glyphs.mjs --check gate.",
	}
	modulePath := ""
	if raw, err := readInventoryFile(root, "go.mod"); err == nil {
		if parsed, err := modfile.ParseLax("go.mod", raw, nil); err == nil && parsed.Module != nil {
			modulePath = parsed.Module.Mod.Path
		}
	}
	for _, entry := range entries {
		if entry.Manifest == nil {
			continue
		}
		for _, icon := range entry.Manifest.Icons {
			if !roleName.MatchString(icon) {
				diagnostics = append(diagnostics, Diagnostic{Code: "source.icon", Module: entry.Key, Path: entry.Path + "/module.json", Message: "icon must be a role name using letters, digits, underscores or hyphens"})
				continue
			}
			// A module's own artwork comes first; shared roles stay in core.
			file := path.Join(entry.Path, "resources/brand/icons", icon+".svg")
			if _, err := inventoryPathInfo(root, file); errors.Is(err, fs.ErrNotExist) {
				file = "core/resources/brand/icons/" + icon + ".svg"
			}
			if raw, err := readInventoryFile(root, file); err != nil {
				diagnostics = append(diagnostics, inventoryIODiagnostic(root, "source.icon", entry.Key, file, err))
			} else if !bytes.Contains(raw, []byte("<svg")) {
				diagnostics = append(diagnostics, Diagnostic{Code: "source.icon", Module: entry.Key, Path: file, Message: "role artwork is not an SVG document"})
			}
		}
		for _, licence := range entry.Manifest.Licences {
			file := path.Join(entry.Path, licence)
			if raw, err := readInventoryFile(root, file); err != nil {
				diagnostics = append(diagnostics, inventoryIODiagnostic(root, "source.licence", entry.Key, file, err))
			} else if len(bytes.TrimSpace(raw)) == 0 {
				diagnostics = append(diagnostics, Diagnostic{Code: "source.licence", Module: entry.Key, Path: file, Message: "declared licence file is empty"})
			}
		}
		diagnostics = append(diagnostics, checkSourceCatalogues(root, entry.Key, entry.Path, true)...)
		diagnostics = append(diagnostics, checkSourceImports(root, modulePath, entry)...)
	}
	// Core is not a module, but its ordinary-user copy follows the same rules.
	if _, err := readInventoryFile(root, "core/resources/lang/en.json"); !errors.Is(err, fs.ErrNotExist) {
		diagnostics = append(diagnostics, checkSourceCatalogues(root, "core", "core", false)...)
	} else if _, err := readInventoryFile(root, "core/resources/lang/fr.json"); !errors.Is(err, fs.ErrNotExist) {
		diagnostics = append(diagnostics, checkSourceCatalogues(root, "core", "core", false)...)
	}
	vocabularyDiagnostics, vocabularyCoverage := CheckVocabulary(root, entries)
	diagnostics = append(diagnostics, vocabularyDiagnostics...)
	coverage = append(coverage, vocabularyCoverage...)
	sortDiagnostics(diagnostics)
	return slices.Compact(diagnostics), coverage
}

var (
	roleName          = regexp.MustCompile("^[a-z][a-z0-9_-]*$")
	sourcePlaceholder = regexp.MustCompile("\\{[^{}]+\\}")
)

func readSourceCatalogue(root, file string) (map[string]string, error) {
	raw, err := readInventoryFile(root, file)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	first, err := decoder.Token()
	if err != nil || first != json.Delim('{') {
		return nil, fmt.Errorf("catalogue must be one JSON object of strings")
	}
	values := map[string]string{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, fmt.Errorf("catalogue has an invalid key")
		}
		key, ok := token.(string)
		if !ok || key == "" {
			return nil, fmt.Errorf("catalogue keys must be non-empty strings")
		}
		if _, repeated := values[key]; repeated {
			return nil, fmt.Errorf("catalogue repeats key %q", key)
		}
		value, err := decoder.Token()
		text, ok := value.(string)
		if err != nil || !ok {
			return nil, fmt.Errorf("catalogue key %q must have a string value", key)
		}
		values[key] = text
	}
	if _, err := decoder.Token(); err != nil {
		return nil, fmt.Errorf("catalogue has an invalid closing delimiter")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("catalogue must contain one JSON document")
	}
	return values, nil
}

func checkSourceCatalogues(root, key, directory string, requireAppName bool) []Diagnostic {
	diagnostics, languages := []Diagnostic{}, map[string]map[string]string{}
	for _, language := range []string{"en", "fr"} {
		file := path.Join(directory, "resources/lang", language+".json")
		values, err := readSourceCatalogue(root, file)
		if err != nil {
			diagnostics = append(diagnostics, inventoryIODiagnostic(root, "source.catalogue", key, file, err))
			continue
		}
		languages[language] = values
		if requireAppName && strings.TrimSpace(values["app_name"]) == "" {
			diagnostics = append(diagnostics, Diagnostic{Code: "source.app_name", Module: key, Path: file, Message: "catalogue must declare non-empty app_name for " + key + ".app_name"})
		}
	}
	if len(languages) != 2 {
		return diagnostics
	}
	keys := map[string]bool{}
	for _, values := range languages {
		for key := range values {
			keys[key] = true
		}
	}
	for message := range keys {
		en, hasEN := languages["en"][message]
		fr, hasFR := languages["fr"][message]
		for _, language := range []string{"en", "fr"} {
			if _, present := languages[language][message]; !present {
				diagnostics = append(diagnostics, Diagnostic{Code: "source.catalogue_key", Module: key, Path: path.Join(directory, "resources/lang", language+".json"), Message: "missing message key " + message})
			}
		}
		if hasEN && hasFR && sourcePlaceholderSet(en) != sourcePlaceholderSet(fr) {
			diagnostics = append(diagnostics, Diagnostic{Code: "source.placeholders", Module: key, Path: path.Join(directory, "resources/lang"), Message: "English/French placeholders differ for message " + message})
		}
	}
	return diagnostics
}

func sourcePlaceholderSet(value string) string {
	tokens := sourcePlaceholder.FindAllString(value, -1)
	slices.Sort(tokens)
	return strings.Join(slices.Compact(tokens), " ")
}

func checkSourceImports(root, modulePath string, entry InventoryEntry) []Diagnostic {
	diagnostics := []Diagnostic{}
	if modulePath == "" {
		return diagnostics // Inventory already reports the missing module path.
	}
	base := filepath.Join(root, filepath.FromSlash(entry.Path))
	installedPrefix, cataloguePrefix := modulePath+"/modules/", modulePath+"/catalogue/"
	ownPrefixes := []string{modulePath + "/" + entry.Path + "/"}
	if strings.HasPrefix(entry.Path, "catalogue/") {
		ownPrefixes = append(ownPrefixes, modulePath+"/modules/"+entry.Group+"/"+entry.Key+"/", modulePath+"/modules/"+entry.Key+"/")
	}
	err := filepath.WalkDir(base, func(file string, item fs.DirEntry, walkErr error) error {
		relative, _ := filepath.Rel(root, file)
		relative = filepath.ToSlash(relative)
		if walkErr != nil {
			diagnostics = append(diagnostics, inventoryIODiagnostic(root, "source.imports", entry.Key, relative, walkErr))
			return nil
		}
		if item.Type()&os.ModeSymlink != 0 {
			diagnostics = append(diagnostics, Diagnostic{Code: "source.symlink", Module: entry.Key, Path: relative, Message: "source inspection does not follow symbolic links"})
			return nil
		}
		if item.IsDir() {
			if file != base && (strings.HasPrefix(item.Name(), ".") || item.Name() == "node_modules" || item.Name() == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(file, ".go") {
			return nil
		}
		raw, err := readInventoryFile(root, relative)
		if err != nil {
			diagnostics = append(diagnostics, inventoryIODiagnostic(root, "source.imports", entry.Key, relative, err))
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), relative, raw, parser.ImportsOnly)
		if err != nil {
			diagnostics = append(diagnostics, Diagnostic{Code: "source.imports", Module: entry.Key, Path: relative, Message: "Go package/import declarations cannot be parsed; module bodies were not checked"})
			return nil
		}
		for _, imported := range parsed.Imports {
			name, err := strconv.Unquote(imported.Path.Value)
			if err != nil || (!strings.HasPrefix(name+"/", installedPrefix) && !strings.HasPrefix(name+"/", cataloguePrefix)) {
				continue
			}
			own := false
			for _, prefix := range ownPrefixes {
				own = own || strings.HasPrefix(name+"/", prefix)
			}
			if !own {
				diagnostics = append(diagnostics, Diagnostic{Code: "source.cross_module_import", Module: entry.Key, Path: relative, Message: "module imports another module: " + name})
			}
		}
		return nil
	})
	if err != nil {
		diagnostics = append(diagnostics, inventoryIODiagnostic(root, "source.imports", entry.Key, entry.Path, err))
	}
	return diagnostics
}

// SourceCheckOptions reads what CheckManifests needs from a product source:
// its starter version, core bindings, npm package names and input names
// (never values). The module commands check a planned selection with it.
func SourceCheckOptions(root string) (ManifestCheckOptions, []Diagnostic) {
	return sourceCheckOptions(root)
}
