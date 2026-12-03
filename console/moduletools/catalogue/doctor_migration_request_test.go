package catalogue

import (
	"bytes"
	"context"
	"slices"
	"testing"

	"github.com/gorazana/core/module"
)

func TestDoctorInspectsMigrationOnlyRetirement(t *testing.T) {
	const signature = "20270101000000_retired_rows"
	for _, tc := range []struct {
		name, state        string
		complete, recorded bool
	}{
		{name: "missing shared placement", state: "unavailable"},
		{name: "recorded migration", state: "passed", complete: true, recorded: true},
		{name: "no retained migration", state: "failed", complete: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inventory := doctorInventory(t)
			inventory.Lock.Retired["old"] = RetiredModule{Migrations: ScopedNames{Tenant: []string{signature}}}
			called := false
			var out bytes.Buffer
			err := runDoctorWithInspector(t.Context(), inventory, commandOptions{json: true}, &out,
				func(_ context.Context, _ string, request module.TableRequest) ([]module.TableObservation, error) {
					called = true
					if len(request.Installation)+len(request.Scoped) != 0 || !slices.Equal(request.ScopedMigrations, []string{signature}) {
						t.Fatalf("migration-only request changed: %#v", request)
					}
					if !tc.complete {
						return nil, nil
					}
					observation := module.TableObservation{Scope: module.ScopedStore, Connection: "shared", Placement: "shared"}
					if tc.recorded {
						observation.Recorded = []string{signature}
					}
					return []module.TableObservation{observation}, nil
				})
			if !called {
				t.Fatal("doctor skipped a nonempty migration-only request")
			}
			result := doctorObservationReviewResult(t, out.Bytes())
			if result.Database.State != tc.state {
				t.Fatalf("database state = %q, want %q: %#v", result.Database.State, tc.state, result.Database)
			}
			if tc.recorded {
				if err != nil || !result.OK || len(result.Database.Observations) != 1 || !slices.Equal(result.Database.Observations[0].Recorded, []string{signature}) {
					t.Fatalf("recorded migration evidence was not retained: result=%#v, err=%v", result, err)
				}
			} else {
				code := "doctor.database_incomplete"
				if tc.complete {
					code = "doctor.retired_empty"
				}
				if err == nil || result.OK || !doctorObservationReviewHasCode(result, code) {
					t.Fatalf("missing migration evidence lost %s: result=%#v, err=%v", code, result, err)
				}
			}
		})
	}
}

func TestDoctorMigrationOnlyRejectsUnrequestedEvidence(t *testing.T) {
	for _, tc := range []struct {
		name        string
		observation module.TableObservation
	}{
		{name: "unrequested installation", observation: module.TableObservation{Scope: module.InstallationStore, Connection: "main", Placement: "installation"}},
		{name: "unrequested table", observation: module.TableObservation{Scope: module.ScopedStore, Connection: "shared", Placement: "shared", Present: []string{"extra_table"}}},
		{name: "unrequested signature", observation: module.TableObservation{Scope: module.ScopedStore, Connection: "shared", Placement: "shared", Recorded: []string{"other_signature"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inventory := doctorInventory(t)
			inventory.Lock.Retired["old"] = RetiredModule{Migrations: ScopedNames{Tenant: []string{"20270101000000_retired_rows"}}}
			var out bytes.Buffer
			err := runDoctorWithInspector(t.Context(), inventory, commandOptions{json: true}, &out,
				func(context.Context, string, module.TableRequest) ([]module.TableObservation, error) {
					return []module.TableObservation{tc.observation}, nil
				})
			result := doctorObservationReviewResult(t, out.Bytes())
			if err == nil || result.OK || !doctorObservationReviewHasCode(result, "doctor.database_unavailable") {
				t.Fatalf("unrequested evidence was accepted: result=%#v, err=%v", result, err)
			}
			if doctorObservationReviewHasCode(result, "doctor.retired_empty") {
				t.Fatal("invalid observations were used to conclude retained data disappeared")
			}
		})
	}
}
