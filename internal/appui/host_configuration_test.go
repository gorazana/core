package appui

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestHostConfigurationUsesBoundApplication(t *testing.T) {
	for _, alias := range []string{"foundation", "contractsfoundation"} {
		t.Run(alias, func(t *testing.T) {
			source := []byte("package bootstrap\nimport " + alias + " \"github.com/goravel/framework/contracts/foundation\"\nfunc configureFor(app " + alias + ".Application) error {\n customSetup(app)\n return nil\n}\n")
			before := bytes.Clone(source)
			got, err := addHostConfiguration(source)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(source, before) || !bytes.Contains(got, []byte("customSetup(app)")) {
				t.Fatal("configuration edit mutated its input or lost application setup")
			}
			file, err := parser.ParseFile(token.NewFileSet(), "app.go", got, parser.AllErrors)
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			ast.Inspect(file, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				name, ok := call.Fun.(*ast.Ident)
				if !ok || name.Name != "configureUI" {
					return true
				}
				calls++
				if len(call.Args) != 1 {
					t.Fatal("UI configuration lost its owning application")
				}
				app, ok := call.Args[0].(*ast.Ident)
				if !ok || app.Name != "app" {
					t.Fatal("UI configuration selected another application")
				}
				return true
			})
			if calls != 1 || strings.Index(string(got), "configureUI(app)") < strings.Index(string(got), "customSetup(app)") {
				t.Fatal("configuration must run exactly once after the existing hook setup")
			}
			again, err := addHostConfiguration(got)
			if err != nil || !bytes.Equal(got, again) {
				t.Fatalf("application-bound configuration is not idempotent: %v", err)
			}
		})
	}
}

func TestHostConfigurationRejectsUnprovedApplicationHooks(t *testing.T) {
	const imported = "package bootstrap\nimport foundation \"github.com/goravel/framework/contracts/foundation\"\n"
	for name, source := range map[string]string{
		"old global hook":   imported + "func configureFor(){ uihttp.Reset() }",
		"foreign type":      "package bootstrap\nimport foundation \"example.test/foundation\"\nfunc configureFor(app foundation.Application) error { return nil }",
		"pointer type":      imported + "func configureFor(app *foundation.Application) error { return nil }",
		"different input":   imported + "func configureFor(other foundation.Application) error { return nil }",
		"two inputs":        imported + "func configureFor(app, other foundation.Application) error { return nil }",
		"early success":     imported + "func configureFor(app foundation.Application) error { if ready { return nil }; return nil }",
		"no success return": imported + "func configureFor(app foundation.Application) error { return setup(app) }",
		"wrong app":         imported + "func configureFor(app foundation.Application) error { if err := configureUI(other); err != nil { return err }; return nil }",
		"old UI call":       imported + "func configureFor(app foundation.Application) error { if err := configureUI(); err != nil { return err }; return nil }",
		"duplicate UI":      imported + "func configureFor(app foundation.Application) error { if err := configureUI(app); err != nil { return err }; if err := configureUI(app); err != nil { return err }; return nil }",
		"nested UI":         imported + "func configureFor(app foundation.Application) error { if ready { if err := configureUI(app); err != nil { return err } }; return nil }",
		"reassigned app":    imported + "func configureFor(app foundation.Application) error { app = other; return nil }",
		"escaped app":       imported + "func configureFor(app foundation.Application) error { changeApplication(&app); return nil }",
		"import alias":      "package bootstrap\nimport foundation \"github.com/goravel/framework/contracts/foundation\"\nimport configureUI \"example.test/custom\"\nfunc configureFor(app foundation.Application) error { return nil }",
		"method hook":       imported + "type other struct{}; func (other) configureFor(app foundation.Application) error { return nil }",
	} {
		t.Run(name, func(t *testing.T) {
			input := []byte(source)
			before := bytes.Clone(input)
			if got, err := addHostConfiguration(input); err == nil || len(got) != 0 {
				t.Fatal("unproved application hook was accepted")
			}
			if !bytes.Equal(input, before) {
				t.Fatal("rejected configuration edit changed input bytes")
			}
		})
	}
}
