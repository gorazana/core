package console

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/goravel/framework/auth/access"
	goravelconsole "github.com/goravel/framework/console"
	"github.com/goravel/framework/contracts/binding"
	frameworkconsole "github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	frameworkfoundation "github.com/goravel/framework/foundation"

	"github.com/gorazana/core/authz"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

// probeCommand records what its Handle saw through the wrapped context.
type probeCommand struct {
	signature string
	run       func(frameworkconsole.Context)
	ctx       context.Context
	scope     scope.Scope
	option    string
	argument  string
}

func (p *probeCommand) Signature() string   { return p.signature }
func (p *probeCommand) Description() string { return "Probe " + p.signature }
func (p *probeCommand) Extend() command.Extend {
	return command.Extend{
		Category:  "probe",
		Flags:     []command.Flag{&command.StringFlag{Name: "name"}},
		Arguments: []command.Argument{&command.ArgumentString{Name: "first"}},
	}
}
func (p *probeCommand) Handle(ctx frameworkconsole.Context) error {
	p.ctx, p.scope = ctx, scope.From(ctx)
	p.option, p.argument = ctx.Option("name"), ctx.ArgumentString("first")
	ctx.Info("probe ran")
	if p.run != nil {
		p.run(ctx)
	}
	return nil
}

// shutdownProbe also implements Goravel's Shutdownable.
type shutdownProbe struct {
	probeCommand
	shutdown scope.Scope
}

func (p *shutdownProbe) Shutdown(ctx frameworkconsole.Context) error {
	p.shutdown = scope.From(ctx)
	return nil
}

// fakeConsoleContext is a Goravel console context with a chosen
// context.Context, options, arguments and captured output.
type fakeConsoleContext struct {
	frameworkconsole.Context
	ctx     context.Context
	options map[string]string
	args    map[string]string
	lines   []string
}

func (c *fakeConsoleContext) Deadline() (time.Time, bool)      { return c.ctx.Deadline() }
func (c *fakeConsoleContext) Done() <-chan struct{}            { return c.ctx.Done() }
func (c *fakeConsoleContext) Err() error                       { return c.ctx.Err() }
func (c *fakeConsoleContext) Value(key any) any                { return c.ctx.Value(key) }
func (c *fakeConsoleContext) Option(key string) string         { return c.options[key] }
func (c *fakeConsoleContext) ArgumentString(key string) string { return c.args[key] }
func (c *fakeConsoleContext) Info(message string)              { c.lines = append(c.lines, message) }

func artisanRegistry(t *testing.T, commands ...frameworkconsole.Command) *module.Registry {
	t.Helper()
	registry := unfinishedConsoleRegistry(t, fakes.App(t))
	for _, c := range commands {
		Commands.Add(registry.Registrar("core"), c)
	}
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	return registry
}

func TestArtisanWrapsEveryCommandInOrderWithItsOwnMetadata(t *testing.T) {
	first, second := &probeCommand{signature: "probe:first"}, &shutdownProbe{probeCommand: probeCommand{signature: "probe:second"}}
	registry := artisanRegistry(t, first, second, &devWorkerFixture{})
	plain, wrapped := Commands.All(registry), Artisan(registry)
	if len(plain) != len(wrapped) || len(plain) != 3 {
		t.Fatalf("Artisan returned %d commands for %d", len(wrapped), len(plain))
	}
	filter := CommandsFilter("production", []string{"probe"})
	for i := range plain {
		if wrapped[i].Signature() != plain[i].Signature() || wrapped[i].Description() != plain[i].Description() || !reflect.DeepEqual(wrapped[i].Extend(), plain[i].Extend()) {
			t.Fatalf("command %d: wrapped %q differs from %q", i, wrapped[i].Signature(), plain[i].Signature())
		}
		if Allowed(filter, wrapped[i].Signature()) != Allowed(filter, plain[i].Signature()) {
			t.Fatalf("filter answers differ for %q", plain[i].Signature())
		}
	}
	if _, ok := wrapped[0].(frameworkconsole.Shutdownable); ok {
		t.Fatal("a plain command's wrapper implements Shutdownable")
	}
	shutdownable, ok := wrapped[1].(frameworkconsole.Shutdownable)
	if !ok {
		t.Fatal("a shutdownable command's wrapper does not implement Shutdownable")
	}
	tenantScope := scope.Scope{Tenant: 0, Correlation: "c-1"}
	if err := shutdownable.Shutdown(&fakeConsoleContext{ctx: scope.With(t.Context(), tenantScope)}); err != nil {
		t.Fatal(err)
	}
	if second.shutdown != (scope.Scope{Correlation: "c-1", Actor: scope.Actor{Kind: scope.System}}) {
		t.Fatalf("Shutdown scope = %+v", second.shutdown)
	}
}

func TestArtisanHandleRunsAsSystemThroughTheOriginalContext(t *testing.T) {
	probe := &probeCommand{signature: "probe:run"}
	wrapped := Artisan(artisanRegistry(t, probe))[0]
	parent, cancel := context.WithCancel(t.Context())
	console := &fakeConsoleContext{ctx: parent, options: map[string]string{"name": "ada"}, args: map[string]string{"first": "first"}}
	if err := wrapped.Handle(console); err != nil {
		t.Fatal(err)
	}
	if probe.scope != (scope.Scope{Tenant: 0, Actor: scope.Actor{Kind: scope.System}}) {
		t.Fatalf("Handle scope = %+v", probe.scope)
	}
	if probe.option != "ada" || probe.argument != "first" || !slices.Equal(console.lines, []string{"probe ran"}) {
		t.Fatalf("console methods not delegated: %q %q %q", probe.option, probe.argument, console.lines)
	}
	select {
	case <-probe.ctx.Done():
		t.Fatal("probe context done before cancellation")
	default:
	}
	cancel()
	select {
	case <-probe.ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("cancelling the original context did not reach the command")
	}
	if probe.ctx.Err() == nil {
		t.Fatal("probe context has no error after cancellation")
	}
}

type countingPort struct{ calls int }

func (p *countingPort) Allows(context.Context, string, ...subject.Ref) (bool, error) {
	p.calls++
	return false, nil
}
func (p *countingPort) AllowsEach(context.Context, []string) (map[string]bool, error) {
	p.calls++
	return map[string]bool{}, nil
}
func (p *countingPort) Where(context.Context, string) ([]string, bool, error) {
	p.calls++
	return nil, false, nil
}

type disabledEntitlements struct {
	contracts.Entitlements
	disabled string
}

func (e disabledEntitlements) ModuleEnabled(_ context.Context, key string) bool {
	return key != e.disabled
}

// Through Goravel's own console: a module permission inside an Artisan
// command is authorised by core as System without reaching the port, and a
// disabled module's permission is still refused (ADR-23 R59.7.4, R59.10).
func TestArtisanCommandRunsAsSystemThroughGoravel(t *testing.T) {
	app := fakes.App(t)
	installed := []module.Module{
		module.New([]byte(`{"schema":2,"key":"operators","package":"example.test/operators","version":"1.0.0","core":"^` + module.CoreVersion + `","title":"Operators","summary":"Operators fixture"}`)),
		module.New([]byte(`{"schema":2,"key":"archive","package":"example.test/archive","version":"1.0.0","core":"^` + module.CoreVersion + `","title":"Archive","summary":"Archive fixture"}`)),
	}
	registry := unfinishedConsoleRegistry(t, app, installed...)
	for _, owner := range []string{"operators", "archive"} {
		security.Declarations.Add(module.For(app, owner), security.Permission{Name: owner + ".records.view", Label: owner + ".view", Available: security.InstallationOnly})
	}
	var enabled, disabled bool
	var enabledErr, disabledErr error
	probe := &probeCommand{signature: "probe:authz", run: func(ctx frameworkconsole.Context) {
		enabled, enabledErr = authz.Allows(ctx, "operators.records.view")
		disabled, disabledErr = authz.Allows(ctx, "archive.records.view")
	}}
	Commands.Add(registry.Registrar("operators"), probe)
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	port := &countingPort{}
	app.Instance(security.PermissionsBinding, port)
	app.Instance(contracts.EntitlementsBinding, disabledEntitlements{disabled: "archive"})
	app.Instance(binding.Gate, access.NewGate(t.Context()))
	if err := authz.Register(app); err != nil {
		t.Fatal(err)
	}
	previous := frameworkfoundation.App
	frameworkfoundation.App = app
	t.Cleanup(func() { frameworkfoundation.App = previous })

	artisan := goravelconsole.NewApplication("artisan", "", "", "", true)
	artisan.Register(Artisan(registry))
	if err := artisan.Run([]string{"main", "artisan", "--no-ansi", "probe:authz", "--name=ada", "first"}, false); err != nil {
		t.Fatal(err)
	}
	if probe.scope != (scope.Scope{Actor: scope.Actor{Kind: scope.System}}) || probe.option != "ada" || probe.argument != "first" {
		t.Fatalf("probe saw scope %+v, option %q, argument %q", probe.scope, probe.option, probe.argument)
	}
	if !enabled || enabledErr != nil || port.calls != 0 {
		t.Fatalf("enabled module permission = %v, %v after %d port calls; want true without the port", enabled, enabledErr, port.calls)
	}
	if disabled || disabledErr != nil {
		t.Fatalf("disabled module permission = %v, %v", disabled, disabledErr)
	}
}

// The generated bootstrap hands Goravel only console.Artisan(registry), so
// every console.Commands command runs as System (ADR-23 R59.10).
func TestBootstrapStubPassesArtisanToWithCommands(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "stubs", "bootstrap", "app.go.stub"))
	if err != nil {
		t.Fatal(err)
	}
	stub := string(raw)
	if !strings.Contains(stub, "WithCommands(func() []contractsconsole.Command { return console.Artisan(registry) })") || strings.Contains(stub, "Commands.All(") {
		t.Fatal("bootstrap stub does not pass console.Artisan(registry) to WithCommands")
	}
}
