package controllers

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/goravel/framework/contracts/binding"
	contractshttp "github.com/goravel/framework/contracts/http"
	contractslog "github.com/goravel/framework/contracts/log"
	framework "github.com/goravel/framework/foundation"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/workspace"
	"github.com/gorazana/core/workspace/domain"
	"github.com/gorazana/core/workspace/usecases"
)

type helpPageIdentity struct{}

func (helpPageIdentity) UserID(ctx context.Context) (uint, error) {
	return uint(scope.From(ctx).Actor.ID), nil
}

type helpPageActors struct{ contracts.WorkspaceActors }

func (helpPageActors) Find(_ context.Context, id uint) (*contracts.WorkspaceActor, error) {
	return &contracts.WorkspaceActor{ID: id, Name: "Reader"}, nil
}

type helpPagePreferences struct{ contracts.WorkspacePreferences }

func (helpPagePreferences) Pins(context.Context, uint) ([]string, error) { return nil, nil }
func (helpPagePreferences) Settings(context.Context, uint) (domain.WorkspaceSettings, error) {
	return domain.DefaultWorkspaceSettings(), nil
}

type helpPageTranslator struct{ contracts.Translator }

func (helpPageTranslator) Text(_ context.Context, key string, _ map[string]any) string { return key }

type helpPageLog struct{ contractslog.Log }

func (l *helpPageLog) WithContext(context.Context) contractslog.Log { return l }
func (*helpPageLog) Warningf(string, ...any)                        {}
func (*helpPageLog) Errorf(string, ...any)                          {}

func helpPageController(t *testing.T, f helpFixture) *WorkspaceController {
	t.Helper()
	previous := framework.App
	framework.App = f.app
	t.Cleanup(func() { framework.App = previous })
	f.app.Instance(contracts.CurrentIdentityBinding, helpPageIdentity{})
	f.app.Instance(contracts.WorkspaceActorsBinding, helpPageActors{})
	f.app.Instance(contracts.TranslatorBinding, helpPageTranslator{})
	f.app.Instance(binding.Log, &helpPageLog{})
	service := usecases.NewWorkspace(workspace.NewRegistry(), helpPagePreferences{}, nil)
	f.app.Instance(contracts.WorkspaceServiceBinding, service)
	return NewWorkspaceController(f.app, service)
}

type helpPageRequest struct{ contractshttp.ContextRequest }

func (helpPageRequest) Method() string                  { return "GET" }
func (helpPageRequest) Path() string                    { return "/help" }
func (helpPageRequest) HasSession() bool                { return false }
func (helpPageRequest) Cookie(string, ...string) string { return "" }
func (helpPageRequest) Header(name string, _ ...string) string {
	if name == "Accept" {
		return "application/json"
	}
	return ""
}

type helpPageContextBase = contractshttp.Context
type helpPageContext struct {
	helpPageContextBase
	base     context.Context
	response *helpPageResponse
}

func (c helpPageContext) Deadline() (time.Time, bool)             { return c.base.Deadline() }
func (c helpPageContext) Done() <-chan struct{}                   { return c.base.Done() }
func (c helpPageContext) Err() error                              { return c.base.Err() }
func (c helpPageContext) Value(key any) any                       { return c.base.Value(key) }
func (c helpPageContext) Request() contractshttp.ContextRequest   { return helpPageRequest{} }
func (c helpPageContext) Response() contractshttp.ContextResponse { return c.response }

type helpPageResponse struct {
	contractshttp.ContextResponse
	status  int
	headers map[string]string
	body    []byte
}

type helpPageReply struct{}

func (helpPageReply) Render() error { return nil }
func (helpPageReply) Abort() error  { return nil }
func (r *helpPageResponse) Header(key, value string) contractshttp.ContextResponse {
	if r.headers == nil {
		r.headers = map[string]string{}
	}
	r.headers[key] = value
	return r
}
func (r *helpPageResponse) Json(status int, body any) contractshttp.AbortableResponse {
	r.status = status
	r.body, _ = json.Marshal(body)
	return helpPageReply{}
}
func (r *helpPageResponse) Status(status int) contractshttp.ResponseStatus {
	r.status = status
	return helpPageStatus{response: r}
}

type helpPageStatus struct {
	contractshttp.ResponseStatus
	response *helpPageResponse
}

func (r helpPageStatus) String(format string, args ...any) contractshttp.AbortableResponse {
	r.response.body = []byte(fmt.Sprintf(format, args...))
	return helpPageReply{}
}

func helpPageRequestContext(t *testing.T) (helpPageContext, *helpPageResponse) {
	t.Helper()
	base := scope.WithActor(t.Context(), scope.Actor{ID: 31, Kind: scope.User})
	base, _ = database.WithRequestFailures(base)
	response := &helpPageResponse{}
	return helpPageContext{base: base, response: response}, response
}
