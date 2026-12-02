package appui

import (
	"embed"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/mod/module"
)

//go:embed templates/*
var hostTemplates embed.FS

var hostImport = regexp.MustCompile(`(?m)^(import[^\r\n]*?['"])(\.{1,2}/[^'"]+)(['"][^\r\n]*)$`)

// renderHost returns a complete candidate without changing the staging tree.
// The installer owns conflict checks, publication, and the managed-file ledger.
func renderHost(root, modulePath string) (map[string][]byte, error) {
	if err := module.CheckImportPath(modulePath); err != nil {
		return nil, fmt.Errorf("application module path: %w", err)
	}
	entry, err := os.ReadFile(filepath.Join(root, "core", "resources", "js", "app.tsx"))
	if err != nil {
		return nil, err
	}
	entry = []byte(strings.ReplaceAll(string(entry), "\r\n", "\n"))
	imports, startup, err := splitHostBootstrap(string(entry))
	if err != nil {
		return nil, err
	}
	imports = hostImport.ReplaceAllStringFunc(imports, func(line string) string {
		parts := hostImport.FindStringSubmatch(line)
		return parts[1] + path.Clean(path.Join("../../core/resources/js", parts[2])) + parts[3]
	})
	const resolver = "resolve: createPageResolver({ pages: pageIndex, isStandalone, defaultLayout: workspaceLayout }),"
	const initialI18n = "syncI18n((props.initialPage.props as { i18n?: I18nView }).i18n, sharedProps.product)"
	if strings.Count(startup, resolver) != 1 || strings.Count(startup, "createInertiaApp({") != 1 || strings.Count(startup, initialI18n) != 1 {
		//lint:ignore ST1005 React is the kit name; preserve the established diagnostic.
		return nil, fmt.Errorf("React kit requires the supported Core Inertia bootstrap and page resolver; preserve custom startup and integrate it explicitly")
	}
	startup = strings.Replace(startup, initialI18n, "syncReactKitPage(props.initialPage.props)", 1)
	startup = strings.Replace(startup, resolver, "resolve: createPageResolver({ pages: pageIndex, isStandalone: name => name === 'kit/DescribedPage' || specialPages[name] !== undefined || isStandalone(name), defaultLayout: workspaceLayout }),", 1)
	startup = strings.Replace(startup, "createInertiaApp({", `pageIndex['kit/DescribedPage'] = async () => ({ default: describedPage })
for (const [name, binding] of Object.entries(specialPages)) {
  if (!binding) continue
  if (!loaders[binding.type.id + '@' + binding.type.version]) throw new Error('Unregistered special workspace: ' + name)
  if (pageIndex[name]) throw new Error('Duplicate special page name: ' + name)
  pageIndex[name] = async () => ({ default: describedPage })
}

createInertiaApp({`, 1)
	bootstrap, err := os.ReadFile(filepath.Join(root, "bootstrap", "app.go"))
	if err != nil {
		return nil, err
	}
	bootstrap, err = addHostConfiguration(bootstrap)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(root, "core", "resources", "js", "lib", "ui", "contract.ts")); err != nil {
		return nil, fmt.Errorf("installed Core strict UI decoder is required: %w", err)
	}
	files := map[string][]byte{"bootstrap/app.go": bootstrap}
	for name, destination := range map[string]string{
		"application.tsx.tmpl": "ui/generated/application.tsx",
		"host.ts":              "ui/generated/host.ts",
		"generate.go.tmpl":     "tools/gorazana-ui/main.go",
	} {
		raw, err := hostTemplates.ReadFile("templates/" + name)
		if err != nil {
			return nil, err
		}
		raw = []byte(strings.NewReplacer("__CORE_IMPORTS__", imports, "__CORE_STARTUP__", startup, "__BOOTSTRAP_IMPORT__", strconv.Quote(modulePath+"/bootstrap")).Replace(string(raw)))
		if strings.HasSuffix(destination, ".go") {
			raw, err = format.Source(raw)
			if err != nil {
				return nil, fmt.Errorf("generate UI tool: %w", err)
			}
		}
		files[destination] = raw
	}
	return files, nil
}

func splitHostBootstrap(source string) (string, string, error) {
	end := 0
	for _, line := range strings.SplitAfter(source, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			end += len(line)
			continue
		}
		if !strings.HasPrefix(trimmed, "import ") {
			break
		}
		// The stock entry has one import per line. Fail rather than damage a
		// custom multiline import or move an import into the start function.
		if !strings.Contains(trimmed, "'") && !strings.Contains(trimmed, `"`) {
			return "", "", fmt.Errorf("unsupported multiline Core bootstrap import; integrate the React kit explicitly")
		}
		end += len(line)
	}
	if end == 0 || !strings.Contains(source[:end], "createInertiaApp") || !strings.Contains(source[end:], "const pageIndex") {
		//lint:ignore ST1005 React is the kit name; preserve the established diagnostic.
		return "", "", fmt.Errorf("React kit cannot replace an unrecognized Core application bootstrap")
	}
	return source[:end], source[end:], nil
}

func addHostConfiguration(source []byte) ([]byte, error) {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, "bootstrap/app.go", source, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("read application bootstrap: %w", err)
	}
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Name.Name != "configureFor" || function.Body == nil {
			continue
		}
		reset, configured := false, false
		ast.Inspect(function.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			if name, ok := call.Fun.(*ast.Ident); ok && name.Name == "configureUI" {
				configured = true
			}
			if selector, ok := call.Fun.(*ast.SelectorExpr); ok && selector.Sel.Name == "Reset" {
				if name, ok := selector.X.(*ast.Ident); ok && name.Name == "uihttp" {
					reset = true
				}
			}
			return true
		})
		if !reset {
			return nil, fmt.Errorf("application configureFor must reset uihttp before selecting a kit")
		}
		if configured {
			return append([]byte(nil), source...), nil
		}
		offset := set.Position(function.Body.Rbrace).Offset
		patched := append([]byte(nil), source[:offset]...)
		patched = append(patched, []byte("\n\tif err := configureUI(); err != nil {\n\t\tpanic(err)\n\t}\n")...)
		patched = append(patched, source[offset:]...)
		return format.Source(patched)
	}
	return nil, fmt.Errorf("application bootstrap has no supported configureFor hook for the React kit")
}
