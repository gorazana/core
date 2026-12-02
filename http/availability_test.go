package http

import (
	"context"
	"errors"
	"fmt"
	"testing"

	kernelerrs "github.com/gorazana/core/kernel/errs"

	contractshttp "github.com/goravel/framework/contracts/http"
	mockshttp "github.com/goravel/framework/mocks/http"
	mockssession "github.com/goravel/framework/mocks/session"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/mock"

	corecontracts "github.com/gorazana/core/contracts"
	coredatabase "github.com/gorazana/core/database"
	coresession "github.com/gorazana/core/session"
)

// captureWarnings replaces the warning writer for one test.
func captureWarnings(t *testing.T) *[]string {
	t.Helper()
	lines := &[]string{}
	previous := warnFailure
	warnFailure = func(_ context.Context, format string, args ...any) {
		*lines = append(*lines, fmt.Sprintf(format, args...))
	}
	t.Cleanup(func() { warnFailure = previous })
	return lines
}

func TestFailureModeMatrix(t *testing.T) {
	for _, status := range []int{401, 403, 404, 500} {
		if failureModeFor(status, false, true) != failureUnavailable {
			t.Errorf("%d on a marked request is not 503", status)
		}
		if failureModeFor(status, true, false) != failureAborted || failureModeFor(status, true, true) != failureAborted {
			t.Errorf("%d on an aborted request is not a bare 503", status)
		}
		if failureModeFor(status, false, false) != failureAsIs {
			t.Errorf("%d on a healthy request changed", status)
		}
	}
	for _, status := range []int{400, 409, 419, 422, 429, 503} {
		if failureModeFor(status, true, true) != failureAsIs {
			t.Errorf("%d changed", status)
		}
	}
}

func TestReportFailureMarksLogsOnceAndIgnoresCancellation(t *testing.T) {
	lines := captureWarnings(t)
	request, failures := coredatabase.WithRequestFailures(context.Background())
	outage := fmt.Errorf("credential: %w", &pgconn.PgError{Code: "53300"})
	for i := 0; i < 10; i++ {
		if !ReportFailure(request, "Identity", outage) {
			t.Fatal("outage not handled")
		}
	}
	if !errors.Is(failures.Err(), outage) || !Unavailable(request) {
		t.Fatal("request not marked")
	}
	if len(*lines) != 1 {
		t.Fatalf("%d warnings for one request, want 1", len(*lines))
	}
	if ReportFailure(request, "Request", errors.New("bug")) {
		t.Fatal("unclassified error handled as infrastructure")
	}

	cancelledRequest, cancelledFailures := coredatabase.WithRequestFailures(context.Background())
	cancelled, cancel := context.WithCancel(cancelledRequest)
	cancel()
	if !ReportFailure(cancelled, "Identity", context.Canceled) {
		t.Fatal("cancellation not handled")
	}
	if cancelledFailures.Err() != nil || len(*lines) != 1 {
		t.Fatal("cancellation marked or logged")
	}
}

type fakeIdentity struct {
	calls int
	err   error
}

func (f *fakeIdentity) UserID(context.Context) (uint, error) {
	f.calls++
	if f.err != nil {
		return 0, f.err
	}
	return 7, nil
}

func useIdentity(t *testing.T, identity corecontracts.CurrentIdentity) {
	t.Helper()
	previous := resolveIdentity
	resolveIdentity = func() (corecontracts.CurrentIdentity, bool) { return identity, true }
	t.Cleanup(func() { resolveIdentity = previous })
}

var errSignedOut = errors.New("user not found")

func TestIdentityFailureIsUnavailableNotSignedOut(t *testing.T) {
	captureWarnings(t)
	fake := &fakeIdentity{err: coredatabase.Classify(&pgconn.PgError{Code: "57P03"})}
	useIdentity(t, fake)
	request, failures := coredatabase.WithRequestFailures(context.Background())
	_, err := UserID(request)
	if !errors.Is(err, ErrUnauthenticated) || kernelerrs.KindOf(err) != kernelerrs.Unavailable {
		t.Fatalf("err = %v, want unauthenticated and unavailable", err)
	}
	if failures.Err() == nil {
		t.Fatal("request not marked")
	}
	// A marked request is not resolved again.
	if _, err := UserID(request); kernelerrs.KindOf(err) != kernelerrs.Unavailable || fake.calls != 1 {
		t.Fatalf("second check: %v after %d calls", err, fake.calls)
	}

	// An ordinary sign-out stays a sign-out.
	signedOut := &fakeIdentity{err: errSignedOut}
	useIdentity(t, signedOut)
	healthy, healthyFailures := coredatabase.WithRequestFailures(context.Background())
	if _, err := UserID(healthy); !errors.Is(err, ErrUnauthenticated) || kernelerrs.KindOf(err) == kernelerrs.Unavailable || healthyFailures.Err() != nil {
		t.Fatalf("sign-out: %v", err)
	}
}

// failingRequest is a mocked JSON request whose failures state is marked
// when marked is true. Any call the 503 path must not make (Redirect,
// FlashForm's session writes, Errorf) is unexpected and fails the test.
func failingRequest(t *testing.T, marked bool) (*mockshttp.Context, *mockshttp.ContextResponse, *coredatabase.RequestFailures) {
	t.Helper()
	failures := coredatabase.NewRequestFailures()
	if marked {
		failures.Mark(kernelerrs.New(kernelerrs.Unavailable, "core.service.unavailable", "core.errors.unavailable"))
	}
	ctx := mockshttp.NewContext(t)
	ctx.EXPECT().Value(mock.Anything).RunAndReturn(func(key any) any {
		if key == coredatabase.FailuresKey() {
			return failures
		}
		return nil
	}).Maybe()
	ctx.EXPECT().Err().Return(nil).Maybe()
	request := mockshttp.NewContextRequest(t)
	ctx.EXPECT().Request().Return(request).Maybe()
	request.EXPECT().Method().Return("GET").Maybe()
	request.EXPECT().Path().Return("/api/me").Maybe()
	request.EXPECT().Header(mock.Anything).Return("").Maybe()
	request.EXPECT().Header(mock.Anything, mock.Anything).Return("").Maybe()
	response := mockshttp.NewContextResponse(t)
	ctx.EXPECT().Response().Return(response).Maybe()
	return ctx, response, failures
}

func expectUnavailable(t *testing.T, response *mockshttp.ContextResponse) {
	t.Helper()
	abortable := mockshttp.NewAbortableResponse(t)
	response.EXPECT().Header("Retry-After", "5").Return(response).Once()
	response.EXPECT().Header("Cache-Control", "no-store").Return(response).Once()
	response.EXPECT().Json(503, corecontracts.APIErrorResponse{Message: "core.error_body_503"}).Return(abortable).Once()
}

func TestMarkedRequestAnswers503InsteadOfSignOutOrDenial(t *testing.T) {
	for name, respond := range map[string]func(contractshttp.Context) contractshttp.Response{
		"unauthorized with redirect and flash": func(ctx contractshttp.Context) contractshttp.Response {
			return UnauthorizedResponse(ctx, ResponseOptions{Redirect: "/login", Namespace: "auth"})
		},
		"forbidden": func(ctx contractshttp.Context) contractshttp.Response { return ForbiddenResponse(ctx) },
		"not found": func(ctx contractshttp.Context) contractshttp.Response { return NotFoundResponse(ctx) },
		"workspace failure": func(ctx contractshttp.Context) contractshttp.Response {
			return WorkspaceFailure(ctx, errors.Join(ErrUnauthenticated, kernelerrs.New(kernelerrs.Unavailable, "core.service.unavailable", "core.errors.unavailable")))
		},
	} {
		t.Run(name, func(t *testing.T) {
			captureWarnings(t)
			ctx, response, _ := failingRequest(t, true)
			expectUnavailable(t, response)
			if respond(ctx) == nil {
				t.Fatal("no response")
			}
		})
	}
}

func TestErrorResponseForAnOutageIs503WithoutErrorf(t *testing.T) {
	lines := captureWarnings(t)
	ctx, response, failures := failingRequest(t, false)
	expectUnavailable(t, response)
	// Log(ctx).Errorf would need the framework logger (not bound here): the
	// test fails if it is called.
	ErrorResponse(ctx, fmt.Errorf("list: %w", &pgconn.PgError{Code: "53300"}), ResponseOptions{Redirect: "/", Namespace: "auth"})
	if failures.Err() == nil || len(*lines) != 1 {
		t.Fatalf("marked=%v warnings=%d", failures.Err() != nil, len(*lines))
	}
}

func TestWorkspaceFailureOfUnavailableIs503(t *testing.T) {
	captureWarnings(t)
	ctx, response, _ := failingRequest(t, false)
	expectUnavailable(t, response)
	WorkspaceFailure(ctx, kernelerrs.New(kernelerrs.Unavailable, "core.service.unavailable", "core.errors.unavailable"))
}

// A read marked unavailable after its shell was built (a later Gate lookup
// failed) answers 503, not a 200 with abilities shown as "not allowed".
func TestMarkedReadAnswers503InsteadOfSuccess(t *testing.T) {
	captureWarnings(t)
	ctx, response, _ := failingRequest(t, true)
	expectUnavailable(t, response)
	if SuccessResponse(ctx, map[string]any{"can_create": false}) == nil {
		t.Fatal("no response")
	}
	page, pageResponse, _ := failingRequest(t, true)
	expectUnavailable(t, pageResponse)
	if Page(page, "tenancy/Landlord", map[string]any{"can_create": false}, nil) == nil {
		t.Fatal("no page response")
	}
}

func TestUnavailableReadOnlyForSuccessfulReads(t *testing.T) {
	marked, _, _ := failingRequest(t, true)
	if !unavailableRead(marked, 0) || !unavailableRead(marked, 200) || unavailableRead(marked, 422) {
		t.Fatal("status filter")
	}
	healthy, _, _ := failingRequest(t, false)
	if unavailableRead(healthy, 200) {
		t.Fatal("an unmarked read became unavailable")
	}
}

// An unreadable session store (the database driver's UnavailableKey) answers
// 503 with Retry-After before CSRF or identity could sign the user out; an
// ordinary session continues.
func TestSessionUnavailableAnswers503AndStops(t *testing.T) {
	lines := captureWarnings(t)
	ctx, response, failures := failingRequest(t, false)
	request := ctx.Request().(*mockshttp.ContextRequest)
	session := mockssession.NewSession(t)
	request.EXPECT().HasSession().Return(true).Once()
	request.EXPECT().Session().Return(session).Once()
	session.EXPECT().Get(coresession.UnavailableKey).Return("read database session: timeout").Once()
	response.EXPECT().Header("Retry-After", "5").Return(response).Once()
	response.EXPECT().Header("Cache-Control", "no-store").Return(response).Once()
	request.EXPECT().AbortWithStatusJson(503, corecontracts.APIErrorResponse{Message: "core.error_body_503"}).Once()
	SessionUnavailable().Handle(ctx)
	if failures.Err() == nil || len(*lines) != 1 {
		t.Fatalf("marked=%v warnings=%d", failures.Err() != nil, len(*lines))
	}

	healthy, _, _ := failingRequest(t, false)
	healthyRequest := healthy.Request().(*mockshttp.ContextRequest)
	healthySession := mockssession.NewSession(t)
	healthyRequest.EXPECT().HasSession().Return(true).Once()
	healthyRequest.EXPECT().Session().Return(healthySession).Once()
	healthySession.EXPECT().Get(coresession.UnavailableKey).Return(nil).Once()
	healthyRequest.EXPECT().Next().Once()
	SessionUnavailable().Handle(healthy)
}
