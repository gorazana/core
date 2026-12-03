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
	var hook *ast.FuncDecl
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Name.Name != "configureFor" {
			continue
		}
		if hook != nil {
			return nil, fmt.Errorf("application bootstrap has multiple configureFor hooks")
		}
		hook = function
	}
	if hook == nil || !hostApplicationHook(file, hook) {
		return nil, fmt.Errorf("application bootstrap needs configureFor(app foundation.Application) error after module.Bind for the React kit")
	}
	tail, ok := hook.Body.List[len(hook.Body.List)-1].(*ast.ReturnStmt)
	if !ok || len(tail.Results) != 1 || !hostIdentifier(tail.Results[0], "nil") {
		return nil, fmt.Errorf("application configureFor needs one final successful return for React configuration")
	}
	allowedReturns := map[*ast.ReturnStmt]bool{tail: true}
	ast.Inspect(hook.Body, func(node ast.Node) bool {
		if _, closure := node.(*ast.FuncLit); closure {
			return false
		}
		if guard, ok := node.(*ast.IfStmt); ok {
			if _, ret := hostCheckedError(guard); ret != nil {
				allowedReturns[ret] = true
			}
		}
		return true
	})
	valid, calls, configured := true, 0, 0
	for _, statement := range hook.Body.List {
		guard, ok := statement.(*ast.IfStmt)
		if !ok {
			continue
		}
		call, ret := hostCheckedError(guard)
		if ret != nil && hostIdentifier(call.Fun, "configureUI") && len(call.Args) == 1 && hostIdentifier(call.Args[0], "app") && !call.Ellipsis.IsValid() {
			configured++
		}
	}
	ast.Inspect(hook.Body, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok && hostIdentifier(call.Fun, "configureUI") {
			calls++
		}
		switch n := node.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				valid = valid && !hostIdentifier(lhs, "app") && !hostIdentifier(lhs, "configureUI")
			}
		case *ast.ValueSpec:
			for _, name := range n.Names {
				valid = valid && name.Name != "app" && name.Name != "configureUI"
			}
		case *ast.TypeSpec:
			valid = valid && n.Name.Name != "app" && n.Name.Name != "configureUI"
		case *ast.RangeStmt:
			for _, name := range []ast.Expr{n.Key, n.Value} {
				valid = valid && !hostIdentifier(name, "app") && !hostIdentifier(name, "configureUI")
			}
		case *ast.UnaryExpr:
			valid = valid && !(n.Op == token.AND && hostIdentifier(n.X, "app"))
		}
		return true
	})
	ast.Inspect(hook.Body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FuncLit:
			return false // Closure returns do not return from configureFor.
		case *ast.ReturnStmt:
			valid = valid && allowedReturns[n]
		}
		return true
	})
	if !valid || calls != configured || configured > 1 {
		return nil, fmt.Errorf("application configureFor has custom control flow or UI configuration; preserve it and integrate configureUI(app) explicitly")
	}
	if configured == 1 {
		return append([]byte(nil), source...), nil
	}
	offset := set.Position(tail.Pos()).Offset
	patched := append([]byte(nil), source[:offset]...)
	patched = append(patched, []byte("if err := configureUI(app); err != nil {\n\t\treturn err\n\t}\n\t")...)
	patched = append(patched, source[offset:]...)
	return format.Source(patched)
}

func hostApplicationHook(file *ast.File, hook *ast.FuncDecl) bool {
	if hook.Recv != nil || hook.Body == nil || len(hook.Body.List) == 0 || hook.Type.TypeParams.NumFields() != 0 || hook.Type.Params.NumFields() != 1 || hook.Type.Results.NumFields() != 1 {
		return false
	}
	parameter := hook.Type.Params.List[0]
	if len(parameter.Names) != 1 || parameter.Names[0].Name != "app" || !hostIdentifier(hook.Type.Results.List[0].Type, "error") {
		return false
	}
	for _, name := range hook.Type.Results.List[0].Names {
		if name.Name == "app" || name.Name == "configureUI" {
			return false
		}
	}
	typ, ok := parameter.Type.(*ast.SelectorExpr)
	if !ok || typ.Sel.Name != "Application" {
		return false
	}
	matched := false
	for _, imported := range file.Imports {
		if imported.Name != nil && imported.Name.Name == "configureUI" {
			return false
		}
		path, err := strconv.Unquote(imported.Path.Value)
		if err != nil || path != "github.com/goravel/framework/contracts/foundation" {
			continue
		}
		name := "foundation"
		if imported.Name != nil {
			name = imported.Name.Name
		}
		if name != "_" && name != "." && hostIdentifier(typ.X, name) {
			matched = true
		}
	}
	return matched
}

func hostCheckedError(guard *ast.IfStmt) (*ast.CallExpr, *ast.ReturnStmt) {
	assignment, ok := guard.Init.(*ast.AssignStmt)
	if !ok || assignment.Tok != token.DEFINE || len(assignment.Lhs) != 1 || len(assignment.Rhs) != 1 || guard.Else != nil || len(guard.Body.List) != 1 {
		return nil, nil
	}
	name, ok := assignment.Lhs[0].(*ast.Ident)
	if !ok || name.Name == "_" {
		return nil, nil
	}
	call, callOK := assignment.Rhs[0].(*ast.CallExpr)
	condition, conditionOK := guard.Cond.(*ast.BinaryExpr)
	ret, returnOK := guard.Body.List[0].(*ast.ReturnStmt)
	if !callOK || !conditionOK || condition.Op != token.NEQ || !hostIdentifier(condition.X, name.Name) || !hostIdentifier(condition.Y, "nil") || !returnOK || len(ret.Results) != 1 || !hostIdentifier(ret.Results[0], name.Name) {
		return nil, nil
	}
	return call, ret
}

func hostIdentifier(expr ast.Expr, name string) bool {
	identifier, ok := ast.Unparen(expr).(*ast.Ident)
	return ok && identifier.Name == name
}
