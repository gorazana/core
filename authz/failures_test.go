package authz

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	kernelerrs "github.com/gorazana/core/kernel/errs"

	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	"github.com/goravel/framework/contracts/foundation"
	contractslog "github.com/goravel/framework/contracts/log"
	"github.com/jackc/pgx/v5/pgconn"

	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	coredatabase "github.com/gorazana/core/database"
	corehttp "github.com/gorazana/core/http"
)

// capturedGate keeps the callbacks RegisterPermissions defines.
type capturedGate struct {
	contractsaccess.Gate
	defined map[string]func(context.Context, map[string]any) contractsaccess.Response
}

func (g *capturedGate) Define(ability string, callback func(context.Context, map[string]any) contractsaccess.Response) {
	g.defined[ability] = callback
}

// countingLog counts Warningf and Errorf (Errorf carries a stack trace).
type countingLog struct {
	contractslog.Log
	mu       sync.Mutex
	warnings int
	errors   int
}

func (l *countingLog) WithContext(context.Context) contractslog.Log { return l }
func (l *countingLog) Warningf(string, ...any) {
	l.mu.Lock()
	l.warnings++
	l.mu.Unlock()
}
func (l *countingLog) Errorf(string, ...any) {
	l.mu.Lock()
	l.errors++
	l.mu.Unlock()
}

type failingChecker struct {
	calls int
	err   error
}

func (c *failingChecker) Allows(context.Context, uint, string) (bool, error) {
	c.calls++
	return false, c.err
}

// abilities defines 10 abilities and returns them with the audit count.
func defineAbilities(t *testing.T, checker corecontracts.PermissionChecker) (*capturedGate, []string, *countingLog, *int) {
	t.Helper()
	return defineAbilitiesWithApp(t, permissionsFixture(t), checker)
}

func defineAbilitiesWithApp(t *testing.T, app foundation.Application, checker corecontracts.PermissionChecker) (*capturedGate, []string, *countingLog, *int) {
	t.Helper()
	gate := &capturedGate{defined: map[string]func(context.Context, map[string]any) contractsaccess.Response{}}
	var definitions []security.Permission
	var names []string
	for i := 0; i < 10; i++ {
		name := fmt.Sprintf("core.things_%d.view", i)
		definitions = append(definitions, security.Permission{Name: name})
		names = append(names, name)
	}
	logger := &countingLog{}
	audits := 0
	previous, previousLimiter := recordLookupFailure, lookupLimiter
	recordLookupFailure = func(context.Context, uint, string, error) { audits++ }
	lookupLimiter = coredatabase.NewLimiter(coredatabase.FailureLogWindow, coredatabase.FailureLogKeys, nil)
	t.Cleanup(func() { recordLookupFailure, lookupLimiter = previous, previousLimiter })
	if err := RegisterPermissions(app, gate, "core", definitions, func(context.Context) (uint, error) { return 7, nil }, checker, logger); err != nil {
		t.Fatal(err)
	}
	return gate, names, logger, &audits
}

func markedRequest(method string) (*requestContext, *coredatabase.RequestFailures) {
	request := newRequest(method)
	failures := coredatabase.NewRequestFailures()
	request.values[coredatabase.FailuresKey()] = failures
	return request, failures
}

func check(gate *capturedGate, ctx context.Context, names []string) (allowed int) {
	for _, name := range names {
		if gate.defined[name](ctx, nil).Allowed() {
			allowed++
		}
	}
	return allowed
}

func TestGateOutageDeniesOnceWithoutAuditAndMarksTheRequest(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		checker := &failingChecker{err: fmt.Errorf("permissions: %w", &pgconn.PgError{Code: "53300"})}
		gate, names, logger, audits := defineAbilities(t, checker)
		request, failures := markedRequest(method)
		if check(gate, request, names) != 0 {
			t.Fatal("allowed during an outage")
		}
		if checker.calls != 1 || logger.warnings != 1 || logger.errors != 0 || *audits != 0 {
			t.Fatalf("%s: calls=%d warnings=%d errors=%d audits=%d, want 1 1 0 0", method, checker.calls, logger.warnings, logger.errors, *audits)
		}
		if failures.Err() == nil || !corehttp.Unavailable(request) {
			t.Fatalf("%s: request not marked (403 would not become 503)", method)
		}
	}
}

func TestGateCancelledRequestIsSilent(t *testing.T) {
	checker := &failingChecker{err: context.Canceled}
	gate, names, logger, audits := defineAbilities(t, checker)
	request, failures := markedRequest("GET")
	request.err = context.Canceled
	check(gate, request, names)
	if checker.calls != 0 || logger.warnings != 0 || logger.errors != 0 || *audits != 0 || failures.Err() != nil {
		t.Fatalf("calls=%d warnings=%d errors=%d audits=%d marked=%v", checker.calls, logger.warnings, logger.errors, *audits, failures.Err())
	}
	// A lookup that raced the cancellation is silent too.
	lookupError(request, logger, 7, names[0], fmt.Errorf("query: %w", context.Canceled))
	if logger.warnings != 0 || logger.errors != 0 || *audits != 0 || failures.Err() != nil {
		t.Fatal("cancelled lookup logged, audited or marked")
	}
}

func TestGateProviderDeadlineDoesNotMarkTheRequest(t *testing.T) {
	checker := &failingChecker{err: context.DeadlineExceeded}
	gate, names, logger, audits := defineAbilities(t, checker)
	request, failures := coredatabase.WithRequestFailures(context.Background())
	provider, cancel := context.WithTimeout(request, 0)
	defer cancel()
	if check(gate, provider, names) != 0 {
		t.Fatal("allowed")
	}
	lookupError(provider, logger, 7, names[0], context.DeadlineExceeded)
	if failures.Err() != nil || logger.warnings != 0 || logger.errors != 0 || *audits != 0 {
		t.Fatalf("provider deadline marked or logged: marked=%v warnings=%d errors=%d audits=%d", failures.Err(), logger.warnings, logger.errors, *audits)
	}
}

func TestGateUnclassifiedErrorLogsAndAuditsOncePerRequest(t *testing.T) {
	checker := &failingChecker{err: errors.New("column grants.scope does not exist")}
	gate, names, logger, audits := defineAbilities(t, checker)
	request, failures := markedRequest("POST")
	check(gate, request, names)
	if logger.errors != 1 || *audits != 1 || failures.Err() == nil {
		t.Fatalf("errors=%d audits=%d marked=%v, want 1 1 true", logger.errors, *audits, failures.Err() != nil)
	}
	// Outside a request (jobs) each failure is still logged and recorded.
	jobLogger, jobAudits := logger.errors, *audits
	lookupError(context.Background(), logger, 7, names[0], checker.err)
	lookupError(context.Background(), logger, 7, names[0], checker.err)
	if logger.errors != jobLogger+2 || *audits != jobAudits+2 {
		t.Fatal("job lookups not logged per failure")
	}
}

// A cancelled or marked request makes no enablement (Licensing) lookups:
// those would log one warning per ability and wait for a connection each.
func TestGateDoneOrMarkedRequestMakesNoEntitlementLookups(t *testing.T) {
	checker := &failingChecker{}
	app := &countingPermissionApp{Application: permissionsFixture(t)}
	gate, names, logger, _ := defineAbilitiesWithApp(t, app, checker)
	app.lookups = 0

	cancelled, _ := markedRequest("GET")
	cancelled.err = context.Canceled
	marked, failures := markedRequest("GET")
	failures.Mark(kernelerrs.New(kernelerrs.Unavailable, "core.service.unavailable", "core.errors.unavailable"))
	for _, ctx := range []context.Context{cancelled, marked} {
		if check(gate, ctx, names) != 0 {
			t.Fatal("allowed")
		}
	}
	if app.lookups != 0 || checker.calls != 0 || logger.warnings != 0 || logger.errors != 0 {
		t.Fatalf("lookups=%d checks=%d warnings=%d errors=%d, want 0", app.lookups, checker.calls, logger.warnings, logger.errors)
	}
}

// Counting the actual application boundary proves canceled/marked requests do
// not even resolve registry enablement, without replacing a process function.
type countingPermissionApp struct {
	foundation.Application
	lookups int
}

func (app *countingPermissionApp) Make(key any) (any, error) {
	if key == "core.modules" {
		app.lookups++
	}
	return app.Application.Make(key)
}
