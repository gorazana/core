package archtest

import (
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"strings"
)

func (a *audit) checkSafety() {
	if !a.core {
		return
	}
	secretSettings := false
	for _, f := range a.files {
		if !f.production || a.layer(f.pkg.PkgPath) == -3 {
			continue
		}
		layer := a.layer(f.pkg.PkgPath)
		for _, decl := range f.ast.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name.IsExported() && layer >= 1 && layer <= 3 {
					a.safetyStreaming(f, d.Name.Name, d.Type)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch x := spec.(type) {
					case *ast.ValueSpec:
						mutex := x.Type != nil && safetyMutex(f, x.Type)
						for _, value := range x.Values {
							mutex = mutex || safetyMutex(f, value)
						}
						if d.Tok == token.VAR && mutex && !a.safetyLocalMutex(f, x) {
							a.add("H-3", f, x, "package mutex has no documented process-local scope")
						}
					case *ast.TypeSpec:
						if layer == 1 && x.Name.IsExported() {
							a.safetySecretFields(f, x)
						}
						if st, ok := x.Type.(*ast.StructType); ok {
							for _, field := range st.Fields.List {
								if x.Name.IsExported() && layer >= 1 && layer <= 3 && safetyFileContentField(f, x.Name.Name, field) {
									a.add("H-2", f, field, "file content field must stream instead of storing []byte")
								}
								if safetyMutex(f, field.Type) && !a.safetyLocalMutex(f, x) {
									a.add("H-3", f, field, "long-lived mutex has no documented process-local scope")
								}
							}
						}
						if iface, ok := x.Type.(*ast.InterfaceType); ok && x.Name.IsExported() && layer >= 1 && layer <= 3 {
							for _, field := range iface.Methods.List {
								if ft, ok := field.Type.(*ast.FuncType); ok {
									for _, name := range field.Names {
										a.safetyStreaming(f, name.Name, ft)
									}
								}
							}
						}
					}
				}
			}
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				if layer >= 3 && layer <= 5 {
					a.safetyUnbounded(f, x)
				}
				if safetySQLCall(x) {
					start := 0
					if sel, ok := x.Fun.(*ast.SelectorExpr); ok && strings.HasSuffix(sel.Sel.Name, "Context") {
						start = 1
					}
					if len(x.Args) > start && safetySQLDynamic(f, x.Args[start], x.Pos(), map[ast.Expr]bool{}) {
						a.add("H-4", f, x, "SQL argument contains non-constant string interpolation")
					}
				}
				if callName(f, x) == "time.Now" && layer >= 0 && layer <= 3 && strings.TrimPrefix(f.pkg.PkgPath, a.modulePath+"/") != "observe" {
					a.warn("H-6", f, x, "time.Now bypasses an injected clock")
				}
			case *ast.BinaryExpr:
				if x.Op == token.ADD && safetySQLPrefix(f, x) && safetySQLDynamic(f, x, x.Pos(), map[ast.Expr]bool{}) {
					a.add("H-4", f, x, "SQL text concatenates non-constant input")
				}
			case *ast.CompositeLit:
				for _, elt := range x.Elts {
					kv, ok := elt.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					key, ok := kv.Key.(*ast.Ident)
					if !ok || key.Name != "Secret" {
						continue
					}
					if value, ok := kv.Value.(*ast.Ident); ok && value.Name == "true" {
						secretSettings = true
					}
				}
			}
			return true
		})
	}
	if secretSettings {
		a.safetySecretTransportProof()
	}
}

func (a *audit) safetySecretFields(f *sourceFile, spec *ast.TypeSpec) {
	if f.pkg.TypesInfo == nil {
		return
	}
	typ := f.pkg.TypesInfo.TypeOf(spec.Type)
	if typ == nil {
		return
	}
	st, ok := typ.Underlying().(*types.Struct)
	if !ok {
		return
	}
	for i := 0; i < st.NumFields(); i++ {
		field := st.Field(i)
		if !safetyCredentialField(field) {
			continue
		}
		// Keep direct fields located at their declaration. An inherited field
		// belongs to the exported type that exposes it, not its private source.
		var node ast.Node = spec
		if field.Pos() >= spec.Pos() && field.Pos() < spec.End() {
			node = &ast.Ident{NamePos: field.Pos(), Name: field.Name()}
		}
		a.add("H-5", f, node, "exported port value contains a secret-shaped field: "+field.Name())
	}
}

func safetyCredentialField(field *types.Var) bool {
	if !field.Exported() {
		return false
	}
	typ := field.Type()
	text, isBasic := typ.Underlying().(*types.Basic)
	if !(isBasic && text.Kind() == types.String) && !types.Identical(typ, types.NewSlice(types.Typ[types.Byte])) {
		return false
	}
	for _, suffix := range []string{
		"Password", "Passphrase", "Secret", "Token", "Credential", "Credentials",
		"APIKey", "AccessKey", "SecretKey", "PrivateKey",
	} {
		if strings.HasSuffix(field.Name(), suffix) {
			return true
		}
	}
	return false
}

func (a *audit) safetyUnbounded(f *sourceFile, call *ast.CallExpr) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Find" && sel.Sel.Name != "Get" {
		return
	}
	orm := mechanismReceiver(f, sel.X, "github.com/goravel/framework/contracts/database/orm") || safetyORMChain(f, sel.X)
	if !orm {
		return
	}
	bounded := false
	ast.Inspect(sel.X, func(n ast.Node) bool {
		inner, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if method, ok := inner.Fun.(*ast.SelectorExpr); ok {
			switch method.Sel.Name {
			case "Limit", "Paginate", "Chunk", "Cursor", "Keyset":
				bounded = true
			}
		}
		return !bounded
	})
	if !bounded {
		a.add("H-1", f, call, "ORM collection read has no limit, pagination, chunk, cursor or keyset bound")
	}
}

func safetyORMChain(f *sourceFile, expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		name := callName(f, call)
		if strings.Contains(name, "/contracts/database/orm.") || name == "github.com/goravel/framework/facades.Orm" || name == "github.com/gorazana/core/facades.Orm" || name == "github.com/gorazana/core/database.Scoped" {
			found = true
		}
		return !found
	})
	return found
}

func (a *audit) safetyStreaming(f *sourceFile, name string, ft *ast.FuncType) {
	lower := strings.ToLower(name)
	fileResult := strings.Contains(lower, "open") || strings.Contains(lower, "read") || strings.Contains(lower, "download") || strings.Contains(lower, "content") || strings.Contains(lower, "export") || strings.Contains(lower, "report")
	if ft.Results != nil {
		for _, result := range ft.Results.List {
			typ := portTypeName(f, result.Type)
			if lower == "rows" && strings.HasPrefix(typ, "[]") {
				a.add("H-2", f, result, "source row results must stream instead of returning a complete slice")
			}
			if typ == "[]byte" || typ == "[]uint8" {
				if fileResult {
					a.add("H-2", f, result, "file content result must stream instead of returning []byte")
				}
			}
		}
	}
	if ft.Params != nil {
		for _, param := range ft.Params.List {
			typ := portTypeName(f, param.Type)
			if !strings.HasPrefix(typ, "[]") {
				continue
			}
			row := strings.Contains(strings.ToLower(typ), "row") || strings.Contains(strings.ToLower(typ), "record")
			for _, id := range param.Names {
				if strings.Contains(strings.ToLower(id.Name), "rows") {
					row = true
				}
			}
			if row && (strings.Contains(lower, "import") || lower == "plan" || lower == "apply" || strings.Contains(lower, "write")) {
				a.add("H-2", f, param, "import rows must stream instead of accepting a complete slice")
			}
		}
	}
}

func safetyFileContentField(f *sourceFile, owner string, field *ast.Field) bool {
	owner = strings.ToLower(owner)
	if !strings.Contains(owner, "file") && !strings.Contains(owner, "upload") && !strings.Contains(owner, "download") {
		return false
	}
	typ := portTypeName(f, field.Type)
	if typ != "[]byte" && typ != "[]uint8" {
		return false
	}
	for _, name := range field.Names {
		if name.Name == "Data" || name.Name == "Content" || name.Name == "Body" {
			return true
		}
	}
	return false
}

func safetyMutex(f *sourceFile, expr ast.Expr) bool {
	name := strings.TrimPrefix(portTypeName(f, expr), "*")
	return name == "sync.Mutex" || name == "sync.RWMutex"
}

func (a *audit) safetyLocalMutex(f *sourceFile, node ast.Node) bool {
	symbol := ""
	switch x := node.(type) {
	case *ast.TypeSpec:
		symbol = x.Name.Name
	case *ast.ValueSpec:
		var names []string
		for _, name := range x.Names {
			names = append(names, name.Name)
		}
		symbol = strings.Join(names, ",")
	}
	for _, e := range a.allow {
		if e.Rule == "H-3" && mechanismExceptionPath(e.Path, f.path) && (e.Symbol == "" || e.Symbol == symbol) && strings.Contains(strings.ToLower(e.Reason), "process-local") {
			return true
		}
	}
	return false
}

func safetySQLCall(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch sel.Sel.Name {
	case "Raw", "Exec", "Query", "ExecContext", "QueryContext", "QueryRow", "QueryRowContext", "Where", "OrWhere", "Having", "Order", "Group":
		return true
	}
	return false
}

func safetySQLPrefix(f *sourceFile, expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if ok {
			if text, ok := stringValue(lit); ok && portSQLStart.MatchString(text) {
				found = true
			}
		}
		return !found
	})
	return found
}

func safetySQLDynamic(f *sourceFile, expr ast.Expr, before token.Pos, seen map[ast.Expr]bool) bool {
	if expr == nil || seen[expr] {
		return false
	}
	seen[expr] = true
	switch x := expr.(type) {
	case *ast.Ident:
		if value := mechanismLocalValue(f, x, before); value != nil {
			return safetySQLDynamic(f, value, value.Pos(), seen)
		}
	case *ast.ParenExpr:
		return safetySQLDynamic(f, x.X, before, seen)
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			return !safetyConstant(f, x)
		}
	case *ast.CallExpr:
		if callName(f, x) == "fmt.Sprintf" {
			for _, arg := range x.Args {
				if !safetyConstant(f, arg) {
					return true
				}
			}
		}
	}
	return false
}

func safetyConstant(f *sourceFile, expr ast.Expr) bool {
	if f.pkg.TypesInfo != nil {
		if value, ok := f.pkg.TypesInfo.Types[expr]; ok && value.Value != nil {
			return true
		}
	}
	switch x := expr.(type) {
	case *ast.BasicLit:
		return true
	case *ast.BinaryExpr:
		return safetyConstant(f, x.X) && safetyConstant(f, x.Y)
	case *ast.ParenExpr:
		return safetyConstant(f, x.X)
	case *ast.Ident:
		if f.pkg.TypesInfo != nil {
			_, ok := f.pkg.TypesInfo.ObjectOf(x).(*types.Const)
			return ok
		}
	}
	return false
}

func (a *audit) safetySecretTransportProof() {
	found := false
	for _, f := range a.files {
		if f.production || !strings.HasPrefix(f.path, "ui/transport/") && !strings.HasPrefix(f.path, "uihttp/") {
			continue
		}
		for _, decl := range f.ast.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") || !strings.Contains(strings.ToLower(fn.Name.Name), "secret") {
				continue
			}
			assertion, transport := false, false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				name := callName(f, call)
				lower := strings.ToLower(name)
				if strings.HasPrefix(name, "testing.") || strings.Contains(name, "testing.T") || strings.Contains(name, "/testify/") {
					assertion = true
				}
				for _, term := range []string{"render", "respond", "payload", "inertia", "settings"} {
					if strings.Contains(lower, term) && !strings.Contains(lower, "test") {
						transport = true
					}
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok && id.Name == "t" {
						switch sel.Sel.Name {
						case "Fatal", "Fatalf", "Error", "Errorf":
							assertion = true
						}
					}
				}
				return true
			})
			if assertion && transport {
				found = true
				a.requireProofTest("./"+path.Dir(f.path), fn.Name.Name)
			}
		}
	}
	if !found {
		a.report("H-5", "ui/transport", "SecretSettings", "secret settings have no executable transport regression test")
	}
}

type portSQLToken struct {
	text       string
	word       bool
	identifier bool
	literal    bool
}

func (a *audit) portSQL(f *sourceFile, node ast.Node, sql string, migrated map[string]bool) {
	tokens, complete := portSQLTokens(sql)
	if len(tokens) == 0 || !tokens[0].word || !portSQLStart.MatchString(tokens[0].text) {
		return
	}
	catalogueRead := complete && portCatalogueSelect(sql, tokens)
	for _, table := range portSQLReferences(tokens) {
		if !migrated[table.name] && !(catalogueRead && table.catalogue) {
			a.add("C-6", f, node, "SQL references table not migrated by core: "+table.name)
		}
	}
}

// Tokens keep quoted identifiers distinct from keywords and dots. In particular,
// "pg_catalog.pg_class" is one table name, not a catalogue-qualified reference.
func portSQLTokens(sql string) ([]portSQLToken, bool) {
	var tokens []portSQLToken
	for sql = strings.TrimSpace(sql); sql != ""; sql = strings.TrimSpace(sql) {
		switch {
		case strings.HasPrefix(sql, "--"):
			if end := strings.IndexByte(sql, '\n'); end >= 0 {
				sql = sql[end+1:]
			} else {
				sql = ""
			}
		case strings.HasPrefix(sql, "/*"):
			depth, end := 1, 2
			for end < len(sql) && depth > 0 {
				switch {
				case strings.HasPrefix(sql[end:], "/*"):
					depth++
					end += 2
				case strings.HasPrefix(sql[end:], "*/"):
					depth--
					end += 2
				default:
					end++
				}
			}
			if depth != 0 {
				return tokens, false
			}
			sql = sql[end:]
		case portSQLDollarStart.MatchString(sql):
			delimiter := portSQLDollarStart.FindString(sql)
			end := strings.Index(sql[len(delimiter):], delimiter)
			if end < 0 {
				return tokens, false
			}
			end += 2 * len(delimiter)
			tokens = append(tokens, portSQLToken{text: sql[:end]})
			sql = sql[end:]
		case strings.ContainsRune("'\"`[", rune(sql[0])):
			close := sql[0]
			if close == '[' {
				close = ']'
			}
			end := 1
			for end < len(sql) {
				if sql[end] == close {
					if end+1 >= len(sql) || sql[end+1] != close {
						break
					}
					end++
				}
				end++
			}
			if end == len(sql) {
				return tokens, false
			}
			text := sql[1:end]
			if sql[0] == '\'' {
				text = sql[:end+1]
			}
			tokens = append(tokens, portSQLToken{text: text, identifier: sql[0] != '\'', literal: sql[0] == '\''})
			sql = sql[end+1:]
		default:
			end := 0
			for end < len(sql) && (sql[end] >= 'a' && sql[end] <= 'z' || sql[end] >= 'A' && sql[end] <= 'Z' || sql[end] == '_' || end > 0 && sql[end] >= '0' && sql[end] <= '9') {
				end++
			}
			word := end > 0
			if !word {
				end = 1
			}
			tokens = append(tokens, portSQLToken{text: sql[:end], word: word, identifier: word})
			sql = sql[end:]
		}
	}
	return tokens, true
}

func portCatalogueSelect(sql string, tokens []portSQLToken) bool {
	// ADR-22 R22 allows whitespace, but not a leading comment or a WITH clause.
	if len(tokens) == 0 || !tokens[0].word || !strings.EqualFold(tokens[0].text, "SELECT") || !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(sql)), "SELECT") {
		return false
	}
	for i, token := range tokens {
		if token.word {
			switch strings.ToUpper(token.text) {
			case "INSERT", "UPDATE", "DELETE", "CREATE", "ALTER", "DROP", "TRUNCATE":
				return false
			}
		}
		if !token.identifier && token.text == ";" && i != len(tokens)-1 {
			return false
		}
	}
	return true
}

type portSQLReference struct {
	name      string
	catalogue bool
}
