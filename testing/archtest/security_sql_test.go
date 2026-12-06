package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// providerTables are owned by the security and tenancy providers (ADR-23
// R42, R48): core issues no SQL naming them (C-6, R55).
var providerTables = []string{"permissions", "permission_role", "permission_user", "tenant_migrations"}

var providerTableSQL = regexp.MustCompile(`(?i)\b(from|join|into|update|table|exists)\s+["` + "`" + `]?(permissions|permission_role|permission_user|tenant_migrations)\b`)

func TestCoreIssuesNoSQLAgainstProviderTables(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var findings []string
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator)))
		if entry.IsDir() {
			switch {
			case entry.Name() == "testdata" || entry.Name() == "node_modules" || strings.HasPrefix(entry.Name(), "."):
				return filepath.SkipDir
			case rel == "docs" || rel == "testing" || rel == "stubs":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.BasicLit:
				if n.Kind == token.STRING {
					if value, err := strconv.Unquote(n.Value); err == nil && providerTableSQL.MatchString(value) {
						findings = append(findings, rel+": "+value)
					}
				}
			case *ast.CallExpr:
				selector, ok := n.Fun.(*ast.SelectorExpr)
				if !ok || selector.Sel.Name != "Table" || len(n.Args) == 0 {
					return true
				}
				if literal, ok := n.Args[0].(*ast.BasicLit); ok {
					value, _ := strconv.Unquote(literal.Value)
					for _, table := range providerTables {
						if value == table {
							findings = append(findings, rel+": Table("+value+")")
						}
					}
				}
			case *ast.FuncDecl:
				if n.Name.Name != "TableName" || n.Body == nil {
					return true
				}
				ast.Inspect(n.Body, func(inner ast.Node) bool {
					if literal, ok := inner.(*ast.BasicLit); ok {
						value, _ := strconv.Unquote(literal.Value)
						for _, table := range providerTables {
							if value == table {
								findings = append(findings, rel+": TableName "+value)
							}
						}
					}
					return true
				})
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 0 {
		t.Fatalf("core names provider-owned tables in SQL:\n%s", strings.Join(findings, "\n"))
	}
}

func TestProviderTableSQLPatternRecognisesStatements(t *testing.T) {
	for _, statement := range []string{"SELECT id FROM permissions", "DELETE FROM permission_role WHERE id = 1", "insert into `permission_user` values (1)", "DROP TABLE tenant_migrations", "JOIN permissions p ON p.id = r.permission_id"} {
		if !providerTableSQL.MatchString(statement) {
			t.Errorf("not recognised: %s", statement)
		}
	}
	for _, text := range []string{"core.permissions.invalid_name", "permissions", "the permissions of a role"} {
		if providerTableSQL.MatchString(text) {
			t.Errorf("false positive: %s", text)
		}
	}
}
