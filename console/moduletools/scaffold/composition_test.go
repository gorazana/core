package scaffold

import (
	"bytes"
	"go/format"
	"os"
	"path/filepath"
	"strconv"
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
	// Only the import, descriptor and matching constant key went; everything else stays.
	before, after := lineSet(source), lineSet(out)
	for line, count := range before {
		if after[line] != count && line != "\tnumberingmodule \""+compositionBase+"records/numbering\"" && line != "\t\tnumberingmodule.Module()," && line != "\t\t\"numbering\"," {
			t.Fatalf("line %q changed", line)
		}
	}
	if len(strings.Split(string(source), "\n"))-len(strings.Split(string(out), "\n")) != 3 {
		t.Fatal("removal must delete the import, descriptor and constant key")
	}
}

func TestAddCompositionAppendsAfterEveryModule(t *testing.T) {
	source := compositionInput(t)
	removed, err := RemoveComposition(source, compositionBase+"records/numbering")
	if err != nil {
		t.Fatal(err)
	}
	out, err := AddComposition(removed, compositionBase+"records/numbering", "numbering")
	if err != nil {
		t.Fatal(err)
	}
	compareGolden(t, "add_numbering", out)
	// Modules added one after another retain their explicit activation order.
	if !strings.Contains(string(out), "tasksmodule.Module(),\n\t\tnumberingmodule.Module(),\n\t}") {
		t.Fatalf("numbering not appended:\n%s", out)
	}
	then, err := AddComposition(out, compositionBase+"records/ledger", "ledger")
	if err != nil || !strings.Contains(string(then), "numberingmodule.Module(),\n\t\tledgermodule.Module(),\n\t}") {
		t.Fatalf("second addition not after the first: %v\n%s", err, then)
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
	restored, err := AddComposition(removed, compositionBase+"collaboration/tasks", "tasks")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restored, source) {
		t.Fatalf("round trip changed the file:\n%s", restored)
	}
	if _, err := AddComposition(source, compositionBase+"collaboration/tasks", "tasks"); err == nil {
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
	if !strings.Contains(string(out), "commentsmodule.Module(),\n\t\tnumberingmodule.Module(),") {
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
	source := compositionFixtureKeys(t, "package bootstrap\n\nimport (\n\t\"example.test/starter/core/module\"\n\t// first\n\tamodule \"example.test/starter/modules/a\"\n)\n\n"+
		"func Modules() []module.Module {\n\treturn []module.Module{\n\t\t// a comes first\n\t\tamodule.Module(), // inline\n\t}\n}\n", "aa")
	out, err := AddComposition(source, compositionBase+"b", "bb")
	if err != nil {
		t.Fatal(err)
	}
	want := compositionFixtureKeys(t, "package bootstrap\n\nimport (\n\t\"example.test/starter/core/module\"\n\t// first\n\tamodule \"example.test/starter/modules/a\"\n\tbbmodule \"example.test/starter/modules/b\"\n)\n\n"+
		"func Modules() []module.Module {\n\treturn []module.Module{\n\t\t// a comes first\n\t\tamodule.Module(), // inline\n\t\tbbmodule.Module(),\n\t}\n}\n", "aa", "bb")
	if !bytes.Equal(out, want) {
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
	source := compositionFixtureKeys(t, "package bootstrap\n\nimport (\n\t\"example.test/starter/core/module\"\n\tbmodule \"example.test/starter/modules/b\"\n\n\t// Access owns identity.\n\tamodule \"example.test/starter/modules/a\"\n)\n\n"+
		"func Modules() []module.Module {\n\treturn []module.Module{\n\t\tbmodule.Module(),\n\n\t\t// A issues references.\n\t\t// Second line.\n\t\tamodule.Module(),\n\n\t\t// Kept: describes the list end.\n\t}\n}\n", "bb", "aa")
	out, err := RemoveComposition(source, compositionBase+"a")
	if err != nil {
		t.Fatal(err)
	}
	want := compositionFixtureKeys(t, "package bootstrap\n\nimport (\n\t\"example.test/starter/core/module\"\n\tbmodule \"example.test/starter/modules/b\"\n)\n\n"+
		"func Modules() []module.Module {\n\treturn []module.Module{\n\t\tbmodule.Module(),\n\n\t\t// Kept: describes the list end.\n\t}\n}\n", "bb")
	if !bytes.Equal(out, want) {
		t.Fatalf("got:\n%s", out)
	}
}

// Review recheck: a section header directly after another descriptor heads
// several descriptors and stays; one after a blank line or the list start
// describes the descriptor below it and goes with it.
func TestRemoveCompositionKeepsSectionHeaders(t *testing.T) {
	source := compositionFixtureKeys(t, "package bootstrap\n\nimport (\n\t\"example.test/starter/core/module\"\n\tamodule \"example.test/starter/modules/a\"\n\tbmodule \"example.test/starter/modules/b\"\n\tcmodule \"example.test/starter/modules/c\"\n)\n\n"+
		"func Modules() []module.Module {\n\treturn []module.Module{\n\t\tamodule.Module(),\n\t\t// Records modules\n\t\tbmodule.Module(),\n\t\tcmodule.Module(),\n\t}\n}\n", "aa", "bb", "cc")
	out, err := RemoveComposition(source, compositionBase+"b")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "amodule.Module(),\n\t\t// Records modules\n\t\tcmodule.Module(),") {
		t.Fatalf("section header removed:\n%s", out)
	}
}

func compositionFixtureKeys(t *testing.T, source string, keys ...string) []byte {
	t.Helper()
	constants := make([]string, len(keys))
	for index, key := range keys {
		constants[index] = strconv.Quote(key)
	}
	value, err := format.Source([]byte(source + "\nfunc ModuleKeys() []string { return []string{" + strings.Join(constants, ", ") + "} }\n"))
	if err != nil {
		t.Fatal(err)
	}
	return value
}
