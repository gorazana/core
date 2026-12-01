package module

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func requireValidationMessages(t *testing.T, err error, messages ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("invalid registry was accepted")
	}
	for _, message := range messages {
		if !strings.Contains(err.Error(), message) {
			t.Errorf("validation error %q does not report %q", err, message)
		}
	}
}

func TestValidateCollectsRegistrationAndStructuralErrors(t *testing.T) {
	r := New("core", "core", "")
	r.Routes("missing", func() {})
	r.Migrations("core", MigrationPhase(7), migration("first"), migration("first"), migration(""))
	r.Seeders("core", SeedPhase(8), seed("first"), seed("first"), seed(""))
	r.Commands("core", command{name: "first:run"}, command{name: "first:run"}, command{})
	sentinel := errors.New("synthetic registration failure")
	r.errors = append(r.errors, sentinel)
	before := append([]error(nil), r.errors...)
	err := r.Validate()
	requireValidationMessages(t, err,
		`duplicate module "core"`, `empty module owner`, `unknown module owner "missing"`,
		`invalid migration phase 7`, `invalid seed phase 8`,
		`empty or duplicate migration signature "first"`, `empty or duplicate migration signature ""`,
		`empty or duplicate seeder signature "first"`, `empty or duplicate seeder signature ""`,
		`empty or duplicate command signature "first:run"`, `empty or duplicate command signature ""`,
	)
	if !errors.Is(err, sentinel) {
		t.Error("joined validation lost the original registration cause")
	}
	for i := 0; i < 5; i++ {
		if again := r.Validate(); again == nil || again.Error() != err.Error() {
			t.Fatalf("repeated validation changed its diagnostics: %v", again)
		}
	}
	if !reflect.DeepEqual(r.errors, before) {
		t.Fatal("validation accumulated diagnostics in registration state")
	}
}

func TestValidateRetainsSingleErrorText(t *testing.T) {
	if err := New("core").Validate(); err != nil {
		t.Fatalf("valid registry failed: %v", err)
	}
	if err := New("core", "core").Validate(); err == nil || err.Error() != `duplicate module "core"` {
		t.Fatalf("single diagnostic changed: %v", err)
	}
}

func TestValidateCollectsDescriptorOwnershipErrors(t *testing.T) {
	r := ownershipRegistry()
	d := r.descriptors["alpha"]
	d.Providers = []ProviderSnapshot{{Bindings: []string{"other.first", "other.second"}}}
	d.Metadata.Launcher = []string{"foreign-first", "foreign-second"}
	r.descriptors["alpha"] = d
	err := r.Validate()
	requireValidationMessages(t, err, `binding "other.first"`, `binding "other.second"`,
		`launcher "foreign-first"`, `launcher "foreign-second"`)
	if again := r.Validate(); again == nil || again.Error() != err.Error() {
		t.Fatalf("ownership diagnostics changed on repetition: %v", again)
	}
}

func TestValidateCollectsRouteOwnershipErrors(t *testing.T) {
	r := routeOwnershipRegistry(Definition{Key: "alpha", StaticAssets: []string{"/other/first", "/other/second"}})
	recordOwnershipRoute(r, "alpha", "GET", "/other/third")
	recordOwnershipRoute(r, "alpha", "GET", "/other/fourth")
	requireValidationMessages(t, r.Validate(),
		`route "/other/third"`, `route "/other/fourth"`,
		`static asset prefix "/other/first"`, `static asset prefix "/other/second"`)
}

func TestValidateCollectsRetainedRecordErrors(t *testing.T) {
	r := New("core")
	r.RetiredTables(
		RetiredModule{Key: "alpha", Tables: RetiredNames{Tenant: []string{"Invalid First", "Invalid Second"}}, Names: []string{"first", "first", "second", "second"}},
		RetiredModule{Key: "beta", Migrations: RetiredNames{Tenant: []string{"one", "one", "two", "two"}}},
	)
	r.PurgedTables("Invalid Third", "Invalid Fourth")
	requireValidationMessages(t, r.Validate(), `invalid table "Invalid First"`, `invalid table "Invalid Second"`,
		`repeated registry name "first"`, `repeated registry name "second"`,
		`repeated migration "one"`, `repeated migration "two"`,
		`purged table "Invalid Third"`, `purged table "Invalid Fourth"`)
}
