package apppackages

import (
	"bytes"
	"go/format"
	"reflect"
	"strings"
	"testing"
)

const compositionBare = `package bootstrap

import contracts "github.com/gorazana/core/module"

// Modules lists packages in dependency order.
func Modules() []contracts.Module {
	return []contracts.Module{}
}

func ModuleKeys() []string { return []string{} }

// Keep this application helper and its path-like data.
const helperPath = "github.com/gorazana/tenancy"
`

const compositionWithCore = `package bootstrap

import (
    contracts "github.com/gorazana/core/module"
    kernel "github.com/gorazana/core/providers"
    alpha "example.com/alpha"
    beta "example.com/beta"
)

func Modules() []contracts.Module {
    return []contracts.Module{
        alpha.Module(), // keep first application package
        kernel.Module(kernel.Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: Retained()}), // keep explicit Core inputs
        beta.Module(),
    }
}

// These keys have no constructor side effects.
func ModuleKeys() []string { return []string{"alpha", "core", "beta"} }
`

func TestCompositionPreservesExplicitCoreInputsAcrossPackageChanges(t *testing.T) {
	source := []byte(compositionWithCore)
	want := []Activation{{ImportPath: "example.com/alpha", Alias: "alpha"}, {ImportPath: "example.com/beta", Alias: "beta"}}
	got, err := ReadComposition(source)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("application package activations = %#v, %v", got, err)
	}
	updated, err := Register(source, "example.com/gamma", "gamma", "gamma")
	if err != nil {
		t.Fatal(err)
	}
	for _, removedPath := range []string{"example.com/alpha", "example.com/beta", "example.com/gamma"} {
		updated, err = Unregister(updated, removedPath)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(updated), "kernel.Module(kernel.Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: Retained()}), // keep explicit Core inputs") {
			t.Fatalf("package removal changed the Core constructor or its inputs: %s", updated)
		}
	}
	got, err = ReadComposition(updated)
	if err != nil || len(got) != 0 {
		t.Fatalf("Core descriptor became an installable package: %#v, %v", got, err)
	}
	if !bytes.Equal(source, []byte(compositionWithCore)) {
		t.Fatal("composition editing mutated caller input")
	}
	if _, err := Unregister(updated, "github.com/gorazana/core/providers"); err == nil {
		t.Fatal("package removal removed Core")
	}
	if _, err := Register(updated, "github.com/gorazana/core/providers", "core", "providers"); err == nil {
		t.Fatal("package registration synthesized Core's explicit inputs")
	}
}

func TestCompositionRejectsUnapprovedCoreConstructorInputs(t *testing.T) {
	for name, call := range map[string]string{
		"missing retained":             "kernel.Module(kernel.Inputs{Sources: PackageSources(), Publications: PublicationDirectories()})",
		"wrong input type":             "kernel.Module(other.Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: Retained()})",
		"duplicate input field":        "kernel.Module(kernel.Inputs{Sources: PackageSources(), Sources: PackageSources(), Retained: Retained()})",
		"nil retained":                 "kernel.Module(kernel.Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: nil})",
		"wrong retained":               "kernel.Module(kernel.Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: other.Retained()})",
		"positional input":             "kernel.Module(kernel.Inputs{PackageSources(), PublicationDirectories(), Retained()})",
		"missing inputs":               "kernel.Module()",
		"source reused as publication": "kernel.Module(PackageSources(), PackageSources())",
		"reversed inputs":              "kernel.Module(PublicationDirectories(), PackageSources())",
		"nil input":                    "kernel.Module(nil, PublicationDirectories())",
		"computed input":               "kernel.Module(resolve(), PublicationDirectories())",
		"argument to accessor":         "kernel.Module(PackageSources(1), PublicationDirectories())",
		"qualified accessor":           "kernel.Module(other.PackageSources(), PublicationDirectories())",
		"ellipsis":                     "kernel.Module(PackageSources(), PublicationDirectories()...)",
		"duplicate Core":               "kernel.Module(kernel.Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: Retained()}), kernel.Module(kernel.Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: Retained()})",
	} {
		t.Run(name, func(t *testing.T) {
			source := strings.Replace(compositionWithCore, "kernel.Module(kernel.Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: Retained()})", call, 1)
			if _, err := ReadComposition([]byte(source)); err == nil {
				t.Fatalf("accepted %s", name)
			}
		})
	}
	t.Run("unrelated package", func(t *testing.T) {
		source := strings.Replace(compositionWithCore, "github.com/gorazana/core/providers", "example.com/providers", 1)
		if _, err := ReadComposition([]byte(source)); err == nil {
			t.Fatal("granted an unrelated package the Core constructor shape")
		}
	})
}

func TestCompositionRegistersReadsAndRemovesExternalPackages(t *testing.T) {
	source := []byte(compositionBare)
	first, err := Register(source, "github.com/gorazana/defender", "access", "defender")
	if err != nil {
		t.Fatal(err)
	}
	second, err := Register(first, "github.com/gorazana/tenancy", "tenancy", "tenancymodule")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadComposition(second)
	want := []Activation{{ImportPath: "github.com/gorazana/defender", Alias: "accessmodule"}, {ImportPath: "github.com/gorazana/tenancy", Alias: "tenancymodule"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("activations = %#v, %v", got, err)
	}
	again, err := Register(second, "github.com/gorazana/tenancy", "tenancy", "tenancymodule")
	if err != nil || !bytes.Equal(second, again) {
		t.Fatalf("repeat registration changed composition: %v\n%s", err, again)
	}
	removed, err := Unregister(second, "github.com/gorazana/tenancy")
	if err != nil {
		t.Fatal(err)
	}
	got, err = ReadComposition(removed)
	if err != nil || !reflect.DeepEqual(got, want[:1]) {
		t.Fatalf("remaining activations = %#v, %v", got, err)
	}
	if !strings.Contains(string(removed), "// Keep this application helper") || !strings.Contains(string(removed), `const helperPath = "github.com/gorazana/tenancy"`) {
		t.Fatalf("removal changed unrelated source: %s", removed)
	}
	if !bytes.Equal(source, []byte(compositionBare)) {
		t.Fatal("registration mutated caller source")
	}
}

func TestCompositionNormalizesAnExistingImplicitPackageName(t *testing.T) {
	source := strings.Replace(compositionBare, "// Modules", "import \"github.com/gorazana/tenancy\"\n\n// Modules", 1)
	source = strings.Replace(source, "return []contracts.Module{}", "return []contracts.Module{tenancymodule.Module()}", 1)
	source = strings.Replace(source, "return []string{}", "return []string{\"tenancy\"}", 1)
	updated, err := Register([]byte(source), "github.com/gorazana/tenancy", "tenancy", "tenancymodule")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadComposition(updated)
	if err != nil || !reflect.DeepEqual(got, []Activation{{ImportPath: "github.com/gorazana/tenancy", Alias: "tenancymodule"}}) {
		t.Fatalf("implicit package name was not retained: %#v, %v\n%s", got, err, updated)
	}
	repeated, err := Register(updated, "github.com/gorazana/tenancy", "tenancy", "tenancymodule")
	if err != nil || !bytes.Equal(updated, repeated) {
		t.Fatalf("repeat changed aliases: %v\n%s", err, repeated)
	}
}

func TestCompositionReusesAnExistingAliasAndReservesCustomNames(t *testing.T) {
	source := strings.Replace(compositionBare, "// Modules", "import chosen \"example.com/alerts\"\n\n// Modules", 1)
	updated, err := Register([]byte(source), "example.com/alerts", "alerts", "notalerts")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadComposition(updated)
	if err != nil || !reflect.DeepEqual(got, []Activation{{ImportPath: "example.com/alerts", Alias: "chosen"}}) {
		t.Fatalf("existing alias changed: %#v, %v", got, err)
	}

	source = strings.Replace(compositionBare, "// Modules", "import \"example.com/other/v2\"\n\n// Modules", 1)
	source += "\nvar custom = alertsmodule.Value\n"
	updated, err = Register([]byte(source), "example.com/alerts", "alerts", "alerts")
	if err != nil {
		t.Fatal(err)
	}
	got, err = ReadComposition(updated)
	if err != nil || !reflect.DeepEqual(got, []Activation{{ImportPath: "example.com/alerts", Alias: "alertsmodule2"}}) {
		t.Fatalf("implicit custom name was shadowed: %#v, %v\n%s", got, err, updated)
	}
}

func TestCompositionRegistrationKeepsCompactLiteralsAndComments(t *testing.T) {
	source := strings.Replace(compositionBare, "// Modules", "import old \"example.com/old\"\n\n// Modules", 1)
	source = strings.Replace(source, "return []contracts.Module{}", "return []contracts.Module{old.Module() /* retain comma, comment */}", 1)
	source = strings.Replace(source, "return []string{}", "return []string{\"old\"}", 1)
	updated, err := Register([]byte(source), "example.com/new", "new", "new")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadComposition(updated)
	if err != nil || len(got) != 2 || got[0].ImportPath != "example.com/old" || got[1].ImportPath != "example.com/new" {
		t.Fatalf("compact registration = %#v, %v", got, err)
	}
	if !strings.Contains(string(updated), "/* retain comma, comment */") || !strings.Contains(string(updated), "// Modules lists packages") {
		t.Fatalf("registration lost comments: %s", updated)
	}
}

func TestCompositionRejectsAmbiguousActivation(t *testing.T) {
	cases := map[string]string{
		"custom body":    strings.Replace(compositionBare, "return []contracts.Module{}", "result := []contracts.Module{}; return result", 1),
		"parameters":     strings.Replace(compositionBare, "func Modules()", "func Modules(enabled bool)", 1),
		"wrong result":   strings.Replace(compositionBare, "func Modules() []contracts.Module", "func Modules() []string", 1),
		"custom factory": strings.Replace(compositionBare, "return []contracts.Module{}", "return []contracts.Module{makeModule()}", 1),
		"unknown alias":  strings.Replace(compositionBare, "return []contracts.Module{}", "return []contracts.Module{unknown.Module()}", 1),
		"shadowed core":  compositionBare + "\nvar contracts = 1\n",
	}
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ReadComposition([]byte(source)); err == nil {
				t.Fatal("accepted an ambiguous descriptor list")
			}
			if _, err := Register([]byte(source), "example.com/new", "new", "new"); err == nil {
				t.Fatal("modified an ambiguous descriptor list")
			}
		})
	}
}

func TestCompositionRefusesDuplicateDescriptorsAndOutsideUses(t *testing.T) {
	registered, err := Register([]byte(compositionBare), "example.com/items", "items", "items")
	if err != nil {
		t.Fatal(err)
	}
	duplicate := bytes.Replace(registered, []byte("itemsmodule.Module(),"), []byte("itemsmodule.Module(),\nitemsmodule.Module(),"), 1)
	if _, err := ReadComposition(duplicate); err == nil {
		t.Fatal("accepted duplicate descriptors")
	}
	if _, err := Unregister(duplicate, "example.com/items"); err == nil {
		t.Fatal("removed duplicate descriptors")
	}
	outside := append(bytes.Clone(registered), []byte("\nvar external = itemsmodule.Other\n")...)
	before := bytes.Clone(outside)
	if _, err := Unregister(outside, "example.com/items"); err == nil {
		t.Fatal("removed an import used outside the descriptor")
	}
	if !bytes.Equal(before, outside) {
		t.Fatal("failed removal mutated the caller source")
	}
	if _, err := Unregister(registered, "example.com/missing"); err == nil {
		t.Fatal("silently removed an unregistered package")
	}
}

func TestCompositionRemovalKeepsUnrelatedImportsAndSectionComments(t *testing.T) {
	source := `package bootstrap
import (
	contracts "github.com/gorazana/core/module"
	one "example.com/one"
	two "example.com/two"
)
func Modules() []contracts.Module {
	return []contracts.Module{
		// Application packages.
		one.Module(), // first package
		two.Module(), // second package
	}
}
func ModuleKeys() []string { return []string{"one", "two"} }
`
	removed, err := Unregister([]byte(source), "example.com/two")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(removed), "// Application packages.") || !strings.Contains(string(removed), "one.Module(), // first package") {
		t.Fatalf("removal changed remaining comments: %s", removed)
	}
	if _, err := format.Source(removed); err != nil {
		t.Fatal(err)
	}
	got, err := ReadComposition(removed)
	if err != nil || !reflect.DeepEqual(got, []Activation{{ImportPath: "example.com/one", Alias: "one"}}) {
		t.Fatalf("remaining package = %#v, %v", got, err)
	}
}

func TestCompositionRefusesSharedLineRemoval(t *testing.T) {
	source := strings.Replace(compositionBare, "// Modules", "import one \"example.com/one\"\n\n// Modules", 1)
	source = strings.Replace(source, "return []contracts.Module{}", "return []contracts.Module{one.Module()}", 1)
	source = strings.Replace(source, "return []string{}", "return []string{\"one\"}", 1)
	if _, err := Unregister([]byte(source), "example.com/one"); err == nil {
		t.Fatal("removed a descriptor sharing a line with custom source")
	}
}
