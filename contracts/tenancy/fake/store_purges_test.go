package fake_test

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/contracts/tenancy/contracttest"
	"github.com/gorazana/core/contracts/tenancy/fake"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

func TestStorePurgesContract(t *testing.T) {
	contracttest.StorePurges(t, purgeFixture)
}

func TestUnconfiguredStorePurgesDoesNotReportSuccess(t *testing.T) {
	for _, f := range []*fake.StorePurges{nil, {}} {
		for _, run := range []func(context.Context, tenancy.StorePurge, func(context.Context, scope.TenantID) error) (tenancy.StorePurgeReport, error){f.Inspect, f.Purge} {
			called := false
			report, err := run(t.Context(), tenancy.StorePurge{}, func(context.Context, scope.TenantID) error { called = true; return nil })
			if errs.KindOf(err) != errs.Unavailable || called || report.Complete {
				t.Fatalf("unconfigured operation reported success or invoked cleanup: %+v, %v", report, err)
			}
		}
	}
}

// The programmable fake is exercised with a count ledger. It has no schema,
// queries, placement lookup, filesystem, or migration engine. Results are
// calculated from callbacks and mutable row counts, never preloaded reports.
type purgeLedger struct {
	tenants      []ledgerTenant
	rows         map[string]map[string]map[scope.TenantID]int64
	locks        map[scope.TenantID]bool
	writes       int
	uninspected  []string
	storeFailure error
}

type ledgerTenant struct {
	id         scope.TenantID
	name       string
	status     string
	connection string
	blocked    string
}

func purgeFixture(_ *testing.T, scenario contracttest.Scenario) contracttest.Fixture {
	l := &purgeLedger{
		tenants: []ledgerTenant{
			{id: 1, name: "One", status: "active", connection: "shared"},
			{id: 2, name: "Two", status: "archived", connection: "shared"},
			{id: 3, name: "Three", status: "active", connection: "tdb_three"},
		},
		rows: map[string]map[string]map[scope.TenantID]int64{
			"shared":    {"old_lists": {1: 2, 2: 1}, "old_items": {1: 5, 2: 4}},
			"tdb_three": {"old_lists": {3: 7}, "old_items": {3: 9}},
		},
		locks: map[scope.TenantID]bool{}, uninspected: slices.Clone(scenario.Uninspected), storeFailure: scenario.StoreFailure,
	}
	for i := range l.tenants {
		if l.tenants[i].id == scenario.BlockedTenant {
			l.tenants[i].blocked = "unfinished placement operation"
		}
	}
	if scenario.EmptyShared {
		l.rows["shared"] = map[string]map[scope.TenantID]int64{"old_lists": {}, "old_items": {}}
	}
	service := &fake.StorePurges{
		InspectFunc: func(ctx context.Context, request tenancy.StorePurge, each func(context.Context, scope.TenantID) error) (tenancy.StorePurgeReport, error) {
			return l.run(ctx, request, each, false)
		},
		PurgeFunc: func(ctx context.Context, request tenancy.StorePurge, each func(context.Context, scope.TenantID) error) (tenancy.StorePurgeReport, error) {
			return l.run(ctx, request, each, true)
		},
	}
	return contracttest.Fixture{
		Service:  service,
		Request:  tenancy.StorePurge{Module: "old", Tables: []string{"old_lists", "old_items"}, Migrations: []string{"create_old_tables"}},
		Snapshot: l.snapshot,
		Lock: func(tenant scope.TenantID) (bool, bool) {
			exclusive, held := l.locks[tenant]
			return held, exclusive
		},
		ClearBlock: func() {
			for i := range l.tenants {
				l.tenants[i].blocked = ""
			}
		},
	}
}

func (l *purgeLedger) snapshot() contracttest.State {
	state := contracttest.State{Rows: map[string]map[string]map[scope.TenantID]int64{}, Writes: l.writes}
	for connection, tables := range l.rows {
		state.Rows[connection] = map[string]map[scope.TenantID]int64{}
		for table, rows := range tables {
			state.Rows[connection][table] = maps.Clone(rows)
		}
	}
	return state
}

func (l *purgeLedger) run(ctx context.Context, request tenancy.StorePurge, each func(context.Context, scope.TenantID) error, apply bool) (tenancy.StorePurgeReport, error) {
	report := tenancy.StorePurgeReport{Uninspected: slices.Clone(l.uninspected)}
	protected := map[string]bool{}
	for _, tenant := range l.tenants {
		if apply {
			if err := ctx.Err(); err != nil {
				return report, err
			}
		}
		entry := l.visit(ctx, request, tenant, each, apply)
		report.Tenants = append(report.Tenants, entry)
		if entry.Blocked != "" || entry.Failed != nil {
			protected[tenant.connection] = true
		}
	}
	for _, connection := range []string{"shared", "tdb_three"} {
		store := tenancy.PurgedStore{Connection: connection, Shared: connection == "shared"}
		if apply && !protected[connection] && count(l.counts(connection, request.Tables, 0)) == 0 {
			for i := len(request.Tables) - 1; i >= 0; i-- {
				table := request.Tables[i]
				if _, exists := l.rows[connection][table]; exists {
					delete(l.rows[connection], table)
					store.Dropped = append(store.Dropped, table)
					l.writes++
				}
			}
		}
		store.Rows = l.counts(connection, request.Tables, 0)
		report.Stores = append(report.Stores, store)
	}
	if l.storeFailure != nil {
		report.Stores = append(report.Stores, tenancy.PurgedStore{Connection: "broken", Failed: failure(l.storeFailure, "tenancy.purge.store_failed")})
	}
	report.Complete = true
	for _, tenant := range report.Tenants {
		if tenant.Blocked != "" || tenant.Failed != nil {
			report.Complete = false
		}
	}
	for _, store := range report.Stores {
		if len(store.Rows) != 0 || store.Failed != nil {
			report.Complete = false
		}
	}
	for _, name := range report.Uninspected {
		if !slices.Contains(request.AcceptUninspected, name) {
			report.Complete = false
		}
	}
	return report, nil
}

func (l *purgeLedger) visit(ctx context.Context, request tenancy.StorePurge, tenant ledgerTenant, each func(context.Context, scope.TenantID) error, apply bool) tenancy.PurgedTenant {
	entry := tenancy.PurgedTenant{Tenant: tenant.id, Name: tenant.name, Status: tenant.status, Connection: tenant.connection, Shared: tenant.connection == "shared", Blocked: tenant.blocked}
	entry.Rows = l.counts(tenant.connection, request.Tables, tenant.id)
	if tenant.blocked != "" {
		return entry
	}
	l.locks[tenant.id] = apply
	defer delete(l.locks, tenant.id)
	if each != nil {
		if err := each(scope.WithTenant(ctx, tenant.id), tenant.id); err != nil {
			entry.Failed = failure(err, "tenancy.purge.tenant_failed")
			return entry
		}
	}
	if apply {
		for i := len(request.Tables) - 1; i >= 0; i-- {
			table := request.Tables[i]
			delete(l.rows[tenant.connection][table], tenant.id)
		}
		l.writes++
	}
	return entry
}

func (l *purgeLedger) counts(connection string, tables []string, tenant scope.TenantID) map[string]int64 {
	result := map[string]int64{}
	for _, table := range tables {
		rows, exists := l.rows[connection][table]
		if !exists {
			continue
		}
		result[table] = 0
		for owner, count := range rows {
			if tenant == 0 || owner == tenant {
				result[table] += count
			}
		}
	}
	return result
}

func count(rows map[string]int64) int64 {
	var result int64
	for _, n := range rows {
		result += n
	}
	return result
}

func failure(err error, code string) *errs.Error {
	if typed, ok := err.(*errs.Error); ok {
		return typed
	}
	return errs.Wrap(err, errs.Internal, code)
}
