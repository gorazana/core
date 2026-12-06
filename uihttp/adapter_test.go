package uihttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	"github.com/goravel/framework/contracts/session"
	"github.com/gorazana/core/contracts/security"
	coredatabase "github.com/gorazana/core/database"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
	"github.com/gorazana/core/ui"
)

type textOptions struct {
	Purpose string `json:"purpose"`
}
type commandOptions struct {
	Dangerous bool `json:"dangerous"`
}
type member struct {
	Key  string `json:"member_key"`
	Name string `json:"name"`
}
type memberData struct {
	Rows []member `json:"rows"`
}

type testRoute struct {
	route.Route
	infos []contractshttp.Info
}

func (r *testRoute) GetRoutes() []contractshttp.Info { return r.infos }

func (r *testRoute) Get(path string, _ contractshttp.HandlerFunc) route.Action {
	r.infos = append(r.infos, contractshttp.Info{Method: "GET|HEAD", Path: path})
	return testAction{router: r, index: len(r.infos) - 1}
}

func (r *testRoute) Delete(path string, _ contractshttp.HandlerFunc) route.Action {
	r.infos = append(r.infos, contractshttp.Info{Method: "DELETE", Path: path})
	return testAction{router: r, index: len(r.infos) - 1}
}

type testAction struct {
	route.Action
	router *testRoute
	index  int
}

func (a testAction) Name(name string) route.Action {
	a.router.infos[a.index].Name = name
	return a
}

func fixture(t *testing.T, policy ui.Policy, withAction ...bool) (Configuration, foundation.Application) {
	t.Helper()
	app := fakes.App(t)
	return fixtureInto(t, app, policy, withAction...), app
}

func fixtureInto(t *testing.T, app foundation.Application, policy ui.Policy, withAction ...bool) Configuration {
	t.Helper()
	column := ui.DefineType(ui.TypeSpec[textOptions]{Ref: ui.TypeRef{ID: "kit.column.text", Version: 1}, Family: ui.ColumnFamily, Accepts: []ui.ValueKind{ui.StringValue}})
	command := ui.DefineType(ui.TypeSpec[commandOptions]{Ref: ui.TypeRef{ID: "kit.action.command", Version: 1}, Family: ui.ActionFamily})
	types := []ui.TypeDefinition{column.Definition(), command.Definition()}
	manifest, err := ui.BuildManifest("fixture.kit", "1.0.0", types)
	if err != nil {
		t.Fatal(err)
	}
	key := ui.Binding{Model: "access.members.record", Property: "member_key"}
	page := ui.Page{ID: "access.members.index", Resource: "access.members", Kind: ui.ListKind, Title: ui.Message{Key: "access.members.title"}, Layout: ui.WorkspaceLayout, RecordKey: &key, List: &ui.ListPage{Rows: "access.members.record", Paging: ui.CursorPaging, PageSize: 50, Columns: []ui.Column{ui.NewColumn(column, ui.ColumnSpec{ID: "name", Label: ui.Message{Key: "access.members.name"}, Value: ui.Binding{Model: "access.members.record", Property: "name"}}, textOptions{Purpose: "plain"})}}}
	core := module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"` + module.CoreVersion + `","core":"^` + module.CoreVersion + `","title":"Core","summary":"Core fixture"}`))
	r := module.NewRegistry(core, module.New([]byte(`{"schema":2,"key":"access","package":"example.test/access","version":"0.1.0","core":"^0.9.0","title":"access.title","summary":"access.summary"}`)))
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	router := &testRoute{}
	app.Instance(binding.Route, router)
	app.Fresh(binding.Route)
	resource := ui.Resource{ID: "access.members", Owner: "access", Key: &key, Models: []ui.Model{ui.DefineReadModel[member]("access.members.record", ui.Property{ID: "member_key", Kind: ui.StringValue}, ui.Property{ID: "name", Kind: ui.StringValue})}, Pages: []ui.PageDeclaration{ui.DefinePage[memberData](ui.PageSpec{Page: page, Route: "access.members.index", Policy: policy}, ui.ModelSlot{Model: "access.members.record", Slot: "rows", Cardinality: ui.ManyObjects})}}
	if len(withAction) > 0 && withAction[0] {
		resource.Actions = []ui.Action{ui.NewAction(command, ui.ActionSpec{ID: "access.members.index.delete", Page: page.ID, Label: ui.Message{Key: "access.members.delete"}, Scope: ui.RecordScope, Policy: ui.Policy{Permission: "access.members.delete"}, Route: "access.members.delete", Parameters: []ui.ParameterSource{{Name: "member", Binding: key}}, Placement: ui.RowMenu}, commandOptions{Dangerous: true})}
	}
	reg := module.For(app, "access")
	ui.Pages.Add(reg, ui.Module{ID: "access", Version: "0.1.0", Resources: []ui.Resource{resource}})
	ui.RouteKeys.Add(reg, ui.RouteKey{Key: "access.members.index", Route: "access.members.index"})
	security.Declarations.Add(reg, security.Permission{Name: "access.members.read"})
	if len(resource.Actions) > 0 {
		ui.RouteKeys.Add(reg, ui.RouteKey{Key: "access.members.delete", Route: "access.members.delete"})
		security.Declarations.Add(reg, security.Permission{Name: "access.members.delete"})
	}
	pipeline.Routes.Add(reg, func(routes route.Router) {
		routes.Get("/access/members", func(contractshttp.Context) contractshttp.Response { return nil }).Name("access.members.index")
		if len(resource.Actions) > 0 {
			routes.Delete("/access/members/{member}", func(contractshttp.Context) contractshttp.Response { return nil }).Name("access.members.delete")
		}
	})
	for _, register := range pipeline.Routes.All(r) {
		register(router)
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	return Configuration{KitID: "fixture.kit", BuildID: "1.0.0", Types: types, ClientManifest: manifest}
}

func fixtureAdapter(t *testing.T) *Adapter {
	t.Helper()
	cfg, app := fixture(t, ui.Policy{Permission: "access.members.read"})
	a, err := New(app, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Compile(); err != nil {
		t.Fatal(err)
	}
	a.access.enabled = func(context.Context, string) bool { return true }
	a.access.allows = func(contractshttp.Context, string) bool { return true }
	a.access.identity = func(context.Context) (uint, error) { return 7, nil }
	return a
}

type testContext struct {
	base     context.Context
	values   map[any]any
	request  *testRequest
	response *testResponse
}

func (c *testContext) Deadline() (time.Time, bool) { return c.base.Deadline() }
func (c *testContext) Done() <-chan struct{}       { return c.base.Done() }
func (c *testContext) Err() error                  { return c.base.Err() }
func (c *testContext) Value(key any) any {
	if v, ok := c.values[key]; ok {
		return v
	}
	return c.base.Value(key)
}
func (c *testContext) Context() context.Context                { return c.base }
func (c *testContext) WithContext(ctx context.Context)         { c.base = ctx }
func (c *testContext) WithValue(k, v any)                      { c.values[k] = v }
func (c *testContext) Request() contractshttp.ContextRequest   { return c.request }
func (c *testContext) Response() contractshttp.ContextResponse { return c.response }

type testRequest struct {
	contractshttp.ContextRequest
	origin *http.Request
	sess   session.Session
	name   string
}

func (r *testRequest) Origin() *http.Request { return r.origin }
func (r *testRequest) Header(key string, defaults ...string) string {
	if value := r.origin.Header.Get(key); value != "" {
		return value
	}
	if len(defaults) > 0 {
		return defaults[0]
	}
	return ""
}
func (r *testRequest) Method() string { return r.origin.Method }
func (r *testRequest) Path() string   { return r.origin.URL.Path }
func (r *testRequest) Name() string {
	if r.name != "" {
		return r.name
	}
	return "access.members.index"
}
func (r *testRequest) HasSession() bool         { return r.sess != nil }
func (r *testRequest) Session() session.Session { return r.sess }
func (r *testRequest) Query(key string, defaults ...string) string {
	if value := r.origin.URL.Query().Get(key); value != "" {
		return value
	}
	if len(defaults) > 0 {
		return defaults[0]
	}
	return ""
}
func (r *testRequest) Route(key string) string {
	if key == "page" {
		return "access.members.index"
	}
	return ""
}

type testSession struct {
	session.Session
	id, token string
	values    map[string]any
}

func (s testSession) GetID() string { return s.id }
func (s testSession) Token() string { return s.token }

type testResponse struct {
	contractshttp.ContextResponse
	recorder *httptest.ResponseRecorder
}

func (r *testResponse) Header(k, v string) contractshttp.ContextResponse {
	r.recorder.Header().Set(k, v)
	return r
}
func (r *testResponse) Writer() http.ResponseWriter { return r.recorder }
func (r *testResponse) Status(status int) contractshttp.ResponseStatus {
	return testResponseStatus{response: r, status: status}
}

type testResponseStatus struct {
	contractshttp.ResponseStatus
	response *testResponse
	status   int
}

func (s testResponseStatus) String(format string, values ...any) contractshttp.AbortableResponse {
	return s.response.Data(s.status, "text/plain; charset=utf-8", []byte(fmt.Sprintf(format, values...)))
}

func (r *testResponse) Data(status int, contentType string, body []byte) contractshttp.AbortableResponse {
	return &testBody{r.recorder, status, contentType, body}
}
func (r *testResponse) NoContent(status ...int) contractshttp.AbortableResponse {
	code := http.StatusNoContent
	if len(status) > 0 {
		code = status[0]
	}
	return &testBody{recorder: r.recorder, status: code}
}

type testBody struct {
	recorder    *httptest.ResponseRecorder
	status      int
	contentType string
	body        []byte
}

func (b *testBody) Render() error {
	if b.contentType != "" {
		b.recorder.Header().Set("Content-Type", b.contentType)
	}
	b.recorder.WriteHeader(b.status)
	if len(b.body) == 0 {
		return nil
	}
	_, err := b.recorder.Write(b.body)
	return err
}
func (b *testBody) Abort() error { return b.Render() }
func request(t *testing.T) *testContext {
	t.Helper()
	base, _ := coredatabase.WithRequestFailures(context.Background())
	return &testContext{base: base, values: map[any]any{}, request: &testRequest{origin: httptest.NewRequest("GET", "/__gorazana/ui/schema/access.members.index", nil), sess: testSession{id: "session-one", token: "csrf-one", values: map[string]any{}}}, response: &testResponse{recorder: httptest.NewRecorder()}}
}
func render(t *testing.T, response contractshttp.Response) {
	t.Helper()
	if err := response.Render(); err != nil {
		t.Fatal(err)
	}
}
func selection() Selection { return Selection{Page: "access.members.index", Version: ui.CurrentSchema} }

func TestSchemaReauthorizesBeforeConditionalResponse(t *testing.T) {
	a := fixtureAdapter(t)
	first := request(t)
	render(t, a.Schema(first, selection()))
	if first.response.recorder.Code != 200 || first.response.recorder.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("schema response = %d %+v", first.response.recorder.Code, first.response.recorder.Header())
	}
	etag := first.response.recorder.Header().Get("ETag")
	if etag == "" {
		t.Fatal("schema has no ETag")
	}
	allowed := request(t)
	allowed.request.origin.Header.Set("If-None-Match", "W/"+etag)
	render(t, a.Schema(allowed, selection()))
	if allowed.response.recorder.Code != 304 || allowed.response.recorder.Body.Len() != 0 {
		t.Fatalf("conditional schema = %d %s", allowed.response.recorder.Code, allowed.response.recorder.Body)
	}
	a.access.allows = func(contractshttp.Context, string) bool { return false }
	denied := request(t)
	denied.request.origin.Header.Set("If-None-Match", etag)
	render(t, a.Schema(denied, selection()))
	if denied.response.recorder.Code != 403 || denied.response.recorder.Header().Get("ETag") != "" || strings.Contains(denied.response.recorder.Body.String(), "access.members") {
		t.Fatalf("revoked permission reused cached schema: %d %s", denied.response.recorder.Code, denied.response.recorder.Body)
	}
}

func TestSchemaNeverReturns304ForDisabledOrUnavailableRequest(t *testing.T) {
	for _, mode := range []string{"disabled", "lookup failure", "cancelled", "cancelled during gate", "marked during gate"} {
		t.Run(mode, func(t *testing.T) {
			a := fixtureAdapter(t)
			ctx := request(t)
			ctx.request.origin.Header.Set("If-None-Match", "*")
			status := 503
			switch mode {
			case "disabled":
				status = 404
				a.access.enabled = func(_ context.Context, owner string) bool {
					if owner != "access" {
						t.Errorf("checked endpoint owner %q instead of page module", owner)
					}
					return false
				}
			case "lookup failure":
				corehttp.MarkUnavailable(ctx, errs.New(errs.Unavailable, "fixture.store.unavailable", "core.errors.unavailable"))
			case "cancelled":
				base, cancel := context.WithCancel(ctx.base)
				cancel()
				ctx.base = base
			case "cancelled during gate":
				base, cancel := context.WithCancel(ctx.base)
				ctx.base = base
				a.access.allows = func(contractshttp.Context, string) bool { cancel(); return true }
			case "marked during gate":
				a.access.allows = func(ctx contractshttp.Context, _ string) bool {
					corehttp.MarkUnavailable(ctx, errs.New(errs.Unavailable, "fixture.store.unavailable", "core.errors.unavailable"))
					return false
				}
			}
			render(t, a.Schema(ctx, selection()))
			if ctx.response.recorder.Code != status || ctx.response.recorder.Header().Get("ETag") != "" || ctx.response.recorder.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s: %d %+v", mode, ctx.response.recorder.Code, ctx.response.recorder.Header())
			}
		})
	}
}

func TestUnavailableBeforeRenderInvalidatesPrepared304(t *testing.T) {
	a := fixtureAdapter(t)
	ctx := request(t)
	ctx.request.origin.Header.Set("If-None-Match", "*")
	response := a.Schema(ctx, selection())
	corehttp.MarkUnavailable(ctx, errs.New(errs.Unavailable, "fixture.store.unavailable", "core.errors.unavailable"))
	render(t, response)
	if ctx.response.recorder.Code != 503 || ctx.response.recorder.Header().Get("ETag") != "" || ctx.response.recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("late outage reused prepared 304: %d %+v", ctx.response.recorder.Code, ctx.response.recorder.Header())
	}
}

func TestGuardCorrelationRejectsPartialMalformedOrUnboundedHints(t *testing.T) {
	for _, headers := range [][3]string{
		{"drawer", "", ""}, {"", "1", "1"}, {"drawer", "0", "1"},
		{"drawer", "1", "9007199254740992"}, {"drawer", "-1", "1"},
		{"drawer", "1", "+2"}, {strings.Repeat("x", 129), "1", "1"},
		{"drawer/one", "1", "1"}, {"-drawer", "1", "1"},
	} {
		ctx := request(t)
		ctx.request.origin.Header.Set(HeaderInstance, headers[0])
		ctx.request.origin.Header.Set(HeaderGeneration, headers[1])
		ctx.request.origin.Header.Set(HeaderRequest, headers[2])
		if _, err := correlation(ctx); errs.KindOf(err) != errs.Invalid {
			t.Fatalf("accepted unsafe correlation hints %#v: %v", headers, err)
		}
	}
}

func TestRawDataUsesExactRegisteredDTOAndNeverRevalidates(t *testing.T) {
	a := fixtureAdapter(t)
	ctx := request(t)
	ctx.request.origin.Header.Set("If-None-Match", "*")
	render(t, a.Data(ctx, selection(), memberData{Rows: []member{}}, ui.Controls{}, nil))
	if ctx.response.recorder.Code != 200 || ctx.response.recorder.Header().Get("Cache-Control") != "no-store" || ctx.response.recorder.Header().Get("ETag") != "" {
		t.Fatalf("raw data used schema caching: %d %+v", ctx.response.recorder.Code, ctx.response.recorder.Header())
	}
	if _, err := a.Prepare(request(t), selection(), map[string]any{"rows": []member{}}, ui.Controls{}, nil); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("ad hoc DTO bypassed typed registration: %v", err)
	}
}

func TestDeniedRecordActionsAreRemovedAndCannotSmuggleAnotherRecord(t *testing.T) {
	cfg, app := fixture(t, ui.Policy{Permission: "access.members.read"}, true)
	a, err := New(app, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Compile(); err != nil {
		t.Fatal(err)
	}
	a.access.enabled = func(context.Context, string) bool { return true }
	a.access.identity = func(context.Context) (uint, error) { return 7, nil }
	a.access.allows = func(_ contractshttp.Context, permission string) bool { return permission == "access.members.read" }
	page, err := a.Registry().Page("access.members.index")
	if err != nil {
		t.Fatal(err)
	}
	action := page.Actions()[0]
	control := action.Control(&ui.ResolvedRoute{Name: "access.members.delete", Parameters: []ui.RouteParameter{{Name: "member", Value: "one"}}}, true, nil)
	controls := ui.Controls{Records: []ui.RecordControls{{Key: "one", Actions: []ui.ActionControl{control}}}}
	data := memberData{Rows: []member{{Key: "one", Name: "Ada"}}}
	body, err := a.Prepare(request(t), selection(), data, controls, nil)
	if err != nil {
		t.Fatal(err)
	}
	var response ui.Response[memberData]
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Controls.Records) != 1 || len(response.Controls.Records[0].Actions) != 0 || response.Controls.Records[0].Actions == nil || strings.Contains(string(body), "access.members.delete") {
		t.Fatalf("forbidden action metadata survived projection: %s", body)
	}
	if len(controls.Records[0].Actions) != 1 {
		t.Fatal("filtering mutated caller's controls")
	}
	control.Target.Parameters[0].Value = "two"
	if _, err := a.Prepare(request(t), selection(), data, controls, nil); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("record one's action was allowed to target record two: %v", err)
	}
	control.Target.Parameters[0].Value = "one"
	a.access.allows = func(ctx contractshttp.Context, permission string) bool {
		if permission == "access.members.delete" {
			corehttp.MarkUnavailable(ctx, errs.New(errs.Unavailable, "fixture.store.unavailable", "core.errors.unavailable"))
			return false
		}
		return true
	}
	if _, err := a.Prepare(request(t), selection(), data, controls, nil); errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("action policy outage became a successful denial snapshot: %v", err)
	}
}

func TestCompilePublishesOnlySuccessfulCompleteRegistry(t *testing.T) {
	a := fixtureAdapter(t)
	before := a.Registry()
	fixtureInto(t, a.app, ui.Policy{Permission: "access.permission_missing"})
	if err := a.Compile(); err == nil {
		t.Fatal("unknown registered permission accepted")
	}
	if a.Registry() != before {
		t.Fatal("failed compile replaced published immutable registry")
	}
	ctx := request(t)
	render(t, a.Schema(ctx, selection()))
	if ctx.response.recorder.Code != 200 {
		t.Fatalf("failed compile broke previous registry: %d", ctx.response.recorder.Code)
	}
}

func TestPublicPolicyIsBoundToExactRegisteredEndpoint(t *testing.T) {
	for _, method := range []string{"POST", "GET"} {
		cfg, app := fixture(t, ui.Policy{PublicPolicy: "access.members.public"})
		calls := 0
		cfg.PublicPolicies = []PublicPolicy{{ID: "access.members.public", Page: "access.members.index", Route: "access.members.index", Method: method, Authorize: func(_ contractshttp.Context, endpoint PublicEndpoint) (bool, error) {
			calls++
			if endpoint.Method != "GET" || endpoint.Route != "access.members.index" || endpoint.Page != "access.members.index" {
				t.Errorf("wrong public endpoint: %+v", endpoint)
			}
			return true, nil
		}}}
		a, err := New(app, cfg)
		if err != nil {
			t.Fatal(err)
		}
		err = a.Compile()
		if method == "POST" {
			if err == nil {
				t.Fatal("public policy accepted a different HTTP method")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		a.access.enabled = func(context.Context, string) bool { return true }
		a.access.allows = func(contractshttp.Context, string) bool {
			t.Fatal("public policy silently became a Gate permission")
			return true
		}
		ctx := request(t)
		render(t, a.Schema(ctx, selection()))
		if ctx.response.recorder.Code != 200 || calls != 1 {
			t.Fatalf("public policy was not evaluated: %d, calls %d", ctx.response.recorder.Code, calls)
		}
		a.access.identity = func(context.Context) (uint, error) { return 0, corehttp.ErrUnauthenticated }
		for _, endpoint := range []struct{ name, method string }{{"access.other", "GET"}, {"access.members.index", "POST"}} {
			wrong := request(t)
			wrong.request.name = endpoint.name
			wrong.request.origin.Method = endpoint.method
			render(t, a.Data(wrong, selection(), memberData{Rows: []member{}}, ui.Controls{}, nil))
			if wrong.response.recorder.Code != 403 {
				t.Fatalf("public read policy escaped endpoint binding to %+v: %d", endpoint, wrong.response.recorder.Code)
			}
		}
	}
}

func TestResponseScopeComesFromTrustedIdentityTenantAndSession(t *testing.T) {
	a := fixtureAdapter(t)
	ctx := request(t)
	ctx.request.origin.Header.Set(HeaderInstance, "drawer-one")
	ctx.request.origin.Header.Set(HeaderGeneration, "3")
	ctx.request.origin.Header.Set(HeaderRequest, "4")
	ctx.request.origin.Header.Set("X-Gorazana-UI-Scope", "attacker-controlled")
	ctx.base = kernelscope.WithTenant(ctx.base, kernelscope.TenantID(10))
	body, err := a.Prepare(ctx, selection(), memberData{Rows: []member{}}, ui.Controls{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var response ui.Response[memberData]
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatal(err)
	}
	if response.Controls.Context.Scope == "attacker-controlled" || response.Controls.Context.Instance != "drawer-one" || response.Controls.Context.Generation != 3 || response.Controls.Context.Request != 4 {
		t.Fatalf("wrong response context: %+v", response.Controls.Context)
	}
	firstScope := response.Controls.Context.Scope
	for _, change := range []string{"identity", "tenant", "session"} {
		next := request(t)
		next.base = kernelscope.WithTenant(next.base, kernelscope.TenantID(10))
		switch change {
		case "identity":
			a.access.identity = func(context.Context) (uint, error) { return 8, nil }
		case "tenant":
			a.access.identity = func(context.Context) (uint, error) { return 7, nil }
			next.base = kernelscope.WithTenant(next.base, kernelscope.TenantID(11))
		case "session":
			next.request.sess = testSession{id: "session-two", token: "csrf-two"}
		}
		body, err := a.Prepare(next, selection(), memberData{Rows: []member{}}, ui.Controls{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(body, &response); err != nil {
			t.Fatal(err)
		}
		if response.Controls.Context.Scope == firstScope {
			t.Fatalf("%s change kept old response scope", change)
		}
	}
	a.access.identity = func(context.Context) (uint, error) {
		return 0, errors.Join(corehttp.ErrUnauthenticated, errs.New(errs.Unavailable, "fixture.store.unavailable", "core.errors.unavailable"))
	}
	if _, err := a.Prepare(request(t), selection(), memberData{Rows: []member{}}, ui.Controls{}, nil); errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("unavailable identity became an anonymous response: %v", err)
	}
}
