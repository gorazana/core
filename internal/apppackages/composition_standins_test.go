package apppackages

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCompositionRegistersUpdatesAndRemovesStaticStandinInputs(t *testing.T) {
	source := []byte(compositionWithCore)
	capabilities := []string{"workspace.tenants", "security.identity"}
	packages := []string{"beta", "alpha"}
	registered, err := RegisterStandins(source, capabilities, packages)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`standins "github.com/gorazana/core/testbench/standins"`,
		`standins.Module(standins.Config{`,
		`Capabilities: []string{"security.identity", "workspace.tenants"}`,
		`Packages:     []string{"alpha", "beta"}`,
		`kernel.Module(kernel.Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: Retained()}), // keep explicit Core inputs`,
		`alpha.Module(), // keep first application package`,
	} {
		if !strings.Contains(string(registered), want) {
			t.Errorf("missing %q in %s", want, registered)
		}
	}
	parsed, err := parseComposition(registered, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, keys, err := compositionKeys(parsed)
	if err != nil || !slices.Equal(keys, []string{"alpha", "core", "beta", "testbench"}) {
		t.Fatalf("static descriptor identity list = %v, %v", keys, err)
	}
	if capabilities[0] != "workspace.tenants" || packages[0] != "beta" || !bytes.Equal(source, []byte(compositionWithCore)) {
		t.Fatal("static registration mutated caller inputs")
	}
	again, err := RegisterStandins(registered, capabilities, packages)
	if err != nil || !bytes.Equal(again, registered) {
		t.Fatalf("repeated static registration changed the source: %v\n%s", err, again)
	}
	updated, err := RegisterStandins(registered, []string{"security.identity"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(updated), "workspace.tenants") || !strings.Contains(string(updated), "Packages:     []string{}") {
		t.Fatalf("old fixture inputs survived replacement: %s", updated)
	}
	activations, err := ReadComposition(updated)
	if err != nil || len(activations) != 3 || activations[2] != (Activation{ImportPath: compositionStandinsPath, Alias: "standins"}) {
		t.Fatalf("static descriptor activations = %v, %v", activations, err)
	}
	updated, err = Register(updated, "example.com/gamma", "gamma", "gamma")
	if err != nil {
		t.Fatal(err)
	}
	removed, err := Unregister(updated, compositionStandinsPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(removed), "standins") || strings.Contains(string(removed), `"testbench"`) || !strings.Contains(string(removed), "gammamodule.Module()") || !strings.Contains(string(removed), "kernel.Module(kernel.Inputs{") {
		t.Fatalf("static descriptor removal crossed composition ownership: %s", removed)
	}
	if _, err := Register(source, compositionStandinsPath, "testbench", "standins"); err == nil {
		t.Fatal("argumentless registration accepted the static-input module")
	}
	outsideUse := append(bytes.Clone(registered), []byte("\nvar extra = standins.Config{}\n")...)
	if _, err := Unregister(outsideUse, compositionStandinsPath); err == nil {
		t.Fatal("static descriptor removal deleted an import used outside its descriptor")
	}
}

func TestCompositionRejectsComputedOrForeignStandinInputs(t *testing.T) {
	valid := `standins.Module(standins.Config{Capabilities: []string{}, Packages: []string{"invoices"}})`
	source := strings.Replace(compositionBare, "// Modules", `import standins "github.com/gorazana/core/testbench/standins"`+"\n\n// Modules", 1)
	source = strings.Replace(source, "return []contracts.Module{}", "return []contracts.Module{"+valid+"}", 1)
	source = strings.Replace(source, "return []string{}", `return []string{"testbench"}`, 1)
	if _, err := ReadComposition([]byte(source)); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]string{
		"old constructor":  `standins.Module()`,
		"computed config":  `standins.Module(configure())`,
		"config variable":  `standins.Module(inputs)`,
		"wrong qualifier":  strings.Replace(valid, "standins.Config", "other.Config", 1),
		"wrong type":       strings.Replace(valid, "standins.Config", "standins.Inputs", 1),
		"extra argument":   strings.Replace(valid, "}})", "}}, nil)", 1),
		"missing field":    strings.Replace(valid, `, Packages: []string{"invoices"}`, "", 1),
		"duplicate field":  strings.Replace(valid, "Capabilities:", "Packages:", 1),
		"removed field":    strings.Replace(valid, "}})", "}, TenantPackages: []string{}})", 1),
		"unknown field":    strings.Replace(valid, "Packages:", "Permissions:", 1),
		"nil list":         strings.Replace(valid, "[]string{}", "nil", 1),
		"computed list":    strings.Replace(valid, "[]string{}", "capabilities()", 1),
		"wrong list type":  strings.Replace(valid, "[]string{}", "[]any{}", 1),
		"array":            strings.Replace(valid, "[]string{}", "[0]string{}", 1),
		"constant element": strings.Replace(valid, `"invoices"`, "packageKey", 1),
		"computed element": strings.Replace(valid, `"invoices"`, `"in" + "voices"`, 1),
		"indexed element":  strings.Replace(valid, `"invoices"`, `0: "invoices"`, 1),
		"pointer":          strings.Replace(valid, "standins.Config{", "&standins.Config{", 1),
		"ellipsis":         strings.TrimSuffix(valid, ")") + "...)",
	} {
		t.Run(name, func(t *testing.T) {
			input := strings.Replace(source, valid, call, 1)
			if _, err := ReadComposition([]byte(input)); err == nil {
				t.Fatalf("accepted %s: %s", name, call)
			}
		})
	}
	foreign := strings.Replace(source, compositionStandinsPath, "example.com/standins", 1)
	if _, err := ReadComposition([]byte(foreign)); err == nil {
		t.Fatal("unrelated package acquired the stand-in constructor shape")
	}
}

func TestCompositionStaticStandinsPreserveAndReserveImportAliases(t *testing.T) {
	imported := strings.Replace(compositionBare, "// Modules", `import chosen "github.com/gorazana/core/testbench/standins"`+"\n\n// Modules", 1)
	registered, err := RegisterStandins([]byte(imported), []string{"security.identity"}, []string{"invoices"})
	if err != nil || !strings.Contains(string(registered), "chosen.Module(chosen.Config{") {
		t.Fatalf("existing stand-in import alias lost: %v\n%s", err, registered)
	}
	reserved := strings.Replace(compositionBare, "// Modules", "const standins = true\n\n// Modules", 1)
	registered, err = RegisterStandins([]byte(reserved), nil, nil)
	if err != nil || !strings.Contains(string(registered), "standins2.Module(standins2.Config{") {
		t.Fatalf("stand-in alias shadowed a declaration: %v\n%s", err, registered)
	}
	if _, err := ReadComposition(registered); err != nil {
		t.Fatal(err)
	}
}

// ADR-23 R60.10: a bench made before v0.9.0 is refused with one instruction,
// and no edit is produced.
func TestCompositionRefusesTheRemovedBenchField(t *testing.T) {
	valid := `standins.Module(standins.Config{Capabilities: []string{}, Packages: []string{"invoices"}})`
	old := `standins.Module(standins.Config{Capabilities: []string{}, TenantPackages: []string{"invoices"}, Packages: []string{"invoices"}})`
	source := strings.Replace(compositionBare, "// Modules", `import standins "github.com/gorazana/core/testbench/standins"`+"\n\n// Modules", 1)
	source = strings.Replace(source, "return []contracts.Module{}", "return []contracts.Module{"+old+"}", 1)
	source = strings.Replace(source, "return []string{}", `return []string{"testbench"}`, 1)
	before := []byte(source)
	const want = "bootstrap/modules.go testbench descriptor uses the removed TenantPackages field (ADR-23 R60.10); recreate the bench"
	if _, err := ReadComposition(before); err == nil || err.Error() != want {
		t.Fatalf("ReadComposition = %v; want %q", err, want)
	}
	for name, edit := range map[string]func() ([]byte, error){
		"register stand-ins": func() ([]byte, error) { return RegisterStandins(before, nil, []string{"invoices"}) },
		"register a package": func() ([]byte, error) { return Register(before, "example.com/gamma", "gamma", "gamma") },
		"unregister":         func() ([]byte, error) { return Unregister(before, compositionStandinsPath) },
	} {
		if out, err := edit(); err == nil || out != nil {
			t.Fatalf("%s accepted the old bench: %v", name, err)
		}
	}
	if string(before) != source {
		t.Fatal("the refused composition was changed")
	}
	if _, err := ReadComposition([]byte(strings.Replace(source, old, valid, 1))); err != nil {
		t.Fatal(err)
	}
}

// ADR-23 R60.10: only the refusal names the removed bench field.
func TestNoToolingNamesTheRemovedBenchField(t *testing.T) {
	var found []string
	for _, dir := range []string{".", "../../.github/scripts"} {
		files, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			name := file.Name()
			if file.IsDir() || strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, "test_") {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.Contains(line, "TenantPackages") {
					found = append(found, name+": "+strings.TrimSpace(line))
				}
			}
		}
	}
	if !slices.Equal(found, []string{`composition.go: const removedStandinField = "TenantPackages"`}) {
		t.Fatalf("TenantPackages is named outside the refusal: %q", found)
	}
}
