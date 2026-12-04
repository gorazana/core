package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
)

func TestDoctorObservationReviewRequiresCompletePlacementsForRetiredEmpty(t *testing.T) {
	for _, tc := range []struct {
		name, state                string
		tables                     ScopedNames
		observed                   []module.TableObservation
		retiredEmpty, tableMissing bool
	}{
		{
			name: "empty installation success", state: "unavailable",
			tables: ScopedNames{Installation: []string{"old_meta"}},
		},
		{
			name: "empty scoped success", state: "unavailable",
			tables: ScopedNames{Tenant: []string{"old_rows"}},
		},
		{
			name: "installation placement omitted", state: "partial",
			tables: ScopedNames{Installation: []string{"old_meta"}, Tenant: []string{"old_rows"}},
			observed: []module.TableObservation{
				{Scope: module.ScopedStore, Connection: "shared", Placement: "shared", Missing: []string{"old_rows"}},
			},
		},
		{
			name: "shared placement omitted with direct missing evidence", state: "partial", tableMissing: true,
			tables: ScopedNames{Installation: []string{"old_meta"}, Tenant: []string{"old_rows"}},
			observed: []module.TableObservation{
				{Scope: module.InstallationStore, Connection: "central", Placement: "installation", Missing: []string{"old_meta"}},
			},
		},
		{
			name: "archived tenant does not substitute for shared placement", state: "partial",
			tables: ScopedNames{Tenant: []string{"old_rows"}},
			observed: []module.TableObservation{
				{Scope: module.ScopedStore, Connection: "archive", Tenant: 7, TenantStatus: "archived", Placement: "current", Missing: []string{"old_rows"}},
			},
		},
		{
			name: "complete absence remains conclusive", state: "failed", retiredEmpty: true,
			tables: ScopedNames{Tenant: []string{"old_rows"}},
			observed: []module.TableObservation{
				{Scope: module.ScopedStore, Connection: "shared", Placement: "shared", Missing: []string{"old_rows"}},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inventory := Inventory{
				Root: t.TempDir(),
				Lock: &Lock{Retired: map[string]RetiredModule{"old": {Tables: tc.tables}}},
			}
			var out bytes.Buffer
			err := runDoctorWithInspector(t.Context(), inventory, commandOptions{json: true}, &out,
				func(context.Context, string, module.TableRequest) ([]module.TableObservation, error) {
					return tc.observed, nil
				})
			result := doctorObservationReviewResult(t, out.Bytes())
			if err == nil || result.OK || result.Database.State != tc.state {
				t.Fatalf("inspection state = %s, ok=%v, err=%v; want %s with a failing command", result.Database.State, result.OK, err, tc.state)
			}
			if len(result.Database.Observations) != len(tc.observed) {
				t.Fatalf("partial observations were discarded: %#v", result.Database.Observations)
			}
			if got := doctorObservationReviewHasCode(result, "doctor.retired_empty"); got != tc.retiredEmpty {
				t.Errorf("retired_empty = %v, want %v; incomplete placement coverage cannot prove retained data disappeared: %#v", got, tc.retiredEmpty, result.Database.Diagnostics)
			}
			if got := doctorObservationReviewHasCode(result, "doctor.table_missing"); got != tc.tableMissing {
				t.Errorf("direct missing-table evidence = %v, want %v: %#v", got, tc.tableMissing, result.Database.Diagnostics)
			}
			if !tc.retiredEmpty && !doctorObservationReviewHasCode(result, "doctor.database_incomplete") {
				t.Errorf("omitted required placement was not reported as incomplete: %#v", result.Database.Diagnostics)
			}
		})
	}
}

func TestDoctorObservationReviewKeepsCancellationAndPlacementEvidence(t *testing.T) {
	for _, sentinel := range []error{context.Canceled, context.DeadlineExceeded} {
		t.Run(sentinel.Error(), func(t *testing.T) {
			const secret = "synthetic-private-driver-credential"
			const migration = "20270101000000_old_rows"
			inventory := Inventory{
				Root: t.TempDir(),
				Lock: &Lock{Retired: map[string]RetiredModule{"old": {
					Tables:     ScopedNames{Installation: []string{"old_meta"}, Tenant: []string{"old_rows", "old_lists"}},
					Migrations: ScopedNames{Tenant: []string{migration}},
				}}},
			}
			observed := []module.TableObservation{
				{Scope: module.ScopedStore, Connection: "cleanup_store", Tenant: 7, TenantStatus: "archived", Placement: "cleanup",
					Present: []string{"old_lists"}, Missing: []string{"old_rows"}, Recorded: []string{migration}},
				{Scope: module.ScopedStore, Connection: "pending_store", Tenant: 7, TenantStatus: "archived", Placement: "pending",
					Err: errs.Wrap(errors.New(secret), errs.Unavailable, "store.unavailable")},
				{Scope: module.ScopedStore, Connection: "current_store", Tenant: 7, TenantStatus: "archived", Placement: "current",
					Present: []string{"old_rows", "old_lists"}, Recorded: []string{migration}},
				{Scope: module.ScopedStore, Connection: "shared", Placement: "shared", Missing: []string{"old_rows", "old_lists"}},
				{Scope: module.InstallationStore, Connection: "central", Placement: "installation", Present: []string{"old_meta"}},
			}
			before, err := json.Marshal(observed)
			if err != nil {
				t.Fatal(err)
			}
			var wire bytes.Buffer
			if err := WriteDatabaseDoctorResponse(&wire, observed, errors.Join(sentinel, errors.New(secret))); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(wire.String(), secret) {
				t.Fatal("the protocol exposed a raw method or per-store private cause")
			}
			decoded, inspectionErr := decodeDatabaseDoctorResponse(&wire)
			if !errors.Is(inspectionErr, sentinel) {
				t.Fatalf("wire lost cancellation identity: %v", inspectionErr)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var out bytes.Buffer
			err = runDoctorWithInspector(ctx, inventory, commandOptions{json: true}, &out,
				func(context.Context, string, module.TableRequest) ([]module.TableObservation, error) {
					if sentinel == context.Canceled {
						cancel() // Cancellation occurs after the command starts inspecting.
					}
					return decoded, inspectionErr
				})
			if !errors.Is(err, sentinel) {
				t.Errorf("doctor command lost the inspection cancellation: %v; want errors.Is(..., %v)", err, sentinel)
			}
			result := doctorObservationReviewResult(t, out.Bytes())
			if result.OK || result.Database.State != "partial" || len(result.Database.Observations) != len(observed) {
				t.Fatalf("partial inspection evidence was lost: %#v", result.Database)
			}
			if strings.Contains(out.String(), secret) || err != nil && strings.Contains(err.Error(), secret) {
				t.Fatal("doctor output or returned error exposed a raw private cause")
			}
			wantPlacements := []string{"installation", "shared", "current", "pending", "cleanup"}
			var placements []string
			for _, observation := range result.Database.Observations {
				placements = append(placements, observation.Placement)
				if observation.TenantID != 0 && (observation.TenantID != 7 || observation.TenantStatus != "archived") {
					t.Errorf("archived tenant association changed: %#v", observation)
				}
				if observation.Placement == "pending" && (observation.Error != "store.unavailable" || len(observation.Present)+len(observation.Missing)+len(observation.Recorded) != 0) {
					t.Errorf("unavailable pending placement gained table claims: %#v", observation)
				}
				if observation.Placement == "cleanup" && !slices.Equal(observation.Recorded, []string{migration}) {
					t.Errorf("cleanup migration evidence was lost: %#v", observation)
				}
			}
			if !reflect.DeepEqual(placements, wantPlacements) {
				t.Errorf("placement associations collapsed or changed order: %v", placements)
			}
			for _, code := range []string{"doctor.database_incomplete", "doctor.database_unavailable", "doctor.table_missing"} {
				if !doctorObservationReviewHasCode(result, code) {
					t.Errorf("partial evidence lost %s: %#v", code, result.Database.Diagnostics)
				}
			}
			if doctorObservationReviewHasCode(result, "doctor.retired_empty") {
				t.Error("interrupted enumeration claimed that retained data disappeared")
			}
			after, err := json.Marshal(observed)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("the diagnostic protocol mutated the inspector's observations: %v", err)
			}
		})
	}
}

func doctorObservationReviewResult(t *testing.T, data []byte) doctorResult {
	t.Helper()
	var result doctorResult
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("doctor did not emit its result: %v", err)
	}
	return result
}

func doctorObservationReviewHasCode(result doctorResult, code string) bool {
	return slices.ContainsFunc(result.Database.Diagnostics, func(d Diagnostic) bool { return d.Code == code })
}
