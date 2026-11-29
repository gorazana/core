package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	corecontracts "github.com/gorazana/core/contracts"
)

func TestDoctorAggregatesRetiredRequestsAndPreservesSourceAssociations(t *testing.T) {
	inventory := doctorInventory(t)
	inventory.Lock.Retired = map[string]RetiredModule{
		"zeta":  {Tables: ScopedNames{Landlord: []string{"a_meta"}, Tenant: []string{"common_items"}}},
		"alpha": {Tables: ScopedNames{Landlord: []string{"z_meta"}, Tenant: []string{"old_items", "common_items"}}},
	}
	want := corecontracts.RetainedTableRequest{Landlord: []string{"a_meta", "z_meta"}, Tenant: []string{"common_items", "old_items"}, TenantMigrations: []string{}}
	calls := 0
	inspect := func(_ context.Context, root string, request corecontracts.RetainedTableRequest) ([]corecontracts.RetainedTableResult, error) {
		calls++
		if root != inventory.Root || !reflect.DeepEqual(request, want) {
			t.Fatalf("inspection request = %q / %#v", root, request)
		}
		return []corecontracts.RetainedTableResult{
			{Scope: "landlord", Connection: "central", Placement: "landlord", Present: request.Landlord},
			{Scope: "tenant", Connection: "shared", Placement: "shared", Present: request.Tenant},
		}, nil
	}
	var out bytes.Buffer
	if err := runDoctorWithInspector(t.Context(), inventory, commandOptions{json: true}, &out, inspect); err != nil {
		t.Fatal(err)
	}
	got := decodeDoctorTestResult(t, &out)
	if calls != 1 || !got.OK || got.Database.State != "passed" || len(got.Database.Observations) != 2 {
		t.Fatalf("doctor evidence = %#v; calls=%d", got, calls)
	}
	wantSources := []doctorTableSource{
		{Scope: "landlord", Table: "a_meta", Modules: []string{"zeta"}},
		{Scope: "landlord", Table: "z_meta", Modules: []string{"alpha"}},
		{Scope: "tenant", Table: "common_items", Modules: []string{"alpha", "zeta"}},
		{Scope: "tenant", Table: "old_items", Modules: []string{"alpha"}},
	}
	if !reflect.DeepEqual(got.Database.Sources, wantSources) || !strings.Contains(got.Database.Limitation, "point-in-time") {
		t.Fatalf("lost source associations or observation limits: %#v", got.Database)
	}
}

func TestDoctorSkipsDatabaseWithoutRetainedTablesAndKeepsSourceFailures(t *testing.T) {
	for _, brokenSource := range []bool{false, true} {
		inventory := doctorInventory(t)
		inventory.Lock.Retired["empty"] = RetiredModule{Tables: ScopedNames{Landlord: []string{}, Tenant: []string{}}}
		if brokenSource {
			inventory.Diagnostics = []Diagnostic{{Code: "inventory.activation.missing", Module: "alpha", Message: "not activated"}}
		}
		var out bytes.Buffer
		err := runDoctorWithInspector(t.Context(), inventory, commandOptions{json: true}, &out,
			func(context.Context, string, corecontracts.RetainedTableRequest) ([]corecontracts.RetainedTableResult, error) {
				t.Fatal("doctor launched a child without retained tables")
				return nil, nil
			})
		got := decodeDoctorTestResult(t, &out)
		if got.Database.State != "not_required" || got.OK == brokenSource || (err != nil) != brokenSource {
			t.Fatalf("source failure/database requirement conflated: %#v; %v", got, err)
		}
		if got.Database.Observations == nil || got.Database.Sources == nil || got.Database.Diagnostics == nil || got.Diagnostics == nil {
			t.Fatal("doctor output contains null evidence arrays")
		}
	}
}

func TestDoctorReportsRecordedSourceChangesWithoutForbiddingCustomization(t *testing.T) {
	inventory := doctorInventory(t)
	inventory.Installed = []InventoryEntry{{Key: "alpha", Path: "modules/records/alpha", ChangedFiles: []string{"module.go"}, MissingFiles: []string{"README.md"}}}
	var out bytes.Buffer
	if err := runDoctorWithInspector(t.Context(), inventory, commandOptions{json: true}, &out, nil); err != nil {
		t.Fatal(err)
	}
	got := decodeDoctorTestResult(t, &out)
	want := []doctorSourceChange{
		{Module: "alpha", Path: "modules/records/alpha/README.md", State: "missing"},
		{Module: "alpha", Path: "modules/records/alpha/module.go", State: "modified"},
	}
	if !got.OK || !reflect.DeepEqual(got.SourceChanges, want) {
		t.Fatalf("local source baseline evidence = %#v", got)
	}
}

func TestDoctorDoesNotTreatUnknownRequirementsOrUnavailableStoresAsMissing(t *testing.T) {
	t.Run("invalid lock", func(t *testing.T) {
		inventory := doctorInventory(t)
		inventory.Lock = nil
		inventory.Diagnostics = []Diagnostic{{Code: "inventory.lock", Message: "invalid lock"}}
		var out bytes.Buffer
		err := runDoctorWithInspector(t.Context(), inventory, commandOptions{json: true}, &out, nil)
		got := decodeDoctorTestResult(t, &out)
		if err == nil || got.OK || got.Database.State != "unavailable" || len(got.Database.Observations) != 0 {
			t.Fatalf("unknown retired requirements were treated as verified: %#v; %v", got, err)
		}
	})
	for _, test := range []struct {
		name, state, code string
		result            corecontracts.RetainedTableResult
	}{
		{"unavailable", "unavailable", "doctor.database_unavailable", corecontracts.RetainedTableResult{Scope: "tenant", Connection: "shared", Placement: "shared", Err: errors.New("store cannot be inspected")}},
		// A store holding only part of a module's tables has lost retained data.
		{"actually missing", "failed", "doctor.table_missing", corecontracts.RetainedTableResult{Scope: "tenant", Connection: "shared", Placement: "shared", Present: []string{"old_lists"}, Missing: []string{"old_items"}}},
		// No store holds anything: the retired record itself is stale.
		{"nothing retained", "failed", "doctor.retired_empty", corecontracts.RetainedTableResult{Scope: "tenant", Connection: "shared", Placement: "shared", Missing: []string{"old_items", "old_lists"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			inventory := doctorInventory(t)
			inventory.Lock.Retired["old"] = RetiredModule{Tables: ScopedNames{Tenant: []string{"old_lists", "old_items"}}}
			var out bytes.Buffer
			err := runDoctorWithInspector(t.Context(), inventory, commandOptions{json: true}, &out,
				func(context.Context, string, corecontracts.RetainedTableRequest) ([]corecontracts.RetainedTableResult, error) {
					return []corecontracts.RetainedTableResult{test.result}, nil
				})
			got := decodeDoctorTestResult(t, &out)
			if err == nil || got.OK || got.Database.State != test.state || len(got.Database.Observations) != 1 {
				t.Fatalf("incorrect availability evidence: %#v; %v", got, err)
			}
			assertDoctorCode(t, got.Database.Diagnostics, test.code)
			if test.result.Err != nil && len(got.Database.Observations[0].Missing) != 0 {
				t.Fatal("an unavailable store was reported as missing retained tables")
			}
			if test.result.Err == nil {
				for _, diagnostic := range got.Database.Diagnostics {
					if diagnostic.Code == "doctor.table_missing" && (diagnostic.Module != "old" || !strings.Contains(diagnostic.Message, "old_items")) {
						t.Fatalf("missing-table drift lost its retired owner: %#v", diagnostic)
					}
				}
			}
		})
	}
}

// A store created after the module was removed never held its tables, and a
// purged store has dropped them together. Neither is lost data while another
// store still retains the module's tables.
func TestDoctorAcceptsStoresThatNeverHeldARetiredModule(t *testing.T) {
	inventory := doctorInventory(t)
	inventory.Lock.Retired["old"] = RetiredModule{Tables: ScopedNames{Tenant: []string{"old_lists", "old_items"}}}
	var out bytes.Buffer
	err := runDoctorWithInspector(t.Context(), inventory, commandOptions{json: true}, &out,
		func(context.Context, string, corecontracts.RetainedTableRequest) ([]corecontracts.RetainedTableResult, error) {
			return []corecontracts.RetainedTableResult{
				{Scope: "tenant", Connection: "shared", Placement: "shared", Present: []string{"old_items", "old_lists"}},
				{Scope: "tenant", Connection: "tdb_new", TenantID: 9, TenantStatus: "active", Placement: "current", Missing: []string{"old_items", "old_lists"}},
			}, nil
		})
	got := decodeDoctorTestResult(t, &out)
	if err != nil || !got.OK || got.Database.State != "passed" || len(got.Database.Diagnostics) != 0 || len(got.Database.Observations) != 2 {
		t.Fatalf("a store without the retired module was reported as a problem: %#v; %v", got, err)
	}
	if missing := got.Database.Observations[1].Missing; len(missing) != 2 {
		t.Fatalf("the absence was not kept as evidence: %#v", got.Database.Observations)
	}
}

// P5: a store that still records a retired module's migration once held its
// tables. Losing all of them, or the only one of a single-table module, is
// reported; a store with neither tables nor record is still accepted.
func TestDoctorReadsTenantMigrationsAsEvidenceOfLoss(t *testing.T) {
	inventory := doctorInventory(t)
	inventory.Lock.Retired["old"] = RetiredModule{Tables: ScopedNames{Tenant: []string{"old_lists", "old_items"}},
		Migrations: ScopedNames{Tenant: []string{"20270101000000_create_old_tables"}}}
	inventory.Lock.Retired["solo"] = RetiredModule{Tables: ScopedNames{Tenant: []string{"solo_rows"}},
		Migrations: ScopedNames{Tenant: []string{"20270101000000_create_solo_rows"}}}
	var request corecontracts.RetainedTableRequest
	var out bytes.Buffer
	err := runDoctorWithInspector(t.Context(), inventory, commandOptions{json: true}, &out,
		func(_ context.Context, _ string, got corecontracts.RetainedTableRequest) ([]corecontracts.RetainedTableResult, error) {
			request = got
			return []corecontracts.RetainedTableResult{
				{Scope: "tenant", Connection: "shared", Placement: "shared", Present: []string{"old_items", "old_lists", "solo_rows"}},
				// Lost everything of both modules but still records their migrations.
				{Scope: "tenant", Connection: "tdb_lost", TenantID: 4, TenantStatus: "active", Placement: "current",
					Missing: []string{"old_items", "old_lists", "solo_rows"}, Recorded: []string{"20270101000000_create_old_tables", "20270101000000_create_solo_rows"}},
				// Created after the removal: no tables, no record.
				{Scope: "tenant", Connection: "tdb_new", TenantID: 9, TenantStatus: "active", Placement: "current",
					Missing: []string{"old_items", "old_lists", "solo_rows"}, Recorded: []string{}},
			}, nil
		})
	if !reflect.DeepEqual(request.TenantMigrations, []string{"20270101000000_create_old_tables", "20270101000000_create_solo_rows"}) {
		t.Fatalf("request = %#v", request)
	}
	got := decodeDoctorTestResult(t, &out)
	if err == nil || got.OK || got.Database.State != "failed" {
		t.Fatalf("total loss was not reported: %#v; %v", got.Database, err)
	}
	var lost []string
	for _, diagnostic := range got.Database.Diagnostics {
		if diagnostic.Code != "doctor.table_missing" || !strings.Contains(diagnostic.Message, "tdb_lost") {
			t.Fatalf("unexpected diagnostic %#v", diagnostic)
		}
		lost = append(lost, diagnostic.Module)
	}
	if !reflect.DeepEqual(lost, []string{"old", "old", "solo"}) {
		t.Fatalf("lost tables reported for %v", lost)
	}
}

func TestDoctorPreservesPartialObservationsAndAllPlacementAssociations(t *testing.T) {
	inventory := doctorInventory(t)
	inventory.Lock.Retired["old"] = RetiredModule{Tables: ScopedNames{Tenant: []string{"old_lists", "old_items"}}}
	both := []string{"old_items", "old_lists"}
	results := []corecontracts.RetainedTableResult{
		{Scope: "tenant", Connection: "shared", Placement: "shared", Present: both},
		{Scope: "tenant", Connection: "archive", TenantID: 7, TenantStatus: "archived", Placement: "current", Present: both},
		{Scope: "tenant", Connection: "target", TenantID: 7, TenantStatus: "archived", Placement: "pending", Err: errors.New("store cannot be inspected")},
		{Scope: "tenant", Connection: "prior", TenantID: 7, TenantStatus: "archived", Placement: "cleanup", Present: []string{"old_lists"}, Missing: []string{"old_items"}},
	}
	var out bytes.Buffer
	err := runDoctorWithInspector(t.Context(), inventory, commandOptions{json: true}, &out,
		func(context.Context, string, corecontracts.RetainedTableRequest) ([]corecontracts.RetainedTableResult, error) {
			return results, errors.New("tenant placement enumeration was incomplete")
		})
	got := decodeDoctorTestResult(t, &out)
	if err == nil || got.OK || got.Database.State != "partial" || len(got.Database.Observations) != 4 {
		t.Fatalf("partial observations discarded: %#v; %v", got, err)
	}
	seen := map[string]bool{}
	for _, result := range got.Database.Observations {
		seen[result.Placement] = true
		if result.Placement != "shared" && (result.TenantID != 7 || result.TenantStatus != "archived") {
			t.Fatalf("archived tenant association lost: %#v", result)
		}
	}
	if len(seen) != 4 {
		t.Fatalf("placement roles collapsed: %#v", seen)
	}
	assertDoctorCode(t, got.Database.Diagnostics, "doctor.database_incomplete")
	assertDoctorCode(t, got.Database.Diagnostics, "doctor.database_unavailable")
	assertDoctorCode(t, got.Database.Diagnostics, "doctor.table_missing")
}

func TestDoctorRejectsIncompleteSuccessAndPropagatesWriterAndContextFailure(t *testing.T) {
	inventory := doctorInventory(t)
	inventory.Lock.Retired["old"] = RetiredModule{Tables: ScopedNames{Tenant: []string{"old_items"}}}
	var out bytes.Buffer
	err := runDoctorWithInspector(t.Context(), inventory, commandOptions{json: true}, &out,
		func(context.Context, string, corecontracts.RetainedTableRequest) ([]corecontracts.RetainedTableResult, error) {
			return []corecontracts.RetainedTableResult{}, nil
		})
	got := decodeDoctorTestResult(t, &out)
	if err == nil || got.OK || got.Database.State != "unavailable" {
		t.Fatalf("empty inspection was reported as success: %#v; %v", got, err)
	}
	failure := errors.New("synthetic doctor writer failure")
	if err := runDoctorWithInspector(t.Context(), doctorInventory(t), commandOptions{json: true}, commandFailedWriter{failure}, nil); !errors.Is(err, failure) {
		t.Fatalf("writer error not preserved: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := runDoctorWithInspector(ctx, inventory, commandOptions{}, io.Discard, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("context error not preserved: %v", err)
	}
}

func doctorInventory(t *testing.T) Inventory {
	t.Helper()
	return Inventory{Root: t.TempDir(), Lock: &Lock{Retired: map[string]RetiredModule{}}, Installed: []InventoryEntry{}, Diagnostics: []Diagnostic{}}
}

func decodeDoctorTestResult(t *testing.T, out *bytes.Buffer) doctorResult {
	t.Helper()
	var result doctorResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("doctor output is not JSON: %v; %q", err, out.String())
	}
	return result
}

func assertDoctorCode(t *testing.T, diagnostics []Diagnostic, code string) {
	t.Helper()
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == code {
			return
		}
	}
	t.Fatalf("missing %s diagnostic: %#v", code, diagnostics)
}

// Review finding 1: an interrupted module command is reported.
func TestDoctorReportsAnInterruptedModuleCommand(t *testing.T) {
	inventory := doctorInventory(t)
	stage := inventory.Root + "/modules/.module-stage-1"
	if err := os.MkdirAll(stage, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stage+"/"+InterruptedJournal, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runDoctor(t.Context(), inventory, commandOptions{json: true}, &out); err == nil {
		t.Fatal("an interrupted command passed the doctor")
	}
	if got := decodeDoctorTestResult(t, &out); !slices.ContainsFunc(got.Diagnostics, func(d Diagnostic) bool { return d.Code == "doctor.interrupted_change" }) {
		t.Fatalf("diagnostics = %+v", got.Diagnostics)
	}
}
