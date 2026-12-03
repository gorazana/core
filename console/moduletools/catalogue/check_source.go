package catalogue

import (
	"bytes"
	"context"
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

	"github.com/gorazana/core/module/manifest"
	"github.com/subosito/gotenv"
	"golang.org/x/mod/modfile"
)

func sourceCheckOptions(root string) (ManifestCheckOptions, []Diagnostic) {
	options := ManifestCheckOptions{NPMPackages: []string{}}
	diagnostics := []Diagnostic{}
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
	entries, diagnostics := currentSourceEntries(root, entries)
	coverage := []string{
		"Source checks read English/French catalogue keys and placeholders, declared licence files and Go import declarations.",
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
		for _, licence := range entry.Manifest.Licences {
			file := path.Join(entry.Path, licence)
			if raw, err := entry.readFile(root, licence); err != nil {
				diagnostics = append(diagnostics, inventoryIODiagnostic(root, "source.licence", entry.Key, file, err))
			} else if len(bytes.TrimSpace(raw)) == 0 {
				diagnostics = append(diagnostics, Diagnostic{Code: "source.licence", Module: entry.Key, Path: file, Message: "declared licence file is empty"})
			}
		}
		diagnostics = append(diagnostics, checkSourceCatalogues(root, entry, true)...)
		diagnostics = append(diagnostics, checkSourceImports(root, modulePath, entry)...)
	}
	// Core's own catalogue copy follows the same source rules.
	if _, err := readInventoryFile(root, "core/resources/lang/en.json"); !errors.Is(err, fs.ErrNotExist) {
		diagnostics = append(diagnostics, checkSourceCatalogues(root, InventoryEntry{Key: "core", Path: "core"}, false)...)
	} else if _, err := readInventoryFile(root, "core/resources/lang/fr.json"); !errors.Is(err, fs.ErrNotExist) {
		diagnostics = append(diagnostics, checkSourceCatalogues(root, InventoryEntry{Key: "core", Path: "core"}, false)...)
	}
	vocabularyDiagnostics, vocabularyCoverage := checkVocabulary(root, entries, true)
	diagnostics = append(diagnostics, vocabularyDiagnostics...)
	coverage = append(coverage, vocabularyCoverage...)
	sortDiagnostics(diagnostics)
	return slices.Compact(diagnostics), coverage
}

var sourcePlaceholder = regexp.MustCompile(`\{[^{}]+\}`)

func readSourceCatalogue(root string, owner InventoryEntry, name string) (map[string]string, error) {
	raw, err := owner.readFile(root, name)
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

func checkSourceCatalogues(root string, entry InventoryEntry, requireAppName bool) []Diagnostic {
	key, directory := entry.Key, entry.Path
	diagnostics, languages := []Diagnostic{}, map[string]map[string]string{}
	for _, language := range []string{"en", "fr"} {
		file := path.Join(directory, "resources/lang", language+".json")
		values, err := readSourceCatalogue(root, entry, path.Join("resources/lang", language+".json"))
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
	base := entry.sourceDirectory(root)
	installedPrefix, cataloguePrefix := modulePath+"/modules/", modulePath+"/catalogue/"
	ownPrefixes := []string{modulePath + "/" + entry.Path + "/"}
	if strings.HasPrefix(entry.Path, "catalogue/") {
		ownPrefixes = append(ownPrefixes, modulePath+"/modules/"+entry.Group+"/"+entry.Key+"/", modulePath+"/modules/"+entry.Key+"/")
	}
	err := filepath.WalkDir(base, func(file string, item fs.DirEntry, walkErr error) error {
		name, _ := filepath.Rel(base, file)
		name = filepath.ToSlash(name)
		relative := path.Join(entry.Path, name)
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
		raw, err := entry.readFile(root, name)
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

// SourceCheckOptions gathers the host's npm names and Core declaration. A Go
// package transaction supplies the descriptor it read from its selected source.
// Other callers use the read-only module lookup for this host.
func SourceCheckOptions(ctx context.Context, root string, core *manifest.Manifest) (ManifestCheckOptions, []Diagnostic) {
	options, diagnostics := sourceCheckOptions(root)
	if core == nil {
		selected, err := readSelectedCoreManifest(ctx, root)
		if err != nil {
			diagnostics = append(diagnostics, Diagnostic{Code: "source.core", Module: "core", Path: "go.mod", Message: err.Error()})
			return options, diagnostics
		}
		core = &selected
	}
	options.core = core
	return options, diagnostics
}
