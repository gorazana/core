package purge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/gorazana/core/contracts/security"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
)

// world is a synthetic product: a central database, two organisations in a
// shared store and one in its own, and what other modules keep about "old".
type world struct {
	log          []string
	landlordRows map[string]int64
	migrations   int64
	tenants      []tenancy.PurgedTenant
	blocked      map[scope.TenantID]string
	failTenant   map[scope.TenantID]error
	failDrop     error
	failBackup   error
	settings     map[scope.TenantID]int64 // organisation → setting values; 0 is the central database
	files        map[scope.TenantID]int64
	permissions  map[scope.TenantID]security.Pruned
	retired      bool
	// What only the counting pass sees: a failure or a block that is gone
	// by the time the purge runs.
	uninspected    []string
	inspectFail    map[scope.TenantID]error
	inspectBlocked map[scope.TenantID]string
	backupsTaken   int
}

func newWorld() *world {
	return &world{
		landlordRows: map[string]int64{"old_rollups": 12},
		migrations:   1,
		blocked:      map[scope.TenantID]string{}, failTenant: map[scope.TenantID]error{},
		tenants: []tenancy.PurgedTenant{
			{Tenant: 1, Name: "One", Status: "active", Connection: "shared", Shared: true, Rows: map[string]int64{"old_lists": 2, "old_items": 5}},
			{Tenant: 2, Name: "Two", Status: "archived", Connection: "shared", Shared: true, Rows: map[string]int64{"old_lists": 0, "old_items": 0}},
			{Tenant: 3, Name: "Three", Status: "active", Connection: "tdb_three", Rows: map[string]int64{"old_lists": 7, "old_items": 9}},
		},
		settings:    map[scope.TenantID]int64{0: 4, 1: 3, 3: 1},
		files:       map[scope.TenantID]int64{},
		inspectFail: map[scope.TenantID]error{}, inspectBlocked: map[scope.TenantID]string{},
		permissions: map[scope.TenantID]security.Pruned{0: {Permissions: 2, Grants: 4}, 1: {Permissions: 2, Grants: 1}, 3: {Permissions: 2}},
		retired:     true,
	}
}

func (w *world) note(format string, args ...any) { w.log = append(w.log, fmt.Sprintf(format, args...)) }

// --- central database
func (w *world) Rows(context.Context, []string) (map[string]int64, error) {
	out := map[string]int64{}
	for table, count := range w.landlordRows {
		out[table] = count
	}
	return out, nil
}
func (w *world) Migrations(context.Context, []string) (int64, error) { return w.migrations, nil }
func (w *world) Drop(_ context.Context, tables, _ []string) ([]string, error) {
	if w.failDrop != nil {
		return nil, w.failDrop
	}
	w.note("drop central")
	var dropped []string
	for i := len(tables) - 1; i >= 0; i-- {
		if _, present := w.landlordRows[tables[i]]; present {
			delete(w.landlordRows, tables[i])
			dropped = append(dropped, tables[i])
		}
	}
	w.migrations = 0
	return dropped, nil
}

// --- organisations (Tenancy's port)

func tenantFailure(err error) *errs.Error {
	if err == nil {
		return nil
	}
	var typed *errs.Error
	if errors.As(err, &typed) {
		return typed
	}
	return errs.Wrap(err, errs.Internal, "tenancy.purge.tenant_failed")
}

func (w *world) report() tenancy.StorePurgeReport {
	var report tenancy.StorePurgeReport
	shared, own := map[string]int64{}, map[string]int64{}
	for _, tenant := range w.tenants {
		tenant.Blocked = w.blocked[tenant.Tenant]
		report.Tenants = append(report.Tenants, tenant)
		for table, count := range tenant.Rows {
			if tenant.Shared {
				shared[table] += count
			} else {
				own[table] += count
			}
		}
	}
	report.Stores = []tenancy.PurgedStore{{Connection: "shared", Shared: true, Rows: shared}, {Connection: "tdb_three", Rows: own}}
	report.Uninspected = w.uninspected
	return report
}
func (w *world) Inspect(ctx context.Context, _ tenancy.StorePurge, each func(context.Context, scope.TenantID) error) (tenancy.StorePurgeReport, error) {
	report := w.report()
	for i, tenant := range report.Tenants {
		if reason := w.inspectBlocked[tenant.Tenant]; reason != "" {
			report.Tenants[i].Blocked = reason
			continue
		}
		if err := w.inspectFail[tenant.Tenant]; err != nil {
			report.Tenants[i].Failed = tenantFailure(err)
			continue
		}
		if tenant.Blocked == "" {
			report.Tenants[i].Failed = tenantFailure(each(scope.WithTenant(ctx, tenant.Tenant), tenant.Tenant))
		}
	}
	return report, nil
}
func (w *world) Purge(ctx context.Context, purge tenancy.StorePurge, each func(context.Context, scope.TenantID) error) (tenancy.StorePurgeReport, error) {
	var report tenancy.StorePurgeReport
	complete := true
	for i := range w.tenants {
		tenant := &w.tenants[i]
		entry := *tenant
		entry.Blocked = w.blocked[tenant.Tenant]
		switch {
		case entry.Blocked != "":
			complete = false
		case w.failTenant[tenant.Tenant] != nil:
			entry.Failed, complete = tenantFailure(w.failTenant[tenant.Tenant]), false
		default:
			if err := each(scope.WithTenant(ctx, tenant.Tenant), tenant.Tenant); err != nil {
				entry.Failed, complete = tenantFailure(err), false
				break
			}
			w.note("rows organisation %d", tenant.Tenant)
			entry.Rows = tenant.Rows
			tenant.Rows = map[string]int64{}
		}
		report.Tenants = append(report.Tenants, entry)
	}
	for _, store := range w.report().Stores {
		left := map[string]int64{}
		for table, count := range store.Rows {
			if count > 0 {
				left[table] = count
			}
		}
		if len(left) == 0 {
			w.note("drop store %s", store.Connection)
			store.Rows, store.Dropped = nil, slices.Clone(purge.Tables)
		} else {
			store.Rows, complete = left, false
		}
		report.Stores = append(report.Stores, store)
	}
	report.Uninspected = w.uninspected
	for _, name := range w.uninspected {
		complete = complete && slices.Contains(purge.AcceptUninspected, name)
	}
	report.Complete = complete
	return report, nil
}

// --- other modules' lifecycle implementations
type purgingModule struct {
	module.Module
	work func(context.Context, module.PurgeRequest) ([]module.PurgeReport, error)
}

func (m purgingModule) Purge(ctx context.Context, req module.PurgeRequest) ([]module.PurgeReport, error) {
	return m.work(ctx, req)
}

func purgeDescriptor(key string) module.Module {
	return module.New([]byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":%q,"title":%q,"summary":"Purge fixture","kind":"feature","version":"1.0.0","core":"^0.9.0"}`, key, "example.com/"+key, key)))
}

func (w *world) organisation(ctx context.Context) scope.TenantID {
	return scope.From(ctx).Tenant
}
func (w *world) purger(owner, key, label string, rows map[scope.TenantID]int64, files bool) module.Module {
	return purgingModule{Module: purgeDescriptor(owner), work: func(ctx context.Context, req module.PurgeRequest) ([]module.PurgeReport, error) {
		if req.Tenant != w.organisation(ctx) {
			return nil, errors.New("purge request and trusted scope disagree")
		}
		id := req.Tenant
		count := rows[id]
		if req.Apply && (!files || req.Files) {
			if !files || count > 0 {
				w.note("%s organisation %d", key, id)
			}
			delete(rows, id)
		}
		report := module.PurgeReport{Key: key, Label: label}
		if files {
			report.Files = count
		} else {
			report.Rows = count
		}
		return []module.PurgeReport{report}, nil
	}}
}
func (w *world) prune(apply bool) func(context.Context, string) (security.Pruned, error) {
	return func(ctx context.Context, _ string) (security.Pruned, error) {
		id := w.organisation(ctx)
		count := w.permissions[id]
		if apply {
			w.note("permissions organisation %d", id)
			delete(w.permissions, id)
		}
		return count, nil
	}
}

type backups struct{ w *world }

func (b backups) Backup(_ context.Context, operator, tenant uint, operation string) (string, error) {
	if b.w.failBackup != nil {
		return "", b.w.failBackup
	}
	b.w.backupsTaken++
	b.w.note("backup organisation %d as %d (%s)", tenant, operator, operation)
	return fmt.Sprintf("archive-%d", tenant), nil
}

func (w *world) deps(out *bytes.Buffer) Dependencies {
	own := map[scope.TenantID]int64{0: 99, 1: 99}
	return Dependencies{
		Environment: "local", Out: out, Landlord: w, Tenants: w,
		Now: func() time.Time { return time.Date(2027, 2, 3, 4, 5, 6, 0, time.UTC) },
		Target: func(key string) (Target, bool, error) {
			if key != "old" {
				return Target{}, false, nil
			}
			return Target{Key: "old", Installed: !w.retired, InstallationTables: []string{"old_rollups"}, TenantTables: []string{"old_lists", "old_items"},
				InstallationMigrations: []string{"create_old_rollups"}, TenantMigrations: []string{"create_old_tables"}}, true, nil
		},
		Modules: []module.Module{
			w.purger("settings", "settings.values", "setting values", w.settings, false),
			w.purger("files", "files.stored", "stored files", w.files, true),
			// A handler the purged module itself registered is never asked.
			w.purger("old", "old.cache", "old's own rows", own, false),
		},
		LandlordPermissions: Permissions{Prunable: w.prune(false), Prune: w.prune(true)},
		TenantPermissions:   &Permissions{Prunable: w.prune(false), Prune: w.prune(true)},
		Backups:             backups{w},
		Retire: func(key string) (string, error) {
			w.note("retire %s", key)
			return "Removed the retired record.", nil
		},
	}
}

func run(t *testing.T, w *world, change func(*Dependencies), options Options) (string, error) {
	t.Helper()
	var out bytes.Buffer
	deps := w.deps(&out)
	if change != nil {
		change(&deps)
	}
	options.Key = "old"
	err := Run(t.Context(), deps, options)
	return out.String(), err
}

func TestDryRunPrintsCountsAndChangesNothing(t *testing.T) {
	w := newWorld()
	w.files[1] = 6
	out, err := run(t, w, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(w.log) != 0 {
		t.Fatalf("a dry run changed something: %v", w.log)
	}
	for _, want := range []string{
		"module:purge old (retired)",
		"table old_rollups", "12 row(s)", "migration records", "2 (4 grant(s))",
		"#1 One (active, shared store \"shared\")", "table old_items", "5 row(s)",
		"#2 Two (archived", "#3 Three (active, store \"tdb_three\")", "9 row(s)",
		"setting values", "stored files", "6 (kept: pass --purge-files)",
		"shared store \"shared\": table old_items, 5 row(s) of all organisations",
		"Kept: audit events", "Dry run: nothing was changed",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the plan lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "old's own rows") {
		t.Errorf("the purged module's own handler was counted:\n%s", out)
	}
}

func TestPurgeRefusesProtectedUnknownAndInvalidModules(t *testing.T) {
	for key, want := range map[string]string{
		"access": "protected", "tenancy": "protected", "localisation": "protected", "settings": "protected",
		"jobs": "protected", "notifications": "protected", "files": "protected", "audit": "protected",
		"ghost": "neither an installed module nor a retired one", "Old Module": "invalid", "core": "reserved",
	} {
		w := newWorld()
		var out bytes.Buffer
		deps := w.deps(&out)
		deps.Target = func(key string) (Target, bool, error) {
			if key == "ghost" {
				return Target{}, false, nil
			}
			return Target{Key: key, Protected: true, Installed: true}, true, nil
		}
		err := Run(t.Context(), deps, Options{Key: key, Apply: true, NoSnapshot: true, Confirm: "purge " + key})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error = %v, want %q", key, err, want)
		}
		if len(w.log) != 0 {
			t.Errorf("%s: something was changed: %v", key, w.log)
		}
	}
}

func production(d *Dependencies) { d.Environment = " Production " }

func TestApplyPreconditionsRefuseBeforeAnyDeletion(t *testing.T) {
	typed := func(answer string) func(string) (string, error) {
		return func(string) (string, error) { return answer, nil }
	}
	cases := map[string]struct {
		change  func(*Dependencies)
		options Options
		want    string
	}{
		"production without --production": {production, Options{Confirm: "purge old", Actor: 7}, "also needs --production"},
		"production with --no-snapshot":   {production, Options{Production: true, NoSnapshot: true, Confirm: "purge old"}, "--no-snapshot is refused with APP_ENV=production"},
		"production without Backup":       {func(d *Dependencies) { production(d); d.Backups = nil }, Options{Production: true, Confirm: "purge old", Actor: 7}, "mandatory with APP_ENV=production"},
		"production without confirmation": {production, Options{Production: true, Actor: 7}, `pass --confirm="purge old"`},
		"backup not installed":            {func(d *Dependencies) { d.Backups = nil }, Options{Confirm: "purge old", Actor: 7}, "Backup module is not installed"},
		"backup installed without actor":  {nil, Options{Confirm: "purge old"}, "pass --actor"},
		"no confirmation, no terminal":    {nil, Options{NoSnapshot: true}, `pass --confirm="purge old"`},
		"wrong flag confirmation":         {nil, Options{NoSnapshot: true, Confirm: "purge other"}, "did not match"},
		"confirmation of another form":    {nil, Options{NoSnapshot: true, Confirm: "yes"}, "did not match"},
		"wrong typed confirmation":        {func(d *Dependencies) { d.Ask = typed("purge") }, Options{NoSnapshot: true}, "did not match"},
		"prompt failed":                   {func(d *Dependencies) { d.Ask = func(string) (string, error) { return "", errors.New("interrupted") } }, Options{NoSnapshot: true}, "interrupted"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			test.options.Apply = true
			out, err := run(t, w, test.change, test.options)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
			if len(w.log) != 0 || w.landlordRows["old_rollups"] != 12 || w.tenants[0].Rows["old_items"] != 5 {
				t.Fatalf("a refused purge changed something: %v", w.log)
			}
			if strings.Contains(out, "Purging") {
				t.Fatalf("a refused purge started:\n%s", out)
			}
		})
	}
}

func TestApplySnapshotsThenPurgesOrganisationsThenTheCentralDatabase(t *testing.T) {
	w := newWorld()
	asked := ""
	out, err := run(t, w, func(d *Dependencies) {
		d.Ask = func(question string) (string, error) { asked = question; return "purge old", nil }
	}, Options{Apply: true, Actor: 7})
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(asked, `"purge old"`) {
		t.Fatalf("the prompt did not name the confirmation: %q", asked)
	}
	want := []string{
		// Only organisations that hold something, before any deletion.
		"backup organisation 1 as 7 (purge-old-1-20270203T040506)", "backup organisation 3 as 7 (purge-old-3-20270203T040506)",
		// Each organisation: permissions and other modules' rows, then its own rows.
		"permissions organisation 1", "settings.values organisation 1", "rows organisation 1",
		"permissions organisation 2", "settings.values organisation 2", "rows organisation 2",
		"permissions organisation 3", "settings.values organisation 3", "rows organisation 3",
		"drop store shared", "drop store tdb_three",
		// The central database comes last, and the record last of all.
		"settings.values organisation 0", "permissions organisation 0", "drop central", "retire old",
	}
	if !slices.Equal(w.log, want) {
		t.Fatalf("order:\n%s\nwant:\n%s", strings.Join(w.log, "\n"), strings.Join(want, "\n"))
	}
	for _, text := range []string{"organisation #1: archive archive-1", "organisation #1 One: 7 table row(s) deleted", "central database: dropped old_rollups", "The data of old is purged.", "Removed the retired record."} {
		if !strings.Contains(out, text) {
			t.Errorf("the report lacks %q:\n%s", text, out)
		}
	}
	// Running it again finds nothing left and still succeeds.
	w.log = nil
	if _, err := run(t, w, nil, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"}); err != nil {
		t.Fatal(err)
	}
}

// Owner decision P1: production may purge, deliberately and with a snapshot.
func TestProductionPurgeNeedsTheFlagAndASnapshot(t *testing.T) {
	// A dry run only reads: no flag needed, nothing written, and the next
	// step names --production.
	w := newWorld()
	out, err := run(t, w, production, Options{})
	if err != nil || len(w.log) != 0 || w.backupsTaken != 0 || !strings.Contains(out, "again with --apply --production") {
		t.Fatalf("production dry run: %v %v\n%s", err, w.log, out)
	}
	// The backup provider cannot snapshot itself, so production refuses it.
	w = newWorld()
	_, err = run(t, w, func(d *Dependencies) {
		production(d)
		target := d.Target
		d.Target = func(key string) (Target, bool, error) {
			item, found, err := target(key)
			item.ProvidesBackups = true
			return item, found, err
		}
	}, Options{Apply: true, Production: true, Confirm: "purge old", Actor: 7})
	if err == nil || !strings.Contains(err.Error(), "provides the backups itself") || len(w.log) != 0 {
		t.Fatalf("the backup provider was purged in production: %v %v", err, w.log)
	}
	// With --production, the typed confirmation and a snapshot it proceeds.
	w = newWorld()
	out, err = run(t, w, production, Options{Apply: true, Production: true, Confirm: "purge old", Actor: 7})
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if w.backupsTaken != 2 || w.log[0] != "backup organisation 1 as 7 (purge-old-1-20270203T040506)" || w.log[len(w.log)-1] != "retire old" {
		t.Fatalf("production purge did not snapshot first and finish: %v", w.log)
	}
	// Outside production --production changes nothing.
	w = newWorld()
	if _, err := run(t, w, nil, Options{Apply: true, Production: true, NoSnapshot: true, Confirm: "purge old"}); err != nil || w.backupsTaken != 0 {
		t.Fatalf("--production outside production: %v %v", err, w.log)
	}
}

// Without --purge-files the files stay, and so does the retired record:
// without it they could never be purged later. The same command with
// --purge-files then finishes.
func TestKeptFilesKeepTheRetiredRecordUntilTheyArePurged(t *testing.T) {
	w := newWorld()
	w.files[1] = 6
	out, err := run(t, w, nil, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"})
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if w.files[1] != 6 || slices.Contains(w.log, "files.stored organisation 1") {
		t.Fatal("stored files were deleted without --purge-files")
	}
	if slices.Contains(w.log, "retire old") || !slices.Contains(w.log, "drop central") {
		t.Fatalf("the record was removed while files remain, or the data was not purged: %v", w.log)
	}
	if !strings.Contains(out, "6 stored file(s) of its file policies were kept") || !strings.Contains(out, "run the command again with --purge-files") {
		t.Fatalf("the operator was not told the files are pending:\n%s", out)
	}
	w.log = nil
	if out, err = run(t, w, nil, Options{Apply: true, NoSnapshot: true, PurgeFiles: true, Confirm: "purge old"}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, kept := w.files[1]; kept || !slices.Contains(w.log, "files.stored organisation 1") || w.log[len(w.log)-1] != "retire old" {
		t.Fatalf("--purge-files did not delete the files and remove the record: %v", w.log)
	}
}

// Snapshot first means: no organisation is purged without its backup from
// this run. One the counting pass could not count stops --apply.
func TestUncountedOrganisationStopsASnapshotFirstPurge(t *testing.T) {
	w := newWorld()
	w.inspectFail[3] = errors.New("store unreachable")
	_, err := run(t, w, nil, Options{Apply: true, Actor: 7, Confirm: "purge old"})
	if err == nil || !strings.Contains(err.Error(), "organisation #3 Three could not be counted") || !strings.Contains(err.Error(), "nothing was changed") {
		t.Fatalf("error = %v", err)
	}
	if len(w.log) != 0 {
		t.Fatalf("something was backed up or deleted: %v", w.log)
	}
	// The operator may still decide to go without snapshots.
	if out, err := run(t, w, nil, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"}); err != nil || !slices.Contains(w.log, "rows organisation 3") {
		t.Fatalf("--no-snapshot did not purge: %v\n%s", err, out)
	}
}

// An organisation blocked while counting gets no backup. If it is free again
// when the purge reaches it, it is still not purged in this run.
func TestOrganisationBlockedWhileCountingIsNotPurgedWithoutItsSnapshot(t *testing.T) {
	w := newWorld()
	w.inspectBlocked[3] = "a database move is in progress"
	out, err := run(t, w, nil, Options{Apply: true, Actor: 7, Confirm: "purge old"})
	if !errors.Is(err, ErrIncomplete) {
		t.Fatalf("error = %v\n%s", err, out)
	}
	for _, forbidden := range []string{"rows organisation 3", "permissions organisation 3", "settings.values organisation 3", "drop central", "retire old"} {
		if slices.Contains(w.log, forbidden) {
			t.Errorf("an organisation without a snapshot was purged (%s): %v", forbidden, w.log)
		}
	}
	if w.tenants[2].Rows["old_items"] != 9 || !strings.Contains(out, "tenancy.purge.tenant_failed") {
		t.Fatalf("rows %v\n%s", w.tenants[2].Rows, out)
	}
	// The next run counts it, backs it up and finishes.
	delete(w.inspectBlocked, 3)
	w.log = nil
	if out, err = run(t, w, nil, Options{Apply: true, Actor: 7, Confirm: "purge old"}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !slices.Contains(w.log, "backup organisation 3 as 7 (purge-old-3-20270203T040506)") || w.log[len(w.log)-1] != "retire old" {
		t.Fatalf("the second run did not back up and finish: %v", w.log)
	}
	// With --no-snapshot the same situation purges at once.
	w = newWorld()
	w.inspectBlocked[3] = "a database move is in progress"
	if _, err := run(t, w, nil, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"}); err != nil || !slices.Contains(w.log, "rows organisation 3") {
		t.Fatalf("--no-snapshot: %v %v", err, w.log)
	}
}

// Owner decision P6: an archived organisation that holds data is backed up
// like any other before the purge; one that holds nothing needs no backup.
func TestArchivedOrganisationWithDataIsBackedUpFirst(t *testing.T) {
	w := newWorld()
	w.tenants[1].Rows = map[string]int64{"old_lists": 1, "old_items": 4}
	out, err := run(t, w, nil, Options{Apply: true, Actor: 7, Confirm: "purge old"})
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	want := []string{"backup organisation 1 as 7 (purge-old-1-20270203T040506)", "backup organisation 2 as 7 (purge-old-2-20270203T040506)", "backup organisation 3 as 7 (purge-old-3-20270203T040506)"}
	if !slices.Equal(w.log[:3], want) || !slices.Contains(w.log, "rows organisation 2") || w.log[len(w.log)-1] != "retire old" {
		t.Fatalf("the archived organisation was not backed up before the purge: %v", w.log)
	}
	if w.tenants[1].Status != "archived" {
		t.Fatal("the purge changed the archived organisation's status")
	}
	w = newWorld()
	if _, err := run(t, w, nil, Options{Apply: true, Actor: 7, Confirm: "purge old"}); err != nil || slices.Contains(w.log, "backup organisation 2 as 7 (purge-old-2-20270203T040506)") {
		t.Fatalf("an archived organisation without data was backed up: %v %v", err, w.log)
	}
}

// The module that provides the backups cannot snapshot its own purge: the
// archive records are its central tables and would be dropped with it.
func TestBackupProviderIsNotSnapshottedThroughItself(t *testing.T) {
	w := newWorld()
	provider := func(d *Dependencies) {
		target := d.Target
		d.Target = func(key string) (Target, bool, error) {
			found, ok, err := target(key)
			found.ProvidesBackups = true
			return found, ok, err
		}
	}
	out, err := run(t, w, provider, Options{Apply: true, Actor: 7, Confirm: "purge old"})
	if err == nil || !strings.Contains(err.Error(), "cannot snapshot its own purge") || !strings.Contains(err.Error(), "--no-snapshot") {
		t.Fatalf("error = %v", err)
	}
	if w.backupsTaken != 0 || len(w.log) != 0 || !strings.Contains(out, "provides the backups itself") {
		t.Fatalf("a snapshot was taken through the purged module: %v\n%s", w.log, out)
	}
	if _, err := run(t, w, provider, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"}); err != nil || w.backupsTaken != 0 {
		t.Fatalf("--no-snapshot: %v", err)
	}
}

func TestFailedBackupDeletesNothing(t *testing.T) {
	w := newWorld()
	w.failBackup = errors.New("backup storage is unavailable")
	_, err := run(t, w, nil, Options{Apply: true, Actor: 7, Confirm: "purge old"})
	if err == nil || !strings.Contains(err.Error(), "nothing was deleted") || !strings.Contains(err.Error(), "organisation 1") {
		t.Fatalf("error = %v", err)
	}
	if len(w.log) != 0 || w.tenants[0].Rows["old_items"] != 5 {
		t.Fatalf("a failed backup did not stop the purge: %v", w.log)
	}
}

// A blocked organisation keeps its data, the central database is not touched
// and the retired record stays, so the same command finishes the work later.
func TestIncompletePurgeKeepsARecoverableState(t *testing.T) {
	w := newWorld()
	w.blocked[3] = "a database move is in progress"
	out, err := run(t, w, nil, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"})
	if !errors.Is(err, ErrIncomplete) {
		t.Fatalf("error = %v\n%s", err, out)
	}
	for _, forbidden := range []string{"drop central", "retire old", "permissions organisation 0", "settings.values organisation 0", "rows organisation 3", "drop store tdb_three"} {
		if slices.Contains(w.log, forbidden) {
			t.Errorf("an incomplete purge did %q: %v", forbidden, w.log)
		}
	}
	if !slices.Contains(w.log, "rows organisation 1") || w.landlordRows["old_rollups"] != 12 || w.tenants[2].Rows["old_items"] != 9 {
		t.Fatalf("unexpected state after an incomplete purge: %v", w.log)
	}
	for _, text := range []string{"The purge is incomplete", "organisation #3 Three was skipped: a database move is in progress", "The central database was not touched yet", "The retired record of old is kept", "run the same command again"} {
		if !strings.Contains(out, text) {
			t.Errorf("the report lacks %q:\n%s", text, out)
		}
	}

	// Another module's cleanup fails for one organisation: same outcome.
	delete(w.blocked, 3)
	w.failTenant[3] = errors.New("settings store unavailable")
	w.log = nil
	out, err = run(t, w, nil, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"})
	if !errors.Is(err, ErrIncomplete) || slices.Contains(w.log, "retire old") || slices.Contains(w.log, "drop central") || !strings.Contains(out, "organisation #3 Three failed: tenancy.purge.tenant_failed") {
		t.Fatalf("error = %v, log = %v\n%s", err, w.log, out)
	}

	// The central drop fails: organisations are done, the record still stays.
	delete(w.failTenant, 3)
	w.failDrop = errors.New("table is referenced")
	w.log = nil
	out, err = run(t, w, nil, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"})
	if !errors.Is(err, ErrIncomplete) || slices.Contains(w.log, "retire old") || !strings.Contains(out, "central tables failed: table is referenced") {
		t.Fatalf("error = %v, log = %v\n%s", err, w.log, out)
	}

	// Resolved: the same command completes and only now removes the record.
	w.failDrop = nil
	w.log = nil
	if out, err = run(t, w, nil, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if w.log[len(w.log)-1] != "retire old" || len(w.landlordRows) != 0 {
		t.Fatalf("the resumed purge did not finish: %v", w.log)
	}
}

// ADR-23 R61.7.2: an installed module is refused before anything is
// counted, dry run included; the operator is told to remove it first.
func TestInstalledModuleIsRefusedBeforeAnythingIsCounted(t *testing.T) {
	want := "old is installed: remove it first with gorazana remove old (its data is kept), then run module:purge old; to purge only what an earlier version left behind, use --leftover; nothing was changed"
	for _, options := range []Options{{}, {Apply: true, NoSnapshot: true, Confirm: "purge old"}} {
		w := newWorld()
		w.retired = false
		out, err := run(t, w, func(d *Dependencies) {
			d.Landlord = refusingLandlord{t}
		}, options)
		if err == nil || err.Error() != want {
			t.Fatalf("apply=%v: error = %v; want %q", options.Apply, err, want)
		}
		if len(w.log) != 0 || out != "" {
			t.Fatalf("apply=%v: something was counted or changed: %v\n%s", options.Apply, w.log, out)
		}
	}
}

// --leftover of an installed module still purges its retired tables.
func TestLeftoverOfAnInstalledModuleStillPurgesItsRetiredTables(t *testing.T) {
	w := newWorld()
	w.retired = false
	out, err := run(t, w, func(d *Dependencies) {
		d.Leftover = func(key string) (Target, bool, error) {
			return Target{Key: key, Leftover: true, InstallationTables: []string{"old_rollups"}, TenantTables: []string{"old_lists", "old_items"}}, true, nil
		}
	}, Options{Leftover: true, Apply: true, NoSnapshot: true, Confirm: "purge old"})
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "central database: dropped old_rollups") || !strings.Contains(out, "The data of old is purged.") {
		t.Fatalf("the leftover tables were not purged:\n%s", out)
	}
}

// refusingLandlord fails the test when the central database is consulted.
type refusingLandlord struct{ t *testing.T }

func (l refusingLandlord) Rows(context.Context, []string) (map[string]int64, error) {
	l.t.Fatal("an installed module's tables were counted")
	return nil, nil
}
func (l refusingLandlord) Migrations(context.Context, []string) (int64, error) {
	l.t.Fatal("an installed module's migrations were counted")
	return 0, nil
}
func (l refusingLandlord) Drop(context.Context, []string, []string) ([]string, error) {
	l.t.Fatal("an installed module's tables were dropped")
	return nil, nil
}

func TestRetireFailureIsReportedAfterTheDataIsGone(t *testing.T) {
	w := newWorld()
	_, err := run(t, w, func(d *Dependencies) {
		d.Retire = func(string) (string, error) { return "", errors.New("generator lock unavailable") }
	}, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"})
	if err == nil || !strings.Contains(err.Error(), "the data is purged, but the retired record could not be removed") {
		t.Fatalf("error = %v", err)
	}
}

// Recheck 3: a configured store that could not be opened may still hold the
// module's tables. The purge says so and keeps the retired record, unless
// the operator acknowledges it.
func TestUnopenedStoreKeepsThePurgeIncompleteUnlessAcknowledged(t *testing.T) {
	w := newWorld()
	w.uninspected = []string{"tenant_a"}
	out, err := run(t, w, nil, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"})
	if !errors.Is(err, ErrIncomplete) || slices.Contains(w.log, "retire old") || slices.Contains(w.log, "drop central") {
		t.Fatalf("error = %v, log = %v", err, w.log)
	}
	if !strings.Contains(out, "store(s) tenant_a could not be opened") || !strings.Contains(out, "--accept-uninspected-stores=tenant_a") {
		t.Fatalf("the apply output does not explain the unopened store:\n%s", out)
	}
	w.log = nil
	// Naming a different store acknowledges nothing, and the report does not
	// call the unnamed store acknowledged.
	out, err = run(t, w, nil, Options{Apply: true, NoSnapshot: true, Confirm: "purge old", AcceptUninspected: []string{"tenant_b"}})
	if !errors.Is(err, ErrIncomplete) || slices.Contains(w.log, "retire old") {
		t.Fatalf("an acknowledgement covered a store it did not name: %v %v", err, w.log)
	}
	if strings.Contains(out, "not inspected, as acknowledged") || !strings.Contains(out, "store(s) tenant_a could not be opened") {
		t.Fatalf("a store the operator did not name was reported as acknowledged:\n%s", out)
	}
	w.log = nil
	out, err = run(t, w, nil, Options{Apply: true, NoSnapshot: true, Confirm: "purge old", AcceptUninspected: []string{"tenant_a"}})
	if err != nil || w.log[len(w.log)-1] != "retire old" || !strings.Contains(out, "not inspected, as acknowledged") {
		t.Fatalf("acknowledged: %v %v\n%s", err, w.log, out)
	}
}

// Review finding 2: --leftover purges only what an earlier version of the
// installed module left: exact names, never its namespace or permissions.
func TestLeftoverPurgeMatchesExactNamesOnly(t *testing.T) {
	w := newWorld()
	var seen []module.PurgeRequest
	out, err := run(t, w, func(d *Dependencies) {
		d.Leftover = func(key string) (Target, bool, error) {
			return Target{Key: key, Leftover: true, TenantTables: []string{"old_drafts"}, Names: []string{"notify.old_digest"}}, true, nil
		}
		d.Modules = append(d.Modules, purgingModule{Module: purgeDescriptor("notifications"),
			work: func(_ context.Context, req module.PurgeRequest) ([]module.PurgeReport, error) {
				seen = append(seen, req)
				return []module.PurgeReport{{Key: "notifications.preferences", Label: "notification preferences"}}, nil
			}})
		d.LandlordPermissions = Permissions{Prunable: func(context.Context, string) (security.Pruned, error) {
			t.Fatal("a leftover purge counted the installed module's permissions")
			return security.Pruned{}, nil
		}}
	}, Options{Leftover: true})
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(seen) == 0 || !seen[0].ExactNames || !slices.Equal(seen[0].Names, []string{"notify.old_digest"}) {
		t.Fatalf("handlers saw %+v", seen)
	}
	if !strings.Contains(out, "only what an earlier version left behind") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestCentralFilesKeepTheRetiredRecord(t *testing.T) {
	w := newWorld()
	w.files[0] = 4
	out, err := run(t, w, nil, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"})
	if err != nil || w.files[0] != 4 || slices.Contains(w.log, "retire old") || !strings.Contains(out, "4 stored file(s)") {
		t.Fatalf("central files lost their retirement authority: %v, %v\n%s", err, w.log, out)
	}
	w.log = nil
	if out, err = run(t, w, nil, Options{Apply: true, NoSnapshot: true, PurgeFiles: true, Confirm: "purge old"}); err != nil || w.files[0] != 0 || !slices.Contains(w.log, "retire old") {
		t.Fatalf("central file continuation: %v, %v\n%s", err, w.log, out)
	}
}

func TestPartialPurgerReportsRemainVisibleAndKeepTheirCause(t *testing.T) {
	cause := errors.New("private storage driver detail")
	failure := errs.Wrap(cause, errs.Unavailable, "notes.purge.unavailable")
	for _, tenant := range []scope.TenantID{0, 1} {
		t.Run(fmt.Sprint(tenant), func(t *testing.T) {
			w := newWorld()
			out, err := run(t, w, func(d *Dependencies) {
				d.Modules = append(d.Modules, purgingModule{Module: purgeDescriptor("notes"), work: func(_ context.Context, req module.PurgeRequest) ([]module.PurgeReport, error) {
					if !req.Apply || req.Tenant != tenant {
						return nil, nil
					}
					return []module.PurgeReport{{Key: "notes.saved", Label: "partial records", Rows: 7}}, failure
				}})
			}, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"})
			if !errors.Is(err, ErrIncomplete) || !errors.Is(err, cause) || !strings.Contains(out, "partial records deleted: 7") || !strings.Contains(out, failure.Code) || strings.Contains(out, cause.Error()) {
				t.Fatalf("partial outcome or cause was lost: %v\n%s", err, out)
			}
			if slices.Contains(w.log, "drop central") || slices.Contains(w.log, "retire old") {
				t.Fatalf("partial work was accepted as complete: %v", w.log)
			}
			if tenant != 0 && w.tenants[0].Rows["old_items"] != 5 {
				t.Fatal("failed callback allowed the tenant's table rows to be deleted")
			}
		})
	}
}

func TestPartialCountingReportsArePrintedBeforeFailure(t *testing.T) {
	w := newWorld()
	cause := errs.New(errs.Unavailable, "notes.count.unavailable", "")
	out, err := run(t, w, func(d *Dependencies) {
		d.Modules = append(d.Modules, purgingModule{Module: purgeDescriptor("notes"), work: func(_ context.Context, req module.PurgeRequest) ([]module.PurgeReport, error) {
			return []module.PurgeReport{{Key: "notes.saved", Label: "partially counted", Rows: 9}}, cause
		}})
	}, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"})
	if !errors.Is(err, ErrIncomplete) || !errors.Is(err, cause) || !strings.Contains(out, "partially counted") || !strings.Contains(out, "9") || len(w.log) != 0 {
		t.Fatalf("partial count was suppressed or used for deletion: %v, %v\n%s", err, w.log, out)
	}
}

type failedStore struct {
	*world
	failure *errs.Error
}

func (f failedStore) Purge(ctx context.Context, req tenancy.StorePurge, each func(context.Context, scope.TenantID) error) (tenancy.StorePurgeReport, error) {
	report, err := f.world.Purge(ctx, req, each)
	report.Stores = append(report.Stores, tenancy.PurgedStore{Connection: "reachable", Failed: f.failure})
	report.Complete = false
	return report, err
}

func TestAnOpenedFailedStoreCannotBeAcknowledged(t *testing.T) {
	w := newWorld()
	cause := errors.New("private driver text")
	failure := errs.Wrap(cause, errs.Unavailable, "tenancy.purge.store_failed")
	out, err := run(t, w, func(d *Dependencies) { d.Tenants = failedStore{w, failure} }, Options{
		Apply: true, NoSnapshot: true, Confirm: "purge old", AcceptUninspected: []string{"reachable"},
	})
	if !errors.Is(err, ErrIncomplete) || !errors.Is(err, cause) || slices.Contains(w.log, "drop central") || slices.Contains(w.log, "retire old") ||
		strings.Contains(out, "not inspected, as acknowledged") || strings.Contains(out, cause.Error()) || !strings.Contains(out, failure.Code) {
		t.Fatalf("reachable failure was acknowledged or exposed: %v, %v\n%s", err, w.log, out)
	}
}

func TestNoStoreOwnerPurgesBothDeclarationsInTheDefaultStore(t *testing.T) {
	w := newWorld()
	w.landlordRows["old_lists"], w.landlordRows["old_items"] = 2, 5
	out, err := run(t, w, func(d *Dependencies) { d.Tenants = nil }, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"})
	if err != nil || len(w.landlordRows) != 0 || !slices.Contains(w.log, "retire old") || !strings.Contains(out, "dropped old_items, old_lists, old_rollups") {
		t.Fatalf("default store skipped scoped tables: %v, %v\n%s", err, w.log, out)
	}
}

func TestPurgersReceiveIndependentNamesAndExactTenantScope(t *testing.T) {
	w := newWorld()
	var seen []scope.TenantID
	out, err := run(t, w, func(d *Dependencies) {
		target := d.Target
		d.Target = func(key string) (Target, bool, error) {
			result, found, err := target(key)
			result.Names = []string{"outside.saved"}
			return result, found, err
		}
		d.Modules = []module.Module{
			purgingModule{Module: purgeDescriptor("first"), work: func(_ context.Context, req module.PurgeRequest) ([]module.PurgeReport, error) {
				req.Names[0] = "mutated"
				return nil, nil
			}},
			purgingModule{Module: purgeDescriptor("second"), work: func(ctx context.Context, req module.PurgeRequest) ([]module.PurgeReport, error) {
				if req.Module != "old" || !slices.Equal(req.Names, []string{"outside.saved"}) || scope.From(ctx).Tenant != req.Tenant {
					t.Fatalf("incorrect purge authority: %+v", req)
				}
				seen = append(seen, req.Tenant)
				return nil, nil
			}},
		}
	}, Options{})
	if err != nil || !slices.Equal(seen, []scope.TenantID{0, 1, 2, 3}) {
		t.Fatalf("scoped callbacks: %v, %v\n%s", seen, err, out)
	}
}

func TestCentralCleanupKeepsPartialReportsAndContinuesOtherOwners(t *testing.T) {
	w := newWorld()
	var applied []string
	cause := errs.New(errs.Unavailable, "notes.purge.unavailable", "")
	out, err := run(t, w, func(d *Dependencies) {
		for _, owner := range []string{"first", "second"} {
			d.Modules = append(d.Modules, purgingModule{Module: purgeDescriptor(owner), work: func(_ context.Context, req module.PurgeRequest) ([]module.PurgeReport, error) {
				if !req.Apply || req.Tenant != 0 {
					return nil, nil
				}
				applied = append(applied, owner)
				reports := []module.PurgeReport{{Key: owner + ".rows", Label: owner, Rows: 2}}
				if owner == "first" {
					return reports, cause
				}
				return reports, nil
			}})
		}
	}, Options{Apply: true, NoSnapshot: true, Confirm: "purge old"})
	if !errors.Is(err, ErrIncomplete) || !errors.Is(err, cause) || !slices.Equal(applied, []string{"first", "second"}) || !strings.Contains(out, "central second deleted: 2") || slices.Contains(w.log, "drop central") {
		t.Fatalf("central continuation lost its safe boundary: %v, %v, %v\n%s", err, applied, w.log, out)
	}
}

type mutatingInspection struct {
	*world
	purged tenancy.StorePurge
}

func (p *mutatingInspection) Inspect(ctx context.Context, req tenancy.StorePurge, each func(context.Context, scope.TenantID) error) (tenancy.StorePurgeReport, error) {
	req.Tables[0], req.Migrations[0], req.AcceptUninspected[0] = "changed_table", "changed_migration", "changed_store"
	return p.world.Inspect(ctx, req, each)
}

func (p *mutatingInspection) Purge(ctx context.Context, req tenancy.StorePurge, each func(context.Context, scope.TenantID) error) (tenancy.StorePurgeReport, error) {
	p.purged = req
	return p.world.Purge(ctx, req, each)
}

func TestInspectionCannotMutateTheFollowingPurgeRequest(t *testing.T) {
	w := newWorld()
	port := &mutatingInspection{world: w}
	out, err := run(t, w, func(d *Dependencies) { d.Tenants = port }, Options{Apply: true, NoSnapshot: true, Confirm: "purge old", AcceptUninspected: []string{"unopened"}})
	if err != nil || !slices.Equal(port.purged.Tables, []string{"old_lists", "old_items"}) || !slices.Equal(port.purged.Migrations, []string{"create_old_tables"}) || !slices.Equal(port.purged.AcceptUninspected, []string{"unopened"}) {
		t.Fatalf("inspection replaced selected authority: %+v, %v\n%s", port.purged, err, out)
	}
}
