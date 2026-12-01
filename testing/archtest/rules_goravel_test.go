package archtest

import (
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/packages"
)

func goravelFixtureContract(path, name string, methods ...string) *packages.Package {
	p := types.NewPackage(path, name)
	var funcs []*types.Func
	for _, method := range methods {
		funcs = append(funcs, types.NewFunc(token.NoPos, p, method, types.NewSignatureType(nil, nil, nil, types.NewTuple(), types.NewTuple(), false)))
	}
	iface := types.NewInterfaceType(funcs, nil).Complete()
	p.Scope().Insert(types.NewTypeName(token.NoPos, p, "Contract", iface))
	return &packages.Package{PkgPath: path, Types: p}
}

func TestGoravelFacadeSurface(t *testing.T) {
	for _, valid := range []bool{false, true} {
		name := "Cache"
		if valid {
			name = "Modules"
		}
		a := parseFixture(t, map[string]string{"facades/get.go": "package facades\nfunc " + name + "() {}"}, true)
		a.checkGoravel()
		assertRuleFinding(t, a, "E-1", !valid)
	}
}

func TestGoravelFacadeRejectsExportedValuesAndTypes(t *testing.T) {
	cases := []struct {
		name, declaration string
		want              bool
	}{
		{"forwarded function variable", "var Print = fmt.Println", true},
		{"approved name variable", "var Modules = func() {}", true},
		{"constant", "const Version = 1", true},
		{"approved name constant", "const Optional = 1", true},
		{"type alias", "type Cache = interface { Get() }", true},
		{"approved name type", "type Modules interface { Get() }", true},
		{"private forwarding", "var print = fmt.Println", false},
		{"approved function", "func Modules() {}", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{"facades/surface.go": "package facades\nimport \"fmt\"\n" + tc.declaration}, true)
			a.checkGoravel()
			assertRuleFinding(t, a, "E-1", tc.want)
		})
	}
}

func TestGoravelInterfaceDuplicationUsesLoadedMethodSets(t *testing.T) {
	for _, valid := range []bool{false, true} {
		name := "Get"
		if valid {
			name = "LookupScopedValue"
		}
		a := parseFixture(t, map[string]string{"contracts/cache.go": "package contracts\ntype Cache interface { " + name + "() }"}, true)
		a.goravel = []*packages.Package{goravelFixtureContract("github.com/goravel/framework/contracts/cache", "cache", "Get", "Put")}
		a.checkGoravel()
		assertRuleFinding(t, a, "E-2", !valid)
	}
}

func TestGoravelFacilityAccessUsesFacades(t *testing.T) {
	for _, valid := range []bool{false, true} {
		path, src := "cache/cache.go", "package cache\nimport _ \"github.com/goravel/framework/cache\""
		if valid {
			path, src = "jobs/jobs.go", "package jobs\nimport _ \"github.com/goravel/framework/facades\""
		}
		a := parseFixture(t, map[string]string{path: src}, true)
		a.checkGoravel()
		assertRuleFinding(t, a, "E-3", !valid)
	}
}

func TestGoravelFacilitiesDoNotUseCoreFacadeDuplicates(t *testing.T) {
	a := parseFixture(t, map[string]string{"jobs/dispatch.go": "package jobs\nimport \"github.com/gorazana/core/facades\"\nfunc Dispatch() { facades.Queue() }"}, true)
	a.checkGoravel()
	assertRuleFinding(t, a, "E-3", true)
	b := parseFixture(t, map[string]string{"jobs/dispatch.go": "package jobs\nimport \"github.com/goravel/framework/facades\"\nfunc Dispatch() { facades.Queue() }"}, true)
	b.checkGoravel()
	assertRuleFinding(t, b, "E-3", false)
}

func TestArtisanCommandsNeedContractAndPointRegistration(t *testing.T) {
	files := map[string]string{"console/command.go": "package console\ntype Command struct{}\nfunc (*Command) Signature() {}\nfunc (*Command) Handle() {}"}
	a := parseFixture(t, files, true)
	contract := goravelFixtureContract("github.com/goravel/framework/contracts/console", "console", "Signature", "Handle")
	obj := contract.Types.Scope().Lookup("Contract")
	contract.Types.Scope().Insert(types.NewTypeName(token.NoPos, contract.Types, "Command", obj.Type()))
	a.goravel = []*packages.Package{contract}
	a.checkGoravel()
	assertRuleFinding(t, a, "E-4", true)
	files["console/register.go"] = "package console\nfunc Register() { Commands.Add(nil, &Command{}) }"
	b := parseFixture(t, files, true)
	b.goravel = []*packages.Package{contract}
	b.checkGoravel()
	assertRuleFinding(t, b, "E-4", false)
}

func TestArtisanClassificationUsesGoravelMiddlewareTypes(t *testing.T) {
	loaderOfflineEnvironment(t)
	root, err := moduleRoot("")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"http/handlers.go": `package http

import (
	console "github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	http "github.com/goravel/framework/contracts/http"
)

type requestScope struct{}
func (*requestScope) Signature() string { return "core.request_scope" }
func (*requestScope) Handle(http.Context) {}
var _ http.Middleware = (*requestScope)(nil)

type valueMiddleware struct{}
func (valueMiddleware) Signature() string { return "core.value" }
func (valueMiddleware) Handle(http.Context) {}
var _ http.Middleware = valueMiddleware{}

// A real command in the same package still needs point registration.
type rawCommand struct{}
func (*rawCommand) Signature() string { return "core:raw" }
func (*rawCommand) Description() string { return "raw command" }
func (*rawCommand) Extend() command.Extend { return command.Extend{} }
func (*rawCommand) Handle(console.Context) error { return nil }
var _ console.Command = (*rawCommand)(nil)

// An incomplete command must still fail both E-4 requirements.
type incompleteCommand struct{}
func (*incompleteCommand) Signature() string { return "core:incomplete" }
func (*incompleteCommand) Handle(console.Context) error { return nil }
`}
	// Reuse the pinned dependencies, loading fixture and contracts in one type
	// universe. A method-name-only fixture cannot distinguish these contracts.
	for _, name := range []string{"go.mod", "go.sum"} {
		contents, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(contents)
	}
	dir := writeLoaderModule(t, t.TempDir(), files)
	a, err := loadAudit(Options{Dir: dir, Key: "core"}, true)
	if err != nil {
		t.Fatal(err)
	}
	a.checkGoravel()
	got := map[string]int{}
	for _, finding := range a.findings {
		if finding.Rule == "E-4" {
			got[finding.Symbol]++
		}
	}
	for _, tc := range []struct {
		symbol string
		want   int
	}{
		{"requestScope", 0},
		{"valueMiddleware", 0},
		{"rawCommand", 1},
		{"incompleteCommand", 2},
	} {
		if got[tc.symbol] != tc.want {
			t.Errorf("%s: got %d E-4 findings, want %d; all findings: %+v", tc.symbol, got[tc.symbol], tc.want, a.findings)
		}
	}
}

func TestGoravelDefectShimsRequireUpstreamIssue(t *testing.T) {
	a := parseFixture(t, map[string]string{"storage/shim.go": "package storage\n// Goravel workaround for a filesystem defect.\nfunc Safe() {}"}, true)
	a.checkGoravel()
	assertRuleFinding(t, a, "E-5", true)
	b := parseFixture(t, map[string]string{"storage/shim.go": "package storage\n// Goravel workaround for a filesystem defect.\nfunc Safe() {}"}, true)
	b.allow = []exception{{Rule: "E-5", Path: "storage/shim.go", Reason: "Goravel filesystem defect", Owner: "core", RemovalStep: "21", Upstream: "https://github.com/goravel/framework/issues/123"}}
	b.checkGoravel()
	assertRuleFinding(t, b, "E-5", false)
}
