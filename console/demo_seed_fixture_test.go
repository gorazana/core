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

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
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

// demoOperations is the tenancy.Tenants of the demo fixture: tenant 1 at
// demo.example.test, tenant 2 (suspended) at paused.example.test.
type demoOperations struct {
	tenancy.Tenants
	hosts                             map[string]scope.TenantID
	tenantCalls, enterCalls, releases int
	listErr, enterErr                 error
	entered                           context.Context
}

// EnterHost maps the host and enters its tenant through Enter, so the
// fixture counts both steps of the one port call.
func (o *demoOperations) EnterHost(ctx context.Context, req security.Request) (context.Context, func(), error) {
	o.tenantCalls++
	if o.listErr != nil {
		return nil, nil, o.listErr
	}
	if id, ok := o.hosts[req.Host()]; ok {
		return o.Enter(ctx, id)
	}
	return nil, nil, errs.New(errs.NotFound, "fixture.tenancy.unknown_host", "")
}
func (o *demoOperations) Enter(ctx context.Context, id scope.TenantID) (context.Context, func(), error) {
	o.enterCalls++
	if o.enterErr != nil {
		return nil, nil, o.enterErr
	}
	if id == 2 {
		return nil, nil, errs.New(errs.Forbidden, "fixture.tenancy.suspended", "")
	}
	o.entered = scope.WithTenant(ctx, id)
	return o.entered, func() { o.releases++ }, nil
}

func demoApplication(t *testing.T) (foundation.Application, *module.Registry, *demoOperations) {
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
	ops := &demoOperations{hosts: map[string]scope.TenantID{"demo.example.test": 1, "paused.example.test": 2}}
	app.Instance(tenancy.TenantsBinding, ops)
	return app, r, ops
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
