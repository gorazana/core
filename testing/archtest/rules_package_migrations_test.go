package archtest

import "testing"

const packageMigrationUp = `func(ctx context.Context,s schema.Schema)error{return s.Create("sample_items",nil)}`

func TestPackageFinalScopedMigrationContributions(t *testing.T) {
	for _, tt := range []struct{ name, declaration, contribution string }{
		{"inline", "", `database.ScopedMigration{Signature:"items",Up:` + packageMigrationUp + `}`},
		{"variable", `var items=database.ScopedMigration{Signature:"items",Up:` + packageMigrationUp + `}`, `items`},
		{"slice", `var items=[]database.ScopedMigration{{Signature:"items",Up:` + packageMigrationUp + `}}`, `items...`},
		{"function", `func up(ctx context.Context,s schema.Schema)error{return s.Create("sample_items",nil)}`, `database.ScopedMigration{Signature:"items",Up:up}`},
		{"callback variable", `var up=` + packageMigrationUp, `database.ScopedMigration{Signature:"items",Up:up}`},
		{"constant range", "", `database.ScopedMigration{Signature:"items",Up:func(ctx context.Context,s schema.Schema)error{for _,name:=range []string{"sample_items"}{if err:=s.Create(name,nil);err!=nil{return err}};return nil}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := packageRulesFixture(t, map[string]string{
				"module.json": packageSchema2(`,"storage":{"scoped":["sample_items"]}`),
				"providers/migrations.go": `package providers;import("context";"github.com/goravel/framework/contracts/database/schema";"github.com/gorazana/core/database");` + tt.declaration + `
func Register(){database.ScopedMigrations.Add(r,` + tt.contribution + `)}`,
			})
			a.checkPackage()
			if packageHasRule(a, "P-3") || packageHasRule(a, "P-4") {
				t.Fatalf("final scoped migration was not observed: %+v", a.findings)
			}
		})
	}
}

func TestPackageMigrationVariableIdentityPreservesScope(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"module.json": packageSchema2(`,"storage":{"scoped":["sample_items"]}`),
		"database/point.go": `package database
import("context";"github.com/goravel/framework/contracts/database/schema")
type ScopedMigration struct{Signature string;Up func(context.Context,schema.Schema)error}
type point struct{}
func(point)Add(any,...ScopedMigration){}
var ScopedMigrations point
`,
		"providers/items.go": `package providers
import("context";"github.com/goravel/framework/contracts/database/schema";"github.com/gorazana/core/database")
var items=database.ScopedMigration{Signature:"uninspectable"}
func unrelated(){var items=database.ScopedMigration{Signature:"unused",Up:` + packageMigrationUp + `};_=items}
func Register(){database.ScopedMigrations.Add(nil,items)}
`,
	}, true)
	a.core = false
	a.modulePath = "example.com/sample"
	a.checkPackage()
	if !packageHasRule(a, "P-4") {
		t.Fatal("an unrelated shadowed local migration proved the registered package variable")
	}
}

func TestPackageMigrationCallbackParameterIsNotSameNamedFunction(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"module.json": packageSchema2(`,"storage":{"scoped":["sample_items"]}`),
		"database/point.go": `package database
import("context";"github.com/goravel/framework/contracts/database/schema")
type ScopedMigration struct{Signature string;Up func(context.Context,schema.Schema)error}
type point struct{}
func(point)Add(any,...ScopedMigration){}
var ScopedMigrations point
`,
		"providers/items.go": `package providers
import("context";"github.com/goravel/framework/contracts/database/schema";"github.com/gorazana/core/database")
func up(ctx context.Context,s schema.Schema)error{return s.Create("sample_items",nil)}
func Register(up func(context.Context,schema.Schema)error){database.ScopedMigrations.Add(nil,database.ScopedMigration{Signature:"items",Up:up})}
`,
	}, true)
	a.core = false
	a.modulePath = "example.com/sample"
	a.checkPackage()
	if !packageHasRule(a, "P-4") {
		t.Fatal("a callback parameter was proved by an unrelated same-named function")
	}
}

func TestPackageComputedScopedMigrationNeedsProof(t *testing.T) {
	for _, contribution := range []string{
		`build()`,
		`database.ScopedMigration{Signature:"items",Up:computed()}`,
		`database.ScopedMigration{Signature:"items",Up:func(ctx context.Context,s schema.Schema)error{return s.Create(tableName(),nil)}}`,
	} {
		a := packageRulesFixture(t, map[string]string{
			"module.json": packageSchema2(`,"storage":{"scoped":["sample_items"]}`),
			"providers/migrations.go": `package providers;import("context";"github.com/goravel/framework/contracts/database/schema";"github.com/gorazana/core/database");
func Register(){database.ScopedMigrations.Add(r,` + contribution + `)}`,
		})
		a.checkPackage()
		if !packageHasRule(a, "P-4") {
			t.Fatalf("computed scoped migration passed: %s", contribution)
		}
	}
}

func TestPackageMigrationWrittenOrEscapedValueNeedsProof(t *testing.T) {
	for _, change := range []string{
		`item=database.ScopedMigration{Signature:"empty",Up:func(context.Context,schema.Schema)error{return nil}}`,
		`(item)=database.ScopedMigration{Signature:"empty",Up:func(context.Context,schema.Schema)error{return nil}}`,
		`item.Up=func(context.Context,schema.Schema)error{return nil}`,
		`mutate(&item)`,
	} {
		a := packageTypedMigrationFixture(t, `var item=database.ScopedMigration{Signature:"items",Up:`+packageMigrationUp+`}
func mutate(item *database.ScopedMigration){item.Up=nil}
func Register(){`+change+`;database.ScopedMigrations.Add(nil,item)}`)
		a.checkPackage()
		if !packageHasRule(a, "P-4") {
			t.Fatalf("written or escaped migration was proved from its stale initializer: %s", change)
		}
	}
}

func packageTypedMigrationFixture(t *testing.T, declarations string) *audit {
	t.Helper()
	a := parseFixture(t, map[string]string{
		"module.json": packageSchema2(`,"storage":{"scoped":["sample_items"]}`),
		"database/point.go": `package database
import("context";"github.com/goravel/framework/contracts/database/schema")
type ScopedMigration struct{Signature string;Up func(context.Context,schema.Schema)error}
type point struct{}
func(point)Add(any,...ScopedMigration){}
var ScopedMigrations point
`,
		"providers/items.go": `package providers
import("context";"github.com/goravel/framework/contracts/database/schema";"github.com/gorazana/core/database")
` + declarations,
	}, true)
	a.core = false
	a.modulePath = "example.com/sample"
	return a
}
