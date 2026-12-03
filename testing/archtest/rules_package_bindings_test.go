package archtest

import (
	"fmt"
	"testing"
)

func TestPackageProviderBindingClassification(t *testing.T) {
	for _, tc := range []struct {
		name, manifest, relationship, sibling string
		invalid                               bool
	}{
		{"framework binding", "", `Bindings:[]string{"goravel.config"}`, "", false},
		{"framework dependency", "", `Dependencies:[]string{"goravel.route"}`, "", false},
		{"framework prefix is exact", "", `Dependencies:[]string{"goravelish.route"}`, "", true},
		{"private binding", "", `Bindings:[]string{"sample.private"}`, "", false},
		{"private prefix is exact", "", `Bindings:[]string{"samplex.private"}`, "", true},
		{"capability under own prefix", `,"provides":[{"capability":"sample.store","version":"1.0"}]`, `Bindings:[]string{"sample.store","sample.private","goravel.config"}`, "", false},
		{"missing declared capability", `,"provides":[{"capability":"sample.store","version":"1.0"}]`, `Bindings:[]string{"sample.private"}`, "", true},
		{"external capability binding declared", `,"provides":[{"capability":"other.store","version":"1.0"}]`, `Bindings:[]string{"other.store"}`, "", false},
		{"external capability binding missing", "", `Bindings:[]string{"other.store"}`, "", true},
		{"same provider uses private binding", "", `Bindings:[]string{"sample.private"},Dependencies:[]string{"sample.private"}`, "", false},
		{"same provider uses capability", `,"provides":[{"capability":"sample.store","version":"1.0"}]`, `Bindings:[]string{"sample.store"},Dependencies:[]string{"sample.store"}`, "", false},
		{"external capability dependency declared", `,"requires":[{"capability":"other.store","range":"^1"}]`, `Dependencies:[]string{"other.store","goravel.config"}`, "", false},
		{"external capability dependency missing", "", `Dependencies:[]string{"other.store"}`, "", true},
		{"sibling private binding needs requirement", "", `Dependencies:[]string{"sample.private"}`, `Bindings:[]string{"sample.private"}`, true},
		{"sibling dependency declared", `,"requires":[{"capability":"sample.private","range":"^1"}]`, `Dependencies:[]string{"sample.private"}`, `Bindings:[]string{"sample.private"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := packageProviderImports + `type Owner struct{};func(Owner)Relationship()binding.Relationship{return binding.Relationship{` + tc.relationship + `}};`
			providers := "Owner{}"
			if tc.sibling != "" {
				source += `type Sibling struct{};func(Sibling)Relationship()binding.Relationship{return binding.Relationship{` + tc.sibling + `}};`
				providers += ",Sibling{}"
			}
			source += `var Module=module.New(raw,` + providers + `)`
			a := packageRulesFixture(t, map[string]string{"module.json": packageSchema2(tc.manifest), "module.go": source})
			a.checkPackage()
			if got := packageHasRule(a, "P-4"); got != tc.invalid {
				t.Fatalf("P-4 = %v; want %v; findings: %+v", got, tc.invalid, a.findings)
			}
		})
	}
}

func TestPackageProviderClassificationKeepsActualTypeIdentities(t *testing.T) {
	cases := []struct {
		name, declaration, instance string
		invalid                     bool
	}{
		{"actual relationship", `func(P)Relationship()b.Relationship{return b.Relationship{Bindings:[]string{"sample.store","sample.private","goravel.config"},Dependencies:[]string{"goravel.route"}}}`, `P{}`, false},
		{"relationship alias", `type Related=b.Relationship;func(P)Relationship()Related{return Related{Bindings:[]string{"sample.store","sample.private"}}}`, `P{}`, false},
		{"relationship copy", `type Related b.Relationship;func(P)Relationship()Related{return Related{Bindings:[]string{"sample.store"}}}`, `P{}`, true},
		{"unrelated relationship", `type Relationship struct{Bindings []string};func(P)Relationship()Relationship{return Relationship{Bindings:[]string{"sample.store"}}}`, `P{}`, true},
		{"pointer method registered as pointer", `func(*P)Relationship()b.Relationship{return b.Relationship{Bindings:[]string{"sample.store","sample.private"}}}`, `&P{}`, false},
		{"pointer method registered as value", `func(*P)Relationship()b.Relationship{return b.Relationship{Bindings:[]string{"sample.store"}}}`, `P{}`, true},
		{"other receiver", `type Other struct{};func(Other)Relationship()b.Relationship{return b.Relationship{Bindings:[]string{"sample.store"}}}`, `P{}`, true},
		{"parameterized method", `func(P)Relationship(string)b.Relationship{return b.Relationship{Bindings:[]string{"sample.store"}}}`, `P{}`, true},
		{"pointer result", `func(P)Relationship()*b.Relationship{return &b.Relationship{Bindings:[]string{"sample.store"}}}`, `P{}`, true},
	}
	files := map[string]string{"module.json": packageSchema2(`,"provides":[{"capability":"sample.store","version":"1.0"}]`)}
	for i, tc := range cases {
		files[fmt.Sprintf("case%d/module.go", i)] = `package sample
import(m "github.com/gorazana/core/module/manifest";b "github.com/goravel/framework/contracts/binding";f "github.com/goravel/framework/contracts/foundation")
var _ b.Relationship
type P struct{f.ServiceProvider}
` + tc.declaration + `
type Module struct{}
func(Module)Manifest()m.Manifest{return m.Manifest{}}
func(Module)Providers()[]f.ServiceProvider{return []f.ServiceProvider{` + tc.instance + `}}
`
	}
	a := packageTypedRulesFixture(t, files)
	a.checkPackage()
	counts := map[string]int{}
	for _, finding := range a.findings {
		if finding.Rule == "P-4" {
			counts[finding.Path]++
		}
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			count := counts[fmt.Sprintf("case%d/module.go", i)]
			if tc.invalid && count == 0 || !tc.invalid && count != 0 {
				t.Fatalf("P-4 findings = %d; invalid = %v; all findings: %+v", count, tc.invalid, a.findings)
			}
		})
	}
}
