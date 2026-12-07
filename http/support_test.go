package http

import (
	"context"
	"net/http/httptest"
	"testing"

	ginengine "github.com/gin-gonic/gin"
	frameworkfoundation "github.com/goravel/framework/foundation"
	goravelgin "github.com/goravel/gin"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/testing/fakes"
)

// countingSupport is a SupportSessions fake whose sessions are read-only.
type countingSupport struct{ current, active int }

func (s *countingSupport) Current(context.Context, string) (contracts.SupportActor, bool) {
	s.current++
	return contracts.SupportActor{}, false
}
func (s *countingSupport) Active(_ context.Context, operator scope.ActorID) (contracts.SupportActor, bool) {
	s.active++
	return contracts.SupportActor{SessionID: "session", TenantID: 1, OperatorID: uint(operator), ReadOnly: true}, true
}
func (s *countingSupport) Banner(context.Context, uint) (*contracts.SupportBanner, error) {
	return nil, nil
}

func TestSupportReadOnlyLooksUpOnlySupportActors(t *testing.T) {
	app := fakes.App(t)
	sessions := &countingSupport{}
	app.Instance(contracts.SupportSessionsBinding, sessions)
	previous := frameworkfoundation.App
	frameworkfoundation.App = app
	t.Cleanup(func() { frameworkfoundation.App = previous })
	for _, tc := range []struct {
		actor  scope.Actor
		status int
		active int
	}{
		{scope.Actor{Kind: scope.Support, ID: 7}, 403, 1},
		{scope.Actor{Kind: scope.User, ID: 7}, 200, 0},
	} {
		sessions.active = 0
		recorder := httptest.NewRecorder()
		engine, _ := ginengine.CreateTestContext(recorder)
		engine.Request = httptest.NewRequest("POST", "/records", nil)
		engine.Request.Header.Set("Accept", "application/json")
		ctx := goravelgin.NewContext(engine)
		ctx.WithContext(scope.With(ctx.Context(), scope.Scope{Tenant: 1, Actor: tc.actor}))
		SupportReadOnly().Handle(ctx)
		if recorder.Code != tc.status || sessions.active != tc.active || sessions.current != 0 {
			t.Fatalf("%+v: status %d, Active %d, Current %d; want %d, %d, 0", tc.actor, recorder.Code, sessions.active, sessions.current, tc.status, tc.active)
		}
	}
}
