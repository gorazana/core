package catalogue

import (
	"bytes"
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
)

func TestDatabaseDoctorUsesNeutralModuleRequest(t *testing.T) {
	raw := `{"installation":["old_metadata"],"scoped":["old_items"],"scopedMigrations":["20270101000000_create_old_items"]}`
	got, err := ReadDatabaseDoctorRequest(strings.NewReader(raw))
	want := module.TableRequest{Installation: []string{"old_metadata"}, Scoped: []string{"old_items"}, ScopedMigrations: []string{"20270101000000_create_old_items"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("neutral module request = %#v; %v, want %#v", got, err, want)
	}
}

func TestDatabaseDoctorPreservesTypedObservationAndFullTenantID(t *testing.T) {
	private := errors.New("SYNTHETIC_PRIVATE_DSN")
	failure := errs.Wrap(private, errs.Unavailable, "fixture.store_unavailable")
	want := []module.TableObservation{
		{Scope: module.InstallationStore, Connection: "default", Placement: "installation", Present: []string{"old_metadata"}},
		{Scope: module.ScopedStore, Connection: "archive", Tenant: ^scope.TenantID(0), TenantStatus: "archived", Placement: "cleanup", Err: failure},
	}
	var out bytes.Buffer
	if err := WriteDatabaseDoctorResponse(&out, want, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), private.Error()) {
		t.Fatalf("wire disclosed a private cause: %s", out.String())
	}
	got, err := decodeDatabaseDoctorResponse(&out)
	if err != nil || len(got) != 2 || got[0].Err != nil || got[1].Tenant != want[1].Tenant || got[1].Scope != module.ScopedStore || got[1].Err == nil || got[1].Err.Error() != failure.Error() {
		t.Fatalf("typed observations or full tenant ID lost: %#v; %v", got, err)
	}
	if got[1].Err.Unwrap() != nil || len(got[1].Present)+len(got[1].Missing)+len(got[1].Recorded) != 0 {
		t.Fatal("unavailable observation gained a private cause or presence claims")
	}
}

func TestDatabaseDoctorMethodErrorsAreSanitizedAndCancellationSurvives(t *testing.T) {
	var typedNil *errs.Error
	for _, test := range []struct {
		name string
		err  error
		text string
	}{
		{"plain private error", errors.New("SYNTHETIC_PRIVATE_DSN"), "database inspection did not complete"},
		{"wrapped private cause", errs.Wrap(errors.New("SYNTHETIC_PRIVATE_DSN"), errs.Unavailable, "fixture.enumeration_incomplete"), "fixture.enumeration_incomplete"},
		{"canceled", context.Canceled, context.Canceled.Error()},
		{"deadline", context.DeadlineExceeded, context.DeadlineExceeded.Error()},
		{"typed nil", typedNil, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := WriteDatabaseDoctorResponse(&out, nil, test.err); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out.String(), "SYNTHETIC_PRIVATE_DSN") {
				t.Fatalf("wire disclosed method error details: %s", out.String())
			}
			got, err := decodeDatabaseDoctorResponse(&out)
			if got == nil || doctorErrorMessage(err) != test.text {
				t.Fatalf("method result = %#v; %v, want %q", got, err, test.text)
			}
			if (test.err == context.Canceled || test.err == context.DeadlineExceeded) && !errors.Is(err, test.err) {
				t.Fatalf("cancellation identity lost: %v", err)
			}
		})
	}
}

func TestDatabaseDoctorRejectsInvalidStoreScopes(t *testing.T) {
	for _, storeScope := range []module.StoreScope{0, 3, 255} {
		result := module.TableObservation{Scope: storeScope, Connection: "default", Placement: "installation", Present: []string{"old_metadata"}}
		if err := WriteDatabaseDoctorResponse(io.Discard, []module.TableObservation{result}, nil); err == nil {
			t.Fatalf("unknown store scope %d accepted", storeScope)
		}
	}
}

func TestDatabaseDoctorRejectsRemovedRequestShape(t *testing.T) {
	for _, raw := range []string{
		`{"landlord":[],"tenant":[],"tenantMigrations":[]}`,
		`{"installation":[],"scoped":[],"scopedMigrations":[],"landlord":[]}`,
	} {
		if _, err := ReadDatabaseDoctorRequest(strings.NewReader(raw)); err == nil {
			t.Fatalf("removed request shape accepted: %s", raw)
		}
	}
}
