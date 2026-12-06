package scaffold

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
)

func TestRenderedMigrationsPreserveExecutableSchema(t *testing.T) {
	for _, storage := range []string{"plain", "tenant"} {
		t.Run(storage, func(t *testing.T) {
			files, err := RenderPackageStorage("inventory", "example.test/inventory", storage)
			if err != nil {
				t.Fatal(err)
			}
			path, name, body := "database/migrations/items.go", "migrations", plainMigrationAcceptance
			if storage == "tenant" {
				path, name, body = "database/migrations/tenant/items.go", "tenant", scopedMigrationAcceptance
			}
			dir := t.TempDir()
			writeRenderedTestFile(t, dir, "items.go", files[path])
			writeRenderedTestFile(t, dir, "items_acceptance_test.go", []byte("package "+name+"\n"+migrationAcceptanceImports+body+migrationAcceptanceSchema))
			// Compile the unmodified generated migration against the actual
			// pinned framework and Core types. This does not boot an app.
			runRenderedGo(t, scaffoldCoreRoot(t), "test", "-count=1", filepath.Join(dir, "items.go"), filepath.Join(dir, "items_acceptance_test.go"))
		})
	}
}

func TestRenderedPlainPackageCompilesAndRegistersTypedContributions(t *testing.T) {
	files, err := RenderPackageStorage("inventory", "example.test/inventory", "plain")
	if err != nil {
		t.Fatal(err)
	}
	root, dir := scaffoldCoreRoot(t), t.TempDir()
	for name, data := range files {
		// As in new-package, app-dependent feature tests belong in the bench.
		if strings.HasPrefix(name, "tests/feature/") {
			name = "_testbench/" + strings.TrimPrefix(name, "tests/")
			data = bytes.ReplaceAll(data, []byte(`"example.test/inventory/bootstrap"`), []byte(`"app/bootstrap"`))
		}
		writeRenderedTestFile(t, dir, name, data)
	}
	// Retain the exact current dependency graph; only this test package's
	// identity and its explicit local Core source differ from Core's go.mod.
	raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	mod, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{mod.AddModuleStmt("example.test/inventory"), mod.AddRequire(manifest.CorePackage, "v0.8.0"), mod.AddReplace(manifest.CorePackage, "", root, "")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	raw, err = mod.Format()
	if err != nil {
		t.Fatal(err)
	}
	writeRenderedTestFile(t, dir, "go.mod", raw)
	raw, err = os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	writeRenderedTestFile(t, dir, "go.sum", raw)
	writeRenderedTestFile(t, dir, "descriptor_acceptance_test.go", []byte(plainDescriptorAcceptance))
	runRenderedGo(t, dir, "test", "-count=1", "./...")
}

func TestRenderedTenantPermissionCommandKeepsExplicitGrantAndRelease(t *testing.T) {
	files, err := RenderPackageStorage("inventory", "example.test/inventory", "tenant")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeRenderedTestFile(t, dir, "permissions.go", files["console/permissions.go"])
	writeRenderedTestFile(t, dir, "permissions_acceptance_test.go", []byte(permissionCommandAcceptance))
	runRenderedGo(t, scaffoldCoreRoot(t), "test", "-count=1", filepath.Join(dir, "permissions.go"), filepath.Join(dir, "permissions_acceptance_test.go"))
}

func scaffoldCoreRoot(t *testing.T) string {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the scaffold source")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(filename), "..", "..", ".."))
}

func writeRenderedTestFile(t *testing.T, root, name string, data []byte) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
}

func runRenderedGo(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated-source go %v: %v\n%s", args, err, output)
	}
	t.Logf("generated-source go %v:\n%s", args, output)
}

const migrationAcceptanceImports = `
import (
 "errors"
 "fmt"
 "reflect"
 "testing"
 "github.com/goravel/framework/contracts/database/driver"
 "github.com/goravel/framework/contracts/database/schema"
 )
`

const migrationAcceptanceSchema = `
type observedSchema struct {
 schema.Schema
 exists bool
 failure error
 table, dropped string
 calls []string
}
func (s *observedSchema) HasTable(name string) bool { s.table=name; return s.exists }
func (s *observedSchema) Create(name string, fn func(schema.Blueprint)) error {
 s.table=name
 fn(&observedBlueprint{s:s})
 return s.failure
}
func (s *observedSchema) DropIfExists(name string) error { s.dropped=name; return s.failure }
type observedBlueprint struct { schema.Blueprint; s *observedSchema }
func (b *observedBlueprint) UnsignedBigInteger(name string) driver.ColumnDefinition {
 b.s.calls=append(b.s.calls,"unsigned:"+name); return nil
}
func (b *observedBlueprint) String(name string, lengths ...int) driver.ColumnDefinition {
 b.s.calls=append(b.s.calls,fmt.Sprintf("string:%s:%v",name,lengths)); return nil
}
func (b *observedBlueprint) Primary(names ...string) { b.s.calls=append(b.s.calls,fmt.Sprintf("primary:%v",names)) }
`

const scopedMigrationAcceptance = `
import "context"
func TestGeneratedScopedMigration(t *testing.T) {
 migration:=Items()
 if migration.Signature!="00000000000000_create_inventory_items" || migration.Up==nil { t.Fatal("scoped migration identity/callback changed") }
 s:=&observedSchema{}
 if err:=migration.Up(context.Background(),s);err!=nil {t.Fatal(err)}
 want:=[]string{"unsigned:tenant_id","string:id:[64]","string:name:[200]","primary:[tenant_id id]"}
 if s.table!="inventory_items" || !reflect.DeepEqual(s.calls,want) {t.Fatalf("scoped table/columns/primary key: %q %v",s.table,s.calls)}
 s=&observedSchema{exists:true}
 if err:=migration.Up(context.Background(),s);err!=nil || len(s.calls)!=0 {t.Fatalf("existing table was recreated: %v %v",err,s.calls)}
 failure:=errors.New("synthetic create failure")
 if err:=migration.Up(context.Background(),&observedSchema{failure:failure});!errors.Is(err,failure) {t.Fatalf("create failure lost: %v",err)}
}
`

const plainMigrationAcceptance = `
import "github.com/goravel/framework/contracts/foundation"
type migrationApp struct { foundation.Application; store schema.Schema; reads int }
func (a *migrationApp) MakeSchema() schema.Schema {a.reads++;return a.store}
func TestGeneratedInstallationMigration(t *testing.T) {
 s:=&observedSchema{}
 app:=&migrationApp{store:s}
 migration:=&Items{App:app}
 if app.reads!=0 || migration.Signature()!="00000000000000_create_inventory_items" {t.Fatal("migration construction performed work or changed its identity")}
 if err:=migration.Up();err!=nil {t.Fatal(err)}
 want:=[]string{"string:id:[64]","string:name:[200]","primary:[id]"}
 if app.reads!=1 || s.table!="inventory_items" || !reflect.DeepEqual(s.calls,want) {t.Fatalf("installation table/columns/primary key: reads=%d %q %v",app.reads,s.table,s.calls)}
 if err:=migration.Down();err!=nil || s.dropped!="inventory_items" {t.Fatalf("down: %q %v",s.dropped,err)}
 failure:=errors.New("synthetic schema failure")
 app.store=&observedSchema{failure:failure}
 if err:=migration.Up();!errors.Is(err,failure) {t.Fatalf("create failure lost: %v",err)}
 if err:=migration.Down();!errors.Is(err,failure) {t.Fatalf("drop failure lost: %v",err)}
}
`

const plainDescriptorAcceptance = `package inventorymodule
import (
 "bytes"
 "errors"
 "encoding/json"
 "io/fs"
 "strings"
 "os"
 "reflect"
 "testing"
 "github.com/goravel/framework/contracts/config"
 contractshttp "github.com/goravel/framework/contracts/http"
 "github.com/goravel/framework/contracts/foundation"
 "github.com/goravel/framework/contracts/route"
 "github.com/gorazana/core/contracts/security"
 "github.com/gorazana/core/database"
 "github.com/gorazana/core/http/pipeline"
 "github.com/gorazana/core/i18n"
 "github.com/gorazana/core/module"
 "github.com/gorazana/core/module/manifest"
 "example.test/inventory/providers"
)
type contributionApp struct { foundation.Application; values map[any]any; bindings []any }
func (a *contributionApp) Instance(k,v any) {a.values[k]=v}
func (a *contributionApp) Make(k any)(any,error) {v,ok:=a.values[k];if !ok{return nil,errors.New("absent test binding")};return v,nil}
func (a *contributionApp) Fresh(...any) {}
func (a *contributionApp) MakeConfig() config.Config {return nil}
func (a *contributionApp) MakeRoute() route.Route {return contributionRoute{}}
type contributionRoute struct { route.Route }
func (contributionRoute) GetRoutes() []contractshttp.Info {return nil}
func (a *contributionApp) Singleton(k any,_ func(foundation.Application)(any,error)) {a.bindings=append(a.bindings,k)}
func TestActualDescriptorAndTypedContributions(t *testing.T) {
 raw,err:=os.ReadFile("module.json");if err!=nil{t.Fatal(err)}
 declared,err:=manifest.Decode(bytes.NewReader(raw));if err!=nil{t.Fatal(err)}
 descriptor:=Module()
 if !reflect.DeepEqual(descriptor.Manifest(),declared) || len(descriptor.Providers())!=1 {t.Fatal("descriptor changed its embedded declaration/providers")}
 for range 2 {
  app:=&contributionApp{values:map[any]any{}}
  registry:=module.NewRegistry(descriptor)
  module.Bind(app,registry)
  // Missing real providers remain unresolved. This test does not invent
  // providers or claim a completed application boot.
  if registry.Err()==nil {t.Fatal("standalone dependencies were silently satisfied")}
  provider:=Module().Providers()[0].(*providers.InventoryProvider)
  if len(provider.Routes)!=1 {t.Fatal("descriptor lost its route callback")}
  called:=false
  provider.Routes=[]func(foundation.Application,route.Router)error{func(owner foundation.Application,_ route.Router)error{called=owner==app;return nil}}
  provider.Register(app)
  if called {t.Fatal("routes ran during provider registration")}
  if !reflect.DeepEqual(app.bindings,[]any{providers.ControllerBinding}) {t.Fatalf("controller bindings: %v",app.bindings)}
  if got:=security.Declarations.All(registry);!reflect.DeepEqual(got,Permissions()) {t.Fatalf("permission declarations: %v",got)}
  catalogues:=i18n.Catalogues.All(registry)
  if len(catalogues)!=1 || catalogues[0].Namespace!="inventory" {t.Fatalf("catalogues: %v",catalogues)}
  for _,locale:=range []string{"en","fr"} {
   raw,err:=fs.ReadFile(catalogues[0].Files,locale+".json");if err!=nil{t.Fatal(err)}
   var messages map[string]string
   if err:=json.Unmarshal(raw,&messages);err!=nil{t.Fatal(err)}
   for _,permission:=range security.Declarations.All(registry) {
    key,owned:=strings.CutPrefix(permission.Label,declared.Key+".")
    if !owned || messages[key]=="" {t.Fatalf("permission %s label %q does not resolve in its %s catalogue",permission.Name,permission.Label,locale)}
   }
  }
  migrations:=database.Migrations.All(registry)
  if len(migrations)!=1 || migrations[0].Signature()!="00000000000000_create_inventory_items" || len(database.ScopedMigrations.All(registry))!=0 {t.Fatal("installation migration placement changed")}
  seeds:=database.Seeders.All(registry)
  if len(seeds)!=0 || len(database.DemoSeeders.All(registry))!=0 {t.Fatal("R35 declarations must not register permission seeders")}
  callbacks:=pipeline.Routes.All(registry)
  if len(callbacks)!=1 {t.Fatalf("route callbacks: %d",len(callbacks))}
  callbacks[0](nil)
  if !called {t.Fatal("route callback used a different application's container")}
 }
}
`

const permissionCommandAcceptance = `package console
import (
 "context"
 "errors"
 "reflect"
 "testing"
 frameworkconsole "github.com/goravel/framework/contracts/console"
 "github.com/goravel/framework/contracts/foundation"
 "github.com/gorazana/core/contracts"
 "github.com/gorazana/core/contracts/security"
)
var _ frameworkconsole.Command = (*InstallPermissions)(nil)
type commandContext struct { frameworkconsole.Context; tenant int; grant bool }
func (c commandContext) OptionInt(string) int {return c.tenant}
func (c commandContext) OptionBool(string) bool {return c.grant}
type commandApp struct {foundation.Application; values map[any]any; reads int}
func (a *commandApp) Make(key any)(any,error) {a.reads++; v,ok:=a.values[key];if !ok{return nil,errors.New("missing test binding")};return v,nil}
type operationProbe struct {contracts.TenantOperations; tenant uint; released bool; scoped context.Context}
func (p *operationProbe) EnterTenant(_ context.Context,tenant uint)(context.Context,func(),error) {
 p.tenant=tenant
 return p.scoped,func(){p.released=true},nil
}
type installerProbe struct {contracts.TenantPermissionInstaller; ctx context.Context; definitions []security.Permission; grant bool; failure error}
func (p *installerProbe) Install(ctx context.Context,definitions []security.Permission,grant bool)(int,error) {
 p.ctx,p.definitions,p.grant=ctx,definitions,grant
 return len(definitions),p.failure
}
func TestGeneratedPermissionCommand(t *testing.T) {
 for _,grant:=range []bool{false,true} {
  t.Run(map[bool]string{false:"install only",true:"explicit owner grant"}[grant],func(t *testing.T){
   scoped,cancel:=context.WithCancel(context.Background());defer cancel()
   operations:=&operationProbe{scoped:scoped}
   installer:=&installerProbe{}
   app:=&commandApp{values:map[any]any{contracts.TenantOperationsBinding:operations,contracts.TenantPermissionsBinding:installer}}
   definitions:=[]security.Permission{{Name:"inventory.items.view",Label:"inventory.permissions.view"}}
   command:=&InstallPermissions{App:app,Definitions:definitions}
   if err:=command.Handle(commandContext{tenant:17,grant:grant});err!=nil{t.Fatal(err)}
   if operations.tenant!=17 || !operations.released || installer.ctx!=scoped || !reflect.DeepEqual(installer.definitions,definitions) || installer.grant!=grant {t.Fatal("command changed its scope, catalogue, explicit grant or release")}
   failure:=errors.New("synthetic installation failure")
   installer.failure=failure;operations.released=false
   if err:=command.Handle(commandContext{tenant:17,grant:grant});!errors.Is(err,failure) || !operations.released {t.Fatalf("installation failure/release lost: %v",err)}
  })
 }
 for _,id:=range []int{0,-1} {
  app:=&commandApp{}
  if err:=(&InstallPermissions{App:app}).Handle(commandContext{tenant:id});err==nil || app.reads!=0 {t.Fatalf("invalid tenant reached container: id=%d err=%v reads=%d",id,err,app.reads)}
 }
 if err:=(&InstallPermissions{}).Handle(commandContext{tenant:1});err==nil {t.Fatal("missing owning application was accepted")}
}
`
