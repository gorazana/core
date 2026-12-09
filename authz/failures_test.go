package authz

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"

	ginengine "github.com/gin-gonic/gin"
	"github.com/goravel/framework/auth/access"
	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	contractslog "github.com/goravel/framework/contracts/log"
	frameworkfoundation "github.com/goravel/framework/foundation"
	goravelgin "github.com/goravel/gin"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	"github.com/gorazana/core/contracts/tenancy"
	tenancyfake "github.com/gorazana/core/contracts/tenancy/fake"
	coredatabase "github.com/gorazana/core/database"
	corehttp "github.com/gorazana/core/http"
	kernelerrs "github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

// countingLog counts Warning(f) and Errorf (Errorf carries a stack trace).
type countingLog struct {
	contractslog.Log
	mu       sync.Mutex
	warnings int
	errors   int
}

func (l *countingLog) WithContext(context.Context) contractslog.Log { return l }
func (l *countingLog) Warning(...any)                               { l.count(&l.warnings) }
func (l *countingLog) Warningf(string, ...any)                      { l.count(&l.warnings) }
func (l *countingLog) Errorf(string, ...any)                        { l.count(&l.errors) }
func (l *countingLog) count(n *int) {
	l.mu.Lock()
	*n++
	l.mu.Unlock()
}

type fixture struct {
	app     foundation.Application
	log     *countingLog
	gate    *capturedGate
	store   *securityfake.Store
	modules *module.Registry
}

// capturedGate records Define while keeping a working Gate.
type capturedGate struct {
	*access.Gate
	defined map[string]bool
}

func (g *capturedGate) Define(ability string, callback func(context.Context, map[string]any) contractsaccess.Response) {
	g.defined[ability] = true
	g.Gate.Define(ability, callback)
}

// newFixture installs core and owners, each declaring "<owner>.records.view",
// binds the security fake unless open, and registers the Gate abilities.
func newFixture(t *testing.T, open bool, owners ...string) *fixture {
	t.Helper()
	app := fakes.App(t, fakes.Open())
	installed := []module.Module{module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"` + module.CoreVersion + `","core":"^` + module.CoreVersion + `","title":"Core","summary":"Core fixture"}`))}
	for _, owner := range owners {
		installed = append(installed, module.New([]byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":%q,"version":"1.0.0","core":%q,"title":%q,"summary":%q}`, owner, "example.test/"+owner, "^"+module.CoreVersion, owner+".title", owner+".summary"))))
	}
	r := module.NewRegistry(installed...)
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	security.Declarations.Add(module.For(app, "core"), security.Permission{Name: "core.home.view", Label: "core.home", Available: security.Everywhere})
	for _, owner := range owners {
		// The owner "operators" declares an installation-only permission;
		// every other owner's is TenantOnly (the default).
		available := security.TenantOnly
		if owner == "operators" {
			available = security.InstallationOnly
		}
		security.Declarations.Add(module.For(app, owner), security.Permission{Name: owner + ".records.view", Label: owner + ".view", Available: available})
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	f := &fixture{app: app, log: &countingLog{}, gate: &capturedGate{Gate: access.NewGate(t.Context()), defined: map[string]bool{}}, modules: r}
	app.Instance(binding.Log, f.log)
	app.Instance(binding.Gate, f.gate)
	if !open {
		f.store = securityfake.NewStore()
		app.Instance(security.IdentityBinding, securityfake.NewIdentity(f.store))
		app.Instance(security.PermissionsBinding, securityfake.NewPermissions(f.store))
	}
	previous, previousLimiter, previousWarn := recordLookupFailure, lookupLimiter, warnOpen
	audits := 0
	recordLookupFailure = func(context.Context, scope.ActorID, string, error) { audits++ }
	lookupLimiter = coredatabase.NewLimiter(coredatabase.FailureLogWindow, coredatabase.FailureLogKeys, nil)
	t.Cleanup(func() { recordLookupFailure, lookupLimiter, warnOpen = previous, previousLimiter, previousWarn })
	return f
}

func (f *fixture) register(t *testing.T) {
	t.Helper()
	if err := Register(f.app); err != nil {
		t.Fatal(err)
	}
}

func actorIn(tenant scope.TenantID, actor scope.Actor) context.Context {
	return scope.With(context.Background(), scope.Scope{Tenant: tenant, Actor: actor})
}

func TestRegisterDefinesAnAbilityForEveryDeclaredPermission(t *testing.T) {
	f := newFixture(t, false, "notes", "tasks")
	f.register(t)
	for _, p := range security.Declarations.All(f.modules) {
		if !f.gate.defined[p.Name] {
			t.Errorf("no Gate ability for %s", p.Name)
		}
	}
	if len(f.gate.defined) != 3 {
		t.Fatalf("abilities = %v", f.gate.defined)
	}
}

func TestAllowsFollowsTheBoundPermissions(t *testing.T) {
	f := newFixture(t, false, "notes")
	f.register(t)
	user := f.store.Account(1, "Ada", "ada@example.test")
	f.store.Grant(1, user.ID, "notes.records.view")
	ctx := actorIn(1, user)
	if ok, err := allows(f.app, ctx, "notes.records.view"); !ok || err != nil {
		t.Fatalf("granted = %v, %v", ok, err)
	}
	if ok, err := allows(f.app, ctx, "core.home.view"); ok || err != nil {
		t.Fatalf("ungranted = %v, %v", ok, err)
	}
	if ok, err := allows(f.app, actorIn(1, scope.Actor{}), "notes.records.view"); ok || err != nil {
		t.Fatalf("anonymous = %v, %v", ok, err)
	}
	if !f.gate.WithContext(ctx).Allows("notes.records.view", nil) || f.gate.WithContext(ctx).Allows("core.home.view", nil) {
		t.Fatal("Gate disagrees with Allows")
	}
	foreign := subject.Ref{Module: "notes", Type: "record", ID: "1", Tenant: 2}
	if ok, err := allows(f.app, ctx, "notes.records.view", foreign); ok || err != nil {
		t.Fatalf("foreign record = %v, %v", ok, err)
	}
}

type disabledModules map[string]bool

func (d disabledModules) ModuleEnabled(_ context.Context, key string) bool { return !d[key] }

type entitlements struct {
	contracts.Entitlements
	disabledModules
}

func (e entitlements) ModuleEnabled(ctx context.Context, key string) bool {
	return e.disabledModules.ModuleEnabled(ctx, key)
}

func TestDisabledModulePermissionIsFalseAlthoughGranted(t *testing.T) {
	f := newFixture(t, false, "notes")
	f.app.Instance(contracts.EntitlementsBinding, entitlements{disabledModules: disabledModules{"notes": true}})
	f.register(t)
	user := f.store.Account(1, "Ada", "ada@example.test")
	f.store.Grant(1, user.ID, "notes.records.view")
	if ok, err := allows(f.app, actorIn(1, user), "notes.records.view"); ok || err != nil {
		t.Fatalf("disabled module allowed: %v, %v", ok, err)
	}
}

func TestOpenModeRunsAsSystemAndWarnsOncePerProcess(t *testing.T) {
	warnings := 0
	openWarned.Store(false)
	t.Cleanup(func() { openWarned.Store(false) })
	for range 2 {
		f := newFixture(t, true, "notes")
		warnOpen = func(foundation.Application) { warnings++ }
		f.app.MakeConfig().Add("app.env", "local")
		f.register(t)
		for _, tc := range []struct {
			tenant scope.TenantID
			name   string
			want   bool
		}{{0, "core.home.view", true}, {1, "core.home.view", true}, {1, "notes.records.view", true}, {0, "notes.records.view", false}, {1, "notes.records.missing", false}} {
			if ok, err := allows(f.app, actorIn(tc.tenant, scope.Actor{Kind: scope.System}), tc.name); ok != tc.want || err != nil {
				t.Fatalf("open mode %s in tenant %d = %v, %v; want %v", tc.name, tc.tenant, ok, err, tc.want)
			}
		}
	}
	if warnings != 1 {
		t.Fatalf("open-mode warnings = %d, want 1 per process", warnings)
	}
}

func TestOpenModeInProductionNeedsTheFlag(t *testing.T) {
	for _, flag := range []bool{false, true} {
		f := newFixture(t, true)
		warnOpen = func(foundation.Application) {}
		f.app.MakeConfig().Add("app.env", "production")
		f.app.MakeConfig().Add("core.security.open", flag)
		err := Register(f.app)
		if flag && err != nil {
			t.Fatalf("flagged production open mode refused: %v", err)
		}
		if !flag && (!kernelerrs.Is(err, "core.security.open_refused") || kernelerrs.KindOf(err) != kernelerrs.Invalid) {
			t.Fatalf("production open mode without the flag = %v", err)
		}
	}
}

func TestOpenFlagIsReadStrictly(t *testing.T) {
	warnings := 0
	for _, tc := range []struct {
		env   string
		flag  any
		code  string
		boots bool
	}{
		{"production", nil, "core.security.open_refused", false},
		{"local", nil, "", true},
		{"local", "maybe", "core.security.invalid_open", false},
		{"production", "maybe", "core.security.invalid_open", false},
		{"production", "", "core.security.invalid_open", false},
		{"local", "1", "core.security.invalid_open", false},
		{"production", "true", "", true},
		{"production", "false", "core.security.open_refused", false},
	} {
		f := newFixture(t, true)
		openWarned.Store(false)
		warnOpen = func(foundation.Application) { warnings++ }
		f.app.MakeConfig().Add("app.env", tc.env)
		if tc.flag != nil {
			f.app.MakeConfig().Add("core.security.open", tc.flag)
		}
		err := Register(f.app)
		if tc.boots != (err == nil) || (!tc.boots && !kernelerrs.Is(err, tc.code)) {
			t.Fatalf("%s/%v: %v; want boots=%v %s", tc.env, tc.flag, err, tc.boots, tc.code)
		}
		if tc.code == "core.security.invalid_open" && (kernelerrs.KindOf(err) != kernelerrs.Invalid || kernelerrs.From(err).Fields[0].Path != "core.security.open") {
			t.Fatalf("invalid flag error = %#v", err)
		}
	}
	openWarned.Store(false)
	if warnings != 2 {
		t.Fatalf("open-mode warnings = %d, want one per boot that opened", warnings)
	}
}

func TestOneSecurityBindingAloneIsIncomplete(t *testing.T) {
	for _, key := range []string{security.IdentityBinding, security.PermissionsBinding} {
		f := newFixture(t, true)
		f.app.Instance(key, securityfake.NewStore())
		err := Register(f.app)
		failure := kernelerrs.From(err)
		if !kernelerrs.Is(err, "core.security.incomplete") || failure.Kind != kernelerrs.Invalid || len(failure.Fields) != 1 || failure.Fields[0].Path != "missing" {
			t.Fatalf("%s alone = %v", key, err)
		}
	}
}

type failingPermissions struct {
	calls int
	err   error
}

func (p *failingPermissions) Allows(context.Context, string, ...subject.Ref) (bool, error) {
	p.calls++
	return false, p.err
}
func (p *failingPermissions) AllowsEach(context.Context, []string) (map[string]bool, error) {
	return nil, p.err
}
func (p *failingPermissions) Where(context.Context, string) ([]string, bool, error) {
	return nil, false, p.err
}

// failing registers ten abilities answered by a failing Permissions.
func failing(t *testing.T, err error) (*fixture, *failingPermissions, []string, *int) {
	t.Helper()
	f := newFixture(t, false, "notes")
	permissions := &failingPermissions{err: err}
	f.app.Instance(security.PermissionsBinding, permissions)
	audits := 0
	recordLookupFailure = func(context.Context, scope.ActorID, string, error) { audits++ }
	f.register(t)
	names := []string{}
	for i := 0; i < 10; i++ {
		names = append(names, "notes.records.view")
	}
	return f, permissions, names, &audits
}

func check(f *fixture, ctx context.Context, names []string) (allowed int) {
	for _, name := range names {
		if f.gate.WithContext(ctx).Allows(name, nil) {
			allowed++
		}
	}
	return allowed
}

func signedIn(ctx context.Context) context.Context {
	return scope.With(ctx, scope.Scope{Tenant: 1, Actor: scope.Actor{ID: 7, Kind: scope.User}})
}

func TestGateOutageDeniesOnceWithoutAuditAndMarksTheRequest(t *testing.T) {
	f, permissions, names, audits := failing(t, fmt.Errorf("permissions: %w", &pgconn.PgError{Code: "53300"}))
	request, failures := coredatabase.WithRequestFailures(context.Background())
	ctx := signedIn(request)
	if check(f, ctx, names) != 0 {
		t.Fatal("allowed during an outage")
	}
	if permissions.calls != 1 || f.log.warnings != 1 || f.log.errors != 0 || *audits != 0 {
		t.Fatalf("calls=%d warnings=%d errors=%d audits=%d, want 1 1 0 0", permissions.calls, f.log.warnings, f.log.errors, *audits)
	}
	if failures.Err() == nil || !corehttp.Unavailable(ctx) {
		t.Fatal("request not marked (403 would not become 503)")
	}
}

func TestGateCancelledRequestIsSilent(t *testing.T) {
	f, permissions, names, audits := failing(t, context.Canceled)
	request, failures := coredatabase.WithRequestFailures(context.Background())
	cancelled, cancel := context.WithCancel(signedIn(request))
	cancel()
	check(f, cancelled, names)
	if permissions.calls != 0 || f.log.warnings != 0 || f.log.errors != 0 || *audits != 0 || failures.Err() != nil {
		t.Fatalf("calls=%d warnings=%d errors=%d audits=%d marked=%v", permissions.calls, f.log.warnings, f.log.errors, *audits, failures.Err())
	}
	// A lookup that raced the cancellation is silent too.
	lookupError(cancelled, f.app, 7, names[0], fmt.Errorf("query: %w", context.Canceled))
	if f.log.warnings != 0 || f.log.errors != 0 || *audits != 0 || failures.Err() != nil {
		t.Fatal("cancelled lookup logged, audited or marked")
	}
}

func TestGateUnclassifiedErrorLogsAndAuditsOncePerRequest(t *testing.T) {
	f, _, names, audits := failing(t, errors.New("column grants.scope does not exist"))
	request, failures := coredatabase.WithRequestFailures(context.Background())
	check(f, signedIn(request), names)
	if f.log.errors != 1 || *audits != 1 || failures.Err() == nil {
		t.Fatalf("errors=%d audits=%d marked=%v, want 1 1 true", f.log.errors, *audits, failures.Err() != nil)
	}
	// Outside a request (jobs) each failure is still logged and recorded.
	before, beforeAudits := f.log.errors, *audits
	lookupError(context.Background(), f.app, 7, names[0], errors.New("boom"))
	lookupError(context.Background(), f.app, 7, names[0], errors.New("boom"))
	if f.log.errors != before+2 || *audits != beforeAudits+2 {
		t.Fatal("job lookups not logged per failure")
	}
}

// A cancelled or marked request makes no enablement lookups: those would log
// one warning per ability and wait for a connection each.
func TestGateDoneOrMarkedRequestMakesNoEntitlementLookups(t *testing.T) {
	f, permissions, names, _ := failing(t, nil)
	cancelled, cancel := context.WithCancel(signedIn(context.Background()))
	cancel()
	request, failures := coredatabase.WithRequestFailures(context.Background())
	failures.Mark(kernelerrs.New(kernelerrs.Unavailable, "core.service.unavailable", "core.errors.unavailable"))
	for _, ctx := range []context.Context{cancelled, signedIn(request)} {
		if check(f, ctx, names) != 0 {
			t.Fatal("allowed")
		}
	}
	if permissions.calls != 0 || f.log.warnings != 0 || f.log.errors != 0 {
		t.Fatalf("checks=%d warnings=%d errors=%d, want 0", permissions.calls, f.log.warnings, f.log.errors)
	}
}

func TestSyncCataloguesFiltersByScopeAndSkipsAnUnboundCatalogue(t *testing.T) {
	f := newFixture(t, false, "notes")
	if err := SyncCatalogues(t.Context(), f.app); err != nil {
		t.Fatalf("unbound catalogue = %v", err)
	}
	f.app.Instance(security.CatalogueBinding, securityfake.NewCatalogue(f.store))
	// A tenant sync reaches only the tenant in scope.
	if err := SyncCatalogues(scope.WithTenant(t.Context(), 2), f.app); err != nil {
		t.Fatal(err)
	}
	if got := f.store.Catalogue(2); len(got) != 2 || got["notes.records.view"] == "" || got["core.home.view"] == "" {
		t.Fatalf("tenant catalogue = %v", got)
	}
	if len(f.store.Catalogue(0)) != 0 || len(f.store.Catalogue(1)) != 0 {
		t.Fatalf("a tenant sync reached another realm: %v %v", f.store.Catalogue(0), f.store.Catalogue(1))
	}
	// An installation sync does step 1, then step 2 for every tenant
	// (fakes.App binds core's default shape: one tenant, id 1).
	if err := SyncCatalogues(t.Context(), f.app); err != nil {
		t.Fatal(err)
	}
	if got := f.store.Catalogue(0); len(got) != 1 || got["core.home.view"] == "" {
		t.Fatalf("installation catalogue = %v; TenantOnly declarations must stay out", got)
	}
	if got := f.store.Catalogue(1); len(got) != 2 || got["notes.records.view"] == "" || got["core.home.view"] == "" {
		t.Fatalf("tenant 1 catalogue after an installation sync = %v (ADR-23 R42 step 2)", got)
	}
}

// countingCatalogue counts Sync calls per realm and module.
type countingCatalogue struct {
	security.Catalogue
	mu    sync.Mutex
	calls map[scope.TenantID]map[string]int
}

func (c *countingCatalogue) Sync(ctx context.Context, owner string, declared []security.Permission) (int, error) {
	c.mu.Lock()
	tenant := scope.From(ctx).Tenant
	if c.calls[tenant] == nil {
		c.calls[tenant] = map[string]int{}
	}
	c.calls[tenant][owner]++
	c.mu.Unlock()
	return c.Catalogue.Sync(ctx, owner, declared)
}

func TestSyncCataloguesWalksEveryTenantOncePerPage(t *testing.T) {
	f := newFixture(t, false, "notes", "operators")
	counting := &countingCatalogue{Catalogue: securityfake.NewCatalogue(f.store), calls: map[scope.TenantID]map[string]int{}}
	f.app.Instance(security.CatalogueBinding, counting)
	tenants := tenancyfake.NewTenants()
	for _, id := range []scope.TenantID{3, 5, 9} {
		tenants.Add(tenancy.Tenant{ID: id, Name: fmt.Sprint("tenant ", id), Active: true})
	}
	tenants.Add(tenancy.Tenant{ID: 11, Name: "archived"})
	tenants.Set(11, tenancyfake.Archived)
	f.app.Instance(tenancy.TenantsBinding, tenants)
	previous := tenantPage
	tenantPage = 1
	t.Cleanup(func() { tenantPage = previous })
	if err := SyncCatalogues(t.Context(), f.app); err != nil {
		t.Fatal(err)
	}
	want := map[scope.TenantID]map[string]int{
		0: {"core": 1, "operators": 1},
		3: {"core": 1, "notes": 1},
		5: {"core": 1, "notes": 1},
		9: {"core": 1, "notes": 1},
	}
	if !reflect.DeepEqual(counting.calls, want) {
		t.Fatalf("Sync calls = %v, want %v", counting.calls, want)
	}
	for _, id := range []scope.TenantID{3, 5, 9} {
		if got := f.store.Catalogue(id); len(got) != 2 || got["notes.records.view"] == "" || got["operators.records.view"] != "" {
			t.Fatalf("tenant %d catalogue = %v", id, got)
		}
	}
	// A tenant that cannot be entered stops the sync with the tenant named.
	tenants.Set(5, tenancyfake.Suspended)
	err := SyncCatalogues(t.Context(), f.app)
	if kernelerrs.KindOf(err) != kernelerrs.Forbidden || kernelerrs.From(err).Params["tenant"] != "5" {
		t.Fatalf("suspended tenant = %v", err)
	}
}

func TestSyncCataloguesStopsAtAConflictNamingTheModule(t *testing.T) {
	f := newFixture(t, false, "notes")
	f.app.Instance(security.CatalogueBinding, securityfake.NewCatalogue(f.store))
	f.store.Claim(1, "notes.records.view", "other", "other.label")
	err := SyncCatalogues(scope.WithTenant(t.Context(), 1), f.app)
	if kernelerrs.KindOf(err) != kernelerrs.Conflict || kernelerrs.From(err).Params["module"] != "notes" {
		t.Fatalf("conflict = %v", err)
	}
}

func requireRequest(t *testing.T, actor scope.Actor) (contractshttp.Context, *httptest.ResponseRecorder) {
	t.Helper()
	recorder := httptest.NewRecorder()
	engine, _ := ginengine.CreateTestContext(recorder)
	engine.Request = httptest.NewRequest("GET", "/api/records", nil)
	engine.Request.Header.Set("Accept", "application/json")
	ctx := goravelgin.NewContext(engine)
	ctx.WithContext(scope.With(ctx.Context(), scope.Scope{Tenant: 1, Actor: actor}))
	return ctx, recorder
}

func TestRequireAnswersUnauthenticatedForbiddenOrContinues(t *testing.T) {
	f := newFixture(t, false, "notes")
	f.register(t)
	previous := frameworkfoundation.App
	frameworkfoundation.App = f.app
	t.Cleanup(func() { frameworkfoundation.App = previous })
	granted := f.store.Account(1, "Ada", "ada@example.test")
	f.store.Grant(1, granted.ID, "notes.records.view")
	denied := f.store.Account(1, "Bob", "bob@example.test")
	for _, tc := range []struct {
		actor scope.Actor
		want  int
	}{{scope.Actor{}, 401}, {denied, 403}, {granted, 200}} {
		ctx, recorder := requireRequest(t, tc.actor)
		Require("notes.records.view").Handle(ctx)
		if recorder.Code != tc.want || (tc.want == 200 && recorder.Body.Len() != 0) {
			t.Fatalf("actor %+v: status %d %q, want %d", tc.actor, recorder.Code, recorder.Body.String(), tc.want)
		}
	}
}

// countingPermissions allows every name it is asked about and counts calls.
type countingPermissions struct{ calls int }

func (p *countingPermissions) Allows(context.Context, string, ...subject.Ref) (bool, error) {
	p.calls++
	return true, nil
}
func (p *countingPermissions) AllowsEach(_ context.Context, names []string) (map[string]bool, error) {
	p.calls++
	out := map[string]bool{}
	for _, name := range names {
		out[name] = true
	}
	return out, nil
}
func (p *countingPermissions) Where(context.Context, string) ([]string, bool, error) {
	p.calls++
	return nil, true, nil
}

// counting binds a counting Permissions over the "notes" and "operators"
// declarations and registers the Gate abilities.
func counting(t *testing.T) (*fixture, *countingPermissions) {
	t.Helper()
	f := newFixture(t, false, "notes", "operators")
	port := &countingPermissions{}
	f.app.Instance(security.PermissionsBinding, port)
	f.register(t)
	return f, port
}

func TestRealmIsEnforcedFromTheDeclarationBeforeThePort(t *testing.T) {
	f, port := counting(t)
	user := scope.Actor{ID: 7, Kind: scope.User}
	for _, tc := range []struct {
		tenant scope.TenantID
		name   string
		want   bool
		called bool
	}{
		{0, "notes.records.view", false, false},     // TenantOnly outside a tenant
		{1, "operators.records.view", false, false}, // InstallationOnly inside a tenant
		{0, "core.home.view", true, true},           // Everywhere
		{1, "core.home.view", true, true},
		{1, "notes.records.view", true, true},
		{0, "operators.records.view", true, true},
		{1, "notes.records.undeclared", false, false},
		{0, "nobody.records.view", false, false},
	} {
		port.calls = 0
		ctx := actorIn(tc.tenant, user)
		ok, err := allows(f.app, ctx, tc.name)
		if ok != tc.want || err != nil || (port.calls != 0) != tc.called {
			t.Fatalf("%s in tenant %d = %v, %v after %d port calls; want %v, called %v", tc.name, tc.tenant, ok, err, port.calls, tc.want, tc.called)
		}
		if f.gate.WithContext(ctx).Inspect(tc.name, nil).Allowed() != tc.want {
			t.Fatalf("Gate.Inspect(%s) in tenant %d disagrees with Allows", tc.name, tc.tenant)
		}
	}
	for _, actor := range []scope.Actor{{Kind: scope.System}} {
		for _, tc := range []struct {
			name string
			want bool
		}{{"notes.records.view", false}, {"operators.records.view", true}, {"core.home.view", true}} {
			port.calls = 0
			if ok, err := allows(f.app, actorIn(0, actor), tc.name); ok != tc.want || err != nil || port.calls != 0 {
				t.Fatalf("System %s in tenant 0 = %v, %v after %d port calls; want %v", tc.name, ok, err, port.calls, tc.want)
			}
		}
	}
	open := newFixture(t, true, "notes", "operators")
	warnOpen = func(foundation.Application) {}
	open.register(t)
	for _, tc := range []struct {
		name string
		want bool
	}{{"notes.records.view", false}, {"operators.records.view", true}} {
		if ok, err := allows(open.app, actorIn(0, scope.Actor{Kind: scope.System}), tc.name); ok != tc.want || err != nil {
			t.Fatalf("open mode %s in tenant 0 = %v, %v; want %v", tc.name, ok, err, tc.want)
		}
	}
}

func TestSystemIsAuthorisedByCoreWithoutThePort(t *testing.T) {
	f, port := counting(t)
	system := actorIn(1, scope.Actor{Kind: scope.System})
	if ok, err := allows(f.app, system, "notes.records.view"); !ok || err != nil || port.calls != 0 {
		t.Fatalf("System = %v, %v after %d port calls; want true without the port", ok, err, port.calls)
	}
	disabled := newFixture(t, false, "notes")
	disabled.app.Instance(contracts.EntitlementsBinding, entitlements{disabledModules: disabledModules{"notes": true}})
	disabled.register(t)
	if ok, err := allows(disabled.app, system, "notes.records.view"); ok || err != nil {
		t.Fatalf("System with a disabled module = %v, %v", ok, err)
	}
}

func TestRequireOnARealmDenialAndForSystem(t *testing.T) {
	f, _ := counting(t)
	previous := frameworkfoundation.App
	frameworkfoundation.App = f.app
	t.Cleanup(func() { frameworkfoundation.App = previous })
	for _, tc := range []struct {
		actor      scope.Actor
		permission string
		want       int
	}{
		{scope.Actor{ID: 7, Kind: scope.User}, "operators.records.view", 403},
		{scope.Actor{}, "operators.records.view", 401},
		{scope.Actor{Kind: scope.System}, "notes.records.view", 200},
	} {
		ctx, recorder := requireRequest(t, tc.actor)
		Require(tc.permission).Handle(ctx)
		if recorder.Code != tc.want {
			t.Fatalf("%+v %s: status %d, want %d", tc.actor, tc.permission, recorder.Code, tc.want)
		}
	}
}
