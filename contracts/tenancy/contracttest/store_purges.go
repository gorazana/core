// Package contracttest checks the behavior shared by scoped-store purge providers.
package contracttest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// Scenario configures a fresh provider fixture, not the result of an operation.
// StoreFailure belongs to a configured store named "broken" that opens but
// fails when its rows are read. Uninspected names identify unopened stores.
type Scenario struct {
	BlockedTenant scope.TenantID
	EmptyShared   bool
	Uninspected   []string
	StoreFailure  error
}

// State observes actual storage effects. Rows are indexed by connection, table,
// then tenant; an empty tenant map still means the table exists. Writes counts
// physical mutation calls, so restoring the same rows does not hide a dry-run write.
type State struct {
	Rows   map[string]map[string]map[scope.TenantID]int64
	Writes int
}

// Fixture is an adapter around the provider under test. It contains tenants 1
// and 2 in "shared" (2 is archived), and tenant 3 in "tdb_three". Request names
// two module tables, parents before children, with positive rows for every
// tenant unless EmptyShared is set. Snapshot returns independent copies.
// Lock observes the lock currently held for a tenant; ClearBlock removes the
// placement block configured by Scenario without otherwise changing storage.
type Fixture struct {
	Service    tenancy.StorePurges
	Request    tenancy.StorePurge
	Snapshot   func() State
	Lock       func(scope.TenantID) (held, exclusive bool)
	ClearBlock func()
}

// StorePurges runs the same behavioral suite against a fake or a real provider.
// The factory must make independent storage and lock state for every scenario.
func StorePurges(t *testing.T, factory func(*testing.T, Scenario) Fixture) {
	t.Helper()
	t.Run("inspect preserves storage and scopes callbacks", func(t *testing.T) {
		f := newFixture(t, factory, Scenario{})
		before := f.Snapshot()
		visited := map[scope.TenantID]int{}
		report, err := f.Service.Inspect(t.Context(), f.Request, func(ctx context.Context, tenant scope.TenantID) error {
			checkCallback(t, f, ctx, tenant, false)
			visited[tenant]++
			return nil
		})
		if err != nil || report.Complete {
			t.Fatalf("inspection = %+v, %v", report, err)
		}
		checkVisits(t, visited, 1, 2, 3)
		if !reflect.DeepEqual(f.Snapshot(), before) {
			t.Fatal("inspection changed storage or called a physical mutation")
		}
		for _, tenant := range []scope.TenantID{1, 2, 3} {
			entry := tenantResult(t, report, tenant)
			if !maps.Equal(entry.Rows, tenantRows(before, f.Request, tenant)) || entry.Failed != nil || entry.Blocked != "" {
				t.Fatalf("inspection did not report the tenant's actual rows: %+v", entry)
			}
		}
		checkReleased(t, f)
	})
	t.Run("purge scopes cleanup before rows and can repeat", func(t *testing.T) {
		f := newFixture(t, factory, Scenario{})
		before := f.Snapshot()
		visited := map[scope.TenantID]int{}
		report, err := f.Service.Purge(t.Context(), f.Request, func(ctx context.Context, tenant scope.TenantID) error {
			checkCallback(t, f, ctx, tenant, true)
			if !maps.Equal(tenantRows(f.Snapshot(), f.Request, tenant), tenantRows(before, f.Request, tenant)) {
				t.Fatalf("tenant %d rows changed before its callback", tenant)
			}
			visited[tenant]++
			return nil
		})
		if err != nil || !report.Complete {
			t.Fatalf("purge = %+v, %v", report, err)
		}
		checkVisits(t, visited, 1, 2, 3)
		checkRemoved(t, f)
		checkReleased(t, f)
		again, err := f.Service.Purge(t.Context(), f.Request, nil)
		if err != nil || !again.Complete {
			t.Fatalf("repeated purge = %+v, %v", again, err)
		}
		checkRemoved(t, f)
		checkReleased(t, f)
	})
	for _, apply := range []bool{false, true} {
		for _, classified := range []bool{false, true} {
			t.Run(fmt.Sprintf("callback failure apply=%v classified=%v", apply, classified), func(t *testing.T) {
				f := newFixture(t, factory, Scenario{})
				before := f.Snapshot()
				cause := &privateCause{detail: "private callback storage details"}
				var failure error = fmt.Errorf("private callback wrapper: %w", cause)
				if classified {
					failure = errs.Wrap(cause, errs.Unavailable, "sample.cleanup.unavailable")
				}
				run := f.Service.Inspect
				if apply {
					run = f.Service.Purge
				}
				visited := map[scope.TenantID]int{}
				report, err := run(t.Context(), f.Request, func(ctx context.Context, tenant scope.TenantID) error {
					checkCallback(t, f, ctx, tenant, apply)
					visited[tenant]++
					if tenant == 1 {
						return failure
					}
					return nil
				})
				if err != nil || report.Complete {
					t.Fatalf("callback failure was lost: %+v, %v", report, err)
				}
				checkVisits(t, visited, 1, 2, 3)
				entry := tenantResult(t, report, 1)
				checkFailure(t, entry.Failed, failure, cause, "tenancy.purge.tenant_failed")
				if entry.Blocked != "" || !maps.Equal(tenantRows(f.Snapshot(), f.Request, 1), tenantRows(before, f.Request, 1)) {
					t.Fatal("a failed tenant became blocked or lost rows/tables")
				}
				checkReleased(t, f)
				if !apply {
					if !reflect.DeepEqual(f.Snapshot(), before) {
						t.Fatal("failed inspection changed storage")
					}
					return
				}
				for _, tenant := range []scope.TenantID{2, 3} {
					if rowCount(tenantRows(f.Snapshot(), f.Request, tenant)) != 0 {
						t.Fatalf("tenant %d did not continue after another failure", tenant)
					}
				}
				retry, err := f.Service.Purge(t.Context(), f.Request, nil)
				if err != nil || !retry.Complete {
					t.Fatalf("failed cleanup was not retryable: %+v, %v", retry, err)
				}
				checkRemoved(t, f)
				checkReleased(t, f)
			})
		}
	}
	for _, blocked := range []bool{false, true} {
		t.Run(fmt.Sprintf("empty shared store protection blocked=%v", blocked), func(t *testing.T) {
			scenario := Scenario{EmptyShared: true}
			if blocked {
				scenario.BlockedTenant = 1
			}
			f := newFixture(t, factory, scenario)
			before := f.Snapshot()
			failure := errors.New("private cleanup failure")
			visited := map[scope.TenantID]int{}
			report, err := f.Service.Purge(t.Context(), f.Request, func(ctx context.Context, tenant scope.TenantID) error {
				checkCallback(t, f, ctx, tenant, true)
				visited[tenant]++
				if tenant == 1 {
					return failure
				}
				return nil
			})
			if err != nil || report.Complete {
				t.Fatalf("protected store completed: %+v, %v", report, err)
			}
			entry := tenantResult(t, report, 1)
			if blocked {
				if entry.Blocked == "" || entry.Failed != nil {
					t.Fatalf("unattempted placement block became a runtime failure: %+v", entry)
				}
				checkVisits(t, visited, 2, 3)
			} else {
				if entry.Blocked != "" || !errors.Is(entry.Failed, failure) {
					t.Fatalf("runtime failure became a placement block: %+v", entry)
				}
				checkVisits(t, visited, 1, 2, 3)
			}
			if !reflect.DeepEqual(f.Snapshot().Rows["shared"], before.Rows["shared"]) {
				t.Fatal("an empty protected shared store was dropped")
			}
			checkReleased(t, f)
			f.ClearBlock()
			retry, err := f.Service.Purge(t.Context(), f.Request, nil)
			if err != nil || !retry.Complete {
				t.Fatalf("protected store could not finish later: %+v, %v", retry, err)
			}
			checkRemoved(t, f)
			checkReleased(t, f)
		})
	}
	t.Run("uninspected stores need their individual names", func(t *testing.T) {
		names := []string{"unreachable", "another_unreachable"}
		f := newFixture(t, factory, Scenario{Uninspected: names})
		for _, acknowledged := range [][]string{nil, {}, {"elsewhere"}, {names[0]}, {names[0], names[1], "elsewhere"}} {
			request := f.Request
			request.AcceptUninspected = acknowledged
			report, err := f.Service.Purge(t.Context(), request, nil)
			wantComplete := slices.Contains(acknowledged, names[0]) && slices.Contains(acknowledged, names[1])
			if err != nil || report.Complete != wantComplete || len(report.Uninspected) != len(names) || !slices.Contains(report.Uninspected, names[0]) || !slices.Contains(report.Uninspected, names[1]) {
				t.Fatalf("acknowledgements %v: report=%+v, err=%v", acknowledged, report, err)
			}
			checkRemoved(t, f)
			for _, entry := range report.Tenants {
				if entry.Blocked != "" || entry.Failed != nil {
					t.Fatalf("tenant failure masked the acknowledgement control: %+v", entry)
				}
			}
			for _, store := range report.Stores {
				if store.Failed != nil || len(store.Rows) != 0 {
					t.Fatalf("store failure masked the acknowledgement control: %+v", store)
				}
			}
		}
	})
	for _, classified := range []bool{false, true} {
		t.Run(fmt.Sprintf("opened store failure cannot be acknowledged classified=%v", classified), func(t *testing.T) {
			cause := &privateCause{detail: "private opened-store details"}
			var failure error = fmt.Errorf("private store wrapper: %w", cause)
			if classified {
				failure = errs.Wrap(cause, errs.Unavailable, "sample.store.unavailable")
			}
			f := newFixture(t, factory, Scenario{StoreFailure: failure})
			request := f.Request
			request.AcceptUninspected = []string{"broken"}
			report, err := f.Service.Purge(t.Context(), request, nil)
			if err != nil || report.Complete || slices.Contains(report.Uninspected, "broken") {
				t.Fatalf("opened failure was acknowledged: %+v, %v", report, err)
			}
			for _, store := range report.Stores {
				if store.Connection == "broken" {
					checkFailure(t, store.Failed, failure, cause, "tenancy.purge.store_failed")
					return
				}
			}
			t.Fatal("opened store failure was omitted")
		})
	}
	t.Run("cancelled purge keeps storage and does not call cleanup", func(t *testing.T) {
		f := newFixture(t, factory, Scenario{})
		before := f.Snapshot()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		calls := 0
		_, err := f.Service.Purge(ctx, f.Request, func(context.Context, scope.TenantID) error { calls++; return nil })
		if !errors.Is(err, context.Canceled) || calls != 0 || !reflect.DeepEqual(f.Snapshot(), before) {
			t.Fatalf("cancelled purge changed storage, called cleanup, or lost its cause: calls=%d, err=%v", calls, err)
		}
		checkReleased(t, f)
	})
}

func newFixture(t *testing.T, factory func(*testing.T, Scenario) Fixture, scenario Scenario) Fixture {
	t.Helper()
	f := factory(t, scenario)
	if f.Service == nil || f.Snapshot == nil || f.Lock == nil || f.ClearBlock == nil || len(f.Request.Tables) != 2 {
		t.Fatal("contract fixture is incomplete")
	}
	before := f.Snapshot()
	for _, tenant := range []scope.TenantID{1, 2, 3} {
		rows := tenantRows(before, f.Request, tenant)
		if len(rows) != len(f.Request.Tables) {
			t.Fatalf("fixture tenant %d does not have both module tables", tenant)
		}
		for table, count := range rows {
			if scenario.EmptyShared && tenant != 3 {
				if count != 0 {
					t.Fatalf("fixture's empty shared table %s has %d rows for tenant %d", table, count, tenant)
				}
			} else if count <= 0 {
				t.Fatalf("fixture table %s has no positive row count for tenant %d", table, tenant)
			}
		}
	}
	checkReleased(t, f)
	return f
}

func checkCallback(t *testing.T, f Fixture, ctx context.Context, tenant scope.TenantID, exclusive bool) {
	t.Helper()
	if tenant == 0 || scope.From(ctx).Tenant != tenant {
		t.Fatalf("callback for tenant %d has no matching trusted scope", tenant)
	}
	if held, write := f.Lock(tenant); !held || write != exclusive {
		t.Fatalf("callback for tenant %d has wrong lock: held=%v exclusive=%v", tenant, held, write)
	}
}

func checkReleased(t *testing.T, f Fixture) {
	t.Helper()
	for _, tenant := range []scope.TenantID{1, 2, 3} {
		if held, _ := f.Lock(tenant); held {
			t.Fatalf("tenant %d operation lock leaked", tenant)
		}
	}
}

func checkVisits(t *testing.T, got map[scope.TenantID]int, want ...scope.TenantID) {
	t.Helper()
	expected := map[scope.TenantID]int{}
	for _, tenant := range want {
		expected[tenant] = 1
	}
	if !maps.Equal(got, expected) {
		t.Fatalf("cleanup visited %v, want %v (including archived tenant 2)", got, expected)
	}
}

func tenantRows(state State, request tenancy.StorePurge, tenant scope.TenantID) map[string]int64 {
	connection := "shared"
	if tenant == 3 {
		connection = "tdb_three"
	}
	rows := map[string]int64{}
	for _, table := range request.Tables {
		if values, held := state.Rows[connection][table]; held {
			rows[table] = values[tenant]
		}
	}
	return rows
}

func rowCount(rows map[string]int64) int64 {
	var n int64
	for _, count := range rows {
		n += count
	}
	return n
}

func tenantResult(t *testing.T, report tenancy.StorePurgeReport, tenant scope.TenantID) tenancy.PurgedTenant {
	t.Helper()
	for _, entry := range report.Tenants {
		if entry.Tenant == tenant {
			return entry
		}
	}
	t.Fatalf("tenant %d missing from report", tenant)
	return tenancy.PurgedTenant{}
}

func checkRemoved(t *testing.T, f Fixture) {
	t.Helper()
	state := f.Snapshot()
	for _, connection := range []string{"shared", "tdb_three"} {
		for _, table := range f.Request.Tables {
			if _, held := state.Rows[connection][table]; held {
				t.Fatalf("completed purge kept table %s in %s", table, connection)
			}
		}
	}
}

type privateCause struct{ detail string }

func (e *privateCause) Error() string { return e.detail }

func checkFailure(t *testing.T, got *errs.Error, original error, cause *privateCause, code string) {
	t.Helper()
	var found *privateCause
	if got == nil || !errors.Is(got, original) || !errors.Is(got, cause) || !errors.As(got, &found) || found != cause || strings.Contains(got.Error(), "private") {
		t.Fatalf("failure lost its private cause chain or exposed it: %v", got)
	}
	if typed, ok := original.(*errs.Error); ok {
		if got != typed {
			t.Fatalf("classified cause was replaced: %v", got)
		}
	} else if got.Kind != errs.Internal || got.Code != code {
		t.Fatalf("unclassified cause = %v, want Internal %s", got, code)
	}
}
