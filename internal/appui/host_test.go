package appui

import (
	"bytes"
	"context"
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"text/template"
	"time"

	core "github.com/gorazana/core"
	"github.com/gorazana/core/internal/browserpackages"
	"github.com/gorazana/core/internal/corepublication"
	"github.com/gorazana/core/module/manifest"
)

func hostFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for source, destination := range map[string]string{
		"resources/js/app.tsx":            "core/resources/js/app.tsx",
		"resources/js/lib/ui/contract.ts": "core/resources/js/lib/ui/contract.ts",
		"stubs/bootstrap/app.go.stub":     "bootstrap/app.go",
	} {
		raw, err := os.ReadFile(filepath.Join("..", "..", source))
		if err != nil {
			t.Fatal(err)
		}
		raw = bytes.ReplaceAll(raw, []byte("starter/"), []byte("example.test/uiapp/"))
		path := filepath.Join(root, destination)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestRenderHostPreservesBootstrapAndProducesCodegen(t *testing.T) {
	root := hostFixture(t)
	before, err := os.ReadFile(filepath.Join(root, "bootstrap", "app.go"))
	if err != nil {
		t.Fatal(err)
	}
	files, err := renderHost(root, "example.test/uiapp")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"ui/generated/application.tsx", "ui/generated/host.ts", "tools/gorazana-ui/main.go", "bootstrap/app.go"} {
		if len(files[path]) == 0 {
			t.Fatalf("missing host output %s", path)
		}
	}
	application := string(files["ui/generated/application.tsx"])
	for _, retained := range []string{"discardAnonymousHistory()", "installHistoryGuard()", "installToastHistory()", "installFileVisitFallback()", "installRequestFailureNotice()", "installCsrf(sharedProps.csrf_token ?? '')", "syncI18n(", "syncServerRoutes(", "createElement(ConfirmProvider", "createPageResolver(", "'/modules/**/resources/js/pages/**/*.tsx'"} {
		if !strings.Contains(application, retained) {
			t.Errorf("lost existing bootstrap behavior %q", retained)
		}
	}
	for _, added := range []string{"export function startReactKit(", "createDescribedPage(", "createReactRegistry(", "kit/DescribedPage", "../../core/resources/js/lib/csrf"} {
		if !strings.Contains(application, added) {
			t.Errorf("missing integration %q", added)
		}
	}
	if strings.Contains(application, "from './lib/") {
		t.Error("relocated bootstrap kept broken relative imports")
	}
	bootstrap := string(files["bootstrap/app.go"])
	if strings.Count(bootstrap, "configureUI(app)") != 1 || !strings.Contains(bootstrap, "if err := configureUI(app); err != nil") {
		t.Fatal("kit configuration must run once in the application hook and return its error")
	}
	bind := strings.Index(bootstrap, "module.Bind(app, registry)")
	configure := strings.Index(bootstrap, "configureUI(app)")
	if bind < 0 || configure < bind {
		t.Fatal("application configuration must run after the owning registry is bound")
	}
	for _, path := range []string{"bootstrap/app.go", "tools/gorazana-ui/main.go"} {
		if _, err := parser.ParseFile(token.NewFileSet(), path, files[path], parser.AllErrors); err != nil {
			t.Fatalf("invalid generated Go %s: %v", path, err)
		}
	}
	tool := string(files["tools/gorazana-ui/main.go"])
	for _, contract := range []string{"uihttp.Of(app)", "codegen.Generate(", "module.Of(app)", "ui.RouteKeys.All(modules)", "modules.NamedRoutes()", "../../core/resources/js/lib/ui/contract", "ui/generated/wire.ts", "ui/generated/registry.ts", "internal/uiassets/wire/wire_gen.go"} {
		if !strings.Contains(tool, contract) {
			t.Errorf("missing real codegen contract %q", contract)
		}
	}
	if after, err := os.ReadFile(filepath.Join(root, "bootstrap", "app.go")); err != nil || !bytes.Equal(before, after) {
		t.Fatal("renderHost mutated staging files")
	}
}

func TestRenderHostRefusesUnknownBootstrapWithoutMutation(t *testing.T) {
	root := hostFixture(t)
	path := filepath.Join(root, "core", "resources", "js", "app.tsx")
	owned := []byte("// application-owned startup\nexport const mount = () => {}\n")
	if err := os.WriteFile(path, owned, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := renderHost(root, "example.test/uiapp"); err == nil {
		t.Fatal("silently replaced an unrecognized startup")
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(after, owned) {
		t.Fatal("changed owned startup")
	}
}

func generatedApplicationForBootstrap(t *testing.T) (string, string) {
	t.Helper()
	if testing.Short() {
		t.Skip("real application bootstrap subprocess verification")
	}
	root := t.TempDir()
	const applicationModule = "example.test/uiapp"
	published, err := corepublication.Render(core.Stubs, core.Resources, applicationModule)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range published {
		writeHostTestFile(t, root, name, data)
	}
	if err := browserpackages.Write(root, nil); err != nil {
		t.Fatal(err)
	}
	host, err := renderHost(root, applicationModule)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range host {
		writeHostTestFile(t, root, name, data)
	}
	for source, destination := range map[string]string{
		"ui.go.tmpl":              "bootstrap/ui.go",
		"client-manifest.go.tmpl": "internal/uiassets/client-manifest.go",
	} {
		raw, err := os.ReadFile(filepath.Join("testdata/react/install/templates", source))
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := template.New(source).Option("missingkey=error").Parse(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		var output bytes.Buffer
		if err := parsed.Execute(&output, struct{ ModulePath string }{applicationModule}); err != nil {
			t.Fatal(err)
		}
		writeHostTestFile(t, root, destination, output.Bytes())
	}
	client, err := os.ReadFile("testdata/react/dist/renderers/generated/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	writeHostTestFile(t, root, "internal/uiassets/client-manifest.json", client)
	coreRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	fixtureRoot := filepath.Join(coreRoot, "internal/appui/testdata/react-go")
	if err := os.CopyFS(filepath.Join(root, "modules/proofs/described_fixture"), os.DirFS(filepath.Join(fixtureRoot, "fixture"))); err != nil {
		t.Fatal(err)
	}
	modules := bytes.Replace(published["bootstrap/modules.go"], []byte(`"github.com/gorazana/core/module"`), []byte("\"github.com/gorazana/core/module\"\nfixture \"github.com/gorazana/ui-react/fixtures/described-module\""), 1)
	const coreDescriptor = "providers.Module(providers.Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: Retained()}),"
	if !bytes.Contains(modules, []byte(coreDescriptor)) {
		t.Fatal("generated composition lacks the explicit Core descriptor")
	}
	modules = bytes.Replace(modules, []byte(coreDescriptor), []byte(coreDescriptor+"\nfixture.Module(),"), 1)
	writeHostTestFile(t, root, "bootstrap/modules.go", modules)
	mod, err := os.ReadFile(filepath.Join(coreRoot, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	mod = bytes.Replace(mod, []byte("module github.com/gorazana/core"), []byte("module "+applicationModule), 1)
	mod = append(mod, []byte("\nrequire github.com/gorazana/core v0.0.0\nreplace github.com/gorazana/core => "+strconv.Quote(coreRoot)+"\n")...)
	mod = append(mod, []byte("require github.com/gorazana/ui-react v0.0.0\nreplace github.com/gorazana/ui-react => "+strconv.Quote(filepath.Join(fixtureRoot, "kit"))+"\n")...)
	mod = append(mod, []byte("require github.com/gorazana/ui-react/fixtures/described-module v0.0.0\nreplace github.com/gorazana/ui-react/fixtures/described-module => ./modules/proofs/described_fixture\n")...)
	writeHostTestFile(t, root, "go.mod", mod)
	sums, err := os.ReadFile(filepath.Join(coreRoot, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	writeHostTestFile(t, root, "go.sum", sums)
	writeHostTestFile(t, root, ".env", bytes.Replace(published[".env.example"], []byte("APP_KEY=\n"), []byte("APP_KEY=0123456789abcdef0123456789abcdef\n"), 1))
	if _, err := os.Stat(filepath.Join(root, "storage")); !os.IsNotExist(err) {
		t.Fatalf("bootstrap proof must begin without storage: %v", err)
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("find Go compiler for the real bootstrap: %v", err)
	}
	// The published bootstrap imports providers that the core tests do not build.
	// Prepare the fixture's complete pinned module graph before checking that its
	// real bootstrap and code generation work with module downloads disabled.
	downloadCtx, cancelDownload := context.WithTimeout(context.Background(), 5*time.Minute)
	download := exec.CommandContext(downloadCtx, goTool, "mod", "download", "all")
	download.Dir = root
	download.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local")
	output, err := download.CombinedOutput()
	cancelDownload()
	if err != nil {
		t.Fatalf("prepare real bootstrap dependencies: %v\n%s", err, output)
	}
	return root, goTool
}

func TestGeneratedHostRunsRealBootstrapWithoutStorage(t *testing.T) {
	root, goTool := generatedApplicationForBootstrap(t)
	for _, args := range [][]string{{"run", "-mod=mod", "./tools/gorazana-ui"}, {"build", "-mod=mod", "./..."}} {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		cmd := exec.CommandContext(ctx, goTool, args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off", "APP_ENV=local", "APP_KEY=0123456789abcdef0123456789abcdef", "DB_CONNECTION=sqlite", "DB_DATABASE=storage/database.sqlite", "CACHE_STORE=memory")
		output, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("real bootstrap go %s: %v\n%s", strings.Join(args, " "), err, output)
		}
		if args[0] == "run" && !bytes.Contains(output, []byte("Generated concrete UI contracts for 1 application pages")) {
			t.Fatalf("real application registry was not generated: %s", output)
		}
		if bytes.Contains(output, []byte("unable to open database file")) {
			t.Fatalf("real staging bootstrap left its SQLite directory unavailable: %s", output)
		}
	}
	if info, err := os.Stat(filepath.Join(root, "storage")); err != nil || !info.IsDir() {
		t.Fatalf("real bootstrap did not prepare its missing storage directory: %v", err)
	}
	registry, err := os.ReadFile(filepath.Join(root, "ui/generated/registry.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(registry, []byte("described_fixture.records.list")) || !bytes.Contains(registry, []byte("/described_fixture/records")) {
		t.Fatal("real registry did not retain the fixture page and finalized route")
	}
}

func TestGeneratedHostFixtureMatchesKitCoreCompatibility(t *testing.T) {
	var kit Manifest
	if err := json.Unmarshal(expectedBase, &kit); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open("testdata/react-go/fixture/module.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	fixture, err := manifest.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"0.7.0", "0.7.2", "0.8.0", "0.8.1", "0.9.0"} {
		want := strings.HasPrefix(version, "0.9.")
		for name, constraint := range map[string]string{"kit": kit.Core, "described fixture": fixture.Core} {
			if err := checkUIRange(name, constraint, version); (err == nil) != want {
				t.Fatalf("%s declares %s for %s: %v", name, constraint, version, err)
			}
		}
	}
}

func TestGeneratedHostContractsCompileAndDecodeRealApplication(t *testing.T) {
	if testing.Short() {
		t.Skip("generated application subprocess verification")
	}
	root := hostFixture(t)
	files, err := renderHost(root, "example.test/uiapp")
	if err != nil {
		t.Fatal(err)
	}
	writeHostTestFile(t, root, "tools/gorazana-ui/main.go", files["tools/gorazana-ui/main.go"])
	writeHostTestFile(t, root, "tools/gorazana-ui/main_test.go", []byte(generatedHostContractTest+generatedHostVariantContractTest))
	writeHostTestFile(t, root, "bootstrap/app.go", []byte("package bootstrap\nimport foundation \"github.com/goravel/framework/contracts/foundation\"\nfunc Setup() foundation.ApplicationBuilder { return nil }\n"))
	core, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	mod, err := os.ReadFile(filepath.Join(core, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	mod = bytes.Replace(mod, []byte("module github.com/gorazana/core"), []byte("module example.test/uiapp"), 1)
	mod = append(mod, []byte("\nrequire github.com/gorazana/core v0.0.0\nreplace github.com/gorazana/core => "+strconv.Quote(core)+"\n")...)
	descriptor, err := os.ReadFile(filepath.Join(core, "providers", "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	writeHostTestFile(t, root, "tools/gorazana-ui/testdata/selected-core.json", descriptor)
	fixtureRoot := filepath.Join(core, "internal", "appui", "testdata", "react-go")
	mod = append(mod, []byte("require github.com/gorazana/ui-react v0.0.0\nreplace github.com/gorazana/ui-react => "+strconv.Quote(filepath.Join(fixtureRoot, "kit"))+"\n")...)
	mod = append(mod, []byte("require github.com/gorazana/ui-react/fixtures/described-module v0.0.0\nreplace github.com/gorazana/ui-react/fixtures/described-module => "+strconv.Quote(filepath.Join(fixtureRoot, "fixture"))+"\n")...)
	writeHostTestFile(t, root, "go.mod", mod)
	sums, err := os.ReadFile(filepath.Join(core, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	writeHostTestFile(t, root, "go.sum", sums)
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("find Go compiler for generated contracts: %v", err)
	}

	for _, pkg := range []string{"./tools/gorazana-ui", "./internal/uiassets/wire", "./react-proof/internal/uiassets/wire", "./variant-proof/legacy-default/internal/uiassets/wire", "./variant-proof/modern-default/internal/uiassets/wire"} {
		cmd := exec.Command(goTool, "test", "-mod=mod", "-count=1", pkg)
		cmd.Dir, cmd.Env = root, append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("generated Go %s: %v\n%s", pkg, err, output)
		}
	}
	// Keep the original generated imports when exporting a fixture for an actual
	// packed-kit TypeScript/Vite check; the Node decoder proof below changes them
	// only so Node can execute TypeScript without a bundler.
	if destination := os.Getenv("GORAZANA_UI_HOST_EXPORT"); destination != "" {
		if !filepath.IsAbs(destination) {
			t.Fatal("GORAZANA_UI_HOST_EXPORT must be an absolute, new directory")
		}
		if err := os.Mkdir(destination, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.CopyFS(filepath.Join(destination, "core", "resources"), os.DirFS(filepath.Join(core, "resources"))); err != nil {
			t.Fatal(err)
		}
		for path, raw := range files {
			writeHostTestFile(t, destination, path, raw)
		}
		for _, path := range []string{"ui/generated/wire.ts", "ui/generated/registry.ts", "internal/uiassets/wire/wire_gen.go", "fixtures.json"} {
			raw, err := os.ReadFile(filepath.Join(root, "react-proof", filepath.FromSlash(path)))
			if err != nil {
				t.Fatal(err)
			}
			writeHostTestFile(t, destination, path, raw)
		}
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Go generation compiled; Node is unavailable for concrete decoder execution")
	}
	runtimeSource, err := os.ReadFile(filepath.Join(core, "resources/js/lib/ui/contract.ts"))
	if err != nil {
		t.Fatal(err)
	}
	for _, proof := range []string{root, filepath.Join(root, "react-proof"), filepath.Join(root, "variant-proof", "legacy-default"), filepath.Join(root, "variant-proof", "modern-default")} {
		wire, err := os.ReadFile(filepath.Join(proof, "ui/generated/wire.ts"))
		if err != nil {
			t.Fatal(err)
		}
		writeHostTestFile(t, proof, "ui/generated/wire.ts", bytes.ReplaceAll(wire, []byte("../../core/resources/js/lib/ui/contract"), []byte("./contract-runtime.ts")))
		raw, err := os.ReadFile(filepath.Join(proof, "ui/generated/registry.ts"))
		if err != nil {
			t.Fatal(err)
		}
		writeHostTestFile(t, proof, "ui/generated/registry.ts", bytes.ReplaceAll(raw, []byte("'./wire'"), []byte("'./wire.ts'")))
		writeHostTestFile(t, proof, "ui/generated/contract-runtime.ts", runtimeSource)
		writeHostTestFile(t, proof, "package.json", []byte("{\"type\":\"module\"}\n"))
		runtimeTest := generatedHostRuntimeTest
		if _, err := os.Stat(filepath.Join(proof, "variant-fixtures.json")); err == nil {
			runtimeTest = generatedHostVariantRuntimeTest
		}
		writeHostTestFile(t, proof, "verify-contracts.mjs", []byte(runtimeTest))
		cmd := exec.Command(node, "--experimental-strip-types", "verify-contracts.mjs")
		cmd.Dir = proof
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("generated concrete decoders in %s: %v\n%s", proof, err, output)
		}
	}
}

func writeHostTestFile(t *testing.T, root, relative string, raw []byte) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0644); err != nil {
		t.Fatal(err)
	}
}

const generatedHostContractTest = `package main
import (
 "bytes"
 "encoding/json"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "testing"
 "github.com/gorazana/core/module"
 "github.com/gorazana/core/testing/fakes"
 "github.com/gorazana/core/ui"
 "github.com/gorazana/core/ui/examples"
 "github.com/gorazana/ui-react/contract"
 fixture "github.com/gorazana/ui-react/fixtures/described-module"
)
func TestCompiledApplicationOutput(t *testing.T) {
 registry, err := examples.Candidate()
 if err != nil { t.Fatal(err) }
 specification := examples.Application(registry.Manifest())
 inputs := specification.Routes
 var routes []module.NamedRoute
 for _, declared := range specification.Routes {
  routes = append(routes, module.NamedRoute{Name:string(declared.Name), Owner:string(declared.Owner), Method:declared.Method, Path:"/fixture/"+string(declared.Name), Params:declared.Parameters})
 }
 files, err := buildContracts(registry, inputs, routes)
 if err != nil { t.Fatal(err) }
 again, err := buildContracts(registry, inputs, routes)
 if err != nil { t.Fatal(err) }
 for name, raw := range files {
  if !bytes.Equal(raw, again[name]) { t.Fatalf("nondeterministic contract %s", name) }
  path := filepath.Join("..", "..", name)
  if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil { t.Fatal(err) }
  if err := os.WriteFile(path, raw, 0644); err != nil { t.Fatal(err) }
 }
 fixtures, err := examples.Fixtures(registry)
 if err != nil { t.Fatal(err) }
 raw, err := json.Marshal(fixtures)
 if err != nil { t.Fatal(err) }
 if err := os.WriteFile(filepath.Join("..", "..", "fixtures.json"), raw, 0644); err != nil { t.Fatal(err) }
 if _, err := buildContracts(registry, inputs, nil); err == nil { t.Fatal("invented a missing route path") }
}

func TestPublishedReactFixture(t *testing.T) {
 manifest, err := ui.BuildManifest(contract.KitID, contract.BuildID, contract.Types())
 if err != nil { t.Fatal(err) }
 if manifest.ContractDigest != "39f4aa255e7edb2318e60af8ce3d6c50c930f6e313a029bed097ac8ce6b9139e" { t.Fatal("pinned kit contract changed") }
 descriptor := fixture.Module()
 app := fakes.App(t)
 coreDescriptor, err := os.ReadFile("testdata/selected-core.json")
 if err != nil { t.Fatal(err) }
 modules := module.NewRegistry(module.New(coreDescriptor), descriptor)
 module.Bind(app, modules)
 for _, provider := range descriptor.Providers() { provider.Register(app) }
 if err := modules.Err(); err != nil { t.Fatal(err) }
 descriptions := ui.Pages.ByOwner(modules, fixture.Key)
 if len(descriptions) != 1 { t.Fatalf("fixture registered %d UI modules, want one", len(descriptions)) }
 spec := ui.Application{KitID:contract.KitID, BuildID:contract.BuildID, Types:contract.Types(), ClientManifest:manifest,
  Modules: descriptions, Permissions: []ui.PermissionID{fixture.ViewPermission},
  Routes: []ui.RouteDefinition{ {Name:ui.RouteName(fixture.ListPageID), Owner:ui.ModuleID(fixture.Key), Method:"GET", Exposed:true} },
 }
 registry, err := ui.Compile(spec)
 if err != nil { t.Fatal(err) }
 inputs := spec.Routes
 named := []module.NamedRoute{ {Name:string(fixture.ListPageID), Owner:fixture.Key, Method:"GET", Path:fixture.ListPath} }
 files, err := buildContracts(registry, inputs, named)
 if err != nil { t.Fatal(err) }
 root := filepath.Join("..", "..", "react-proof")
 for name, raw := range files {
  path := filepath.Join(root, name)
  if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil { t.Fatal(err) }
  if err := os.WriteFile(path, raw, 0644); err != nil { t.Fatal(err) }
 }
 page, err := registry.Page(fixture.ListPageID)
 if err != nil { t.Fatal(err) }
 document, err := page.Schema("", ui.CurrentSchema)
 if err != nil { t.Fatal(err) }
 pageNumber, total := uint32(1), uint64(3)
 data := fixture.ListData{Rows:[]fixture.Row{ {Key:"flora", Name:"Flora Lane", Category:"Operations"} }, Query:fixture.ListQuery{},
  State:fixture.ListState{Pagination:ui.Pagination{Mode:ui.PageNumberPaging, Limit:2, Page:&pageNumber, Total:&total}, Sort:[]ui.Sort{}, VisibleColumns:[]string{"name", "category"}},
 }
 controls := ui.Controls{Context:ui.ResponseContext{Scope:"fixture-session", Instance:"fixture", Generation:1, Request:1}, Revision:"fixture-revision", Page:[]ui.ActionControl{}, Records:[]ui.RecordControls{}, Bulk:[]ui.ActionControl{}, Fields:[]ui.FieldAccess{}, Named:[]ui.NamedActionControl{}}
 response, err := json.Marshal(ui.Response[fixture.ListData]{SchemaRef:document.Ref(), Data:data, Controls:controls, FieldErrors:[]ui.FieldError{}})
 if err != nil { t.Fatal(err) }
 if err := page.ValidateResponseJSON("", response); err != nil { t.Fatal(err) }
 record := examples.Fixture{Schema:document.Bytes(), Response:response}
 if legacy, err := page.Schema("", ui.SchemaV1); err == nil { record.LegacySchema = legacy.Bytes() }
 raw, err := json.Marshal(map[ui.PageID]examples.Fixture{fixture.ListPageID:record})
 if err != nil { t.Fatal(err) }
 if err := os.WriteFile(filepath.Join(root, "fixtures.json"), raw, 0644); err != nil { t.Fatal(err) }
}
`

const generatedHostRuntimeTest = `import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { decodeSchema, decodeResponse, schemaEntry, routes, listState, listRequest } from './ui/generated/registry.ts'
const fixtures = JSON.parse(readFileSync('fixtures.json', 'utf8'))
for (const [pageID, fixture] of Object.entries(fixtures)) {
  const schema = decodeSchema(JSON.stringify(fixture.schema))
  const response = decodeResponse(JSON.stringify(fixture.response), pageID)
  assert.equal(schema.page.id, pageID)
  assert.equal(schemaEntry(response.schemaRef).pageID, pageID)
  assert.ok(schemaEntry(response.schemaRef).url.includes('version=2'))
  if (fixture.legacySchema) {
    const legacy = decodeSchema(JSON.stringify(fixture.legacySchema))
    assert.equal(schemaEntry(legacy.ref).pageID, pageID)
    assert.ok(schemaEntry(legacy.ref).url.includes('version=1'))
  }
  assert.throws(() => decodeResponse(JSON.stringify({ ...fixture.response, data: { ...fixture.response.data, unexpected: true } }), pageID))
  assert.throws(() => decodeResponse(JSON.stringify(fixture.response).replace('"data":', '"data":null,"data":'), pageID))
}
assert.throws(() => schemaEntry({ id: 'unknown', version: 2 }), /Unknown UI schema/)
assert.throws(() => decodeResponse('{}', '__proto__'), /No generated response decoder/)
if (fixtures['access.members.index']) {
  assert.equal(routes.get('access.members.update').method, 'patch')
  assert.throws(() => listState({schema: decodeSchema(JSON.stringify(fixtures['access.members.index'].schema)), response: decodeResponse(JSON.stringify(fixtures['access.members.index'].response), 'access.members.index')}), /explicit typed application adapter/)
}
if (fixtures['described_fixture.records.list']) {
  const pageID = 'described_fixture.records.list'
  const fixture = fixtures[pageID]
  const document = {schema:decodeSchema(JSON.stringify(fixture.schema)), response:decodeResponse(JSON.stringify(fixture.response), pageID)}
  const state = listState(document)
  assert.equal(routes.get(pageID).method, 'get')
  assert.equal(routes.get(pageID).path, '/described_fixture/records')
  assert.deepEqual(state.pagination, {mode:'page_number', limit:2, page:1, nextCursor:null, total:3})
  assert.deepEqual(state.query.columns, ['name', 'category'])
  assert.deepEqual(listRequest(document, {...state.query, search:'Flora', page:2}), {route:pageID, parameters:{q:'Flora', page:'2', format:'data'}})
  assert.throws(() => listRequest(document, {...state.query, filters:[{id:'guess', operator:'eq', value:'guess'}]}), /Unsupported/)
  assert.throws(() => listRequest(document, {...state.query, page:0}), /Unsupported/)
  const empty = structuredClone(fixture.response)
  empty.data.state.sort = null
  empty.data.state.visibleColumns = null
  const emptyDocument = {schema:document.schema, response:decodeResponse(JSON.stringify(empty), pageID)}
  const emptyState = listState(emptyDocument)
  assert.deepEqual(emptyState.query.sort, [])
  assert.deepEqual(emptyState.query.columns, [])
  assert.deepEqual(listRequest(emptyDocument, emptyState.query), {route:pageID, parameters:{q:'', page:'1', format:'data'}})
}
console.log('Generated schema lookup and concrete decoders verified against real compiled Core application fixtures')
`

// Both fixtures use real compiled pages. The named modern variant requires v2;
// the second fixture also keeps a v1-capable named default beside a v2-only base.
const generatedHostVariantContractTest = `
func TestNamedVariantContracts(t *testing.T) {
 const expectNamedVariants = true
 for _, modernDefault := range []bool{false, true} {
  name := "legacy-default"
  if modernDefault { name = "modern-default" }
  t.Run(name, func(t *testing.T) {
   baseline, err := examples.Candidate()
   if err != nil { t.Fatal(err) }
   original, err := baseline.Page("access.members.index")
   if err != nil { t.Fatal(err) }
   _, hasVariants := any(original).(interface { Variants() []ui.VariantID })
   if hasVariants != expectNamedVariants { t.Fatalf("named variant capability = %v, want %v", hasVariants, expectNamedVariants) }
   document, err := original.Schema("", ui.SchemaV2)
   if err != nil { t.Fatal(err) }
   legacy := document.Schema().Page
   legacy.List.Accessories = nil
   modern := document.Schema().Page
   modern.Title = ui.Message{Key:"access.members.modern"}
   namedDefault := legacy
   namedDefault.Title = ui.Message{Key:"access.members.named_default"}
   base := legacy
   if modernDefault { base = modern }
   specification := examples.Application(baseline.Manifest())
   // The example's drawer action requires v2 on every variant; remove those
   // actions so this fixture isolates per-variant presentation capabilities.
   specification.Modules[0].Resources[0].Actions = nil
   specification.Modules[0].Resources[0].Pages[0] = ui.DefinePage[examples.MemberListData](ui.PageSpec{
    Page:base, Route:original.Route(), Policy:original.Policy(),
    Variants:[]ui.VariantSpec{
     {ID:"modern", Page:modern, Policy:original.Policy()},
     {ID:"default", Page:namedDefault, Policy:original.Policy()},
    },
   }, original.ModelSlots()...)
   registry, err := ui.Compile(specification)
   if err != nil { t.Fatal(err) }
   page, err := registry.Page(original.ID())
   if err != nil { t.Fatal(err) }
   inputs := specification.Routes
   var routes []module.NamedRoute
   for _, declared := range specification.Routes {
    routes = append(routes, module.NamedRoute{Name:string(declared.Name), Owner:string(declared.Owner), Method:declared.Method, Path:"/fixture/"+string(declared.Name), Params:declared.Parameters})
   }
   files, err := buildContracts(registry, inputs, routes)
   if err != nil { t.Fatal(err) }
   again, err := buildContracts(registry, inputs, routes)
   if err != nil { t.Fatal(err) }
   root := filepath.Join("..", "..", "variant-proof", name)
   for path, raw := range files {
    if !bytes.Equal(raw, again[path]) { t.Fatalf("nondeterministic named contracts %s", path) }
    destination := filepath.Join(root, path)
    if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil { t.Fatal(err) }
    if err := os.WriteFile(destination, raw, 0644); err != nil { t.Fatal(err) }
   }
   baseFixtures, err := examples.Fixtures(registry)
   if err != nil { t.Fatal(err) }
   var response ui.Response[examples.MemberListData]
   if err := json.Unmarshal(baseFixtures[page.ID()].Response, &response); err != nil { t.Fatal(err) }
   type selection struct {
    Variant ui.VariantID "json:\"variant\""
    Schema json.RawMessage "json:\"schema\""
    Response json.RawMessage "json:\"response\""
    Present bool "json:\"present\""
    URL string "json:\"url\""
   }
   var selections []selection
   for _, variant := range []ui.VariantID{"", "default", "modern"} {
    for _, major := range []ui.SchemaMajor{ui.SchemaV1, ui.SchemaV2} {
     document, err := page.Schema(variant, major)
     if major == ui.SchemaV1 && (variant == "modern" || (variant == "" && modernDefault)) {
      if !errors.Is(err, ui.ErrUnrepresentable) { t.Fatalf("fixture variant %q unexpectedly supports v1: %v", variant, err) }
      continue
     }
     if err != nil { t.Fatal(err) }
     query := ""
     if variant == "default" { query = "variant=default&" }
     if variant == "modern" { query = "variant=modern&" }
     location := "/__gorazana/ui/schema/access.members.index?" + query + fmt.Sprintf("version=%d", major)
     response.SchemaRef = document.Ref()
     raw, err := json.Marshal(response)
     if err != nil { t.Fatal(err) }
     if err := page.ValidateResponseJSON(variant, raw); err != nil { t.Fatal(err) }
     selections = append(selections, selection{Variant:variant, Schema:document.Bytes(), Response:raw, Present:variant == "" || expectNamedVariants, URL:location})
    }
   }
   raw, err := json.Marshal(selections)
   if err != nil { t.Fatal(err) }
   if err := os.WriteFile(filepath.Join(root, "variant-fixtures.json"), raw, 0644); err != nil { t.Fatal(err) }
  })
 }
}
`

const generatedHostVariantRuntimeTest = `import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { decodeSchema, decodeResponse, schemaEntry } from './ui/generated/registry.ts'
const selections = JSON.parse(readFileSync('variant-fixtures.json', 'utf8'))
for (const selection of selections) {
  const {schema, response, variant, present, url} = selection
  const ref = response.schemaRef
  const pageID = 'access.members.index'
  if (!present) {
    assert.throws(() => schemaEntry(ref), /Unknown UI schema or unsupported named variant/)
    assert.throws(() => decodeSchema(JSON.stringify(schema)), /Unknown UI schema or unsupported named variant/)
    assert.throws(() => decodeResponse(JSON.stringify(response), pageID), /Unknown UI schema or unsupported named variant/)
    continue
  }
  assert.deepEqual(schemaEntry(ref), {pageID, variant, url})
  const decoded = decodeSchema(JSON.stringify(schema))
  assert.equal(decoded.page.id, pageID)
  assert.deepEqual({...decoded.ref}, ref)
  assert.deepEqual({...decodeResponse(JSON.stringify(response), pageID).schemaRef}, ref)
  const endpoint = new URL(schemaEntry(ref).url, 'https://fixture.invalid')
  assert.equal(endpoint.pathname, '/__gorazana/ui/schema/access.members.index')
  assert.equal(endpoint.searchParams.get('version'), String(ref.version))
  assert.equal(endpoint.searchParams.get('variant'), variant === '' ? null : variant)
  assert.deepEqual([...endpoint.searchParams.keys()].sort(), variant === '' ? ['version'] : ['variant', 'version'])
}
console.log('Generated default and named variant contracts verified against supported Core')
`
