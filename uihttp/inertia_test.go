package uihttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	access "github.com/goravel/framework/auth/access"
	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	contractfoundation "github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/session"
	"github.com/goravel/framework/foundation"
	goravelinertia "github.com/goravel/inertia"
	inertiafacades "github.com/goravel/inertia/facades"
	corecontracts "github.com/gorazana/core/contracts"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/ui"
	petaki "github.com/petaki/inertia-go"
)

type testConfig struct{ config.Config }

func (testConfig) GetString(_ string, fallback ...string) string {
	if len(fallback) > 0 {
		return fallback[0]
	}
	return ""
}

type testTranslator struct{}

func (testTranslator) Text(context.Context, string, map[string]any) string { return "" }
func (testTranslator) Messages(context.Context, ...string) map[string]string {
	return map[string]string{}
}

type testLocales struct{}

func (testLocales) Resolve(context.Context) corecontracts.Regional {
	return corecontracts.Regional{Locale: "en", TimeZone: "UTC"}
}
func (testLocales) Locales(context.Context) []string { return []string{"en"} }

type pageApp struct {
	contractfoundation.Application
	gate contractsaccess.Gate
}

func (pageApp) MakeConfig() config.Config        { return testConfig{} }
func (a pageApp) MakeGate() contractsaccess.Gate { return a.gate }
func (a pageApp) Make(key any) (any, error) {
	switch key {
	case corecontracts.TranslatorBinding:
		return testTranslator{}, nil
	case corecontracts.LocaleResolverBinding:
		return testLocales{}, nil
	default:
		if a.Application != nil {
			return a.Application.Make(key)
		}
		return nil, fmt.Errorf("binding %v is not installed in test", key)
	}
}
func (s testSession) Pull(key string, defaults ...any) any {
	value := s.Get(key, defaults...)
	delete(s.values, key)
	return value
}
func (s testSession) Get(key string, defaults ...any) any {
	if value, ok := s.values[key]; ok {
		return value
	}
	if len(defaults) > 0 {
		return defaults[0]
	}
	return nil
}
func (s testSession) Put(key string, value any) session.Session {
	if s.values == nil {
		s.values = map[string]any{}
	}
	s.values[key] = value
	return s
}

func TestActualCoreInertiaPageAlwaysSendsAnAtomicSnapshot(t *testing.T) {
	a := fixtureAdapter(t)
	a.config.Component = "kit/DescribedPage"
	previousApp, previousInertia := foundation.App, inertiafacades.Inertia()
	manager := goravelinertia.NewInertiaManager(goravelinertia.NewAdapter(petaki.New("http://localhost", "app", "test-build")), "http://localhost", "test-build")
	foundation.App = pageApp{Application: a.app}
	inertiafacades.RegisterInertia(manager)
	t.Cleanup(func() { foundation.App = previousApp; inertiafacades.RegisterInertia(previousInertia) })
	// Use the actual corehttp.Page bridge and actual Goravel/Petaki manager.
	// The partial protocol explicitly excludes the UI prop. Always must put
	// the complete new envelope back, without merge/deep-merge metadata.
	for _, partial := range []struct{ data, except string }{
		{"title", ""}, {"", InertiaProp}, {"", "other," + InertiaProp},
		{"", " ui "}, {"", "other, ui "}, {"", InertiaProp + ",urls"},
	} {
		ctx := request(t)
		ctx.request.origin.Header.Set("X-Inertia", "true")
		ctx.request.origin.Header.Set("X-Inertia-Partial-Component", "kit/DescribedPage")
		ctx.request.origin.Header.Set("X-Inertia-Partial-Data", partial.data)
		ctx.request.origin.Header.Set("X-Inertia-Partial-Except", partial.except)
		rows := []member{{Key: "one", Name: "Current name"}}
		response := a.Page(ctx, selection(), memberData{Rows: rows}, ui.Controls{}, nil, nil)
		if ctx.response.recorder.Body.Len() != 0 {
			t.Fatal("Core/Inertia rendered before Always could be installed")
		}
		// Mutating the producer after Page must not mutate its frozen snapshot.
		rows[0].Name = "Late mutation"
		render(t, response)
		if ctx.request.origin.Header.Get("X-Inertia-Partial-Except") != partial.except {
			t.Fatal("UI transport changed original request headers after rendering")
		}
		var page struct {
			Props          map[string]json.RawMessage `json:"props"`
			MergeProps     []string                   `json:"mergeProps"`
			DeepMergeProps []string                   `json:"deepMergeProps"`
			EncryptHistory bool                       `json:"encryptHistory"`
			ClearHistory   bool                       `json:"clearHistory"`
		}
		if err := json.Unmarshal(ctx.response.recorder.Body.Bytes(), &page); err != nil {
			t.Fatalf("decode actual Inertia page: %v: %s", err, ctx.response.recorder.Body)
		}
		var envelope map[string]json.RawMessage
		if err := json.Unmarshal(page.Props[InertiaProp], &envelope); err != nil {
			t.Fatalf("Always UI snapshot was dropped by partial filtering: %v: %s", err, ctx.response.recorder.Body)
		}
		if len(envelope) != 4 || string(envelope["fieldErrors"]) != "[]" {
			t.Fatalf("incomplete UI envelope: %s", page.Props[InertiaProp])
		}
		if partial.except == InertiaProp+",urls" {
			if _, present := page.Props["urls"]; present {
				t.Fatal("UI transport discarded an unrelated partial exclusion")
			}
		}
		var payload ui.Response[memberData]
		if err := json.Unmarshal(page.Props[InertiaProp], &payload); err != nil {
			t.Fatal(err)
		}
		if payload.Data.Rows[0].Name != "Current name" {
			t.Fatal("Inertia callback read mutable producer data")
		}
		if payload.Controls.Page == nil || payload.Controls.Records == nil || payload.Controls.Bulk == nil || payload.Controls.Fields == nil || payload.Controls.Named == nil {
			t.Fatalf("empty control sets omitted, allowing old controls to survive: %+v", payload.Controls)
		}
		if len(page.MergeProps) != 0 || len(page.DeepMergeProps) != 0 {
			t.Fatalf("UI snapshot advertised merge behavior: %+v", page)
		}
		if !page.EncryptHistory || !page.ClearHistory {
			t.Fatalf("initial described page omitted history protections: %s", ctx.response.recorder.Body)
		}
		if ctx.response.recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("Inertia UI data was cacheable")
		}
	}
}

type renderFunc func() error

func (f renderFunc) Render() error { return f() }

func TestAtomicInertiaRestoresHeadersOnRenderFailure(t *testing.T) {
	for _, panics := range []bool{false, true} {
		ctx := request(t)
		ctx.request.origin.Header.Set("X-Inertia-Partial-Except", "other, ui ")
		innerErr := errors.New("render failed")
		response := atomicInertiaResponse{ctx: ctx, inner: renderFunc(func() error {
			if got := ctx.request.origin.Header.Get("X-Inertia-Partial-Except"); got != "other" {
				t.Fatalf("unexpected normalized exclusion %q", got)
			}
			if panics {
				panic(innerErr)
			}
			return innerErr
		})}
		func() {
			if panics {
				defer func() {
					if recover() != innerErr {
						t.Error("render panic was swallowed or replaced")
					}
				}()
			}
			if err := response.Render(); err != innerErr {
				t.Errorf("render error = %v", err)
			}
		}()
		if got := ctx.request.origin.Header.Get("X-Inertia-Partial-Except"); got != "other, ui " {
			t.Fatalf("original exclusions lost after failed render: %q", got)
		}
	}
}

type historyPage struct {
	EncryptHistory bool `json:"encryptHistory"`
	ClearHistory   bool `json:"clearHistory"`
	Props          struct {
		UI ui.Response[memberData] `json:"ui"`
	} `json:"props"`
}

func historyAdapter(t *testing.T) *Adapter {
	t.Helper()
	a := fixtureAdapter(t)
	a.config.Component = "kit/DescribedPage"
	previousApp, previousInertia := foundation.App, inertiafacades.Inertia()
	manager := goravelinertia.NewInertiaManager(goravelinertia.NewAdapter(petaki.New("http://localhost", "app", "test-build")), "http://localhost", "test-build")
	foundation.App = pageApp{Application: a.app}
	inertiafacades.RegisterInertia(manager)
	t.Cleanup(func() { foundation.App = previousApp; inertiafacades.RegisterInertia(previousInertia) })
	return a
}

func historyContext(t *testing.T, sess testSession, tenant uint, hint string) *testContext {
	t.Helper()
	ctx := request(t)
	ctx.request.sess = sess
	ctx.request.origin.Header.Set("X-Inertia", "true")
	if hint != "" {
		ctx.request.origin.Header.Set(HeaderHistoryScope, hint)
	}
	if tenant != 0 {
		ctx.base = kernelscope.WithTenant(ctx.base, kernelscope.TenantID(tenant))
	}
	if historyActor != nil {
		ctx.base = kernelscope.WithActor(ctx.base, historyActor())
	}
	return ctx
}

// historyActor, when set, is the trusted scope actor of each history request.
var historyActor func() kernelscope.Actor

func renderHistoryPage(t *testing.T, a *Adapter, sess testSession, tenant uint, hint string) historyPage {
	t.Helper()
	ctx := historyContext(t, sess, tenant, hint)
	render(t, a.Page(ctx, selection(), memberData{Rows: []member{}}, ui.Controls{}, nil, nil))
	var page historyPage
	if err := json.Unmarshal(ctx.response.recorder.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if !page.EncryptHistory {
		t.Fatalf("history was not encrypted: %s", ctx.response.recorder.Body)
	}
	return page
}

func TestActualInertiaHistoryClearsOnTrustedScopeTransitions(t *testing.T) {
	a := historyAdapter(t)
	sess := testSession{id: "session-one", token: "csrf-one", values: map[string]any{}}
	actor := uint(7)
	a.access.identity = func(context.Context) error {
		if actor == 0 {
			return corehttp.ErrUnauthenticated
		}
		return nil
	}
	historyActor = func() kernelscope.Actor {
		if actor == 0 {
			return kernelscope.Actor{}
		}
		return kernelscope.Actor{ID: kernelscope.ActorID(actor), Kind: kernelscope.User}
	}
	t.Cleanup(func() { historyActor = nil })
	tenant := uint(0)
	accepted := ""
	for _, step := range []struct {
		name  string
		clear bool
	}{
		{"first", true}, {"same", false}, {"tenant", true}, {"identity", true},
		{"session", true}, {"anonymous", true}, {"same anonymous", false},
	} {
		switch step.name {
		case "tenant":
			tenant = 11
		case "identity":
			actor = 8
		case "session":
			sess.id, sess.token = "session-two", "csrf-two"
		case "anonymous":
			actor, tenant = 0, 0
		}
		page := renderHistoryPage(t, a, sess, tenant, accepted)
		if page.ClearHistory != step.clear {
			t.Fatalf("%s: clear history = %v", step.name, page.ClearHistory)
		}
		accepted = page.Props.UI.Controls.Context.Scope // Simulate accepted navigation in this tab only.
	}
	for _, hint := range []string{"", "invalid", "s1." + strings.Repeat("a", 64), strings.ToUpper(accepted), accepted + " "} {
		if page := renderHistoryPage(t, a, sess, tenant, hint); !page.ClearHistory {
			t.Fatalf("absent, invalid, or mismatched hint retained history: %q", hint)
		}
	}
	if _, exists := sess.values["gorazana.ui.scope"]; exists {
		t.Fatal("server persisted a shared history cursor")
	}
}

func TestActualInertiaHistoryIsAcknowledgedPerBrowsingContext(t *testing.T) {
	a := historyAdapter(t)
	sess := testSession{id: "shared-session", token: "shared-csrf", values: map[string]any{}}
	tabOne := renderHistoryPage(t, a, sess, 11, "")
	tabTwo := renderHistoryPage(t, a, sess, 11, "")
	if !tabOne.ClearHistory || !tabTwo.ClearHistory {
		t.Fatal("each tab's absent hint must clear independently")
	}
	oneAccepted, twoAccepted := tabOne.Props.UI.Controls.Context.Scope, tabTwo.Props.UI.Controls.Context.Scope
	if oneAccepted != twoAccepted {
		t.Fatal("shared trusted scope differs between tabs")
	}

	oneTransition := renderHistoryPage(t, a, sess, 22, oneAccepted)
	if !oneTransition.ClearHistory {
		t.Fatal("first tab retained tenant-A history")
	}
	oneAccepted = oneTransition.Props.UI.Controls.Context.Scope
	if page := renderHistoryPage(t, a, sess, 22, oneAccepted); page.ClearHistory {
		t.Fatal("accepted same-scope history was discarded")
	}

	// A successful render for tab one cannot acknowledge tab two's history.
	ignored := renderHistoryPage(t, a, sess, 22, twoAccepted)
	if !ignored.ClearHistory {
		t.Fatal("first tab's adoption suppressed second tab's clear")
	}
	// This response was rendered but not adopted. Its retry still has A's hint.
	retry := renderHistoryPage(t, a, sess, 22, twoAccepted)
	if !retry.ClearHistory {
		t.Fatal("an unaccepted response consumed second tab's clear")
	}
	twoAccepted = retry.Props.UI.Controls.Context.Scope
	if page := renderHistoryPage(t, a, sess, 22, twoAccepted); page.ClearHistory {
		t.Fatal("accepted second-tab history was not retained")
	}
	if _, exists := sess.values["gorazana.ui.scope"]; exists {
		t.Fatal("server persisted a shared history cursor")
	}
}

func TestFailedPageRenderKeepsHistoryInvalidationForRetry(t *testing.T) {
	for _, mode := range []string{"error", "panic", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			a := historyAdapter(t)
			sess := testSession{id: "session-one", token: "csrf-one", values: map[string]any{}}
			initial := renderHistoryPage(t, a, sess, 11, "")
			accepted := initial.Props.UI.Controls.Context.Scope
			failureErr := errors.New("renderer failed before sending page")
			a.page = func(contractshttp.Context, string, any, *corehttp.Frame, ...corehttp.PageOptions) contractshttp.Response {
				return renderFunc(func() error {
					if mode == "panic" {
						panic(failureErr)
					}
					return failureErr
				})
			}
			ctx := historyContext(t, sess, 22, accepted)
			response := a.Page(ctx, selection(), memberData{Rows: []member{}}, ui.Controls{}, nil, nil)
			if mode == "unavailable" {
				corehttp.MarkUnavailable(ctx, errs.New(errs.Unavailable, "fixture.store.unavailable", "core.errors.unavailable"))
			}
			func() {
				if mode == "panic" {
					defer func() {
						if recover() != failureErr {
							t.Error("expected renderer panic")
						}
					}()
				}
				err := response.Render()
				if mode == "error" && err != failureErr {
					t.Errorf("render error = %v", err)
				}
				if mode == "unavailable" && (err != nil || ctx.response.recorder.Code != 503) {
					t.Errorf("unavailable response = %d, %v", ctx.response.recorder.Code, err)
				}
			}()
			a.page = corehttp.Page
			retry := renderHistoryPage(t, a, sess, 22, accepted)
			if !retry.ClearHistory {
				t.Fatal("failed render consumed history invalidation")
			}
			if _, exists := sess.values["gorazana.ui.scope"]; exists {
				t.Fatal("server persisted a shared history cursor")
			}
		})
	}
}

func TestHistoryHintDoesNotAuthorizeOrSelectIdentity(t *testing.T) {
	a := historyAdapter(t)
	sess := testSession{id: "session-one", token: "csrf-one", values: map[string]any{}}
	first := renderHistoryPage(t, a, sess, 11, "")
	accepted := first.Props.UI.Controls.Context.Scope
	current := renderHistoryPage(t, a, sess, 22, accepted)
	if current.Props.UI.Controls.Context.Scope == accepted {
		t.Fatal("history hint selected the trusted tenant scope")
	}
	a.access.allows = func(contractshttp.Context, string) bool { return false }
	ctx := historyContext(t, sess, 22, current.Props.UI.Controls.Context.Scope)
	render(t, a.Page(ctx, selection(), memberData{Rows: []member{}}, ui.Controls{}, nil, nil))
	if ctx.response.recorder.Code != 403 {
		t.Fatalf("matching history hint bypassed policy: %d", ctx.response.recorder.Code)
	}
}

func TestDefaultAdapterUsesActualRequestGateAndPreservesFailures(t *testing.T) {
	cfg, app := fixture(t, ui.Policy{Permission: "access.members.read"})
	a, err := New(app, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Compile(); err != nil {
		t.Fatal(err)
	}
	a.access.enabled = func(context.Context, string) bool { return true }
	gate := access.NewGate(context.Background())
	app.Instance(binding.Gate, gate)
	for _, mode := range []string{"allow", "deny", "unavailable"} {
		ctx := request(t)
		ctx.request.origin.Header.Set("If-None-Match", "*")
		gate.Define("access.members.read", func(actual context.Context, _ map[string]any) contractsaccess.Response {
			if actual != ctx {
				t.Fatal("Gate did not receive the real request context")
			}
			if mode == "allow" {
				return access.NewAllowResponse()
			}
			if mode == "unavailable" {
				corehttp.MarkUnavailable(actual, errs.New(errs.Unavailable, "fixture.store.unavailable", "core.errors.unavailable"))
			}
			return access.NewDenyResponse("denied")
		})
		render(t, a.Schema(ctx, selection()))
		want := map[string]int{"allow": 304, "deny": 403, "unavailable": 503}[mode]
		if ctx.response.recorder.Code != want {
			t.Fatalf("real Gate %s returned %d, want %d", mode, ctx.response.recorder.Code, want)
		}
	}
}

func TestPageDoesNotAttachSuccessfulDataWhenShellBecomesUnavailable(t *testing.T) {
	a := fixtureAdapter(t)
	a.config.Component = "kit/DescribedPage"
	a.page = func(ctx contractshttp.Context, _ string, _ any, _ *corehttp.Frame, _ ...corehttp.PageOptions) contractshttp.Response {
		corehttp.MarkUnavailable(ctx, errs.New(errs.Unavailable, "fixture.store.unavailable", "core.errors.unavailable"))
		return ctx.Response().Data(503, "application/json", []byte(`{"shell":"unavailable"}`))
	}
	a.inertia = func() inertiaRenderer { t.Fatal("installed successful UI Always prop on unavailable page"); return nil }
	ctx := request(t)
	render(t, a.Page(ctx, selection(), memberData{Rows: []member{}}, ui.Controls{}, nil, nil))
	if ctx.response.recorder.Code != 503 {
		t.Fatalf("shell outage became success: %d", ctx.response.recorder.Code)
	}
}

type missingPageRegistryApp struct {
	pageApp
	lookups int
	cancel  context.CancelFunc
}

func (app *missingPageRegistryApp) Make(key any) (any, error) {
	if key == "core.modules" {
		app.lookups++
		// Bound an erroneous recursive error-render path so the test can report it.
		if app.lookups > 1 {
			app.cancel()
		}
		return nil, errors.New("fixture registry unavailable")
	}
	return app.pageApp.Make(key)
}

func TestCorePageRegistryFailureReturnsOnceWithoutSuccessfulProps(t *testing.T) {
	a := historyAdapter(t)
	ctx := request(t)
	ctx.request.origin.Header.Set("X-Inertia", "true")
	base, cancel := context.WithCancel(ctx.base)
	defer cancel()
	ctx.base = base
	previous := foundation.App
	failed := &missingPageRegistryApp{pageApp: pageApp{Application: a.app}, cancel: cancel}
	foundation.App = failed
	t.Cleanup(func() { foundation.App = previous })
	render(t, corehttp.Page(ctx, "kit/DescribedPage", map[string]string{"private": "must-not-render"}, nil))
	if failed.lookups != 1 {
		t.Fatalf("registry failure recursively rendered another page: %d reads", failed.lookups)
	}
	if ctx.response.recorder.Code != 503 || strings.Contains(ctx.response.recorder.Body.String(), "must-not-render") || ctx.response.recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("registry failure response = %d %s", ctx.response.recorder.Code, ctx.response.recorder.Body)
	}
}
