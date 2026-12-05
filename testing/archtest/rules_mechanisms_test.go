package archtest

import "testing"

func TestMechanismRulesRejectViolations(t *testing.T) {
	cases := []struct{ rule, path, bad, good string }{
		{"D-1", "database/value.go", "var Mutable = 1", "const Immutable = 1"},
		{"D-2", "module/registry.go", "type Registry struct{}; func NewRegistry() *Registry { return &Registry{} }; var registry = NewRegistry()", "type Registry struct{}; func NewRegistry() *Registry { return &Registry{} }; func Create() *Registry { return NewRegistry() }"},
		{"D-3", "module/start.go", "func init() { register() }; func register() {}", "func init() {}"},
		{"D-4", "database/errors.go", "func Read() error { err := errors.New(\"bad\"); return err }", "func Read() error { return errs.Wrap(nil) }"},
		{"D-5", "database/exit.go", "func Run() { os.Exit(1) }", "func mustValue() { panic(\"bad\") }; func New() { mustValue() }"},
		{"D-6", "database/context.go", "func With(ctx context.Context) { _ = context.WithValue(ctx, 1, 2) }", "func With(ctx context.Context) { _ = scope.With(ctx, scope.Scope{}) }"},
		{"D-7", "database/cache.go", "func Read() { facades.Cache().Get(\"tenant-value\") }", "func Read() { facades.Cache().Get(scope.CacheKey(context.Background(), \"value\")) }"},
		{"D-8", "database/events.go", "func SQL() string { return \"INSERT INTO core_events (id) VALUES (?)\" }", "func SQL() string { return \"SELECT id FROM core_events\" }"},
	}
	for _, tc := range cases {
		for _, valid := range []bool{false, true} {
			t.Run(tc.rule+map[bool]string{true: "/valid", false: "/violation"}[valid], func(t *testing.T) {
				body := tc.bad
				if valid {
					body = tc.good
				}
				a := parseFixture(t, map[string]string{tc.path: "package " + mechanismTestPackage(tc.path) + "\nimport (\"context\"; \"errors\"; \"os\"; \"github.com/goravel/framework/facades\"; \"github.com/gorazana/core/kernel/scope\"; \"github.com/gorazana/core/kernel/errs\")\n" + body}, true)
				a.checkMechanisms()
				assertRuleFinding(t, a, tc.rule, !valid)
			})
		}
	}
}

func mechanismTestPackage(path string) string {
	if len(path) > 7 && path[:7] == "module/" {
		return "module"
	}
	return "database"
}

func TestMechanismExceptionsAreNarrow(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"kernel/extension/point.go": pointDefinitionFixture,
		"module/points.go":          "package module\nimport (\"embed\"; \"github.com/gorazana/core/kernel/extension\")\nvar Files embed.FS\nvar Points = extension.Define[string](\"core.points\", extension.Options[string]{})",
		"kernel/scope/context.go":   "package scope\nimport \"context\"\nfunc With(ctx context.Context) context.Context { return context.WithValue(ctx, 1, 2) }",
		"cmd/tool/main.go":          "package main\nimport \"os\"\nfunc main() { os.Exit(1) }",
	}, true)
	a.checkMechanisms()
	for _, rule := range []string{"D-1", "D-2", "D-5", "D-6"} {
		assertRuleFinding(t, a, rule, false)
	}
}

func TestMustHelperCalledAfterBootStillReportsPanic(t *testing.T) {
	a := parseFixture(t, map[string]string{"database/runtime.go": "package database\nfunc mustValue() { panic(\"bad\") }; func Handle() { mustValue() }"}, true)
	a.checkMechanisms()
	assertRuleFinding(t, a, "D-5", true)
}

func TestMechanismBootPanicReachability(t *testing.T) {
	provider := `package providers
import "github.com/goravel/framework/contracts/foundation"
type CoreProvider struct{}
func (*CoreProvider) Register(foundation.Application) {}
`
	cases := []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"provider boot", map[string]string{"providers/provider.go": provider + `
func (*CoreProvider) Boot(foundation.Application) { mustValue() }
func mustValue() { panic("bad") }
`}, false},
		{"provider with value register", map[string]string{"providers/provider.go": `package providers
import "github.com/goravel/framework/contracts/foundation"
type CoreProvider struct{}
func (CoreProvider) Register(foundation.Application) {}
func (*CoreProvider) Boot(foundation.Application) { mustValue() }
func mustValue() { panic("bad") }
`}, false},
		{"bootstrap boot", map[string]string{"bootstrap/app.go": `package bootstrap
func Boot() { mustValue() }
func mustValue() { panic("bad") }
`}, false},
		{"runtime calls provider boot", map[string]string{"providers/provider.go": provider + `
func (p *CoreProvider) Handle() { p.Boot(nil) }
func (*CoreProvider) Boot(foundation.Application) { mustValue() }
func mustValue() { panic("bad") }
`}, true},
		{"runtime calls bootstrap boot", map[string]string{
			"bootstrap/app.go": `package bootstrap
func Boot() { mustValue() }
func mustValue() { panic("bad") }
`,
			"http/handler.go": `package http
import "github.com/gorazana/core/bootstrap"
func Handle() { bootstrap.Boot() }
`,
		}, true},
		{"indirect method chain", map[string]string{"providers/provider.go": provider + `
func (p *CoreProvider) Handle() { p.prepare() }
func (p *CoreProvider) prepare() { p.Boot(nil) }
func (p *CoreProvider) Boot(foundation.Application) { p.validate() }
func (p *CoreProvider) validate() { p.mustValue() }
func (*CoreProvider) mustValue() { panic("bad") }
`}, true},
		{"boot method helper", map[string]string{"providers/provider.go": provider + `
func (p *CoreProvider) Boot(foundation.Application) { p.mustValue() }
func (*CoreProvider) mustValue() { panic("bad") }
`}, false},
		{"other receiver stays separate", map[string]string{"providers/provider.go": provider + `
func (p *CoreProvider) Boot(foundation.Application) { p.mustValue() }
func (*CoreProvider) mustValue() { panic("bad") }
type Handler struct{}
func (p *Handler) Handle() { p.mustValue() }
func (*Handler) mustValue() {}
`}, false},
		{"ordinary boot function", map[string]string{"providers/provider.go": `package providers
func Boot() { mustValue() }
func mustValue() { panic("bad") }
`}, true},
		{"boot method without provider contract", map[string]string{"providers/provider.go": `package providers
type Worker struct{}
func (*Worker) Register() {}
func (*Worker) Boot() { mustValue() }
func mustValue() { panic("bad") }
`}, true},
		{"provider-shaped local application", map[string]string{"providers/provider.go": `package providers
type Application interface{}
type Worker struct{}
func (*Worker) Register(Application) {}
func (*Worker) Boot(Application) { mustValue() }
func mustValue() { panic("bad") }
`}, true},
		{"other boot prefix", map[string]string{"providers/provider.go": provider + `
func (*CoreProvider) Boot(foundation.Application) {}
func (*CoreProvider) BootRequest() { mustValue() }
func mustValue() { panic("bad") }
`}, true},
		{"provider panic requires must helper", map[string]string{"providers/provider.go": provider + `
func (*CoreProvider) Boot(foundation.Application) { panic("bad") }
`}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := parseFixture(t, tc.files, true)
			a.checkMechanisms()
			assertRuleFinding(t, a, "D-5", tc.want)
		})
	}
}

func TestEventWritesThroughORMAndNilTransactionsAreRejected(t *testing.T) {
	a := parseFixture(t, map[string]string{"database/event.go": "package database\nimport \"github.com/goravel/framework/facades\"\nfunc Write() { facades.Orm().Query().Table(\"core_events\").Create(nil) }"}, true)
	a.checkMechanisms()
	assertRuleFinding(t, a, "D-8", true)
}

func TestEventPublisherNeedsTransactionAndOwnsItsSubpackages(t *testing.T) {
	a := parseFixture(t, map[string]string{"database/publish.go": "package database\nimport (\"context\"; \"github.com/gorazana/core/events\")\nfunc Write(p events.Publisher) { p.Publish(context.Background(), nil) }"}, true)
	a.checkMechanisms()
	assertRuleFinding(t, a, "D-8", true)
	b := parseFixture(t, map[string]string{"events/relay/store.go": "package relay\nfunc SQL() string { return \"INSERT INTO core_events (id) VALUES (?)\" }"}, true)
	b.checkMechanisms()
	assertRuleFinding(t, b, "D-8", false)
}

func TestInitIncrementIsASideEffect(t *testing.T) {
	a := parseFixture(t, map[string]string{"module/init.go": "package module\nvar counter int\nfunc init() { counter++ }"}, true)
	a.checkMechanisms()
	assertRuleFinding(t, a, "D-3", true)
}

func TestMechanismErrorValuesRespectIdentifierScope(t *testing.T) {
	cases := []struct {
		name, body string
		want       bool
	}{
		{"other function local", `func helper() { err := errors.New("unrelated"); _ = err }; func Read(err error) error { return err }`, false},
		{"shadowed local", `func Read(err error) error { { err := errors.New("unrelated"); _ = err }; return err }`, false},
		{"shadow cannot conceal raw error", `func Read() error { err := errors.New("raw"); { err := wrapped(); _ = err }; return err }`, true},
		{"closure cannot clear raw error", `func Read() error { err := errors.New("raw"); _ = func() { err = nil }; return err }`, true},
		{"other function global assignment", `var err error; func helper() { err = errors.New("unrelated") }; func Read() error { return err }`, false},
		{"parameter shadows global", `var err = errors.New("unrelated"); func Read(err error) error { return err }`, false},
		{"closure parameter shadows outer", `func Read() error { err := errors.New("unrelated"); _ = err; inner := func(err error) error { return err }; return inner(nil) }`, false},
		{"zero value shadows raw error", `func Read() error { err := errors.New("unrelated"); _ = err; { var err error; return err } }`, false},
		{"same variable wrapped", `func Read() error { err := errors.New("raw"); err = wrapped(); return err }`, false},
	}
	for _, typed := range []bool{true, false} {
		for _, tc := range cases {
			t.Run(tc.name+map[bool]string{true: "/typed", false: "/syntax"}[typed], func(t *testing.T) {
				a := parseFixture(t, map[string]string{"database/errors.go": "package database\nimport \"errors\"\nfunc wrapped() error { return nil }\n" + tc.body}, true)
				if !typed {
					a.files[0].pkg.TypesInfo = nil
				}
				a.checkMechanisms()
				assertRuleFinding(t, a, "D-4", tc.want)
			})
		}
	}
}

func TestMechanismEventValuesRespectIdentifierScope(t *testing.T) {
	cases := []struct {
		name, body string
		want       bool
	}{
		{"other function local", `func helper() { q := query{}.Table("core_events"); _ = q }; func Write(q query) { q.Create() }`, false},
		{"shadow cannot conceal event write", `func Write() { q := query{}.Table("core_events"); { q := query{}.Table("other"); _ = q }; q.Create() }`, true},
		{"unrelated shadow event query", `func Write() { q := query{}.Table("other"); { q := query{}.Table("core_events"); _ = q }; q.Create() }`, false},
		{"other function global assignment", `var q = query{}.Table("other"); func helper() { q = query{}.Table("core_events") }; func Write() { q.Create() }`, false},
		{"parameter shadows global", `var q = query{}.Table("core_events"); func Write(q query) { q.Create() }`, false},
		{"closure parameter shadows outer", `func Write() { q := query{}.Table("core_events"); _ = q; _ = func(q query) { q.Create() } }`, false},
		{"same variable event query", `func Write() { q := query{}.Table("other"); q = query{}.Table("core_events"); q.Create() }`, true},
	}
	for _, typed := range []bool{true, false} {
		for _, tc := range cases {
			t.Run(tc.name+map[bool]string{true: "/typed", false: "/syntax"}[typed], func(t *testing.T) {
				a := parseFixture(t, map[string]string{"database/events.go": "package database\ntype query struct{}\nfunc (query) Table(string) query { return query{} }; func (query) Create() {}\n" + tc.body}, true)
				if !typed {
					a.files[0].pkg.TypesInfo = nil
				}
				a.checkMechanisms()
				assertRuleFinding(t, a, "D-8", tc.want)
			})
		}
	}
}
