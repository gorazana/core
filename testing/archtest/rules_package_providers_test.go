package archtest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const packageProviderImports = `package sample
import (
 "github.com/gorazana/core/module"
 "github.com/gorazana/core/module/manifest"
 "github.com/goravel/framework/contracts/binding"
 "github.com/goravel/framework/contracts/foundation"
)
`

const packageProviderOwner = `type Owner struct{}
func(Owner) Relationship()binding.Relationship{return binding.Relationship{Bindings:[]string{"sample.store"}}}
`

func TestPackageProviderInventoryCountsInstances(t *testing.T) {
	for _, tt := range []struct {
		name, source string
		invalid      bool
	}{
		{"one owner", `var Module=module.New(raw,Owner{})`, false},
		{"pointer owner", `var Module=module.New(raw,&Owner{})`, false},
		{"unused owner is not another instance", `type Unused struct{};func(Unused)Relationship()binding.Relationship{return binding.Relationship{Bindings:[]string{"sample.store"}}};var Module=module.New(raw,Owner{})`, false},
		{"two values of one type", `var Module=module.New(raw,Owner{},Owner{})`, true},
		{"two pointers of one type", `var Module=module.New(raw,&Owner{},&Owner{})`, true},
		{"same value twice", `var owner=Owner{};var Module=module.New(raw,owner,owner)`, true},
		{"two receiver types", `type Other struct{};func(Other)Relationship()binding.Relationship{return binding.Relationship{Bindings:[]string{"sample.store"}}};var Module=module.New(raw,Owner{},Other{})`, true},
		{"no providers", `var Module=module.New(raw)`, true},
		{"owner is unused", `var Module=module.New(raw,struct{}{})`, true},
		{"duplicate strings are one provider", `type Repeated struct{};func(Repeated)Relationship()binding.Relationship{return binding.Relationship{Bindings:[]string{"sample.store","sample.store"}}};var Module=module.New(raw,Repeated{})`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := packageRulesFixture(t, map[string]string{
				"module.json": packageSchema2(`,"provides":[{"capability":"sample.store","version":"1.0"}]`),
				"module.go":   packageProviderImports + packageProviderOwner + tt.source,
			})
			a.checkPackage()
			if got := packageHasRule(a, "P-4"); got != tt.invalid {
				t.Fatalf("invalid=%v: findings=%+v", tt.invalid, a.findings)
			}
			if tt.invalid && !packageFindingContains(a, "exactly one provider") {
				t.Fatalf("missing provider multiplicity diagnostic: %+v", a.findings)
			}
		})
	}
}

func TestPackageProviderInventoryLiteralForms(t *testing.T) {
	for _, tt := range []struct{ name, source string }{
		{"variadic literal", `var Module=module.New(raw,[]foundation.ServiceProvider{Owner{}}...)`},
		{"named slice", `var services=[]foundation.ServiceProvider{Owner{}};var Module=module.New(raw,services...)`},
		{"named slice alias", `var services=[]foundation.ServiceProvider{Owner{}};var copied=services;var Module=module.New(raw,copied...)`},
		{"method literal", `type Module struct{};func(Module)Manifest()manifest.Manifest{return manifest.Manifest{}};func(Module)Providers()[]foundation.ServiceProvider{return []foundation.ServiceProvider{Owner{}}}`},
		{"method named slice", `var services=[]foundation.ServiceProvider{Owner{}};type Module struct{};func(Module)Manifest()manifest.Manifest{return manifest.Manifest{}};func(Module)Providers()[]foundation.ServiceProvider{return services}`},
		{"local slice declaration", `type Module struct{};func(Module)Manifest()manifest.Manifest{return manifest.Manifest{}};func(Module)Providers()[]foundation.ServiceProvider{services:=[]foundation.ServiceProvider{Owner{}};return services}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := packageRulesFixture(t, map[string]string{
				"module.json": packageSchema2(`,"provides":[{"capability":"sample.store","version":"1.0"}]`),
				"module.go":   packageProviderImports + packageProviderOwner + tt.source,
			})
			a.checkPackage()
			if packageHasRule(a, "P-4") {
				t.Fatalf("statically declared inventory rejected: %+v", a.findings)
			}
		})
	}
}

func TestPackageProviderInventoryComputedNeedsObservedContract(t *testing.T) {
	for _, tt := range []struct{ name, source string }{
		{"computed slice", `var Module=module.New(raw,build()...)`},
		{"computed provider", `var Module=module.New(raw,buildProvider())`},
		{"no inventory", ``},
		{"conditional return", `type Module struct{};func(Module)Manifest()manifest.Manifest{return manifest.Manifest{}};func(Module)Providers()[]foundation.ServiceProvider{if yes{return []foundation.ServiceProvider{Owner{}}};return nil}`},
		{"computed method", `type Module struct{};func(Module)Manifest()manifest.Manifest{return manifest.Manifest{}};func(Module)Providers()[]foundation.ServiceProvider{return build()}`},
		{"mutated named slice", `var services=[]foundation.ServiceProvider{Owner{}};func mutate(){services[0]=Other{}};var Module=module.New(raw,services...)`},
		{"mutated alias", `var services=[]foundation.ServiceProvider{Owner{}};var shared=services;func mutate(){shared[0]=Other{}};var Module=module.New(raw,services...)`},
		{"escaped slice", `var services=[]foundation.ServiceProvider{Owner{}};func mutate(){change(services)};var Module=module.New(raw,services...)`},
		{"mutated slice view", `var services=[]foundation.ServiceProvider{Owner{}};var view=services[:];func mutate(){view[0]=Other{}};var Module=module.New(raw,services...)`},
		{"escaped slice view", `var services=[]foundation.ServiceProvider{Owner{}};func mutate(){change(services[:])};var Module=module.New(raw,services...)`},
		{"aggregate alias", `var services=[]foundation.ServiceProvider{Owner{}};var box=struct{Items []foundation.ServiceProvider}{services};func mutate(){box.Items[0]=Other{}};var Module=module.New(raw,services...)`},
		{"returned alias", `var services=[]foundation.ServiceProvider{Owner{}};func expose()[]foundation.ServiceProvider{return services};func mutate(){expose()[0]=Other{}};var Module=module.New(raw,services...)`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := packageRulesFixture(t, map[string]string{
				"module.json": packageSchema2(`,"provides":[{"capability":"sample.store","version":"1.0"}]`),
				"module.go":   packageProviderImports + packageProviderOwner + tt.source,
			})
			a.checkPackage()
			if !packageFindingContains(a, "observed provider/manifest contract test") {
				t.Fatalf("unproved inventory silently accepted: %+v", a.findings)
			}
		})
	}
}

func TestPackageProviderOwnCrossProviderRequirement(t *testing.T) {
	for _, tt := range []struct {
		name, fields, source string
		invalid              bool
	}{
		{"own provider dependency declared", `,"requires":[{"capability":"sample.store","range":"^1"}]`, `type User struct{};func(User)Relationship()binding.Relationship{return binding.Relationship{Dependencies:[]string{"sample.store"}}};var Module=module.New(raw,Owner{},User{})`, false},
		{"own provider dependency optional", `,"requires":[{"capability":"sample.store","range":"^1","optional":true}]`, `type User struct{};func(User)Relationship()binding.Relationship{return binding.Relationship{Dependencies:[]string{"sample.store"}}};var Module=module.New(raw,Owner{},User{})`, false},
		{"own provider dependency missing", ``, `type User struct{};func(User)Relationship()binding.Relationship{return binding.Relationship{Dependencies:[]string{"sample.store"}}};var Module=module.New(raw,Owner{},User{})`, true},
		{"same provider binds and uses", ``, `type Self struct{};func(Self)Relationship()binding.Relationship{return binding.Relationship{Bindings:[]string{"sample.store"},Dependencies:[]string{"sample.store"}}};var Module=module.New(raw,Self{})`, false},
		{"unused consumer is not a dependency", ``, `type User struct{};func(User)Relationship()binding.Relationship{return binding.Relationship{Dependencies:[]string{"sample.store"}}};var Module=module.New(raw,Owner{})`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := packageRulesFixture(t, map[string]string{
				"module.json": packageSchema2(`,"provides":[{"capability":"sample.store","version":"1.0"}]` + tt.fields),
				"module.go":   packageProviderImports + packageProviderOwner + tt.source,
			})
			a.checkPackage()
			if got := packageHasRule(a, "P-4"); got != tt.invalid {
				t.Fatalf("invalid=%v: findings=%+v", tt.invalid, a.findings)
			}
			if tt.invalid && !packageFindingContains(a, "another provider") {
				t.Fatalf("cross-provider requirement lacks a specific diagnostic: %+v", a.findings)
			}
		})
	}
}

func TestPackageProviderIntegrationOptionalMembership(t *testing.T) {
	for _, tt := range []struct {
		name, fields, method, inventory string
		invalid                         bool
	}{
		{"optional gate", `,"requires":[{"capability":"other.store","range":"^1","optional":true}]`, `func(Owner)Integrates()[]string{return []string{"other.store"}}`, `Owner{}`, false},
		{"missing declaration", ``, `func(Owner)Integrates()[]string{return []string{"other.store"}}`, `Owner{}`, true},
		{"mandatory declaration", `,"requires":[{"capability":"other.store","range":"^1"}]`, `func(Owner)Integrates()[]string{return []string{"other.store"}}`, `Owner{}`, true},
		{"empty gate", ``, `func(Owner)Integrates()[]string{return nil}`, `Owner{}`, false},
		{"computed gate", ``, `func(Owner)Integrates()[]string{return gates()}`, `Owner{}`, true},
		{"unused gate", ``, `type Unused struct{};func(Unused)Integrates()[]string{return []string{"other.store"}}`, `Owner{}`, false},
		{"wrong signature is not Integration", ``, `func(Owner)Integrates(string)[]string{return []string{"other.store"}}`, `Owner{}`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := packageRulesFixture(t, map[string]string{
				"module.json": packageSchema2(`,"provides":[{"capability":"sample.store","version":"1.0"}]` + tt.fields),
				"module.go":   packageProviderImports + packageProviderOwner + tt.method + `;var Module=module.New(raw,` + tt.inventory + `)`,
			})
			a.checkPackage()
			if got := packageHasRule(a, "P-4"); got != tt.invalid {
				t.Fatalf("invalid=%v: findings=%+v", tt.invalid, a.findings)
			}
			if tt.invalid && !packageFindingContains(a, "Integrates") {
				t.Fatalf("integration has no located explanation: %+v", a.findings)
			}
		})
	}
}

func TestPackageProviderComputedRelationshipNeedsObservedContract(t *testing.T) {
	for _, body := range []string{
		`return build()`,
		`if yes{return binding.Relationship{Bindings:[]string{"sample.store"}}};return binding.Relationship{}`,
		`unused:=func()binding.Relationship{return binding.Relationship{Bindings:[]string{"sample.store"}}};_=unused;return binding.Relationship{}`,
	} {
		a := packageRulesFixture(t, map[string]string{
			"module.json": packageSchema2(`,"provides":[{"capability":"sample.store","version":"1.0"}]`),
			"module.go":   packageProviderImports + `type Owner struct{};func(Owner)Relationship()binding.Relationship{` + body + `};var Module=module.New(raw,Owner{})`,
		})
		a.checkPackage()
		if !packageFindingContains(a, "observed provider/manifest contract test") {
			t.Fatalf("computed or nested Relationship evidence passed: %+v", a.findings)
		}
	}
}

func TestPackageProviderParityRemainsTwoWay(t *testing.T) {
	for _, tt := range []struct{ name, fields, dependency string }{
		{"unused mandatory requirement", `,"requires":[{"capability":"other.store","range":"^1"}]`, ``},
		{"unused optional requirement", `,"requires":[{"capability":"other.store","range":"^1","optional":true}]`, ``},
		{"undeclared dependency", ``, `Dependencies:[]string{"other.store"}`},
		{"undeclared binding", ``, `Bindings:[]string{"other.store"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := packageRulesFixture(t, map[string]string{
				"module.json": packageSchema2(tt.fields),
				"module.go":   packageProviderImports + `type Owner struct{};func(Owner)Relationship()binding.Relationship{return binding.Relationship{` + tt.dependency + `}};var Module=module.New(raw,Owner{})`,
			})
			a.checkPackage()
			if !packageHasRule(a, "P-4") {
				t.Fatalf("two-way declaration parity was relaxed: %+v", a.findings)
			}
		})
	}
}

func TestPackageProviderPositionalRelationshipNeedsObservedContract(t *testing.T) {
	a := packageRulesFixture(t, map[string]string{
		"module.go": packageProviderImports + `type Owner struct{};func(Owner)Relationship()binding.Relationship{return binding.Relationship{[]string{"other.store"},nil,nil}};var Module=module.New(raw,Owner{})`,
	})
	a.checkPackage()
	if !packageFindingContains(a, "observed provider/manifest contract test") {
		t.Fatalf("unparsed positional declarations silently passed: %+v", a.findings)
	}
}

func TestPackageProviderDuplicateHasOneLocatedDiagnostic(t *testing.T) {
	a := packageRulesFixture(t, map[string]string{
		"module.json": packageSchema2(`,"provides":[{"capability":"sample.store","version":"1.0"}]`),
		"module.go":   packageProviderImports + packageProviderOwner + `var Module=module.New(raw,Owner{},Owner{})`,
	})
	a.checkPackage()
	var findings []finding
	for _, f := range a.findings {
		if f.Rule == "P-4" {
			findings = append(findings, f)
		}
	}
	if len(findings) != 1 || findings[0].Path != "module.go" || findings[0].Line == 0 || findings[0].Symbol != "Module" || !strings.Contains(findings[0].Detail, "observed 2") {
		t.Fatalf("provider instances lost their located count: %+v", findings)
	}
}

func TestPackageProviderComputedModuleDescriptorNeedsObservedContract(t *testing.T) {
	for _, source := range []string{
		`func Module()module.Module{return build()}`,
		`var Module module.Module=build()`,
		`var Module module.Module=module.New(raw);func mutate(){Module=build()}`,
		`func Module()module.Module{if yes{return module.New(raw)};return module.New(raw)}`,
	} {
		a := packageRulesFixture(t, map[string]string{"module.go": packageProviderImports + source})
		a.checkPackage()
		if !packageFindingContains(a, "observed provider/manifest contract test") {
			t.Fatalf("empty metadata hid a computed module inventory: %+v", a.findings)
		}
	}
}

func TestPackageProviderDirectModuleDescriptorDoesNotDuplicateInventory(t *testing.T) {
	for _, source := range []string{
		`func Module()module.Module{return module.New(raw,Owner{})}`,
		`var descriptor=module.New(raw,Owner{});func Module()module.Module{return descriptor}`,
		`type App struct{};func(App)Manifest()manifest.Manifest{return manifest.Manifest{}};func(App)Providers()[]foundation.ServiceProvider{return []foundation.ServiceProvider{Owner{}}};func Module()module.Module{return App{}}`,
	} {
		a := packageRulesFixture(t, map[string]string{
			"module.json": packageSchema2(`,"provides":[{"capability":"sample.store","version":"1.0"}]`),
			"module.go":   packageProviderImports + packageProviderOwner + source,
		})
		a.checkPackage()
		if packageHasRule(a, "P-4") {
			t.Fatalf("direct descriptor should use its one declared inventory: %+v", a.findings)
		}
	}
}

func TestPackageProviderRelationshipRequiresExactMethodSignature(t *testing.T) {
	for _, declaration := range []string{
		`func(Owner)Relationship(string)binding.Relationship{return binding.Relationship{Bindings:[]string{"sample.store"}}}`,
		`func(Owner)Relationship()*binding.Relationship{return &binding.Relationship{Bindings:[]string{"sample.store"}}}`,
		`func Relationship()binding.Relationship{return binding.Relationship{Bindings:[]string{"sample.store"}}}`,
		`type Related binding.Relationship;func(Owner)Relationship()Related{return Related{Bindings:[]string{"sample.store"}}}`,
	} {
		a := packageRulesFixture(t, map[string]string{
			"module.json": packageSchema2(`,"provides":[{"capability":"sample.store","version":"1.0"}]`),
			"module.go":   packageProviderImports + `type Owner struct{};` + declaration + `;var Module=module.New(raw,Owner{})`,
		})
		a.checkPackage()
		if !packageFindingContains(a, "observed 0") {
			t.Fatalf("non-provider method supplied a capability claim: %+v", a.findings)
		}
	}
}

func TestPackageProviderRealLoaderPreservesAliasesAndPromotedMethods(t *testing.T) {
	loaderOfflineEnvironment(t)
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	goMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	goSum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	fixtureMod := strings.Replace(string(goMod), "module github.com/gorazana/core", "module example.com/sample", 1)
	fixtureMod += "\nrequire github.com/gorazana/core v0.0.0\nreplace github.com/gorazana/core => " + filepath.ToSlash(root) + "\n"
	dir := writeLoaderModule(t, t.TempDir(), map[string]string{
		"go.mod":      fixtureMod,
		"go.sum":      string(goSum),
		"module.json": packageSchema2(`,"provides":[{"capability":"sample.store","version":"1.0"}]`),
		"owner/provider.go": `package owner
import("github.com/goravel/framework/contracts/binding";"github.com/goravel/framework/contracts/foundation")
const StoreBinding="sample.store"
type Provider struct{foundation.ServiceProvider}
type Relationship=binding.Relationship
func(Provider)Relationship()Relationship{return Relationship{Bindings:[]string{StoreBinding}}}
`,
		"unused/provider.go": `package unused
import("github.com/goravel/framework/contracts/binding";"github.com/goravel/framework/contracts/foundation")
type Provider struct{foundation.ServiceProvider}
func(Provider)Relationship()binding.Relationship{return binding.Relationship{Bindings:[]string{"unused.store"}}}
`,
		"module.go": `package sample
import("example.com/sample/owner";"github.com/gorazana/core/module/manifest";"github.com/goravel/framework/contracts/foundation")
type Alias=owner.Provider
type Wrapped struct{Alias}
func(Wrapped)Integrates(string)[]string{return []string{"unrelated.helper"}}
type Good struct{}
func(Good)Manifest()manifest.Manifest{return manifest.Manifest{}}
func(Good)Providers()[]foundation.ServiceProvider{return []foundation.ServiceProvider{&Wrapped{}}}
`,
		"duplicate.go": `package sample
import("github.com/gorazana/core/module/manifest";"github.com/goravel/framework/contracts/foundation")
type Duplicate struct{}
func(*Duplicate)Manifest()manifest.Manifest{return manifest.Manifest{}}
func(Duplicate)Providers()[]foundation.ServiceProvider{return []foundation.ServiceProvider{Alias{},&Alias{}}}
`,
	})
	a, err := loadAudit(Options{Dir: dir, Key: "sample"}, false)
	if err != nil {
		t.Fatal(err)
	}
	a.checkPackage()
	var findings []finding
	for _, f := range a.findings {
		if f.Rule == "P-4" {
			findings = append(findings, f)
		}
	}
	if len(findings) != 1 || findings[0].Path != "duplicate.go" || findings[0].Symbol != "Duplicate.Providers" || !strings.Contains(findings[0].Detail, "observed 2") {
		t.Fatalf("real type identities, aliases or promoted methods lost: %+v", findings)
	}
}

func packageFindingContains(a *audit, text string) bool {
	for _, f := range a.findings {
		if f.Rule == "P-4" && strings.Contains(f.Detail, text) {
			return true
		}
	}
	return false
}
