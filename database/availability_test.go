package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"
	"sync"
	"syscall"
	"testing"
	"time"

	kernelerrs "github.com/gorazana/core/kernel/errs"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

func TestIsUnavailableClassifiesInfrastructureErrors(t *testing.T) {
	pg := func(code string) error { return fmt.Errorf("query: %w", &pgconn.PgError{Code: code}) }
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"too many connections", pg("53300"), true},
		{"admin shutdown", pg("57P01"), true},
		{"cannot connect now", pg("57P03"), true},
		{"connection failure", pg("08006"), true},
		{"query canceled", pg("57014"), true},
		{"unique violation", pg("23505"), false},
		{"undefined table", pg("42P01"), false},
		{"serialization failure", pg("40001"), false},
		{"connect error", &pgconn.ConnectError{}, true},
		{"refused", &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}, true},
		{"bad conn", fmt.Errorf("x: %w", driver.ErrBadConn), true},
		{"conn done", sql.ErrConnDone, true},
		{"deadline", context.DeadlineExceeded, true},
		{"connection wait", errors.Join(kernelerrs.New(kernelerrs.Unavailable, "core.service.unavailable", "core.errors.unavailable"), ErrConnectionWait), true},
		{"classified", Classify(errors.New("anything")), true},
		{"nil", nil, false},
		{"not found", gorm.ErrRecordNotFound, false},
		{"plain", errors.New("boom"), false},
	} {
		if got := IsUnavailable(tc.err); got != tc.want {
			t.Errorf("%s: IsUnavailable = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestAbortedIsDecidedByTheCallersContext(t *testing.T) {
	live := context.Background()
	if Aborted(live, context.Canceled) {
		t.Fatal("cancellation with a live context counted as aborted")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if !Aborted(cancelled, context.Canceled) || !Aborted(cancelled, fmt.Errorf("query: %w", context.Canceled)) {
		t.Fatal("cancelled context not aborted")
	}
	if !Aborted(cancelled, &pgconn.PgError{Code: "57014"}) {
		t.Fatal("infrastructure error caused by the cancellation not aborted")
	}
	if Aborted(cancelled, errors.New("unique violation")) {
		t.Fatal("unrelated error counted as aborted")
	}
	// A provider's own expired deadline aborts the provider's call ...
	provider, stop := context.WithTimeout(context.Background(), time.Nanosecond)
	defer stop()
	<-provider.Done()
	if !Aborted(provider, context.DeadlineExceeded) {
		t.Fatal("expired provider deadline not aborted")
	}
	// ... but not the request around it.
	if Aborted(live, context.DeadlineExceeded) {
		t.Fatal("provider deadline aborted the live request")
	}
	//lint:ignore SA1012 Verify that a nil context does not classify an error as an aborted request.
	if Aborted(nil, context.Canceled) || Aborted(cancelled, nil) {
		t.Fatal("nil context or error aborted")
	}
}

func TestClassifyKeepsBothSentinels(t *testing.T) {
	cause := &pgconn.PgError{Code: "53300"}
	err := Classify(fmt.Errorf("credential: %w", cause))
	var pgErr *pgconn.PgError
	if kernelerrs.KindOf(err) != kernelerrs.Unavailable || !errors.As(err, &pgErr) || pgErr.Code != "53300" {
		t.Fatalf("Classify lost a sentinel: %v", err)
	}
	if Classify(err) != err {
		t.Fatal("Classify wrapped twice")
	}
	if Classify(nil) != nil || Classify(context.Canceled) != context.Canceled {
		t.Fatal("Classify changed nil or a cancellation")
	}
	if Kind(err) != "pg_53300" || Kind(context.Canceled) != "canceled" || Kind(errors.Join(kernelerrs.New(kernelerrs.Unavailable, "core.service.unavailable", "core.errors.unavailable"), ErrConnectionWait)) != "connection_wait" {
		t.Fatalf("Kind = %q", Kind(err))
	}
}

func TestRequestFailuresFirstErrorWinsAndLogsOnce(t *testing.T) {
	ctx, failures := WithRequestFailures(context.Background())
	//lint:ignore SA1012 Verify the supported nil-context lookup returns no request failures.
	if FailuresFrom(ctx) != failures || FailuresFrom(context.Background()) != nil || FailuresFrom(nil) != nil {
		t.Fatal("FailuresFrom")
	}
	var wg sync.WaitGroup
	logged := make(chan struct{}, 64)
	first := errors.New("first")
	failures.Mark(first)
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			failures.Mark(fmt.Errorf("later %d", i))
			if failures.LogOnce() {
				logged <- struct{}{}
			}
		}(i)
	}
	wg.Wait()
	close(logged)
	if failures.Err() != first {
		t.Fatalf("Err = %v, want the first error", failures.Err())
	}
	if n := len(logged); n != 1 {
		t.Fatalf("LogOnce true %d times, want 1", n)
	}
	if !failures.Once("a") || failures.Once("a") || !failures.Once("b") {
		t.Fatal("Once")
	}
	// Outside a request (nil state) nothing is remembered.
	var none *RequestFailures
	none.Mark(first)
	if none.Err() != nil || !none.LogOnce() || !none.LogOnce() || !none.Once("a") {
		t.Fatal("nil state")
	}
}

func TestLimiterWindowSuppressedCountAndKeyCap(t *testing.T) {
	now := time.Unix(0, 0)
	limiter := NewLimiter(time.Minute, 3, func() time.Time { return now })
	if ok, n := limiter.Allow("a"); !ok || n != 0 {
		t.Fatal("first event refused")
	}
	for i := 0; i < 5; i++ {
		if ok, _ := limiter.Allow("a"); ok {
			t.Fatal("event inside the window allowed")
		}
	}
	now = now.Add(time.Minute)
	if ok, n := limiter.Allow("a"); !ok || n != 5 {
		t.Fatalf("after the window: %v %d, want true 5", ok, n)
	}
	limiter.Allow("b")
	limiter.Allow("c")
	if limiter.Len() != 3 {
		t.Fatalf("keys = %d", limiter.Len())
	}
	if ok, _ := limiter.Allow("d"); !ok || limiter.Len() != 1 {
		t.Fatalf("overflow did not reset: %d keys", limiter.Len())
	}
}

func TestClassifyUsesKernelErrorAndPreservesCause(t *testing.T) {
	cause := errors.New("synthetic private database failure")
	got := Classify(cause)
	if kernelerrs.KindOf(got) != kernelerrs.Unavailable || !errors.Is(got, cause) {
		t.Fatalf("classification/cause lost: %v", got)
	}
	if got.Error() == cause.Error() {
		t.Fatal("classified error exposed its private cause")
	}
	if Classify(got) != got {
		t.Fatal("classifying an unavailable error again changed it")
	}
}

func TestUnavailableClassificationSurvivesJoinedDecisions(t *testing.T) {
	unavailable := kernelerrs.New(kernelerrs.Unavailable, "synthetic.store.unavailable", "")
	joined := errors.Join(kernelerrs.New(kernelerrs.Forbidden, "synthetic.denied", ""), unavailable)
	if !IsUnavailable(joined) {
		t.Fatal("an earlier denial hid a storage failure")
	}
	classified := Classify(joined)
	if kernelerrs.KindOf(classified) != kernelerrs.Unavailable || !errors.Is(classified, joined) {
		t.Fatalf("classification did not preserve the availability priority and cause: %v", classified)
	}
}
