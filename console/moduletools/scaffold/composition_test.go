package scaffold

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const compositionBase = "example.test/starter/modules/"

func compositionInput(t *testing.T) []byte {
	t.Helper()
	source, err := os.ReadFile(filepath.Join("testdata", "composition", "modules.go.input"))
	if err != nil {
		t.Fatal(err)
	}
	return source
}

// compareGolden compares with testdata/composition/<name>.golden; refresh
// with UPDATE_GOLDEN=1 and review the diff with the code change.
func compareGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	file := filepath.Join("testdata", "composition", name+".golden")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(file, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s differs from its golden file:\n%s", name, got)
	}
}

// changedLines returns the lines removed from a and added in b, in order,
// assuming one contiguous edit region per change (enough for these files).
func lineSet(source []byte) map[string]int {
	out := map[string]int{}
	for _, line := range strings.Split(string(source), "\n") {
		out[line]++
	}
	return out
}

func TestRemoveCompositionGolden(t *testing.T) {
	source := compositionInput(t)
	out, err := RemoveComposition(source, compositionBase+"records/numbering")
	if err != nil {
		t.Fatal(err)
	}
	compareGolden(t, "remove_numbering", out)
	// Exactly the import and the descriptor line went; everything else stays.
	before, after := lineSet(source), lineSet(out)
	for line, count := range before {
		if after[line] != count && line != "\tnumberingmodule \""+compositionBase+"records/numbering\"" && line != "\t\tnumberingmodule.Module()," {
			t.Fatalf("line %q changed", line)
		}
	}
	if len(strings.Split(string(source), "\n"))-len(strings.Split(string(out), "\n")) != 2 {
		t.Fatal("removal must delete exactly two lines")
	}
}

func TestAddCompositionAppendsAfterEveryModule(t *testing.T) {
	source := compositionInput(t)
	removed, err := RemoveComposition(source, compositionBase+"records/numbering")
	if err != nil {
		t.Fatal(err)
	}
	out, err := AddComposition(removed, compositionBase+"records/numbering", "numbering", []string{"access", "tenancy"})
	if err != nil {
		t.Fatal(err)
	}
	compareGolden(t, "add_numbering", out)
	// After every module, base modules included, never right after its last
	// requirement: modules added one after another keep that order.
	if !strings.Contains(string(out), "tasksmodule.Module(),\n\t\tnumberingmodule.Module(),\n\t}") {
		t.Fatalf("numbering not appended:\n%s", out)
	}
	then, err := AddComposition(out, compositionBase+"records/ledger", "ledger", []string{"numbering"})
	if err != nil || !strings.Contains(string(then), "numberingmodule.Module(),\n\t\tledgermodule.Module(),\n\t}") {
		t.Fatalf("second addition not after the first: %v\n%s", err, then)
	}
	// A requirement that is not activated is refused: the list stays in
	// dependency order.
	if _, err := AddComposition(removed, compositionBase+"records/numbering", "numbering", []string{"access", "payroll"}); err == nil || !strings.Contains(err.Error(), "payroll") {
		t.Fatalf("missing requirement accepted: %v", err)
	}
}

// Removing the last module and adding it back gives back the original file
// byte for byte.
func TestCompositionRoundTrip(t *testing.T) {
	source := compositionInput(t)
	removed, err := RemoveComposition(source, compositionBase+"collaboration/tasks")
	if err != nil {
		t.Fatal(err)
	}
	restored, err := AddComposition(removed, compositionBase+"collaboration/tasks", "tasks", []string{"access", "jobs", "notifications", "tenancy"})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restored, source) {
		t.Fatalf("round trip with requirements changed the file:\n%s", restored)
	}
	appended, err := AddComposition(removed, compositionBase+"collaboration/tasks", "tasks", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(appended, source) {
		t.Fatalf("round trip changed the file:\n%s", appended)
	}
	if _, err := AddComposition(source, compositionBase+"collaboration/tasks", "tasks", nil); err == nil {
		t.Fatal("duplicate registration accepted")
	}
}

func TestMoveCompositionGolden(t *testing.T) {
	source := compositionInput(t)
	out, err := MoveComposition(source, compositionBase+"records/numbering", compositionBase+"finance/numbering")
	if err != nil {
		t.Fatal(err)
	}
	compareGolden(t, "move_numbering", out)
	if strings.Contains(string(out), "records/numbering") || !strings.Contains(string(out), `numberingmodule "example.test/starter/modules/finance/numbering"`) {
		t.Fatalf("import not moved:\n%s", out)
	}
	if strings.Index(string(out), "commentsmodule.Module(),\n\t\tnumberingmodule.Module(),") < 0 {
		t.Fatal("descriptor line moved")
	}
	if _, err := MoveComposition(source, compositionBase+"records/numbering", compositionBase+"records/reference"); err == nil {
		t.Fatal("move onto an existing import accepted")
	}
}

func TestRemoveCompositionRefusals(t *testing.T) {
	for name, source := range map[string]string{
		"missing import": "package bootstrap\nimport (\n\t\"example.test/starter/core/module\"\n)\nfunc Modules() []module.Module {\n\treturn []module.Module{\n\t}\n}\n",
		"missing descriptor": "package bootstrap\nimport (\n\t\"example.test/starter/core/module\"\n\tnumberingmodule \"example.test/starter/modules/records/numbering\"\n)\n" +
			"var _ = numberingmodule.Module\nfunc Modules() []module.Module {\n\treturn []module.Module{\n\t}\n}\n",
		"shared line": "package bootstrap\nimport (\n\t\"example.test/starter/core/module\"\n\tnumberingmodule \"example.test/starter/modules/records/numbering\"\n\tothermodule \"example.test/starter/modules/records/other\"\n)\n" +
			"func Modules() []module.Module {\n\treturn []module.Module{\n\t\tothermodule.Module(), numberingmodule.Module(),\n\t}\n}\n",
		"used elsewhere": "package bootstrap\nimport (\n\t\"example.test/starter/core/module\"\n\tnumberingmodule \"example.test/starter/modules/records/numbering\"\n)\n" +
			"var extra = numberingmodule.Module\nfunc Modules() []module.Module {\n\treturn []module.Module{\n\t\tnumberingmodule.Module(),\n\t}\n}\n",
		"no Modules": "package bootstrap\nimport (\n\t\"example.test/starter/core/module\"\n)\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := RemoveComposition([]byte(source), compositionBase+"records/numbering"); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestAddCompositionKeepsComments(t *testing.T) {
	source := []byte("package bootstrap\n\nimport (\n\t\"example.test/starter/core/module\"\n\t// first\n\tamodule \"example.test/starter/modules/a\"\n)\n\n" +
		"func Modules() []module.Module {\n\treturn []module.Module{\n\t\t// a comes first\n\t\tamodule.Module(), // inline\n\t}\n}\n")
	out, err := AddComposition(source, compositionBase+"b", "b", []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	want := "package bootstrap\n\nimport (\n\t\"example.test/starter/core/module\"\n\t// first\n\tamodule \"example.test/starter/modules/a\"\n\tbmodule \"example.test/starter/modules/b\"\n)\n\n" +
		"func Modules() []module.Module {\n\treturn []module.Module{\n\t\t// a comes first\n\t\tamodule.Module(), // inline\n\t\tbmodule.Module(),\n\t}\n}\n"
	if string(out) != want {
		t.Fatalf("got:\n%s", out)
	}
	back, err := RemoveComposition(out, compositionBase+"b")
	if err != nil || !bytes.Equal(back, source) {
		t.Fatalf("inverse failed: %v\n%s", err, back)
	}
}

// Review finding 8: a comment directly above a descriptor or an import
// belongs to it and goes with it; other comments stay.
func TestRemoveCompositionTakesLeadingComments(t *testing.T) {
	source := []byte("package bootstrap\n\nimport (\n\t\"example.test/starter/core/module\"\n\tbmodule \"example.test/starter/modules/b\"\n\n\t// Access owns identity.\n\tamodule \"example.test/starter/modules/a\"\n)\n\n" +
		"func Modules() []module.Module {\n\treturn []module.Module{\n\t\tbmodule.Module(),\n\n\t\t// A issues references.\n\t\t// Second line.\n\t\tamodule.Module(),\n\n\t\t// Kept: describes the list end.\n\t}\n}\n")
	out, err := RemoveComposition(source, compositionBase+"a")
	if err != nil {
		t.Fatal(err)
	}
	want := "package bootstrap\n\nimport (\n\t\"example.test/starter/core/module\"\n\tbmodule \"example.test/starter/modules/b\"\n)\n\n" +
		"func Modules() []module.Module {\n\treturn []module.Module{\n\t\tbmodule.Module(),\n\n\t\t// Kept: describes the list end.\n\t}\n}\n"
	if string(out) != want {
		t.Fatalf("got:\n%s", out)
	}
}

// Review recheck: a section header directly after another descriptor heads
// several descriptors and stays; one after a blank line or the list start
// describes the descriptor below it and goes with it.
func TestRemoveCompositionKeepsSectionHeaders(t *testing.T) {
	source := []byte("package bootstrap\n\nimport (\n\t\"example.test/starter/core/module\"\n\tamodule \"example.test/starter/modules/a\"\n\tbmodule \"example.test/starter/modules/b\"\n\tcmodule \"example.test/starter/modules/c\"\n)\n\n" +
		"func Modules() []module.Module {\n\treturn []module.Module{\n\t\tamodule.Module(),\n\t\t// Records modules\n\t\tbmodule.Module(),\n\t\tcmodule.Module(),\n\t}\n}\n")
	out, err := RemoveComposition(source, compositionBase+"b")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "amodule.Module(),\n\t\t// Records modules\n\t\tcmodule.Module(),") {
		t.Fatalf("section header removed:\n%s", out)
	}
}
