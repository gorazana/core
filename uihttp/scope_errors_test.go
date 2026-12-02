package uihttp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	contractshttp "github.com/goravel/framework/contracts/http"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/ui"
)

func TestFailureMapsTypedKindsAndKeepsUnavailablePrecedence(t *testing.T) {
	cause := errors.New("private store connection details")
	unavailable := errs.Wrap(cause, errs.Unavailable, "fixture.store.unavailable")
	forbidden := errs.New(errs.Forbidden, "fixture.denied", "fixture.denied")
	invalid := errs.New(errs.Invalid, "fixture.invalid", "fixture.invalid")
	for _, test := range []struct {
		name   string
		err    error
		marked bool
		status int
	}{
		{"forbidden", forbidden, false, http.StatusForbidden},
		{"invalid request", invalid, false, http.StatusUnprocessableEntity},
		{"not found", ui.ErrNotFound, false, http.StatusNotFound},
		{"unsupported version", ui.ErrUnsupportedVersion, false, http.StatusNotAcceptable},
		{"unrepresentable version", ui.ErrUnrepresentable, false, http.StatusNotAcceptable},
		{"invalid server response", ui.ErrInvalid, false, http.StatusInternalServerError},
		{"unavailable", unavailable, false, http.StatusServiceUnavailable},
		{"joined unavailable", errors.Join(forbidden, unavailable), false, http.StatusServiceUnavailable},
		{"wrapped unavailable", errs.Wrap(unavailable, errs.Forbidden, "fixture.denied"), false, http.StatusServiceUnavailable},
		{"marked request", invalid, true, http.StatusServiceUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := request(t)
			if test.marked {
				corehttp.MarkUnavailable(ctx, cause)
			}
			render(t, failure(ctx, test.err))
			if got := ctx.response.recorder.Code; got != test.status {
				t.Fatalf("response status = %d; want %d", got, test.status)
			}
			if ctx.response.recorder.Header().Get("Cache-Control") != "no-store" || strings.Contains(ctx.response.recorder.Body.String(), cause.Error()) {
				t.Fatalf("failure was cacheable or exposed its private cause: %s", ctx.response.recorder.Body)
			}
			if test.status == http.StatusServiceUnavailable && ctx.response.recorder.Header().Get("Retry-After") == "" {
				t.Fatal("unavailable response omitted Retry-After")
			}
		})
	}
}

func TestInvalidUIRequestsReturn422AndUnknownVersionsReturn406(t *testing.T) {
	for _, test := range []struct {
		name, method, query string
		partialCorrelation  bool
		status              int
	}{
		{"zero version", http.MethodGet, "version=0", false, http.StatusUnprocessableEntity},
		{"malformed version", http.MethodGet, "version=invalid", false, http.StatusUnprocessableEntity},
		{"unbounded variant", http.MethodGet, "variant=" + strings.Repeat("x", 81), false, http.StatusUnprocessableEntity},
		{"wrong method", http.MethodPost, "", false, http.StatusUnprocessableEntity},
		{"partial correlation", http.MethodGet, "", true, http.StatusUnprocessableEntity},
		{"unknown version", http.MethodGet, "version=65535", false, http.StatusNotAcceptable},
	} {
		t.Run(test.name, func(t *testing.T) {
			a, ctx := fixtureAdapter(t), request(t)
			ctx.request.origin.Method, ctx.request.origin.URL.RawQuery = test.method, test.query
			if test.partialCorrelation {
				ctx.request.origin.Header.Set(HeaderInstance, "drawer")
				render(t, a.Data(ctx, selection(), memberData{Rows: []member{}}, ui.Controls{}, nil))
			} else {
				render(t, a.SchemaHandler(ctx))
			}
			if got := ctx.response.recorder.Code; got != test.status {
				t.Fatalf("response status = %d; want %d", got, test.status)
			}
		})
	}
}

func TestRequestAvailabilityRetainsCancellationAndStoreCauses(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		ctx := request(t)
		cause := errors.New("private store failure")
		if cancelled {
			base, cancel := context.WithCancel(ctx.base)
			cancel()
			ctx.base, cause = base, context.Canceled
		} else {
			corehttp.MarkUnavailable(ctx, cause)
		}
		if err := requestAvailable(ctx); errs.KindOf(err) != errs.Unavailable || !errors.Is(err, cause) || strings.Contains(err.Error(), cause.Error()) {
			t.Fatalf("availability lost classification, privacy, or cause: %v", err)
		}
	}
}

func TestUnavailableIdentityOutranksJoinedAuthenticationAndDenial(t *testing.T) {
	a := fixtureAdapter(t)
	cause := errors.New("private identity store failure")
	a.access.identity = func(context.Context) (uint, error) {
		return 0, errors.Join(corehttp.ErrUnauthenticated,
			errs.New(errs.Forbidden, "fixture.denied", "fixture.denied"),
			errs.Wrap(cause, errs.Unavailable, "fixture.identity.unavailable"))
	}
	_, err := a.Prepare(request(t), selection(), memberData{Rows: []member{}}, ui.Controls{}, nil)
	if errs.KindOf(err) != errs.Unavailable || !errors.Is(err, cause) || !errors.Is(err, corehttp.ErrUnauthenticated) {
		t.Fatalf("unavailable identity became anonymous or lost causes: %v", err)
	}
}

func TestPublicPolicyFailureRetainsItsCause(t *testing.T) {
	cause := errors.New("private policy evaluation failure")
	cfg, registry := fixture(t, ui.Policy{PublicPolicy: "access.members.public"})
	cfg.PublicPolicies = []PublicPolicy{{ID: "access.members.public", Page: "access.members.index", Route: "access.members.index", Method: "GET", Authorize: func(contractshttp.Context, PublicEndpoint) (bool, error) {
		return false, cause
	}}}
	a, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Compile(registry); err != nil {
		t.Fatal(err)
	}
	a.access.enabled = func(context.Context, string) bool { return true }
	_, err = a.Prepare(request(t), selection(), memberData{Rows: []member{}}, ui.Controls{}, nil)
	if errs.KindOf(err) != errs.Unavailable || !errors.Is(err, cause) || strings.Contains(err.Error(), cause.Error()) {
		t.Fatalf("policy failure lost classification, privacy, or cause: %v", err)
	}
}

func TestResponseFingerprintIncludesCanonicalScopeAndPrivateSession(t *testing.T) {
	a := fixtureAdapter(t)
	trusted := scope.Scope{Tenant: 10, Unit: "units.unit:private-unit@10", Actor: scope.Actor{ID: 7, Kind: scope.User}, Correlation: "request-one", Locale: "en", TimeZone: "UTC"}
	session := testSession{id: "private-session-one", token: "private-csrf-one"}
	fingerprint := func(t *testing.T, current scope.Scope, session testSession) string {
		t.Helper()
		ctx := request(t)
		ctx.base = scope.With(ctx.base, current)
		ctx.request.sess = session
		body, err := a.Prepare(ctx, selection(), memberData{Rows: []member{}}, ui.Controls{}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{current.Unit, session.id, session.token, `"OnBehalfOf"`} {
			if strings.Contains(string(body), private) {
				t.Fatalf("response exposed private scope/session state %q", private)
			}
		}
		var response ui.Response[memberData]
		if err := json.Unmarshal(body, &response); err != nil {
			t.Fatal(err)
		}
		value := response.Controls.Context.Scope
		if !historyScopeMatches(value, value) {
			t.Fatalf("invalid opaque fingerprint %q", value)
		}
		return value
	}
	before := fingerprint(t, trusted, session)
	for _, change := range []string{"unit", "actor ID", "actor kind", "on behalf of", "session ID", "session token"} {
		t.Run(change, func(t *testing.T) {
			next, nextSession := trusted, session
			switch change {
			case "unit":
				next.Unit = "units.unit:other-private-unit@10"
			case "actor ID":
				next.Actor.ID = 8
			case "actor kind":
				next.Actor.Kind = scope.Service
			case "on behalf of":
				next.Actor.OnBehalfOf = 9
			case "session ID":
				nextSession.id = "private-session-two"
			case "session token":
				nextSession.token = "private-csrf-two"
			}
			if fingerprint(t, next, nextSession) == before {
				t.Fatal("trusted scope transition kept a stale response fingerprint")
			}
		})
	}
	// A request's correlation and regional presentation values do not identify
	// a new authorization boundary or make an accepted history scope stale.
	trusted.Correlation, trusted.Causation, trusted.Locale, trusted.TimeZone = "request-two", "event-two", "fr", "Europe/Paris"
	if fingerprint(t, trusted, session) != before {
		t.Fatal("per-request metadata changed the authorization fingerprint")
	}
}
