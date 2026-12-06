package scaffold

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

const explicitComposition = `package bootstrap

import (
	odd "example.test/library/v2"
	"github.com/gorazana/core/module"
	kernel "github.com/gorazana/core/providers"
)

func Modules() []module.Module {
	return []module.Module{
		kernel.Module(kernel.Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: Retained()}),
		odd.Module(), // the import name is not the module key
	}
}

// Keep explicit keys independent of constructor effects.
func ModuleKeys() []string {
	return []string{
		"core",
		"notes",
	}
}
`

func scaffoldKeys(t *testing.T, source []byte) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "bootstrap/modules.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Name.Name != "ModuleKeys" || function.Recv != nil {
			continue
		}
		if function.Body == nil || len(function.Body.List) != 1 {
			t.Fatal("keys must not construct descriptors")
		}
		returned, ok := function.Body.List[0].(*ast.ReturnStmt)
		if !ok || len(returned.Results) != 1 {
			t.Fatal("keys must have one explicit return")
		}
		list, ok := returned.Results[0].(*ast.CompositeLit)
		if !ok {
			t.Fatal("keys are not explicit")
		}
		keys := []string{}
		for _, element := range list.Elts {
			literal, ok := element.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				t.Fatal("key is not a string constant")
			}
			key, err := strconv.Unquote(literal.Value)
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

func TestScaffoldMaintainsExplicitKeys(t *testing.T) {
	source := []byte(explicitComposition)
	before := bytes.Clone(source)
	added, err := AddComposition(source, "example.test/alerts", "alerts")
	if err != nil {
		t.Fatal(err)
	}
	if got := scaffoldKeys(t, added); !reflect.DeepEqual(got, []string{"core", "notes", "alerts"}) {
		t.Fatalf("added keys = %v", got)
	}
	removed, err := RemoveComposition(added, "example.test/library/v2")
	if err != nil {
		t.Fatal(err)
	}
	if got := scaffoldKeys(t, removed); !reflect.DeepEqual(got, []string{"core", "alerts"}) {
		t.Fatalf("remaining keys = %v", got)
	}
	if !strings.Contains(string(removed), "Keep explicit keys independent of constructor effects.") || !bytes.Equal(source, before) {
		t.Fatal("key editing changed unrelated text or caller bytes")
	}
	restored, err := RemoveComposition(added, "example.test/alerts")
	if err != nil || !bytes.Equal(restored, source) {
		t.Fatalf("add/remove changed existing composition: %v\n%s", err, restored)
	}
	moved, err := MoveComposition(source, "example.test/library/v2", "example.test/renamed/v3")
	if err != nil || !reflect.DeepEqual(scaffoldKeys(t, moved), []string{"core", "notes"}) {
		t.Fatalf("move changed module identity: %v", err)
	}
}

func TestScaffoldRejectsUnknownOrInconsistentKeys(t *testing.T) {
	const keyFunction = `func ModuleKeys() []string {
	return []string{
		"core",
		"notes",
	}
}`
	for name, replacement := range map[string]string{
		"missing":       "",
		"short":         `func ModuleKeys() []string { return []string{"core"} }`,
		"duplicate":     `func ModuleKeys() []string { return []string{"core", "core"} }`,
		"wrong core":    `func ModuleKeys() []string { return []string{"notes", "core"} }`,
		"reserved":      `func ModuleKeys() []string { return []string{"core", "config"} }`,
		"computed":      `func ModuleKeys() []string { return allKeys() }`,
		"side effects":  `func ModuleKeys() []string { _ = Modules(); return []string{"core", "notes"} }`,
		"named result":  `func ModuleKeys() (keys []string) { return []string{"core", "notes"} }`,
		"parameter":     `func ModuleKeys(extra string) []string { return []string{"core", "notes"} }`,
		"variable":      `var ModuleKeys = func() []string { return []string{"core", "notes"} }`,
		"shadowed type": "type string int\n" + keyFunction,
		"two functions": keyFunction + "\n" + keyFunction,
	} {
		t.Run(name, func(t *testing.T) {
			source := []byte(strings.Replace(explicitComposition, keyFunction, replacement, 1))
			if bytes.Equal(source, []byte(explicitComposition)) {
				t.Fatal("negative control did not change fixture")
			}
			before := bytes.Clone(source)
			if _, err := AddComposition(source, "example.test/alerts", "alerts"); err == nil || !strings.Contains(err.Error(), "ModuleKeys") {
				t.Fatalf("unsafe key list accepted on add: %v", err)
			}
			if _, err := RemoveComposition(source, "example.test/library/v2"); err == nil || !strings.Contains(err.Error(), "ModuleKeys") {
				t.Fatalf("unsafe key list accepted on remove: %v", err)
			}
			if !bytes.Equal(source, before) {
				t.Fatal("refusal changed caller bytes")
			}
		})
	}
	if _, err := AddComposition([]byte(explicitComposition), "example.test/collision", "notes"); err == nil {
		t.Fatal("duplicate key with a different import accepted")
	}
}

func TestScaffoldCreatesOnlyKnownKeys(t *testing.T) {
	for name, source := range map[string]string{
		"empty": "package bootstrap\nimport \"github.com/gorazana/core/module\"\nfunc Modules() []module.Module { return []module.Module{} }\n",
		"core":  strings.Replace(strings.Replace(explicitComposition, "\todd \"example.test/library/v2\"\n", "", 1), "\t\todd.Module(), // the import name is not the module key\n", "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if name == "core" {
				source = source[:strings.Index(source, "// Keep explicit keys")]
			}
			added, err := AddComposition([]byte(source), "example.test/library/v2", "notes")
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"notes"}
			if name == "core" {
				want = []string{"core", "notes"}
			}
			if got := scaffoldKeys(t, added); !reflect.DeepEqual(got, want) {
				t.Fatalf("created keys = %v, want %v", got, want)
			}
		})
	}
}

func TestScaffoldRefusesCreatingKeysWithShadowedString(t *testing.T) {
	source := []byte("package bootstrap\nimport \"github.com/gorazana/core/module\"\ntype string int\nfunc Modules() []module.Module { return []module.Module{} }\n")
	before := bytes.Clone(source)
	if _, err := AddComposition(source, "example.test/library/v2", "notes"); err == nil || !strings.Contains(err.Error(), "ModuleKeys") {
		t.Fatalf("created an invalid string-key function: %v", err)
	}
	if !bytes.Equal(source, before) {
		t.Fatal("refusal changed caller bytes")
	}
}
