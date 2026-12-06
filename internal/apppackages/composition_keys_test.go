package apppackages

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func compositionKeysForTest(t *testing.T, source []byte) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "bootstrap/modules.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Recv != nil || function.Name.Name != "ModuleKeys" {
			continue
		}
		if function.Body == nil || len(function.Body.List) != 1 {
			t.Fatal("ModuleKeys must return constants without constructing descriptors")
		}
		statement, ok := function.Body.List[0].(*ast.ReturnStmt)
		if !ok || len(statement.Results) != 1 {
			t.Fatal("ModuleKeys must have one explicit return")
		}
		list, ok := statement.Results[0].(*ast.CompositeLit)
		if !ok {
			t.Fatal("ModuleKeys must return an explicit literal")
		}
		keys := []string{}
		for _, element := range list.Elts {
			value, ok := element.(*ast.BasicLit)
			if !ok || value.Kind != token.STRING {
				t.Fatal("ModuleKeys must contain string constants only")
			}
			key, err := strconv.Unquote(value.Value)
			if err != nil {
				t.Fatal(err)
			}
			keys = append(keys, key)
		}
		return keys
	}
	t.Fatal("ModuleKeys is missing")
	return nil
}

func TestCompositionMaintainsKeysInExplicitOrder(t *testing.T) {
	source := []byte(compositionWithCore)
	before := bytes.Clone(source)
	updated, err := Register(source, "example.com/gamma/v2", "event_bus", "events")
	if err != nil {
		t.Fatal(err)
	}
	if got := compositionKeysForTest(t, updated); !reflect.DeepEqual(got, []string{"alpha", "core", "beta", "event_bus"}) {
		t.Fatalf("registered keys = %v", got)
	}
	repeated, err := Register(updated, "example.com/gamma/v2", "event_bus", "events")
	if err != nil || !bytes.Equal(repeated, updated) {
		t.Fatalf("repeat changed keys: %v", err)
	}
	removed, err := Unregister(updated, "example.com/alpha")
	if err != nil {
		t.Fatal(err)
	}
	if got := compositionKeysForTest(t, removed); !reflect.DeepEqual(got, []string{"core", "beta", "event_bus"}) {
		t.Fatalf("removed keys = %v", got)
	}
	if !strings.Contains(string(removed), "// These keys have no constructor side effects.") {
		t.Fatal("key editing removed an unrelated comment")
	}
	if !bytes.Equal(source, before) {
		t.Fatal("key editing changed the caller's bytes")
	}
}

func TestCompositionCreatesKeysOnlyFromExplicitlyKnownIdentity(t *testing.T) {
	const empty = "package bootstrap\nimport \"github.com/gorazana/core/module\"\nfunc Modules() []module.Module { return []module.Module{} }\n"
	updated, err := Register([]byte(empty), "example.com/renamed/v3", "events", "eventsapi")
	if err != nil {
		t.Fatal(err)
	}
	if got := compositionKeysForTest(t, updated); !reflect.DeepEqual(got, []string{"events"}) {
		t.Fatalf("synthesized keys = %v", got)
	}
	unknown := strings.Replace(empty, "import ", "import odd \"example.com/unknown\"\nimport ", 1)
	unknown = strings.Replace(unknown, "[]module.Module{}", "[]module.Module{odd.Module()}", 1)
	if _, err := Register([]byte(unknown), "example.com/new", "new", "new"); err == nil || !strings.Contains(err.Error(), "ModuleKeys") {
		t.Fatalf("guessed an unknown descriptor key: %v", err)
	}
	if _, err := Unregister([]byte(unknown), "example.com/unknown"); err == nil || !strings.Contains(err.Error(), "ModuleKeys") {
		t.Fatalf("removed an unknown key without a located diagnostic: %v", err)
	}
}

func TestCompositionRejectsUnsafeKeyListsWithoutMutation(t *testing.T) {
	const original = "func ModuleKeys() []string { return []string{} }"
	base := strings.Replace(compositionBare, original, "", 1)
	for name, keys := range map[string]string{
		"count":         `func ModuleKeys() []string { return []string{"extra"} }`,
		"computed":      `func ModuleKeys() []string { return keys() }`,
		"constructor":   `func ModuleKeys() []string { _ = Modules(); return []string{} }`,
		"named result":  `func ModuleKeys() (out []string) { return []string{} }`,
		"parameter":     `func ModuleKeys(enabled bool) []string { return []string{} }`,
		"wrong type":    `func ModuleKeys() []int { return []int{} }`,
		"variable":      `var ModuleKeys = func() []string { return []string{} }`,
		"duplicate":     original + "\n" + original,
		"shadow string": "type string int\n" + original,
	} {
		t.Run(name, func(t *testing.T) {
			source := []byte(base + "\n" + keys + "\n")
			before := bytes.Clone(source)
			if _, err := Register(source, "example.com/alerts", "alerts", "alerts"); err == nil || !strings.Contains(err.Error(), "bootstrap/modules.go") {
				t.Fatalf("accepted unsafe key function: %v", err)
			}
			if !bytes.Equal(source, before) {
				t.Fatal("refusal mutated source")
			}
		})
	}
}

func TestCompositionRejectsIncorrectDescriptorKeyIdentity(t *testing.T) {
	source := []byte(compositionWithCore)
	for name, edit := range map[string]func(string) string{
		"Core position": func(s string) string {
			return strings.Replace(s, `"alpha", "core", "beta"`, `"core", "alpha", "beta"`, 1)
		},
		"reserved": func(s string) string {
			return strings.Replace(s, `"alpha", "core", "beta"`, `"config", "core", "beta"`, 1)
		},
		"duplicate": func(s string) string {
			return strings.Replace(s, `"alpha", "core", "beta"`, `"alpha", "core", "alpha"`, 1)
		},
		"dynamic": func(s string) string {
			return strings.Replace(s, `"alpha", "core", "beta"`, `alpha.Name(), "core", "beta"`, 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			input := []byte(edit(string(source)))
			if bytes.Equal(input, source) {
				t.Fatal("negative control did not alter the source")
			}
			if _, err := Register(input, "example.com/new", "new", "new"); err == nil {
				t.Fatal("accepted inconsistent ModuleKeys")
			}
			if _, err := Unregister(input, "example.com/alpha"); err == nil {
				t.Fatal("removed from inconsistent ModuleKeys")
			}
		})
	}
	if _, err := Register(source, "example.com/alpha", "renamed", "alpha"); err == nil {
		t.Fatal("existing descriptor was silently renamed")
	}
	if _, err := Register(source, "example.com/new", "beta", "new"); err == nil {
		t.Fatal("new descriptor reused an existing key")
	}
}
