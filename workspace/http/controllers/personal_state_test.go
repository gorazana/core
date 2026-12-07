package controllers

import (
	"context"
	"fmt"
	"maps"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	ginengine "github.com/gin-gonic/gin"
	"github.com/goravel/framework/auth/access"
	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	"github.com/goravel/framework/contracts/binding"
	contractshttp "github.com/goravel/framework/contracts/http"
	framework "github.com/goravel/framework/foundation"
	goravelgin "github.com/goravel/gin"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/database"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/testing/fakes"
	"github.com/gorazana/core/workspace"
	"github.com/gorazana/core/workspace/domain"
	"github.com/gorazana/core/workspace/usecases"
)

// memberRows is the in-memory store of the three member_workspace_* tables:
// pins, visits and settings by user id.
type memberRows struct {
	pins     map[uint][]string
	visits   map[uint][]domain.WorkspaceVisit
	settings map[uint]domain.WorkspaceSettings
	calls    []string
}

func (m *memberRows) clone() memberRows {
	out := memberRows{pins: map[uint][]string{}, visits: map[uint][]domain.WorkspaceVisit{}, settings: map[uint]domain.WorkspaceSettings{}}
	for id, pins := range m.pins {
		out.pins[id] = slices.Clone(pins)
	}
	for id, visits := range m.visits {
		out.visits[id] = slices.Clone(visits)
	}
	maps.Copy(out.settings, m.settings)
	return out
}

func (m *memberRows) call(name string, id uint) { m.calls = append(m.calls, fmt.Sprint(name, ":", id)) }

func (m *memberRows) Pins(_ context.Context, id uint) ([]string, error) {
	m.call("Pins", id)
	return slices.Clone(m.pins[id]), nil
}
func (m *memberRows) Pin(_ context.Context, id uint, key string) error {
	m.call("Pin", id)
	m.pins[id] = append(m.pins[id], key)
	return nil
}
func (m *memberRows) Unpin(_ context.Context, id uint, key string) error {
	m.call("Unpin", id)
	m.pins[id] = slices.DeleteFunc(m.pins[id], func(k string) bool { return k == key })
	return nil
}
func (m *memberRows) RecordVisit(_ context.Context, id uint, key string, at time.Time) error {
	m.call("RecordVisit", id)
	m.visits[id] = append(m.visits[id], domain.WorkspaceVisit{AppKey: key, VisitedAt: at})
	return nil
}
func (m *memberRows) RecentVisits(_ context.Context, id uint, _ int) ([]domain.WorkspaceVisit, error) {
	m.call("RecentVisits", id)
	return slices.Clone(m.visits[id]), nil
}
func (m *memberRows) Settings(_ context.Context, id uint) (domain.WorkspaceSettings, error) {
	m.call("Settings", id)
	if settings, ok := m.settings[id]; ok {
		return settings, nil
	}
	return domain.DefaultWorkspaceSettings(), nil
}
func (m *memberRows) SaveSettings(_ context.Context, id uint, settings domain.WorkspaceSettings) error {
	m.call("SaveSettings", id)
	m.settings[id] = settings
	return nil
}
func (m *memberRows) SetTablePageSize(_ context.Context, id uint, key string, size int) error {
	m.call("SetTablePageSize", id)
	return nil
}
func (m *memberRows) SetTableColumns(_ context.Context, id uint, key string, hidden []string) error {
	m.call("SetTableColumns", id)
	return nil
}

type countingActors struct{ calls int }

func (a *countingActors) Find(_ context.Context, id uint) (*contracts.WorkspaceActor, error) {
	a.calls++
	return &contracts.WorkspaceActor{ID: id, Name: "Member Seven", Roles: []string{"owner"}}, nil
}
func (a *countingActors) FindByEmail(context.Context, string) (*contracts.WorkspaceActor, error) {
	a.calls++
	return nil, nil
}

type countingInbox struct{ unread, latest int }

func (i *countingInbox) Unread(context.Context, uint) (int, error) { i.unread++; return 3, nil }
func (i *countingInbox) Latest(context.Context, uint, int) ([]contracts.InboxItem, error) {
	i.latest++
	return []contracts.InboxItem{{Title: "Private note", At: time.Now()}}, nil
}

type countingTenants struct{ forUser, selected int }

func (d *countingTenants) ForUser(context.Context, uint) ([]contracts.WorkspaceTenant, error) {
	d.forUser++
	return []contracts.WorkspaceTenant{{ID: 1, Name: "A", Current: true}, {ID: 2, Name: "B"}}, nil
}
func (d *countingTenants) Select(context.Context, uint, uint) error { d.selected++; return nil }

type countingCounter struct{ calls int }

func (c *countingCounter) Count(context.Context, uint) (int, error) { c.calls++; return 4, nil }

type operatorSessions struct{ banner int }

func (*operatorSessions) Current(context.Context, string) (contracts.SupportActor, bool) {
	return contracts.SupportActor{}, false
}
func (*operatorSessions) Active(_ context.Context, operator scope.ActorID) (contracts.SupportActor, bool) {
	if operator != 7 {
		return contracts.SupportActor{}, false
	}
	return contracts.SupportActor{SessionID: "s", TenantID: 1, OperatorID: 7, OperatorLabel: "Operator", ExpiresAt: time.Now().Add(time.Hour)}, true
}
func (s *operatorSessions) Banner(context.Context, uint) (*contracts.SupportBanner, error) {
	s.banner++
	return &contracts.SupportBanner{SessionID: "s", Operator: "Operator", ExpiresAt: time.Now().Add(time.Hour)}, nil
}

type personalFixture struct {
	controller *WorkspaceController
	rows       *memberRows
	actors     *countingActors
	inbox      *countingInbox
	tenants    *countingTenants
	counter    *countingCounter
	sessions   *operatorSessions
}

// personalStateFixture is tenant 1 holding member User 7 with two pins, a
// recent visit and non-default settings (theme, table columns), and an
// active support session of operator 7 (ADR-23 R59.9).
func personalStateFixture(t *testing.T) *personalFixture {
	t.Helper()
	app := fakes.App(t)
	previous := framework.App
	framework.App = app
	t.Cleanup(func() { framework.App = previous })
	registry := workspace.NewRegistry()
	var apps []contracts.WorkspaceApp
	for i, key := range []string{"notes", "tasks", "files", "reports", "people"} {
		apps = append(apps, contracts.WorkspaceApp{Key: key, Name: key, Icon: "dashboard", Group: "work", Order: (i + 1) * 10, Href: "/" + key, Ability: "core.home.view"})
	}
	if err := registry.Register(apps...); err != nil {
		t.Fatal(err)
	}
	f := &personalFixture{
		rows: &memberRows{pins: map[uint][]string{7: {"reports", "people"}}, visits: map[uint][]domain.WorkspaceVisit{7: {{AppKey: "files", VisitedAt: time.Now()}}},
			settings: map[uint]domain.WorkspaceSettings{}},
		actors: &countingActors{}, inbox: &countingInbox{}, tenants: &countingTenants{}, counter: &countingCounter{}, sessions: &operatorSessions{},
	}
	settings := domain.DefaultWorkspaceSettings()
	settings.Theme, settings.TableColumns = domain.ThemeDark, map[string][]string{"notes.index": {"owner"}}
	f.rows.settings[7] = settings
	registry.AddCounter("reports", "core.home.view", f.counter)
	registry.AddCounter("notes", "core.home.view", f.counter)
	gate := access.NewGate(t.Context())
	gate.Define("core.home.view", func(context.Context, map[string]any) contractsaccess.Response { return access.NewAllowResponse() })
	app.Instance(binding.Gate, gate)
	app.Instance(binding.Log, &helpPageLog{})
	app.Instance(contracts.TranslatorBinding, helpPageTranslator{})
	app.Instance(contracts.WorkspaceActorsBinding, f.actors)
	app.Instance(contracts.InboxBinding, f.inbox)
	app.Instance(contracts.WorkspaceTenantsBinding, f.tenants)
	app.Instance(contracts.SupportSessionsBinding, f.sessions)
	app.Instance(contracts.WorkspacePreferencesBinding, f.rows)
	service := usecases.NewWorkspace(registry, f.rows, nil)
	app.Instance(contracts.WorkspaceServiceBinding, service)
	f.controller = NewWorkspaceController(app, service)
	return f
}

func personalRequest(t *testing.T, actor scope.Actor, method, target string, form url.Values) (contractshttp.Context, *httptest.ResponseRecorder) {
	t.Helper()
	recorder := httptest.NewRecorder()
	engine, _ := ginengine.CreateTestContext(recorder)
	engine.Request = httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	engine.Request.Header.Set("Accept", "application/json")
	if method == "POST" {
		engine.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	ctx := goravelgin.NewContext(engine)
	base, _ := database.WithRequestFailures(scope.With(ctx.Context(), scope.Scope{Tenant: 1, Actor: actor}))
	ctx.WithContext(base)
	return ctx, recorder
}

var supportActor = scope.Actor{Kind: scope.Support, ID: 7}

func TestPersonalAccountIsOnlyAUserAccount(t *testing.T) {
	for _, tc := range []struct {
		actor scope.Actor
		id    uint
		ok    bool
	}{
		{scope.Actor{Kind: scope.User, ID: 5}, 5, true},
		{scope.Actor{Kind: scope.User}, 0, false},
		{scope.Actor{}, 0, false},
		{scope.Actor{Kind: scope.System}, 0, false},
		{scope.Actor{Kind: scope.Service, ID: 5}, 0, false},
		{scope.Actor{Kind: scope.Support, ID: 7}, 0, false},
		{scope.Actor{Kind: scope.Support, ID: 7, OnBehalfOf: 9}, 0, false},
	} {
		id, ok := corehttp.PersonalAccount(scope.With(t.Context(), scope.Scope{Tenant: 1, Actor: tc.actor}))
		if id != tc.id || ok != tc.ok {
			t.Fatalf("%+v: PersonalAccount = %d, %v; want %d, %v", tc.actor, id, ok, tc.id, tc.ok)
		}
	}
}

// The support session's shell has the operator label, the default pins and
// settings, and reads none of member 7's personal state (ADR-23 R59.9).
func TestSupportShellHasNoPersonalState(t *testing.T) {
	f := personalStateFixture(t)
	before := f.rows.clone()
	ctx, _ := personalRequest(t, supportActor, "GET", "/workspace/notes", nil)
	frame, err := corehttp.WorkspacePage(ctx, corehttp.WorkspacePageOptions{Title: "core.workspace", Active: "notes", RecordVisit: true})
	if err != nil {
		t.Fatal(err)
	}
	shell := frame.Shell
	view := corehttp.BuildShellView(shell)
	if shell.Actor.Name != "Operator" || view.Actor == nil || view.Actor.ID != "" || len(view.Actor.Roles) != 0 {
		t.Fatalf("support actor = %+v, view %+v", shell.Actor, view.Actor)
	}
	var pinned []string
	for _, app := range shell.Pinned {
		pinned = append(pinned, app.Key)
	}
	if !slices.Equal(pinned, []string{"notes", "tasks", "files"}) {
		t.Fatalf("support pins = %v, want the defaults", pinned)
	}
	if shell.Inbox != nil || len(shell.Badges) != 0 || shell.Tenants != nil || shell.CanSwitch || !reflect.DeepEqual(shell.Settings, domain.DefaultWorkspaceSettings()) {
		t.Fatalf("support shell carries personal state: inbox %+v badges %v tenants %v settings %+v", shell.Inbox, shell.Badges, shell.Tenants, shell.Settings)
	}
	if shell.Support == nil || f.sessions.banner != 1 {
		t.Fatalf("support banner %+v after %d calls", shell.Support, f.sessions.banner)
	}
	if f.actors.calls != 0 || f.inbox.unread != 0 || f.inbox.latest != 0 || f.counter.calls != 0 || f.tenants.forUser != 0 || len(f.rows.calls) != 0 {
		t.Fatalf("personal lookups: actors %d unread %d latest %d counters %d tenants %d store %v", f.actors.calls, f.inbox.unread, f.inbox.latest, f.counter.calls, f.tenants.forUser, f.rows.calls)
	}
	if !reflect.DeepEqual(f.rows.clone(), before) {
		t.Fatal("a support page view wrote personal state")
	}
	home := f.controller.workspace.Home(ctx, 0, shell.Apps, corehttp.Authorize(ctx))
	if len(home.Visits) != 0 || len(f.rows.calls) != 0 {
		t.Fatalf("support home visits %v, store %v", home.Visits, f.rows.calls)
	}
}

// Every personal write as the support actor answers 403 before the use case
// or directory runs; member 7's rows are unchanged and no other row appears.
func TestSupportPersonalWritesAreForbidden(t *testing.T) {
	f := personalStateFixture(t)
	before := f.rows.clone()
	for name, tc := range map[string]struct {
		handler func(contractshttp.Context) contractshttp.Response
		form    url.Values
	}{
		"Pin":           {f.controller.Pin, url.Values{"app": {"notes"}}},
		"SaveSettings":  {f.controller.SaveSettings, url.Values{"theme": {domain.ThemeLight}}},
		"Theme":         {f.controller.Theme, url.Values{"theme": {domain.ThemeLight}}},
		"Arrange":       {f.controller.Arrange, url.Values{"order[]": {"notes"}}},
		"HomeApp":       {f.controller.HomeApp, url.Values{"app": {"notes"}, "action": {"home-hide"}}},
		"TablePageSize": {f.controller.TablePageSize, url.Values{"table": {"notes.index"}, "size": {"50"}}},
		"TableColumns":  {f.controller.TableColumns, url.Values{"table": {"notes.index"}, "hidden": {`["owner"]`}}},
		"Tenant":        {f.controller.Tenant, url.Values{"tenant": {"2"}}},
	} {
		ctx, recorder := personalRequest(t, supportActor, "POST", "/workspace/"+strings.ToLower(name), tc.form)
		if response := tc.handler(ctx); response != nil {
			_ = response.Render()
		}
		if recorder.Code != 403 {
			t.Fatalf("%s as support: status %d, want 403", name, recorder.Code)
		}
	}
	if len(f.rows.calls) != 0 || f.tenants.selected != 0 || !reflect.DeepEqual(f.rows.clone(), before) {
		t.Fatalf("support writes reached the store: %v, tenant selects %d", f.rows.calls, f.tenants.selected)
	}
	// A service credential has no workspace at all.
	ctx, _ := personalRequest(t, scope.Actor{Kind: scope.Service, ID: 7}, "GET", "/dashboard", nil)
	if _, err := corehttp.WorkspacePage(ctx, corehttp.WorkspacePageOptions{Title: "core.home", Active: "home"}); err == nil || !strings.Contains(err.Error(), corehttp.ErrUnauthenticated.Error()) {
		t.Fatalf("service workspace page: %v", err)
	}
	if !reflect.DeepEqual(f.rows.clone(), before) || f.actors.calls != 0 {
		t.Fatal("service request touched member 7's state")
	}
}

// Member 7 then sees its own pins, visit and settings, and no support banner.
func TestMemberKeepsOwnStateAndSeesNoSupportBanner(t *testing.T) {
	f := personalStateFixture(t)
	ctx, _ := personalRequest(t, scope.Actor{Kind: scope.User, ID: 7}, "GET", "/dashboard", nil)
	frame, err := corehttp.WorkspacePage(ctx, corehttp.WorkspacePageOptions{Title: "core.home", Active: "home"})
	if err != nil {
		t.Fatal(err)
	}
	shell := frame.Shell
	var pinned []string
	for _, app := range shell.Pinned {
		pinned = append(pinned, app.Key)
	}
	if !slices.Equal(pinned, []string{"reports", "people"}) || shell.Settings.Theme != domain.ThemeDark || shell.Actor.Name != "Member Seven" || corehttp.BuildShellView(shell).Actor.ID != "7" {
		t.Fatalf("member shell: pins %v settings %+v actor %+v", pinned, shell.Settings, shell.Actor)
	}
	if shell.Support != nil || f.sessions.banner != 0 {
		t.Fatalf("member was shown a support banner (%d Banner calls)", f.sessions.banner)
	}
	if shell.Inbox == nil || f.tenants.forUser != 1 || f.counter.calls == 0 {
		t.Fatalf("member personal state missing: inbox %+v tenants %d counters %d", shell.Inbox, f.tenants.forUser, f.counter.calls)
	}
	home := f.controller.workspace.Home(ctx, 7, shell.Apps, corehttp.Authorize(ctx))
	if len(home.Visits) != 1 || home.Visits[0].App.Key != "files" {
		t.Fatalf("member visits = %+v", home.Visits)
	}
}
