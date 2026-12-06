package apppackages

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestCompositionRegistersUpdatesAndRemovesStaticStandinInputs(t *testing.T) {
	source := []byte(compositionWithCore)
	capabilities := []string{"tenancy.database", "security.current_identity"}
	packages := []string{"beta", "alpha"}
	registered, err := RegisterStandins(source, capabilities, packages, []string{"beta"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`standins "github.com/gorazana/core/testbench/standins"`,
		`standins.Module(standins.Config{`,
		`Capabilities:   []string{"security.current_identity", "tenancy.database"}`,
		`Packages:       []string{"alpha", "beta"}`,
		`TenantPackages: []string{"beta"}`,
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
	if capabilities[0] != "tenancy.database" || packages[0] != "beta" || !bytes.Equal(source, []byte(compositionWithCore)) {
		t.Fatal("static registration mutated caller inputs")
	}
	again, err := RegisterStandins(registered, capabilities, packages, []string{"beta"})
	if err != nil || !bytes.Equal(again, registered) {
		t.Fatalf("repeated static registration changed the source: %v\n%s", err, again)
	}
	updated, err := RegisterStandins(registered, []string{"security.current_identity"}, packages, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(updated), "tenancy.database") || !strings.Contains(string(updated), "TenantPackages: []string{}") {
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
	valid := `standins.Module(standins.Config{Capabilities: []string{"security.current_identity"}, Packages: []string{"invoices"}, TenantPackages: []string{}})`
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
		"missing field":    strings.Replace(valid, ", TenantPackages: []string{}", "", 1),
		"duplicate field":  strings.Replace(valid, "TenantPackages:", "Packages:", 1),
		"unknown field":    strings.Replace(valid, "Packages:", "Permissions:", 1),
		"nil list":         strings.Replace(valid, "[]string{}", "nil", 1),
		"computed list":    strings.Replace(valid, "[]string{}", "tenantPackages()", 1),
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
	registered, err := RegisterStandins([]byte(imported), []string{"security.current_identity"}, []string{"invoices"}, nil)
	if err != nil || !strings.Contains(string(registered), "chosen.Module(chosen.Config{") {
		t.Fatalf("existing stand-in import alias lost: %v\n%s", err, registered)
	}
	reserved := strings.Replace(compositionBare, "// Modules", "const standins = true\n\n// Modules", 1)
	registered, err = RegisterStandins([]byte(reserved), nil, nil, nil)
	if err != nil || !strings.Contains(string(registered), "standins2.Module(standins2.Config{") {
		t.Fatalf("stand-in alias shadowed a declaration: %v\n%s", err, registered)
	}
	if _, err := ReadComposition(registered); err != nil {
		t.Fatal(err)
	}
}
