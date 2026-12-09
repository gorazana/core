package module

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module/manifest"
)

func TestCheckManifestsStorageOwnership(t *testing.T) {
	for _, tc := range []struct {
		name, firstScope, secondScope, secondKey string
		duplicate                                bool
	}{
		{"distinct existing names", "installation", "scoped", "beta", false},
		{"installation owners", "installation", "installation", "beta", true},
		{"scoped owners", "scoped", "scoped", "beta", true},
		{"owners across scopes", "installation", "scoped", "beta", true},
		{"Core owner", "scoped", "installation", "core", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			alpha := checkedManifest(t, "alpha", `,"storage":{"`+tc.firstScope+`":["users"]}`)
			beta := checkedManifest(t, "beta", `,"storage":{"`+tc.secondScope+`":["users"]}`)
			core := checkedCore(CoreVersion)
			if !tc.duplicate {
				beta.Storage.Scoped = []string{"member_users"}
			}
			metadata := []manifest.Manifest{alpha, beta, core}
			if tc.secondKey == "core" {
				core.Storage.Installation = beta.Storage.Installation
				metadata = []manifest.Manifest{alpha, core}
			}
			before, err := json.Marshal(metadata)
			if err != nil {
				t.Fatal(err)
			}
			want := CheckManifests(metadata, nil)
			if tc.duplicate {
				assertStorageDuplicate(t, want, "users", "alpha,"+tc.secondKey)
			} else if want != nil {
				t.Fatalf("existing physical table names rejected: %v", want)
			}
			after, err := json.Marshal(metadata)
			if err != nil || string(after) != string(before) {
				t.Fatalf("storage check changed declarations: %v", err)
			}
			slices.Reverse(metadata)
			got := CheckManifests(metadata, nil)
			if tc.duplicate && (got == nil || got.Error() != want.Error()) {
				t.Fatalf("input order changed ownership diagnostic: %v then %v", want, got)
			}
			var modules []Module
			for _, m := range metadata {
				modules = append(modules, finalRangeModule{Module: finalModule("unused"), metadata: m})
			}
			registry := NewRegistry(modules...)
			if tc.duplicate {
				assertStorageDuplicate(t, registry.Err(), "users", "alpha,"+tc.secondKey)
				if got := registry.Providers(finalConfig{}); len(got) != 0 {
					t.Fatalf("conflicting table owners returned providers: %v", got)
				}
				assertStorageDuplicate(t, registry.Err(), "users", "alpha,"+tc.secondKey)
				assertStorageDuplicate(t, registry.Finalize(), "users", "alpha,"+tc.secondKey)
			} else if err := registry.Err(); err != nil {
				t.Fatalf("registry rejected existing physical table names: %v", err)
			}
		})
	}
}

func TestCheckManifestsReportsEveryTableAndDistinctOwnerStably(t *testing.T) {
	alpha := checkedManifest(t, "alpha", `,"storage":{"installation":["users","roles"],"scoped":["users"]}`)
	beta := checkedManifest(t, "beta", `,"storage":{"scoped":["roles","users"]}`)
	gamma := checkedManifest(t, "gamma", `,"storage":{"installation":["users"]}`)
	metadata := []manifest.Manifest{gamma, beta, checkedCore(CoreVersion), alpha}
	first := CheckManifests(metadata, nil)
	joined, ok := first.(interface{ Unwrap() []error })
	if !ok || len(joined.Unwrap()) != 2 {
		t.Fatalf("expected one failure for each of two tables: %v", first)
	}
	assertStorageDuplicate(t, joined.Unwrap()[0], "roles", "alpha,beta")
	assertStorageDuplicate(t, joined.Unwrap()[1], "users", "alpha,beta,gamma")
	for range len(metadata) {
		metadata = append(metadata[1:], metadata[0])
		if got := CheckManifests(metadata, nil); got == nil || got.Error() != first.Error() {
			t.Fatalf("input order changed joined diagnostics: %v then %v", first, got)
		}
	}
}

func assertStorageDuplicate(t *testing.T, err error, table, modules string) {
	t.Helper()
	const code = "core.storage.duplicate_table"
	var typed *errs.Error
	if !errors.As(err, &typed) || typed.Code != code || typed.Kind != errs.Invalid {
		t.Fatalf("expected an Invalid table ownership failure: %v", err)
	}
	if !slices.Equal(manifestCodes(err), []string{code}) {
		t.Fatalf("unexpected ownership diagnostics: %v", err)
	}
	if want := map[string]string{"table": table, "modules": modules}; !reflect.DeepEqual(typed.Params, want) {
		t.Fatalf("ownership parameters = %#v, want %#v", typed.Params, want)
	}
	wantFields := []errs.Field{{Path: "modules", Code: code, Message: code}, {Path: "table", Code: code, Message: code}}
	if !slices.Equal(typed.Fields, wantFields) {
		t.Fatalf("ownership fields = %#v, want %#v", typed.Fields, wantFields)
	}
}

// ADR-23 R61.2: core_scoped_migrations is store metadata; no manifest, core's
// included, may list it in either storage list.
func TestCheckManifestsRefusesTheReservedScopedMigrationsTable(t *testing.T) {
	const code = "core.manifest.reserved_table"
	for _, scope := range []string{"scoped", "installation"} {
		for _, owner := range []string{"alpha", "core"} {
			t.Run(scope+"/"+owner, func(t *testing.T) {
				core := checkedCore(CoreVersion)
				metadata := []manifest.Manifest{core}
				if owner == "core" {
					if scope == "scoped" {
						core.Storage.Scoped = []string{"core_scoped_migrations"}
					} else {
						core.Storage.Installation = []string{"core_scoped_migrations"}
					}
					metadata = []manifest.Manifest{core}
				} else {
					metadata = append(metadata, checkedManifest(t, "alpha", `,"storage":{"`+scope+`":["core_scoped_migrations"]}`))
				}
				err := CheckManifests(metadata, nil)
				var typed *errs.Error
				if !errors.As(err, &typed) || typed.Code != code || typed.Kind != errs.Invalid {
					t.Fatalf("CheckManifests = %v; want Invalid %s", err, code)
				}
				if want := map[string]string{"table": "core_scoped_migrations", "module": owner}; !reflect.DeepEqual(typed.Params, want) {
					t.Fatalf("params = %#v; want %#v", typed.Params, want)
				}
			})
		}
	}
}
