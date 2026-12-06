package appui

import (
	"bytes"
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
	bootstrap, err = validateHostConfiguration(bootstrap)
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

// validateHostConfiguration validates the kit's fixed startup slot. The generated
// bootstrap already owns the call; installation never injects a second hook.
func validateHostConfiguration(source []byte) ([]byte, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "bootstrap/app.go", source, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("read application bootstrap: %w", err)
	}
	imports := map[string]string{}
	for _, item := range file.Imports {
		imported, err := strconv.Unquote(item.Path.Value)
		if err != nil {
			return nil, err
		}
		name := path.Base(imported)
		if item.Name != nil {
			name = item.Name.Name
		}
		if name == "configureUI" {
			return nil, fmt.Errorf("application bootstrap shadows configureUI with an import")
		}
		imports[name] = imported
	}
	var setup *ast.FuncDecl
	for _, declaration := range file.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "SetupFor" {
			continue
		}
		if setup != nil {
			return nil, fmt.Errorf("application bootstrap declares SetupFor more than once")
		}
		setup = fn
	}
	invalid := func() ([]byte, error) {
		return nil, fmt.Errorf("application bootstrap requires one checked configureUI(app) call inside WithProviders after module.Bind and before registry.Providers; preserve custom startup and integrate it explicitly")
	}
	if setup == nil || setup.Body == nil {
		return invalid()
	}
	var callback *ast.FuncLit
	count := 0
	ast.Inspect(setup.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		member, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if !ok || member.Sel.Name != "WithProviders" {
			return true
		}
		count++
		if len(call.Args) == 1 && !call.Ellipsis.IsValid() && hostBuilderSetup(member.X, imports) {
			callback, _ = ast.Unparen(call.Args[0]).(*ast.FuncLit)
		}
		return true
	})
	if count != 1 || callback == nil || callback.Body == nil || callback.Type.Params.NumFields() != 0 || callback.Type.Results.NumFields() != 1 {
		return invalid()
	}
	result := callback.Type.Results.List[0]
	array, ok := result.Type.(*ast.ArrayType)
	if !ok || array.Len != nil || len(result.Names) != 0 || !hostImportedSelector(array.Elt, imports, "github.com/goravel/framework/contracts/foundation", "ServiceProvider") {
		return invalid()
	}
	body := callback.Body.List
	if len(body) < 4 {
		return invalid()
	}
	declared, ok := body[0].(*ast.AssignStmt)
	if !ok || declared.Tok != token.DEFINE || len(declared.Lhs) != 1 || len(declared.Rhs) != 1 || !hostIdentifier(declared.Lhs[0], "app") {
		return invalid()
	}
	app := ast.Unparen(declared.Lhs[0]).(*ast.Ident)
	application, ok := ast.Unparen(declared.Rhs[0]).(*ast.CallExpr)
	if !ok || len(application.Args) != 0 || application.Ellipsis.IsValid() {
		return invalid()
	}
	facades, ok := ast.Unparen(application.Fun).(*ast.SelectorExpr)
	if !ok || facades.Sel.Name != "App" {
		return invalid()
	}
	facadeName, ok := facades.X.(*ast.Ident)
	if !ok || !strings.HasSuffix(imports[facadeName.Name], "/app/facades") {
		return invalid()
	}
	bound, configured, provided := -1, -1, -1
	calls, bindings, providers, valid := 0, 0, 0, true
	for i, statement := range body {
		if expression, ok := statement.(*ast.ExprStmt); ok {
			if call, ok := ast.Unparen(expression.X).(*ast.CallExpr); ok && hostImportedSelector(call.Fun, imports, "github.com/gorazana/core/module", "Bind") && len(call.Args) == 2 && hostIdentifier(call.Args[0], "app") && hostIdentifier(call.Args[1], "registry") && !call.Ellipsis.IsValid() {
				bound = i
			}
		}
		if guard, ok := statement.(*ast.IfStmt); ok {
			if call := hostCheckedFailure(guard); call != nil && hostIdentifier(call.Fun, "configureUI") && len(call.Args) == 1 && hostIdentifier(call.Args[0], "app") && !call.Ellipsis.IsValid() {
				configured = i
			}
		}
		ast.Inspect(statement, func(node ast.Node) bool {
			if call, ok := node.(*ast.CallExpr); ok {
				if hostIdentifier(call.Fun, "configureUI") {
					calls++
				}
				if hostImportedSelector(call.Fun, imports, "github.com/gorazana/core/module", "Bind") {
					bindings++
				}
				if member, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok && member.Sel.Name == "Providers" {
					providers++
					provided = i
				}
			}
			switch n := node.(type) {
			case *ast.Ident:
				if n.Name == "app" && n.Obj != app.Obj {
					valid = false
				}
				if n.Name == "configureUI" && n.Obj != nil && n.Obj.Kind != ast.Fun {
					valid = false
				}
			case *ast.AssignStmt:
				if n != declared {
					for _, lhs := range n.Lhs {
						if hostIdentifier(lhs, "app") || hostIdentifier(lhs, "configureUI") {
							valid = false
						}
					}
				}
			case *ast.RangeStmt:
				if hostIdentifier(n.Key, "app") || hostIdentifier(n.Value, "app") {
					valid = false
				}
			case *ast.UnaryExpr:
				if n.Op == token.AND && hostIdentifier(n.X, "app") {
					valid = false
				}
			case *ast.ReturnStmt:
				if i != len(body)-1 || node != statement {
					valid = false
				}
			}
			return true
		})
	}
	if !valid || calls != 1 || bindings != 1 || providers != 1 || bound < 1 || configured <= bound || provided <= configured {
		return invalid()
	}
	if _, ok := body[len(body)-1].(*ast.ReturnStmt); !ok {
		return invalid()
	}
	return bytes.Clone(source), nil
}

func hostImportedSelector(expression ast.Expr, imports map[string]string, packagePath, member string) bool {
	if expression == nil {
		return false
	}
	selector, ok := ast.Unparen(expression).(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != member {
		return false
	}
	name, ok := selector.X.(*ast.Ident)
	return ok && name.Obj == nil && imports[name.Name] == packagePath
}

func hostBuilderSetup(expression ast.Expr, imports map[string]string) bool {
	for {
		call, ok := ast.Unparen(expression).(*ast.CallExpr)
		if !ok {
			return false
		}
		if hostImportedSelector(call.Fun, imports, "github.com/goravel/framework/foundation", "Setup") {
			return len(call.Args) == 0 && !call.Ellipsis.IsValid()
		}
		selector, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if !ok {
			return false
		}
		expression = selector.X
	}
}

func hostCheckedFailure(guard *ast.IfStmt) *ast.CallExpr {
	assignment, ok := guard.Init.(*ast.AssignStmt)
	if !ok || assignment.Tok != token.DEFINE || len(assignment.Lhs) != 1 || len(assignment.Rhs) != 1 || guard.Else != nil || len(guard.Body.List) != 1 {
		return nil
	}
	name, ok := assignment.Lhs[0].(*ast.Ident)
	if !ok || name.Name == "_" {
		return nil
	}
	call, callOK := assignment.Rhs[0].(*ast.CallExpr)
	condition, conditionOK := guard.Cond.(*ast.BinaryExpr)
	expression, expressionOK := guard.Body.List[0].(*ast.ExprStmt)
	if !callOK || !conditionOK || condition.Op != token.NEQ || !hostIdentifier(condition.X, name.Name) || !hostIdentifier(condition.Y, "nil") || !expressionOK {
		return nil
	}
	failure, ok := expression.X.(*ast.CallExpr)
	if !ok || !hostIdentifier(failure.Fun, "fail") || len(failure.Args) != 1 || !hostIdentifier(failure.Args[0], name.Name) || failure.Ellipsis.IsValid() {
		return nil
	}
	return call
}

func validateKitConfiguration(source []byte) error {
	file, err := parser.ParseFile(token.NewFileSet(), "bootstrap/ui.go", source, parser.AllErrors)
	if err != nil {
		return fmt.Errorf("read UI configuration: %w", err)
	}
	var hook *ast.FuncDecl
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Name.Name != "configureUI" {
			continue
		}
		if hook != nil {
			return fmt.Errorf("UI kit declares configureUI more than once")
		}
		hook = function
	}
	if hook == nil || !hostApplicationHook(file, hook) {
		return fmt.Errorf("UI kit must supply configureUI(app foundation.Application) error")
	}
	return nil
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

func hostIdentifier(expr ast.Expr, name string) bool {
	identifier, ok := ast.Unparen(expr).(*ast.Ident)
	return ok && identifier.Name == name
}
