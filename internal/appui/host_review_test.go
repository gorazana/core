package appui

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

const reviewHookImport = "package bootstrap\nimport foundation \"github.com/goravel/framework/contracts/foundation\"\n"

func TestHostReviewParenthesizedUIIsNotDuplicated(t *testing.T) {
	source := []byte(reviewHookImport + "func configureFor(app foundation.Application) error { if err := (configureUI)(app); err != nil { return err }; return nil }")
	before := bytes.Clone(source)
	got, err := addHostConfiguration(source)
	if !bytes.Equal(source, before) {
		t.Fatal("input changed")
	}
	if err != nil {
		return // Conservatively preserve an unrecognized custom hook.
	}
	file, err := parser.ParseFile(token.NewFileSet(), "app.go", got, 0)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	ast.Inspect(file, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			if name, ok := ast.Unparen(call.Fun).(*ast.Ident); ok && name.Name == "configureUI" {
				calls++
			}
		}
		return true
	})
	if calls != 1 {
		t.Fatalf("valid existing UI configuration became %d calls:\n%s", calls, got)
	}
}

func TestHostReviewRejectsConfigureUIShadow(t *testing.T) {
	for name, hook := range map[string]string{
		"named result": "func configureFor(app foundation.Application) (configureUI error) { return nil }",
		"local type":   "func configureFor(app foundation.Application) error { type configureUI func(foundation.Application) error; return nil }",
	} {
		t.Run(name, func(t *testing.T) {
			source := []byte(reviewHookImport + hook)
			before := bytes.Clone(source)
			if got, err := addHostConfiguration(source); err == nil {
				t.Fatalf("inserted call resolves to a local declaration, not the UI helper:\n%s", got)
			}
			if !bytes.Equal(source, before) {
				t.Fatal("input changed")
			}
		})
	}
}

func TestHostReviewRejectsOtherAppWrites(t *testing.T) {
	for name, hook := range map[string]string{
		"captured assignment": "func configureFor(app foundation.Application) error { func(){ app = other }(); return nil }",
		"range assignment":    "func configureFor(app foundation.Application) error { for _, app = range applications {} ; return nil }",
	} {
		t.Run(name, func(t *testing.T) {
			source := []byte(reviewHookImport + hook)
			before := bytes.Clone(source)
			if got, err := addHostConfiguration(source); err == nil {
				t.Fatalf("injected call can receive a different application:\n%s", got)
			}
			if !bytes.Equal(source, before) {
				t.Fatal("input changed")
			}
		})
	}
}
