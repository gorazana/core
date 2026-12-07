package archtest

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// personalStateCalls are the per-user store call sites of ADR-23 R59.9: the
// workspace use case, contracts.WorkspacePreferences and its updaters, Inbox,
// InboxPreview, MessagesInbox, workspace counters, WorkspaceTenants and
// WorkspaceActors. Their user id comes from http.PersonalAccount.
var personalStateCalls = map[string]bool{
	"Shell": true, "Settings": true, "Home": true, "Visit": true, "SaveSettings": true, "SetHomeVisible": true,
	"Arrange": true, "Move": true, "Pin": true, "Unpin": true, "Pins": true, "RecordVisit": true, "RecentVisits": true,
	"UpdatePins": true, "SetTablePageSize": true, "SetTableColumns": true,
	"Unread": true, "Latest": true, "List": true, "Get": true, "SetRead": true, "Archive": true, "Count": true,
	"ForUser": true, "Select": true, "Find": true,
}

// TestPersonalStateIsKeyedByPersonalAccount is the R59.9 grep rule: no core
// non-test file outside http/identity.go passes scope.Actor.ID, or a value
// read from it, to a personal-state call.
func TestPersonalStateIsKeyedByPersonalAccount(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	packages := map[string]map[string][]byte{}
	err = filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(strings.TrimPrefix(name, root+string(filepath.Separator)))
		if entry.IsDir() {
			if entry.Name() == "testdata" || entry.Name() == "node_modules" || strings.HasPrefix(entry.Name(), ".") || rel == "docs" || rel == "testing" || rel == "stubs" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		dir := path.Dir(rel)
		if packages[dir] == nil {
			packages[dir] = map[string][]byte{}
		}
		packages[dir][rel] = raw
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, files := range packages {
		for _, finding := range personalStateFindings(t, files) {
			t.Error(finding)
		}
	}
}

func TestPersonalStateRuleDetectsActorIDs(t *testing.T) {
	for name, tc := range map[string]struct {
		body string
		want bool
	}{
		"direct":           {"func F(ctx context.Context, w W) { w.Shell(ctx, uint(scope.From(ctx).Actor.ID), nil) }", true},
		"variable":         {"func F(ctx context.Context, w W) { id := uint(scope.From(ctx).Actor.ID); w.Visit(ctx, id, \"a\") }", true},
		"actor variable":   {"func F(ctx context.Context, i I) { actor := scope.From(ctx).Actor; i.Unread(ctx, uint(actor.ID)) }", true},
		"helper":           {"func id(ctx context.Context) uint { return uint(scope.From(ctx).Actor.ID) }\nfunc F(ctx context.Context, d D) { d.ForUser(ctx, id(ctx)) }", true},
		"personal account": {"func F(ctx context.Context, w W) { id, _ := corehttp.PersonalAccount(ctx); w.Shell(ctx, id, nil) }", false},
		"other call":       {"func F(ctx context.Context, s S) { s.Active(ctx, scope.From(ctx).Actor.ID) }", false},
		"signed-in helper": {"func signedIn(ctx context.Context) (uint, error) { actor := scope.From(ctx).Actor; return uint(actor.ID), nil }\nfunc F(ctx context.Context, w W) { id, _ := signedIn(ctx); w.Pin(ctx, id, \"a\", nil) }", true},
	} {
		t.Run(name, func(t *testing.T) {
			got := personalStateFindings(t, map[string][]byte{"p/p.go": []byte("package p\n" + tc.body + "\n")})
			if (len(got) > 0) != tc.want {
				t.Fatalf("findings = %v, want %v", got, tc.want)
			}
		})
	}
}

// personalStateFindings reports, in one package's files, personal-state
// calls whose arguments read Actor.ID directly, through a variable assigned
// from it (or from an actor), or through a package function that returns it.
// http.PersonalAccount is the one function allowed to return it.
func personalStateFindings(t *testing.T, files map[string][]byte) []string {
	t.Helper()
	fset := token.NewFileSet()
	type function struct {
		rel  string
		decl *ast.FuncDecl
	}
	var functions []function
	for rel, raw := range files {
		file, err := parser.ParseFile(fset, rel, raw, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
				functions = append(functions, function{rel, fn})
			}
		}
	}
	text := func(node ast.Node) string {
		var out bytes.Buffer
		_ = printer.Fprint(&out, fset, node)
		return out.String()
	}
	helpers := map[string]bool{}
	readsID := func(expr string, actors, tainted map[string]bool) bool {
		if strings.Contains(expr, "Actor.ID") {
			return true
		}
		for name := range actors {
			if strings.Contains(expr, name+".ID") {
				return true
			}
		}
		for name := range tainted {
			if personalIdent(expr, name) {
				return true
			}
		}
		for name := range helpers {
			if personalIdent(expr, name) && strings.Contains(expr, name+"(") {
				return true
			}
		}
		return false
	}
	// analyse runs the local taint over fn; it reports whether a return
	// value reads Actor.ID and every personal-state call keyed by it.
	analyse := func(rel string, fn *ast.FuncDecl) (bool, []string) {
		actors, tainted := map[string]bool{}, map[string]bool{}
		returns := false
		var findings []string
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				for i, rhs := range n.Rhs {
					value := text(rhs)
					for j, lhs := range n.Lhs {
						id, ok := lhs.(*ast.Ident)
						if !ok || len(n.Rhs) > 1 && i != j {
							continue
						}
						if strings.HasSuffix(value, ".Actor") {
							actors[id.Name] = true
						} else if readsID(value, actors, tainted) {
							tainted[id.Name] = true
						}
					}
				}
			case *ast.ReturnStmt:
				for _, result := range n.Results {
					returns = returns || readsID(text(result), actors, tainted)
				}
			case *ast.CallExpr:
				selector, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || !personalStateCalls[selector.Sel.Name] {
					return true
				}
				for _, arg := range n.Args {
					if readsID(text(arg), actors, tainted) {
						findings = append(findings, fmt.Sprintf("%s:%d: %s is keyed by Actor.ID; use http.PersonalAccount (ADR-23 R59.9)", rel, fset.Position(n.Pos()).Line, selector.Sel.Name))
						break
					}
				}
			}
			return true
		})
		return returns, findings
	}
	for changed := true; changed; {
		changed = false
		for _, fn := range functions {
			if fn.rel == "http/identity.go" && fn.decl.Name.Name == "PersonalAccount" || helpers[fn.decl.Name.Name] {
				continue
			}
			if returns, _ := analyse(fn.rel, fn.decl); returns {
				helpers[fn.decl.Name.Name], changed = true, true
			}
		}
	}
	var findings []string
	for _, fn := range functions {
		if fn.rel == "http/identity.go" {
			continue
		}
		_, found := analyse(fn.rel, fn.decl)
		findings = append(findings, found...)
	}
	return findings
}

// personalIdent reports name as a whole identifier in expr.
func personalIdent(expr, name string) bool {
	for i := strings.Index(expr, name); i >= 0; {
		before := i == 0 || !personalIdentByte(expr[i-1])
		end := i + len(name)
		after := end == len(expr) || !personalIdentByte(expr[end])
		if before && after && (i == 0 || expr[i-1] != '.') {
			return true
		}
		next := strings.Index(expr[i+1:], name)
		if next < 0 {
			return false
		}
		i += next + 1
	}
	return false
}

func personalIdentByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}
