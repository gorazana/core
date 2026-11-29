package usecases_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/workspace"
	"github.com/gorazana/core/workspace/domain"
	"github.com/gorazana/core/workspace/usecases"
	"github.com/gorazana/core/workspace/workspacetest"
)

type preferences struct {
	pins     map[uint][]string
	visits   map[uint][]domain.WorkspaceVisit
	settings map[uint]domain.WorkspaceSettings
	err      error
}

func (p *preferences) Settings(_ context.Context, id uint) (domain.WorkspaceSettings, error) {
	if s, ok := p.settings[id]; ok {
		return s, nil
	}
	return domain.DefaultWorkspaceSettings(), nil
}
func (p *preferences) SaveSettings(_ context.Context, id uint, s domain.WorkspaceSettings) error {
	if p.settings == nil {
		p.settings = map[uint]domain.WorkspaceSettings{}
	}
	p.settings[id] = s
	return nil
}

func newPreferences() *preferences {
	return &preferences{pins: map[uint][]string{}, visits: map[uint][]domain.WorkspaceVisit{}}
}

func (p *preferences) Pins(_ context.Context, id uint) ([]string, error) { return p.pins[id], p.err }
func (p *preferences) Pin(_ context.Context, id uint, key string) error {
	p.pins[id] = append(p.pins[id], key)
	return nil
}
func (p *preferences) Unpin(_ context.Context, id uint, key string) error {
	var kept []string
	for _, pinned := range p.pins[id] {
		if pinned != key {
			kept = append(kept, pinned)
		}
	}
	p.pins[id] = kept
	return nil
}
func (p *preferences) RecordVisit(_ context.Context, id uint, key string, at time.Time) error {
	p.visits[id] = append([]domain.WorkspaceVisit{{AppKey: key, VisitedAt: at}}, p.visits[id]...)
	return nil
}
func (p *preferences) RecentVisits(_ context.Context, id uint, limit int) ([]domain.WorkspaceVisit, error) {
	visits := p.visits[id]
	if len(visits) > limit {
		visits = visits[:limit]
	}
	return visits, p.err
}

type source struct {
	metrics []contracts.WorkspaceMetric
	updates []contracts.WorkspaceUpdate
	err     error
}

func (s source) Metrics(context.Context) ([]contracts.WorkspaceMetric, error) {
	return s.metrics, s.err
}
func (s source) Updates(context.Context, int) ([]contracts.WorkspaceUpdate, error) {
	return s.updates, s.err
}

func registry(t *testing.T) *workspace.Registry {
	t.Helper()
	registry := workspace.NewRegistry()
	if err := registry.Register(workspacetest.Apps()...); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(contracts.WorkspaceApp{Key: "users", Name: "Users", Icon: "accounts", Ability: "access.users.view", Href: "/admin/users", Order: 55}); err != nil {
		t.Fatal(err)
	}
	return registry
}

func allow(abilities ...string) usecases.Authorizer {
	return func(ability string) bool {
		for _, allowed := range abilities {
			if allowed == ability {
				return true
			}
		}
		return false
	}
}

func TestTenantOnlyAppsAreTenantCataloguesHiddenHere(t *testing.T) {
	registry := workspace.NewRegistry()
	if err := registry.Register(
		contracts.WorkspaceApp{Key: "people", Name: "People", Icon: "members", Ability: "directory.people.view", Href: "/directory", Order: 10},
		contracts.WorkspaceApp{Key: "docs", Name: "Docs", Icon: "documents", Order: 20, Sections: []contracts.WorkspaceSection{
			{Key: "list", Label: "List", Glyph: "people", Href: "/docs", Ability: "documentation.documents.view"}}},
		contracts.WorkspaceApp{Key: "users", Name: "Users", Icon: "accounts", Ability: "access.users.view", Href: "/admin/users", Order: 30},
		contracts.WorkspaceApp{Key: "mixed", Name: "Mixed", Icon: "jobs", Order: 40, Sections: []contracts.WorkspaceSection{
			{Key: "tenant", Label: "Tenant", Glyph: "people", Href: "/jobs", Ability: "jobs.executions.view"},
			{Key: "platform", Label: "Platform", Glyph: "people", Href: "/admin/jobs", Ability: "jobs.platform_executions.view"}}},
		contracts.WorkspaceApp{Key: "off", Name: "Off", Icon: "cms", Ability: "cms.pages.view", Href: "/cms", Order: 50},
		contracts.WorkspaceApp{Key: "open", Name: "Open", Icon: "files", Ability: "files.files.view", Href: "/files", Order: 60},
	); err != nil {
		t.Fatal(err)
	}
	in := func(names ...string) func(string) bool {
		return func(name string) bool {
			for _, n := range names {
				if n == name {
					return true
				}
			}
			return false
		}
	}
	tenant := in("directory.people.view", "documentation.documents.view", "access.users.view", "jobs.executions.view", "cms.pages.view", "files.files.view")
	landlord := in("access.users.view", "jobs.platform_executions.view")
	enabled := func(module string) bool { return module != "cms" }
	ws := usecases.NewWorkspace(registry, newPreferences(), nil)
	var keys []string
	for _, app := range ws.TenantOnly(tenant, landlord, enabled, allow("files.files.view")) {
		keys = append(keys, app.Key)
	}
	// users: also a landlord permission; mixed: has a platform section;
	// off: disabled; open: the actor can already open it here.
	if len(keys) != 2 || keys[0] != "people" || keys[1] != "docs" {
		t.Fatalf("tenant-only apps = %v", keys)
	}
}

func TestVisibleAppsRequireTheirAbility(t *testing.T) {
	ws := usecases.NewWorkspace(registry(t), newPreferences(), nil)
	if apps := ws.Visible(allow()); len(apps) != 0 {
		t.Fatalf("no grants exposed %d apps", len(apps))
	}
	apps := ws.Visible(allow("access.users.view"))
	if len(apps) != 1 || apps[0].Key != "users" {
		t.Fatalf("access.users.view exposed %#v", apps)
	}
	if _, err := ws.App("directory", allow("access.users.view")); !errors.Is(err, usecases.ErrWorkspaceAppUnavailable) {
		t.Fatal("placeholder opened without workspace access")
	}
	checks := 0
	ws.Visible(func(string) bool { checks++; return true })
	if checks != 2 {
		t.Fatalf("Gate consulted %d times, want once per distinct ability", checks)
	}
}

func TestPinsAreGatedDeduplicatedAndLimited(t *testing.T) {
	prefs := newPreferences()
	ws := usecases.NewWorkspace(registry(t), prefs, nil)
	ctx := context.Background()
	if err := ws.Pin(ctx, 1, "users", allow("access.dashboard.view")); !errors.Is(err, usecases.ErrWorkspaceAppUnavailable) {
		t.Fatal("pinned an app without its ability")
	}
	if err := ws.Pin(ctx, 1, "missing", allow("access.dashboard.view")); err == nil {
		t.Fatal("pinned an unknown app")
	}
	all := allow("access.dashboard.view", "access.users.view")
	for i := 0; i < 2; i++ {
		if err := ws.Pin(ctx, 1, "directory", all); err != nil {
			t.Fatal(err)
		}
	}
	if len(prefs.pins[1]) != 1 {
		t.Fatal("duplicate pin stored")
	}
	for _, app := range workspacetest.Apps()[:usecases.PinLimit+1] {
		_ = ws.Pin(ctx, 1, app.Key, all)
	}
	if len(prefs.pins[1]) != usecases.PinLimit {
		t.Fatalf("pins = %d, want limit %d", len(prefs.pins[1]), usecases.PinLimit)
	}
	shell, err := ws.Shell(ctx, 1, allow("access.users.view"))
	if err != nil || len(shell.Pinned) != 0 {
		t.Fatal("shell exposed pins the actor can no longer open")
	}
	shell, _ = ws.Shell(ctx, 1, all)
	if !shell.IsPinned("directory") || len(shell.Primary) != 3 {
		t.Fatalf("shell = %#v", shell)
	}
}

func TestTilesSkipSidebarAppsAndOfferMore(t *testing.T) {
	ws := usecases.NewWorkspace(registry(t), newPreferences(), nil)
	tiles, more := usecases.Tiles(ws.Visible(allow("access.dashboard.view", "access.users.view")))
	if len(tiles) != usecases.HomeTileLimit || !more {
		t.Fatalf("tiles = %d more=%t", len(tiles), more)
	}
	for _, tile := range tiles {
		if tile.Section != "" {
			t.Fatal("sidebar app placed in the launcher grid")
		}
	}
	if tiles[5].Key != "users" {
		t.Fatalf("live app not ordered into the grid: %s", tiles[5].Key)
	}
}

func TestSearchMatchesAllTerms(t *testing.T) {
	apps := workspacetest.Apps()
	if results := usecases.Search(apps, "delivery routes"); len(results) != 1 || results[0].Key != "logistics" {
		t.Fatalf("search = %#v", results)
	}
	if usecases.Search(apps, "  ") != nil {
		t.Fatal("blank search returned results")
	}
}

func TestHomeUsesPermittedSourcesAndIsolatesFailures(t *testing.T) {
	now := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	reg := registry(t)
	reg.AddInsights("access.users.view", source{
		metrics: []contracts.WorkspaceMetric{{Label: "Roles", Value: "3", Order: 2}, {Label: "Users", Value: "5", Order: 1}},
		updates: []contracts.WorkspaceUpdate{{Title: "Old", At: now.Add(-72 * time.Hour)}, {Title: "New", At: now.Add(-time.Hour)}},
	})
	reg.AddInsights("finance.ledger.view", source{metrics: []contracts.WorkspaceMetric{{Label: "Secret"}}})
	reg.AddInsights("access.users.view", source{err: errors.New("unavailable")})
	prefs := newPreferences()
	ws := usecases.NewWorkspace(reg, prefs, func() time.Time { return now })
	ctx := context.Background()
	_ = ws.Visit(ctx, 1, "directory")
	_ = ws.Visit(ctx, 1, "users")
	_ = ws.Visit(ctx, 1, "not-registered")
	allows := allow("access.users.view")
	home := ws.Home(ctx, 1, ws.Visible(allows), allows)
	if len(home.Metrics) != 2 || home.Metrics[0].Label != "Users" {
		t.Fatalf("metrics = %#v", home.Metrics)
	}
	if len(home.Updates) != 2 || home.Updates[0].Title != "New" || !home.Updates[0].Fresh || home.Updates[1].Fresh {
		t.Fatalf("updates = %#v", home.Updates)
	}
	if len(home.Warnings) != 2 {
		t.Fatalf("warnings = %v", home.Warnings)
	}
	if len(home.Visits) != 1 || home.Visits[0].App.Key != "users" {
		t.Fatalf("visits exposed hidden or unknown apps: %#v", home.Visits)
	}
}

func TestHomeDerivesTrendsFromComparisonsOnly(t *testing.T) {
	reg := registry(t)
	reg.AddInsights("access.users.view", source{metrics: []contracts.WorkspaceMetric{
		{Label: "Up", Comparison: &contracts.WorkspaceComparison{Current: 5, Previous: 2, Better: contracts.BetterDown}, Order: 1},
		{Label: "Down", Comparison: &contracts.WorkspaceComparison{Current: 1.5, Previous: 2, Decimals: 9, Better: "sideways"}, Order: 2},
		{Label: "Flat", Comparison: workspace.Compare(3.001, 3.002, 2), Order: 3},
		{Label: "Broken", Value: "?", Comparison: workspace.Compare(math.NaN(), 1, 0), Order: 4},
		{Label: "Plain", Value: "7", Order: 5},
	}})
	ws := usecases.NewWorkspace(reg, newPreferences(), nil)
	allows := allow("access.users.view")
	home := ws.Home(context.Background(), 1, ws.Visible(allows), allows)
	got := map[string]usecases.Metric{}
	for _, m := range home.Metrics {
		got[m.Label] = m
	}
	if got["Up"].Trend != contracts.TrendUp || got["Down"].Trend != contracts.TrendDown || got["Flat"].Trend != contracts.TrendFlat {
		t.Fatalf("trends = %#v", home.Metrics)
	}
	// A rise where less is better is bad news; no hint means no tone.
	if got["Up"].Tone != contracts.TrendToneBad || got["Down"].Tone != "" || got["Flat"].Tone != "" {
		t.Fatalf("tones = %#v", home.Metrics)
	}
	if c := got["Down"].Comparison; c == nil || c.Decimals != workspace.MaxDecimals || c.Better != "" {
		t.Fatalf("comparison was not normalised: %#v", c)
	}
	if got["Broken"].Trend != "" || got["Broken"].Comparison != nil || got["Plain"].Trend != "" || got["Plain"].Comparison != nil {
		t.Fatalf("a metric without a valid comparison has a trend: %#v %#v", got["Broken"], got["Plain"])
	}
	if len(home.Periods) != 0 || home.Period.Key != "" {
		t.Fatalf("the plain starter has periods: %#v %#v", home.Periods, home.Period)
	}
}

// periodSource reports the period it was asked for, as a product source does.
type periodSource struct{ seen *string }

func (s periodSource) Metrics(ctx context.Context) ([]contracts.WorkspaceMetric, error) {
	period, _ := contracts.WorkspacePeriodFrom(ctx)
	*s.seen = period.Key
	return []contracts.WorkspaceMetric{{Label: "Records", Comparison: workspace.CompareCounts(3, 4)}}, nil
}
func (periodSource) Updates(context.Context, int) ([]contracts.WorkspaceUpdate, error) {
	return nil, nil
}

func TestHomeCarriesTheSelectedPeriodToSources(t *testing.T) {
	reg := registry(t)
	if err := reg.AddPeriods(contracts.WorkspacePeriod{Key: "month", Label: "This month"}, contracts.WorkspacePeriod{Key: "quarter", Label: "This quarter", Default: true}); err != nil {
		t.Fatal(err)
	}
	var seen string
	reg.AddInsights("access.users.view", periodSource{seen: &seen})
	ws := usecases.NewWorkspace(reg, newPreferences(), nil)
	allows := allow("access.users.view")
	for key, want := range map[string]string{"": "quarter", "month": "month", "unknown": "quarter"} {
		period, ok := ws.SelectPeriod(key)
		if !ok || period.Key != want {
			t.Fatalf("select %q = %#v", key, period)
		}
		home := ws.Home(contracts.WithWorkspacePeriod(context.Background(), period), 1, ws.Visible(allows), allows)
		if seen != want || home.Period.Key != want || len(home.Periods) != 2 || home.Metrics[0].Trend != contracts.TrendDown {
			t.Fatalf("period %q: source saw %q, home %#v", key, seen, home)
		}
	}
	// Without a registered period in the context (another caller, or a key
	// that is not registered) Home selects the default and passes it on.
	for _, ctx := range []context.Context{context.Background(), contracts.WithWorkspacePeriod(context.Background(), contracts.WorkspacePeriod{Key: "year", Label: "Year"})} {
		seen = ""
		home := ws.Home(ctx, 1, ws.Visible(allows), allows)
		if home.Period.Key != "quarter" || seen != "quarter" {
			t.Fatalf("default period: home %#v, source saw %q", home.Period, seen)
		}
	}
}

func TestSectionWorkspacesOpenTheirFirstPermittedSection(t *testing.T) {
	reg := workspace.NewRegistry()
	if err := reg.Register(contracts.WorkspaceApp{Key: "access", Name: "Access", Icon: "permissions", Sections: []contracts.WorkspaceSection{
		{Key: "users", Label: "Users", Glyph: "people", Href: "/admin/users", Ability: "access.users.view"},
		{Key: "roles", Label: "Roles", Glyph: "roles", Href: "/admin/roles", Ability: "access.roles.view"},
	}}); err != nil {
		t.Fatal(err)
	}
	ws := usecases.NewWorkspace(reg, newPreferences(), nil)
	if apps := ws.Visible(allow("access.dashboard.view")); len(apps) != 0 {
		t.Fatal("a workspace without any permitted section was visible")
	}
	apps := ws.Visible(allow("access.roles.view"))
	if len(apps) != 1 || apps[0].URL() != "/admin/roles" {
		t.Fatalf("entry = %#v", apps)
	}
	current := ws.Current("access", "roles", allow("access.roles.view"))
	if current == nil || len(current.Sections) != 1 || !current.Sections[0].Current || current.Sections[0].Key != "roles" {
		t.Fatalf("current = %#v", current)
	}
	if ws.Current("access", "users", allow()) != nil || ws.Current("home", "", allow("access.roles.view")) != nil {
		t.Fatal("current workspace exposed without access or for a non-workspace page")
	}
	if err := ws.Pin(context.Background(), 1, "access", allow("access.users.view")); err != nil {
		t.Fatalf("pin a section workspace: %v", err)
	}
}

func TestLauncherOrderAndPreferences(t *testing.T) {
	prefs := newPreferences()
	ws := usecases.NewWorkspace(registry(t), prefs, nil)
	ctx := context.Background()
	all := allow("access.dashboard.view", "access.users.view")
	if err := ws.Arrange(ctx, 1, []string{"users", "finance", "messages", "not-registered"}, allow("access.users.view")); err != nil {
		t.Fatal(err)
	}
	if got := prefs.settings[1].Order; len(got) != 1 || got[0] != "users" {
		t.Fatalf("arranged order kept apps the actor cannot open: %v", got)
	}
	if err := ws.Arrange(ctx, 1, []string{"finance", "users"}, all); err != nil {
		t.Fatal(err)
	}
	settings, _ := ws.Settings(ctx, 1)
	settings.HomeApps = 6
	if err := ws.SaveSettings(ctx, 1, settings, false); err != nil {
		t.Fatal(err)
	}
	settings, _ = ws.Settings(ctx, 1)
	tiles, more := usecases.ArrangedTiles(ws.Visible(all), settings)
	if len(tiles) != 6 || !more || tiles[0].Key != "finance" || tiles[1].Key != "users" {
		t.Fatalf("tiles = %v more=%t", tiles, more)
	}
	if err := ws.Move(ctx, 1, "users", true, all); err != nil {
		t.Fatal(err)
	}
	settings, _ = ws.Settings(ctx, 1)
	if launcher := usecases.Launcher(ws.Visible(all), settings.Order); launcher[0].Key != "users" {
		t.Fatalf("move earlier = %s", launcher[0].Key)
	}
	settings.Arrange = false
	_ = ws.SaveSettings(ctx, 1, settings, true)
	if err := ws.Arrange(ctx, 1, []string{"finance"}, all); !errors.Is(err, usecases.ErrArrangeDisabled) {
		t.Fatalf("arranging while disabled: %v", err)
	}
	if settings, _ = ws.Settings(ctx, 1); len(settings.Order) != 0 || settings.HomeApps != 6 {
		t.Fatalf("reset kept the order or lost preferences: %#v", settings)
	}
}

func TestVisitsAreRecordedAtMostOncePerRefreshWindow(t *testing.T) {
	now := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	prefs := newPreferences()
	ws := usecases.NewWorkspace(registry(t), prefs, func() time.Time { return now })
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if err := ws.Visit(ctx, 1, "users"); err != nil {
			t.Fatal(err)
		}
	}
	if len(prefs.visits[1]) != 1 {
		t.Fatalf("repeated views wrote %d visits, want 1", len(prefs.visits[1]))
	}
	now = now.Add(usecases.VisitRefresh)
	if err := ws.Visit(ctx, 1, "users"); err != nil {
		t.Fatal(err)
	}
	if len(prefs.visits[1]) != 2 || !prefs.visits[1][0].VisitedAt.Equal(now) {
		t.Fatalf("stale visit was not refreshed: %+v", prefs.visits[1])
	}
}

type countSource struct {
	count int
	err   error
	calls *int
}

func (c countSource) Count(context.Context, uint) (int, error) {
	if c.calls != nil {
		*c.calls++
	}
	return c.count, c.err
}

func primaryRegistry(t *testing.T) *workspace.Registry {
	t.Helper()
	reg := workspace.NewRegistry()
	if err := reg.Register(
		contracts.WorkspaceApp{Key: "inbox", Name: "Inbox", Icon: "notifications", Ability: "notifications.inbox.view", Href: "/inbox", Order: 5},
		contracts.WorkspaceApp{Key: "messages", Name: "Messages", Icon: "messages", Ability: "messages.conversations.use", Href: "/messages", Within: "inbox", Primary: true, Order: 15},
		contracts.WorkspaceApp{Key: "calendar", Name: "Calendar", Icon: "calendar", Ability: "calendar.events.view", Href: "/calendar", Primary: true, Order: 25},
		contracts.WorkspaceApp{Key: "people", Name: "People", Icon: "members", Ability: "directory.people.view", Href: "/directory", Order: 30},
		contracts.WorkspaceApp{Key: "files", Name: "Files", Icon: "files", Ability: "files.files.view", Href: "/files", Order: 40},
	); err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestShellPrimaryIsGatedAndKeepsLauncherTiles(t *testing.T) {
	ws := usecases.NewWorkspace(primaryRegistry(t), newPreferences(), nil)
	all := allow("notifications.inbox.view", "messages.conversations.use", "calendar.events.view", "directory.people.view", "files.files.view")
	shell, err := ws.Shell(context.Background(), 1, all)
	if err != nil {
		t.Fatal(err)
	}
	if len(shell.Primary) != 2 || shell.Primary[0].Key != "messages" || shell.Primary[1].Key != "calendar" {
		t.Fatalf("primary = %#v, want messages (despite Within) then calendar", shell.Primary)
	}
	tiles, _ := usecases.Tiles(shell.Apps)
	keys := map[string]bool{}
	for _, tile := range tiles {
		keys[tile.Key] = true
	}
	if !keys["messages"] || !keys["calendar"] {
		t.Fatalf("primary apps left the launcher tiles: %v", keys)
	}
	shell, _ = ws.Shell(context.Background(), 1, allow("calendar.events.view", "files.files.view"))
	if len(shell.Primary) != 1 || shell.Primary[0].Key != "calendar" {
		t.Fatalf("primary = %#v, want only the Gate-visible calendar", shell.Primary)
	}
}

func TestShellBadgesAreGatedAndIsolateFailures(t *testing.T) {
	reg := primaryRegistry(t)
	unpinnedCalls := 0
	reg.AddCounter("messages", "messages.conversations.use", countSource{count: 3})
	reg.AddCounter("calendar", "calendar.badge.view", countSource{count: 9})
	reg.AddCounter("files", "files.files.view", countSource{err: errors.New("files offline")})
	reg.AddCounter("people", "directory.people.view", countSource{count: 4, calls: &unpinnedCalls})
	reg.AddCounter("inbox", "notifications.inbox.view", countSource{count: 0})
	prefs := newPreferences()
	prefs.pins[1] = []string{"files", "inbox"}
	ws := usecases.NewWorkspace(reg, prefs, nil)
	all := allow("notifications.inbox.view", "messages.conversations.use", "calendar.events.view", "directory.people.view", "files.files.view")
	shell, err := ws.Shell(context.Background(), 1, all)
	if err != nil {
		t.Fatal(err)
	}
	if shell.Badges["messages"] != 3 {
		t.Fatalf("badges = %v, want messages 3", shell.Badges)
	}
	if _, ok := shell.Badges["calendar"]; ok {
		t.Fatal("badge shown without its counter ability")
	}
	if _, ok := shell.Badges["files"]; ok || len(shell.Warnings) != 1 {
		t.Fatalf("failing counter: badges %v warnings %v", shell.Badges, shell.Warnings)
	}
	if _, ok := shell.Badges["people"]; ok || unpinnedCalls != 0 {
		t.Fatal("an unpinned, non-primary app was counted")
	}
	if _, ok := shell.Badges["inbox"]; ok {
		t.Fatal("a zero count produced a badge")
	}
	if len(shell.Primary) != 2 || len(shell.Pinned) != 2 {
		t.Fatalf("a counter failure changed the shell: %#v", shell)
	}
}

func TestHomeVisibilityIsPerAccountAndRequiresAppAccess(t *testing.T) {
	prefs := newPreferences()
	ws := usecases.NewWorkspace(registry(t), prefs, nil)
	ctx := context.Background()
	allowed := allow("access.dashboard.view", "access.users.view")
	if err := ws.SetHomeVisible(ctx, 1, "users", false, allowed); err != nil {
		t.Fatal(err)
	}
	one, err := ws.Settings(ctx, 1)
	if err != nil || len(one.HiddenApps) != 1 || one.HiddenApps[0] != "users" {
		t.Fatalf("hidden for account 1 = %+v, %v", one.HiddenApps, err)
	}
	two, err := ws.Settings(ctx, 2)
	if err != nil || len(two.HiddenApps) != 0 {
		t.Fatalf("another account inherited hidden selection: %+v, %v", two.HiddenApps, err)
	}
	if err := ws.SetHomeVisible(ctx, 1, "users", true, allow()); !errors.Is(err, usecases.ErrWorkspaceAppUnavailable) {
		t.Fatalf("unauthorised app selection: %v", err)
	}
	if err := ws.SetHomeVisible(ctx, 1, "users", true, allowed); err != nil {
		t.Fatal(err)
	}
	one, _ = ws.Settings(ctx, 1)
	if len(one.HiddenApps) != 0 {
		t.Fatalf("restoring an app did not clear the hidden selection: %+v", one.HiddenApps)
	}
}
