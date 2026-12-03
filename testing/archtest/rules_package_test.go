package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

func TestPackageRulesDetectViolations(t *testing.T) {
	for _, tt := range []struct{ rule, name, bad, good, manifest string }{
		{"P-1", "providers/ports.go", `package providers; import _ "github.com/gorazana/other/usecases"`, `package providers; import _ "github.com/gorazana/other/contracts"`, ""},
		{"P-2", "domain/model.go", `package domain; import _ "example.com/sample/usecases"`, `package domain; import _ "time"`, ""},
		{"P-3", "providers/permission.go", `package providers; import "github.com/gorazana/core/contracts/security"; var P = security.Permission{Name:"foreign.read"}`, `package providers; import "github.com/gorazana/core/contracts/security"; var P = security.Permission{Name:"sample.read"}`, ""},
		{"P-3", "providers/routes.go", `package providers; import "github.com/gorazana/core/ui"; var R=ui.RouteKey{Key:"auth.login",Route:"foreign.login"}`, `package providers; import "github.com/gorazana/core/ui"; var R=ui.RouteKey{Key:"auth.login",Route:"sample.login"}`, ""},
		{"P-3", "providers/source.go", `package providers;import "github.com/gorazana/core/contracts";var S=contracts.ReadSourceSchema{SourceID:"foreign.items"}`, `package providers;import "github.com/gorazana/core/contracts";var S=contracts.ReadSourceSchema{SourceID:"sample.items"}`, ""},
		{"P-4", "providers/provider.go", `package providers; import("github.com/goravel/framework/contracts/binding";"github.com/gorazana/core/module"); type Provider struct{}; func (Provider) Relationship() binding.Relationship { return binding.Relationship{Bindings:[]string{"sample.other"}} };var Module=module.New(raw,Provider{})`, `package providers; import("github.com/goravel/framework/contracts/binding";"github.com/gorazana/core/module"); type Provider struct{}; func (Provider) Relationship() binding.Relationship { return binding.Relationship{Bindings:[]string{"sample.store"}} };var Module=module.New(raw,Provider{})`, packageSchema2(`,"provides":[{"capability":"sample.store","version":"1.0"}]`)},
		{"P-5", "domain/item.go", `package domain; type Item struct { TenantID uint64 }; func(Item) TableName() string { return "sample_items" }`, `package domain; import "github.com/gorazana/core/database"; type Item struct { database.Owned }; func(Item) TableName() string { return "sample_items" }`, packageSchema2(`,"storage":{"scoped":["sample_items"]}`)},
		{"P-6", "providers/events.go", `package providers; import "github.com/gorazana/core/events"; type Payload struct{}; func Register(){events.Catalogue.Add(r,events.Definition{Name:"sample.created",Payload:Payload{}})}; var E = events.Event{Name:"sample.missing",Payload:Payload{}}`, `package providers; import "github.com/gorazana/core/events"; type Payload struct{}; func Register(){events.Catalogue.Add(r,events.Definition{Name:"sample.created",Payload:Payload{}})}; var E = events.Event{Name:"sample.created",Payload:Payload{}}`, ""},
		{"P-7", "providers/bench.go", `package providers; import _ "github.com/gorazana/core/testing/bench"`, `package providers; import _ "github.com/gorazana/core/module"`, ""},
		{"P-8", "usecases/load.go", `package usecases; import _ "github.com/goravel/framework/facades"`, `package usecases; import _ "context"`, ""},
		{"P-9", "providers/permissions.go", `package providers; import "github.com/gorazana/core/contracts/security"; var P = security.Permission{Name:"sample.read"}`, `package providers; var P = "sample.read"`, ""},
	} {
		t.Run(tt.rule, func(t *testing.T) {
			for _, valid := range []bool{false, true} {
				code := tt.bad
				if valid {
					code = tt.good
				}
				files := map[string]string{tt.name: code}
				if tt.manifest != "" {
					files["module.json"] = tt.manifest
				}
				a := packageRulesFixture(t, files)
				a.checkPackage()
				if got := packageHasRule(a, tt.rule); got == valid {
					t.Fatalf("valid=%v: rule %s present=%v; findings=%+v", valid, tt.rule, got, a.findings)
				}
			}
		})
	}
}

func TestPackageScopedQueryMustOriginateFromScoped(t *testing.T) {
	for _, scoped := range []bool{false, true} {
		query := `facades.Orm().Query().Table("sample_items").Get(&rows)`
		if scoped {
			query = `db, _ := database.Scoped(ctx); db.Table("sample_items").Get(&rows)`
		}
		a := packageRulesFixture(t, map[string]string{
			"module.json":       packageSchema2(`,"storage":{"scoped":["sample_items"]}`),
			"database/query.go": `package database; import("github.com/gorazana/core/database"; "github.com/goravel/framework/facades"); func Read(ctx context.Context) { var rows []int; ` + query + ` }`,
		})
		a.checkPackage()
		if got := packageHasRule(a, "P-5"); got == scoped {
			t.Fatalf("scoped=%v findings=%+v", scoped, a.findings)
		}
	}
}

func TestPackageDynamicRelationshipNeedsRuntimeProof(t *testing.T) {
	a := packageRulesFixture(t, map[string]string{"providers/provider.go": `package providers; import("github.com/goravel/framework/contracts/binding";"github.com/gorazana/core/module"); type Provider struct{}; func (Provider) Relationship() binding.Relationship { return buildRelationship() };var Module=module.New(raw,Provider{})`})
	a.checkPackage()
	if !packageHasRule(a, "P-4") {
		t.Fatal("computed relationship was silently accepted")
	}
}

func TestPackagePermissionRequiresNonOptionalSecurityPort(t *testing.T) {
	for _, required := range []bool{false, true} {
		req := `{"capability":"security.permissions","range":"^1","optional":true}`
		if required {
			req = `{"capability":"security.permissions","range":"^1"}`
		}
		a := packageRulesFixture(t, map[string]string{
			"module.json": packageSchema2(`,"requires":[` + req + `]`),
			"sample.go":   `package sample; import "github.com/gorazana/core/contracts/security"; var P=security.Permission{Name:"sample.read"}`,
		})
		a.checkPackage()
		if got := packageHasRule(a, "P-9"); got == required {
			t.Fatalf("required=%v findings=%+v", required, a.findings)
		}
	}
}

func TestPackageEventPayloadAndListenerCatalogue(t *testing.T) {
	for _, tt := range []struct {
		name, declaration string
		valid             bool
	}{
		{"missing payload", `func Register(){events.Catalogue.Add(r,events.Definition{Name:"sample.created"})}`, false},
		{"nil payload", `func Register(){events.Catalogue.Add(r,events.Definition{Name:"sample.created",Payload:nil})}`, false},
		{"unknown event", `var L = events.Listener{Name:"sample.listen",Events:[]string{"sample.unknown"}}`, false},
		{"known event", `var L = events.Listener{Name:"sample.listen",Events:[]string{"sample.created"}}`, true},
		{"pattern", `var L = events.Listener{Name:"sample.listen",Events:[]string{"other.*.deleted"}}`, true},
		{"malformed pattern", `var L = events.Listener{Name:"sample.listen",Events:[]string{"sample.["}}`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			base := `package providers; import "github.com/gorazana/core/events"; type Payload struct{}; `
			if !strings.Contains(tt.name, "payload") {
				base += `func Register(){events.Catalogue.Add(r,events.Definition{Name:"sample.created",Payload:Payload{}})}; `
			}
			a := packageRulesFixture(t, map[string]string{"providers/events.go": base + tt.declaration})
			a.checkPackage()
			if got := packageHasRule(a, "P-6"); got == tt.valid {
				t.Fatalf("valid=%v findings=%+v", tt.valid, a.findings)
			}
		})
	}
}

func TestPackageTableOwnershipAndMigrationParity(t *testing.T) {
	for _, tt := range []struct {
		table                string
		nameRule, parityRule bool
	}{
		{"sample_items", false, false}, {"sample_other", false, true}, {"foreign_items", true, true},
	} {
		a := packageRulesFixture(t, map[string]string{
			"module.json":                         packageSchema2(`,"storage":{"scoped":["sample_items"]}`),
			"database/migrations/scoped/items.go": `package scoped; import("context";"github.com/goravel/framework/contracts/database/schema");func Up(ctx context.Context,s schema.Schema)error{return s.Create("` + tt.table + `",nil)}`,
			"providers/migrations.go":             `package providers;import("github.com/gorazana/core/database";"example.com/sample/database/migrations/scoped");func Register(){database.ScopedMigrations.Add(r,database.ScopedMigration{Signature:"create_items",Up:scoped.Up})}`,
		})
		a.checkPackage()
		if packageHasRule(a, "P-3") != tt.nameRule || packageHasRule(a, "P-4") != tt.parityRule {
			t.Fatalf("table=%s findings=%+v", tt.table, a.findings)
		}
	}
}

func TestPackageCoreTestImportAllowedOnlyInTestFiles(t *testing.T) {
	a := packageRulesFixture(t, map[string]string{"providers/bench_test.go": `package providers; import _ "github.com/gorazana/core/testing/bench"`})
	a.checkPackage()
	if packageHasRule(a, "P-7") {
		t.Fatalf("test helper import rejected: %+v", a.findings)
	}
}

func TestPackageLayersRejectImportOfOwnRoot(t *testing.T) {
	for _, layer := range []string{"domain", "usecases", "database", "http", "providers"} {
		a := packageRulesFixture(t, map[string]string{layer + "/consumer.go": `package ` + layer + `;import _ "example.com/sample"`})
		a.checkPackage()
		if got := packageHasRule(a, "P-2"); got != (layer != "providers") {
			t.Fatalf("layer=%s findings=%+v", layer, a.findings)
		}
	}
}

func TestPackagePermissionElidedLiteral(t *testing.T) {
	for _, name := range []string{"foreign.read", "sample.read"} {
		a := parseFixture(t, map[string]string{
			"module.json":                      packageSchema2(""),
			"contracts/security/permission.go": `package security;type Permission struct{Name string;Label string;Installation bool}`,
			"providers/permissions.go":         `package providers;import "github.com/gorazana/core/contracts/security";var Permissions=[]security.Permission{{Name:"` + name + `"}}`,
		}, true)
		a.core = false
		a.modulePath = "example.test/sample"
		a.checkPackage()
		if got := packageHasRule(a, "P-3"); got != (name == "foreign.read") {
			t.Fatalf("name=%s ownership=%v findings=%+v", name, got, a.findings)
		}
		if !packageHasRule(a, "P-9") {
			t.Fatalf("elided permission declaration did not require security.permissions: %+v", a.findings)
		}
	}
}

func TestPackageListenerEventsAreChecked(t *testing.T) {
	for _, event := range []string{"sample.unknown", "*.record.created"} {
		a := packageRulesFixture(t, map[string]string{"providers/events.go": `package providers;import "github.com/gorazana/core/events";var Listener=events.Listener{Name:"sample.listen",Events:[]string{"` + event + `"}}`})
		a.checkPackage()
		if got := packageHasRule(a, "P-6"); got != (event == "sample.unknown") {
			t.Fatalf("event=%s findings=%+v", event, a.findings)
		}
	}
}

func TestPackageTenantDTOIsNotAnORMModel(t *testing.T) {
	for _, model := range []bool{false, true} {
		code := "package http;type Request struct{TenantID uint64 `json:\"tenant_id\"`}"
		if model {
			code = "package domain;type Record struct{TenantID uint64 `gorm:\"column:tenant_id\"`}"
		}
		a := packageRulesFixture(t, map[string]string{"http/request.go": code})
		a.checkPackage()
		if got := packageHasRule(a, "P-5"); got != model {
			t.Fatalf("model=%v findings=%+v", model, a.findings)
		}
	}
}

func TestPackageRegisteredDefinitionFieldNames(t *testing.T) {
	for _, declaration := range []string{
		`job := jobs.Definition{Name:"sample.run"}; _ = job`,
		`permission := security.Permission{Name:"sample.read"}; _ = permission`,
		`setting := settings.Definition{Key:"sample.enabled"}; _ = setting`,
	} {
		a := packageRulesFixture(t, map[string]string{"providers/register.go": `package providers; import("github.com/gorazana/core/jobs";"github.com/gorazana/core/contracts/security";"github.com/gorazana/core/contracts/settings");func Register(){` + declaration + `}`})
		a.checkPackage()
		if packageHasRule(a, "P-3") {
			t.Fatalf("valid declaration rejected: %s; %+v", declaration, a.findings)
		}
	}
}

func TestPackageUnusedDefinitionDoesNotProveCatalogue(t *testing.T) {
	a := packageRulesFixture(t, map[string]string{"providers/events.go": `package providers;import "github.com/gorazana/core/events";type Payload struct{};var D=events.Definition{Name:"sample.created",Payload:Payload{}};var E=events.Event{Name:"sample.created",Payload:Payload{}}`})
	a.checkPackage()
	if !packageHasRule(a, "P-6") {
		t.Fatal("an unused Definition was treated as a catalogue registration")
	}
}

func TestPackageComputedPublicationNeedsRuntimeProof(t *testing.T) {
	a := packageRulesFixture(t, map[string]string{"providers/events.go": `package providers;import "github.com/gorazana/core/facades";func Publish(ctx context.Context,tx database.Tx,e events.Event){facades.Events().Publish(ctx,tx,e)}`})
	a.checkPackage()
	if !packageHasRule(a, "P-6") {
		t.Fatal("computed publication was silently accepted")
	}
}

func TestPackageConditionalScopeIsNotGuaranteed(t *testing.T) {
	a := packageRulesFixture(t, map[string]string{
		"module.json":       packageSchema2(`,"storage":{"scoped":["sample_items"]}`),
		"database/query.go": `package database;import "github.com/gorazana/core/database";func Load(ctx context.Context,condition bool){var db DB;if condition{db,_=database.Scoped(ctx)};db.Table("sample_items").Get(&rows)}`,
	})
	a.checkPackage()
	if !packageHasRule(a, "P-5") {
		t.Fatal("conditionally scoped variable was treated as guaranteed scoped")
	}
}

func TestPackageUnregisteredMigrationDoesNotProveParity(t *testing.T) {
	a := packageRulesFixture(t, map[string]string{
		"module.json":                         packageSchema2(`,"storage":{"scoped":["sample_items"]}`),
		"database/migrations/scoped/items.go": `package scoped;import("context";"github.com/goravel/framework/contracts/database/schema");func Up(ctx context.Context,s schema.Schema)error{return s.Create("sample_items",nil)}`,
	})
	a.checkPackage()
	if !packageHasRule(a, "P-4") {
		t.Fatal("unregistered migration was treated as an observed registration")
	}
}

func TestPackageImplicitModelQueryMustBeScoped(t *testing.T) {
	for _, scoped := range []bool{false, true} {
		query := `facades.Orm().Query().Find(&[]domain.Item{})`
		if scoped {
			query = `db,_:=database.Scoped(ctx);db.Query().Find(&[]domain.Item{})`
		}
		a := packageRulesFixture(t, map[string]string{
			"module.json":       packageSchema2(`,"storage":{"scoped":["sample_items"]}`),
			"domain/model.go":   `package domain;import "github.com/gorazana/core/database";type Item struct{database.Owned};func(Item)TableName()string{return "sample_items"}`,
			"database/query.go": `package database;import("github.com/gorazana/core/database";"github.com/goravel/framework/facades";"example.com/sample/domain");func Load(){` + query + `}`,
		})
		a.checkPackage()
		if got := packageHasRule(a, "P-5"); got == scoped {
			t.Fatalf("scoped=%v: %+v", scoped, a.findings)
		}
	}
}

func TestPackagePublicCoreNameIsNotAnImportViolation(t *testing.T) {
	a := packageRulesFixture(t, map[string]string{"providers/provider.go": `package providers;import "github.com/gorazana/core/legacy";func Register(){legacy.Old()}`})
	f := a.files[0]
	oldPath := filepath.Join(t.TempDir(), "legacy.go")
	oldSource := "package legacy\n// Old is retained.\n// Deprecated: use New.\nfunc Old() {}\n"
	if err := os.WriteFile(oldPath, []byte(oldSource), 0644); err != nil {
		t.Fatal(err)
	}
	oldAST, err := parser.ParseFile(f.pkg.Fset, oldPath, oldSource, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	oldPackage := types.NewPackage(packageCorePath+"/legacy", "legacy")
	oldFunc := types.NewFunc(oldAST.Decls[0].(*ast.FuncDecl).Name.Pos(), oldPackage, "Old", types.NewSignatureType(nil, nil, nil, nil, nil, false))
	f.pkg.TypesInfo = &types.Info{Uses: map[*ast.Ident]types.Object{}}
	ast.Inspect(f.ast, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == "Old" {
			f.pkg.TypesInfo.Uses[id] = oldFunc
		}
		return true
	})
	a.checkPackage()
	if packageHasRule(a, "P-7") {
		t.Fatalf("public core use must not trigger the import-only P-7 rule: %+v", a.findings)
	}
}

func TestPackageRestrictedCoreImportsAreProductionOnly(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		want         bool
	}{
		{"internal production", "providers/provider.go", true},
		{"internal test", "providers/provider_test.go", false},
		{"testing production", "providers/provider.go", true},
		{"testing test", "providers/provider_test.go", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			area, _, _ := strings.Cut(tc.name, " ")
			a := packageRulesFixture(t, map[string]string{tc.source: `package providers;import _ "github.com/gorazana/core/` + area + `/helper"`})
			a.checkPackage()
			if got := packageHasRule(a, "P-7"); got != tc.want {
				t.Fatalf("P-7 = %v, want %v: %+v", got, tc.want, a.findings)
			}
			for _, item := range a.findings {
				if item.Rule == "P-7" && item.Warning {
					t.Fatalf("restricted production import must be an error: %+v", item)
				}
			}
		})
	}
}

func packageHasRule(a *audit, rule string) bool {
	for _, f := range a.findings {
		if f.Rule == rule {
			return true
		}
	}
	return false
}

func packageRulesFixture(t *testing.T, files map[string]string) *audit {
	t.Helper()
	root := t.TempDir()
	if _, ok := files["module.json"]; !ok {
		files["module.json"] = packageSchema2("")
	}
	a := &audit{root: root, modulePath: "example.com/sample", opts: Options{Key: "sample", Dir: root}}
	fset := token.NewFileSet()
	for path, content := range files {
		absolute := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(absolute), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolute, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
		a.allFiles = append(a.allFiles, path)
		if !strings.HasSuffix(path, ".go") {
			continue
		}
		file, err := parser.ParseFile(fset, absolute, content, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		pkgPath := a.modulePath
		if dir := filepath.ToSlash(filepath.Dir(path)); dir != "." {
			pkgPath += "/" + dir
		}
		pkg := &packages.Package{PkgPath: pkgPath, Name: file.Name.Name, Fset: fset, Syntax: []*ast.File{file}, Imports: map[string]*packages.Package{}}
		a.packages = append(a.packages, pkg)
		a.files = append(a.files, &sourceFile{path: path, ast: file, pkg: pkg, production: !strings.HasSuffix(path, "_test.go"), text: []byte(content)})
	}
	return a
}
