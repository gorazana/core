package http

import (
	"context"
	"errors"
	contractshttp "github.com/goravel/framework/contracts/http"
	mockshttp "github.com/goravel/framework/mocks/http"
	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/errs"
	"github.com/stretchr/testify/mock"
	nethttp "net/http"
	"net/http/httptest"
	"testing"
)

type bearerService struct {
	calls int
	err   error
}

func (s *bearerService) Authenticate(context.Context, string, string) (corecontracts.APIActor, error) {
	s.calls++
	return corecontracts.APIActor{ID: 7, Prefix: "testprefix"}, s.err
}
func (*bearerService) Current(context.Context, string) (corecontracts.APIActor, error) {
	return corecontracts.APIActor{ID: 7}, nil
}
func (*bearerService) Allows(context.Context, string, uint, string) (bool, error) { return true, nil }

type countingCSRF struct{ calls int }

func (s *countingCSRF) Signature() string            { return "csrf" }
func (s *countingCSRF) Handle(contractshttp.Context) { s.calls++ }

func TestBearerCSRFNeverSkipsCookieRequestsOrPages(t *testing.T) {
	for _, tc := range []struct {
		path             string
		cookie, fail     bool
		csrf, auth, next int
	}{
		{"/api/me", false, false, 0, 1, 1}, {"/api/me", true, false, 1, 0, 0},
		{"/account", false, false, 1, 0, 0}, {"/api/me", false, true, 0, 1, 0},
	} {
		t.Run(tc.path+map[bool]string{true: "cookie", false: "no-cookie"}[tc.cookie]+map[bool]string{true: "invalid", false: "valid"}[tc.fail], func(t *testing.T) {
			ctx := mockshttp.NewContext(t)
			ctx.EXPECT().Value(mock.Anything).Return(nil).Maybe()
			req := mockshttp.NewContextRequest(t)
			origin := httptest.NewRequest("POST", "http://example.test"+tc.path, nil)
			origin.Header.Set("Authorization", "Bearer testprefix_secret")
			if tc.cookie {
				origin.AddCookie(&nethttp.Cookie{Name: "session", Value: "x"})
			}
			ctx.EXPECT().Request().Return(req).Maybe()
			req.EXPECT().Origin().Return(origin).Maybe()
			req.EXPECT().OriginPath().Return(tc.path).Maybe()
			if tc.next > 0 {
				req.EXPECT().Next().Times(tc.next)
			}
			csrf := &countingCSRF{}
			svc := &bearerService{}
			if tc.fail {
				svc.err = errors.New("invalid")
				response := mockshttp.NewContextResponse(t)
				abort := mockshttp.NewAbortableResponse(t)
				ctx.EXPECT().Response().Return(response).Maybe()
				response.EXPECT().Header("Cache-Control", "no-store").Return(response)
				response.EXPECT().Json(401, corecontracts.APIErrorResponse{Message: "Unauthorized"}).Return(abort)
				abort.EXPECT().Abort().Return(nil)
			} else if tc.auth > 0 {
				ctx.EXPECT().WithValue(mock.Anything, mock.Anything).Once()
			}
			m := &bearerCSRF{inner: csrf, cookie: func() (string, error) { return "session", nil }, credentials: func() (corecontracts.APICredentials, error) { return svc, nil }, rule: func(string, string) (bool, string, bool, bool, error) {
				return false, "access.accounts.view", false, true, nil
			}}
			m.Handle(ctx)
			if tc.next == 0 {
				req.AssertNotCalled(t, "Next")
			}
			if csrf.calls != tc.csrf || svc.calls != tc.auth {
				t.Fatalf("csrf=%d auth=%d", csrf.calls, svc.calls)
			}
		})
	}
}

func TestSignedCookieRequestStillUsesCSRF(t *testing.T) {
	for _, cookie := range []bool{false, true} {
		ctx := mockshttp.NewContext(t)
		ctx.EXPECT().Value(mock.Anything).Return(nil).Maybe()
		req := mockshttp.NewContextRequest(t)
		request := httptest.NewRequest("POST", "http://example.test/api/hooks/key", nil)
		if cookie {
			request.AddCookie(&nethttp.Cookie{Name: "session", Value: "present"})
		}
		ctx.EXPECT().Request().Return(req).Maybe()
		req.EXPECT().Origin().Return(request).Maybe()
		req.EXPECT().Method().Return("POST").Maybe()
		csrf := &countingCSRF{}
		if !cookie {
			req.EXPECT().Next().Once()
		}
		handler := &unlessSignedEndpoint{prefixes: []string{"/api/hooks"}, inner: csrf, cookie: func() string { return "session" }}
		handler.Handle(ctx)
		if cookie && csrf.calls != 1 {
			t.Fatal("signed request with a session cookie skipped CSRF")
		}
		if cookie {
			req.AssertNotCalled(t, "Next")
		}
	}
}

// Board F-7 preserves signature verification for existing non-API protocols.
func TestLegacySignedEndpointsIgnoreStaleSessionCookie(t *testing.T) {
	for _, prefix := range []string{"/site-forms", "/data/hooks", "/notifications/receipts"} {
		t.Run(prefix, func(t *testing.T) {
			ctx := mockshttp.NewContext(t)
			req := mockshttp.NewContextRequest(t)
			request := httptest.NewRequest("POST", "http://example.test"+prefix+"/key", nil)
			request.AddCookie(&nethttp.Cookie{Name: "session", Value: "stale"})
			ctx.EXPECT().Request().Return(req).Maybe()
			req.EXPECT().Origin().Return(request).Maybe()
			req.EXPECT().Method().Return("POST").Maybe()
			req.EXPECT().Next().Once()
			csrf := &countingCSRF{}
			handler := &unlessSignedEndpoint{prefixes: []string{prefix}, inner: csrf, cookie: func() string { return "session" }}
			handler.Handle(ctx)
			if csrf.calls != 0 {
				t.Fatal("legacy signed protocol acquired a CSRF requirement")
			}
		})
	}
}

type testAuthorizationRule struct {
	Public     bool
	Permission string
	AnyActor   bool
}

type admissionService struct {
	bearerService
	allowed bool
	err     error
	asked   []string
}

func (s *admissionService) Allows(_ context.Context, _ string, _ uint, ability string) (bool, error) {
	s.asked = append(s.asked, ability)
	return s.allowed, s.err
}

// A credential reaches only declared, non-public operations whose ability its
// scope allows (or AnyActor ones); identity-only routes stay session-only.
func TestBearerAdmissionRequiresAnAbilityProtectedOperation(t *testing.T) {
	for _, tc := range []struct {
		name      string
		operation testAuthorizationRule
		found     bool
		allowed   bool
		err       error
		status    int
	}{
		{"undeclared", testAuthorizationRule{}, false, true, nil, 403},
		{"registry unavailable", testAuthorizationRule{}, false, true, nil, 503},
		{"public", testAuthorizationRule{Public: true}, true, true, nil, 403},
		{"identity-only", testAuthorizationRule{}, true, true, nil, 403},
		{"ability denied", testAuthorizationRule{Permission: "access.accounts.view"}, true, false, nil, 403},
		{"ability unavailable", testAuthorizationRule{Permission: "access.accounts.view"}, true, false, corecontracts.ErrAPIUnavailable, 503},
		{"ability revoked", testAuthorizationRule{Permission: "access.accounts.view"}, true, false, errors.New("revoked"), 401},
		{"ability allowed", testAuthorizationRule{Permission: "access.accounts.view"}, true, true, nil, 0},
		{"any principal", testAuthorizationRule{AnyActor: true}, true, false, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := mockshttp.NewContext(t)
			ctx.EXPECT().Value(mock.Anything).Return(nil).Maybe()
			ctx.EXPECT().WithValue(mock.Anything, mock.Anything).Once()
			req := mockshttp.NewContextRequest(t)
			origin := httptest.NewRequest("GET", "http://example.test/api/me", nil)
			origin.Header.Set("Authorization", "Bearer testprefix_secret")
			ctx.EXPECT().Request().Return(req).Maybe()
			req.EXPECT().Origin().Return(origin).Maybe()
			req.EXPECT().OriginPath().Return("/api/me").Once()
			if tc.status == 0 {
				req.EXPECT().Next().Once()
			} else {
				response := mockshttp.NewContextResponse(t)
				abort := mockshttp.NewAbortableResponse(t)
				ctx.EXPECT().Response().Return(response).Maybe()
				response.EXPECT().Header("Cache-Control", "no-store").Return(response)
				if tc.status == 503 {
					// An unavailable store answers 503 with Retry-After (PERF-F2).
					response.EXPECT().Header("Retry-After", "5").Return(response).Once()
				}
				response.EXPECT().Json(tc.status, corecontracts.APIErrorResponse{Message: nethttp.StatusText(tc.status)}).Return(abort)
				abort.EXPECT().Abort().Return(nil)
			}
			svc := &admissionService{allowed: tc.allowed, err: tc.err}
			csrf := &countingCSRF{}
			m := &bearerCSRF{inner: csrf, cookie: func() (string, error) { return "session", nil }, credentials: func() (corecontracts.APICredentials, error) { return svc, nil }, rule: func(method, pattern string) (bool, string, bool, bool, error) {
				if method != "GET" || pattern != "/api/me" {
					t.Errorf("looked up %s %s", method, pattern)
				}
				if tc.name == "registry unavailable" {
					return false, "", false, false, errs.New(errs.Unavailable, "core.modules.unavailable", "")
				}
				return tc.operation.Public, tc.operation.Permission, tc.operation.AnyActor, tc.found, nil
			}}
			m.Handle(ctx)
			if csrf.calls != 0 {
				t.Fatal("bearer request fell back to session CSRF")
			}
			if tc.operation.Permission != "" && (len(svc.asked) != 1 || svc.asked[0] != tc.operation.Permission) {
				t.Fatalf("ability not rechecked: %v", svc.asked)
			}
			if tc.operation.Permission == "" && len(svc.asked) != 0 {
				t.Fatalf("unexpected ability check: %v", svc.asked)
			}
			if tc.status != 0 {
				req.AssertNotCalled(t, "Next")
			}
		})
	}
}
