package testbench

import (
	"bytes"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/apppackages"
)

const bare = `package bootstrap

import contracts "github.com/gorazana/core/module"

// Modules holds the descriptors.
func Modules() []contracts.Module {
 return []contracts.Module{}
}

func ModuleKeys() []string { return []string{} }
`

func TestRegister(t *testing.T) {
	src := strings.Replace(bare, "// Modules", "import old \"example.com/old\"\n\n// Modules", 1)
	src = strings.Replace(src, "return []contracts.Module{}", "return []contracts.Module{\n old.Module(), // retain comment\n}", 1)
	src = strings.Replace(src, "return []string{}", `return []string{"old"}`, 1)
	registered, err := apppackages.Register([]byte(src), "example.com/new", "things", "things")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"// Modules holds", "old.Module(), // retain comment", "thingsmodule \"example.com/new\"", "thingsmodule.Module(),"} {
		if !strings.Contains(string(registered), want) {
			t.Errorf("missing %q in %s", want, registered)
		}
	}
	again, err := apppackages.Register(registered, "example.com/new", "things", "things")
	if err != nil || !bytes.Equal(registered, again) {
		t.Fatalf("repeated registration changed file: %v\n%s", err, again)
	}
	aliased, err := apppackages.Register([]byte(strings.Replace(bare, "// Modules", "import chosen \"example.com/new\"\n\n// Modules", 1)), "example.com/new", "things", "things")
	if err != nil || !strings.Contains(string(aliased), "chosen.Module()") || strings.Count(string(aliased), "example.com/new") != 1 {
		t.Fatalf("existing alias: %v\n%s", err, aliased)
	}
}

func TestRegisterRejectsUnexpectedSource(t *testing.T) {
	for _, src := range []string{"package !", strings.Replace(bare, "return []contracts.Module{}", "panic(1)", 1), strings.Replace(bare, "func Modules", "func Other", 1), strings.Replace(bare, "[]contracts.Module{}", "[]other.Module{}", 1)} {
		if _, err := apppackages.Register([]byte(src), "example.com/new", "new", "new"); err == nil {
			t.Errorf("unexpected success for %s", src)
		}
	}
}

func TestRegisterFromBareCoreAndCompactLiteral(t *testing.T) {
	sources := []string{
		strings.Replace(bare, "import contracts \"github.com/gorazana/core/module\"", "import (\n contracts \"github.com/gorazana/core/module\"\n)", 1),
		strings.Replace(strings.Replace(bare, "// Modules", "import (\"example.com/old\")\n// Modules", 1), "return []contracts.Module{}", "return []contracts.Module{old.Module() /*retain comma, comment*/}", 1),
	}
	for _, src := range sources {
		if strings.Contains(src, "old.Module()") {
			src = strings.Replace(src, "return []string{}", `return []string{"old"}`, 1)
		}
		updated, err := apppackages.Register([]byte(src), "example.com/alerts", "alert_rules", "alerts")
		if err != nil {
			t.Fatal(err)
		}
		repeated, err := apppackages.Register(updated, "example.com/alerts", "alert_rules", "alerts")
		if err != nil || !bytes.Equal(updated, repeated) {
			t.Fatalf("repeat changed result: %v\n%s", err, repeated)
		}
		if !strings.Contains(string(repeated), "alert_rulesmodule.Module(),") {
			t.Fatalf("no descriptor: %s", repeated)
		}
	}
}

func TestRegisterReservesExplicitPackageAliases(t *testing.T) {
	src := strings.Replace(bare, "// Modules", "import thingsmodule \"example.com/other/v2\"\n\n// Modules", 1)
	src = strings.Replace(src, "return []contracts.Module{}", "return []contracts.Module{thingsmodule.Module()}", 1)
	src = strings.Replace(src, "return []string{}", `return []string{"other"}`, 1)
	got, err := apppackages.Register([]byte(src), "example.com/new", "things", "things")
	if err != nil || !strings.Contains(string(got), "thingsmodule2.Module()") {
		t.Fatalf("conflicting name: %v\n%s", err, got)
	}
}

func TestRegisterRefusesUnresolvedImportedPackageName(t *testing.T) {
	src := strings.Replace(bare, "// Modules", "import \"example.com/other/v2\"\n\n// Modules", 1)
	src = strings.Replace(src, "return []contracts.Module{}", "return []contracts.Module{thingsmodule.Module()}", 1)
	src = strings.Replace(src, "return []string{}", `return []string{"other"}`, 1)
	input := []byte(src)
	// An unaliased external import can have a different package clause. The
	// composition editor has no authority to execute or resolve that package.
	if _, err := apppackages.Register(input, "example.com/new", "things", "things"); err == nil {
		t.Fatal("guessed an unresolved external constructor's import name")
	}
	if !bytes.Equal(input, []byte(src)) {
		t.Fatal("refused registration changed its source")
	}
}
