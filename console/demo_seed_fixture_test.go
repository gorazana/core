package console

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/binding"
	frameworkconsole "github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

type demoCommandContext struct {
	frameworkconsole.Context
	ctx              context.Context
	options          map[string]string
	infos, successes []string
}

func (c *demoCommandContext) Deadline() (time.Time, bool) { return c.ctx.Deadline() }
func (c *demoCommandContext) Done() <-chan struct{}       { return c.ctx.Done() }
func (c *demoCommandContext) Err() error                  { return c.ctx.Err() }
func (c *demoCommandContext) Value(key any) any           { return c.ctx.Value(key) }
func (c *demoCommandContext) Option(key string) string    { return c.options[key] }
func (c *demoCommandContext) Info(value string)           { c.infos = append(c.infos, value) }
func (c *demoCommandContext) Success(value string)        { c.successes = append(c.successes, value) }

type demoOperations struct {
	contracts.TenantOperations
	ids                               []uint
	tenantCalls, enterCalls, releases int
	listErr, enterErr                 error
	entered                           context.Context
}

func (o *demoOperations) Tenants(context.Context) ([]uint, error) {
	o.tenantCalls++
	return o.ids, o.listErr
}
func (o *demoOperations) EnterTenant(ctx context.Context, id uint) (context.Context, func(), error) {
	o.enterCalls++
	if o.enterErr != nil {
		return nil, nil, o.enterErr
	}
	o.entered = scope.WithTenant(ctx, scope.TenantID(id))
	return o.entered, func() { o.releases++ }, nil
}

type demoCommandDirectory struct {
	contracts.TenantDirectory
	rows  map[uint]contracts.TenantSummary
	err   error
	calls int
}

func (d *demoCommandDirectory) Tenants(_ context.Context, ids []uint) (map[uint]contracts.TenantSummary, error) {
	d.calls++
	if d.err != nil {
		return nil, d.err
	}
	rows := map[uint]contracts.TenantSummary{}
	for _, id := range ids {
		if row, ok := d.rows[id]; ok {
			rows[id] = row
		}
	}
	return rows, nil
}

func demoApplication(t *testing.T) (foundation.Application, *module.Registry, *demoOperations, *demoCommandDirectory) {
	t.Helper()
	t.Setenv("APP_KEY", "0123456789abcdef0123456789abcdef")
	app := fakes.App(t)
	cfg := frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env"))
	cfg.Add("app", map[string]any{"env": "local"})
	cfg.Add("core", map[string]any{"capabilities": map[string]string{}})
	app.Instance(binding.Config, cfg)
	var modules []module.Module
	for _, key := range []string{"core", "files", "directory"} {
		pkg := "example.test/" + key
		if key == "core" {
			pkg = "github.com/gorazana/core"
		}
		raw, err := json.Marshal(map[string]any{"schema": 2, "key": key, "package": pkg, "version": "0.9.0", "core": "^0.9.0", "title": key, "summary": "Demo command fixture"})
		if err != nil {
			t.Fatal(err)
		}
		modules = append(modules, module.New(raw))
	}
	r := module.NewRegistry(modules...)
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	ops := &demoOperations{ids: []uint{1, 2}}
	directory := &demoCommandDirectory{rows: map[uint]contracts.TenantSummary{
		1: {ID: 1, Status: "active", Domains: []string{"demo.example.test"}},
		2: {ID: 2, Status: "suspended", Domains: []string{"paused.example.test"}},
	}}
	app.Instance(contracts.TenantOperationsBinding, ops)
	app.Instance(contracts.TenantDirectoryBinding, directory)
	return app, r, ops, directory
}

func demoContext(t *testing.T, selection, size string) *demoCommandContext {
	t.Helper()
	return &demoCommandContext{ctx: scope.With(t.Context(), scope.Scope{Actor: scope.Actor{ID: 7, Kind: scope.User}, Correlation: "demo-request"}), options: map[string]string{"organisation": " DEMO.EXAMPLE.TEST ", "modules": selection, "size": size}}
}

type demoOrdinarySeeder struct{ runs int }

func (*demoOrdinarySeeder) Signature() string { return "ordinary" }
func (s *demoOrdinarySeeder) Run() error      { s.runs++; return nil }

func demoFinalize(t *testing.T, registry *module.Registry, seed func(context.Context, int) error) {
	t.Helper()
	database.DemoSeeders.Add(registry.Registrar("files"), database.DemoSeeder{Name: "files.demo", Seed: seed})
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
}
