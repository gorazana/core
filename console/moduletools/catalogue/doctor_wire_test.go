package catalogue

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
)

const doctorWireFixture = `{"observations":[{"scope":"scoped","connection":"shared","tenantId":0,"tenantStatus":"","placement":"shared","present":["old_items"],"missing":[],"recorded":[],"error":""}],"error":""}`

func TestDatabaseDoctorRequestRequiresOneStrictDocument(t *testing.T) {
	got, err := ReadDatabaseDoctorRequest(strings.NewReader(`{"installation":[],"scoped":["old_items"],"scopedMigrations":["20270101000000_create_old_items"]}`))
	if err != nil || !reflect.DeepEqual(got, module.TableRequest{Installation: []string{}, Scoped: []string{"old_items"}, ScopedMigrations: []string{"20270101000000_create_old_items"}}) {
		t.Fatalf("request = %#v; %v", got, err)
	}
	for _, raw := range []string{
		`null`, `{}`, `{"Landlord":[],"scoped":[]}`, `{"installation":null,"scoped":[]}`,
		`{"installation":[],"installation":[],"scoped":[]}`, `{"installation":[],"scoped":[],"dsn":"SYNTHETIC_SECRET"}`,
		`{"installation":[],"scoped":["old_items","old_items"]}`, `{"installation":[],"scoped":[""]}`,
		`{"installation":[],"scoped":[]} {}`, `{"installation":[],"scoped":[false]}`,
	} {
		if _, err := ReadDatabaseDoctorRequest(strings.NewReader(raw)); err == nil || strings.Contains(err.Error(), "SYNTHETIC_SECRET") {
			t.Errorf("invalid request accepted or disclosed input: %q; %v", raw, err)
		}
	}
}

func TestDatabaseDoctorResponseRequiresStrictShapeAndValidObservationState(t *testing.T) {
	got, err := decodeDatabaseDoctorResponse(strings.NewReader(doctorWireFixture))
	if err != nil || len(got) != 1 || got[0].Scope != module.ScopedStore || !reflect.DeepEqual(got[0].Present, []string{"old_items"}) {
		t.Fatalf("response = %#v; %v", got, err)
	}
	for name, raw := range map[string]string{
		"null":                   `null`,
		"missing top error":      strings.Replace(doctorWireFixture, `}],"error":""}`, `}]}`, 1),
		"unknown field":          strings.Replace(doctorWireFixture, `"scope":`, `"dsn":"SYNTHETIC_SECRET","scope":`, 1),
		"case variant":           strings.Replace(doctorWireFixture, `"tenantId":`, `"TenantID":`, 1),
		"duplicate field":        strings.Replace(doctorWireFixture, `"scope":`, `"scope":"scoped","scope":`, 1),
		"null observations":      `{"observations":null,"error":""}`,
		"null table array":       strings.Replace(doctorWireFixture, `"missing":[]`, `"missing":null`, 1),
		"trailing document":      doctorWireFixture + `{}`,
		"negative identifier":    strings.Replace(doctorWireFixture, `"tenantId":0`, `"tenantId":-1`, 1),
		"overflow identifier":    strings.Replace(doctorWireFixture, `"tenantId":0`, `"tenantId":18446744073709551616`, 1),
		"fractional identifier":  strings.Replace(doctorWireFixture, `"tenantId":0`, `"tenantId":1.5`, 1),
		"unknown scope":          strings.Replace(doctorWireFixture, `"scope":"scoped"`, `"scope":"unknown"`, 1),
		"wrong placement scope":  strings.Replace(doctorWireFixture, `"placement":"shared"`, `"placement":"installation"`, 1),
		"empty current id":       strings.Replace(doctorWireFixture, `"placement":"shared"`, `"placement":"current"`, 1),
		"shared tenant id":       strings.Replace(doctorWireFixture, `"tenantId":0`, `"tenantId":4`, 1),
		"duplicate present":      strings.Replace(doctorWireFixture, `["old_items"]`, `["old_items","old_items"]`, 1),
		"present and missing":    strings.Replace(doctorWireFixture, `"missing":[]`, `"missing":["old_items"]`, 1),
		"unavailable with facts": strings.Replace(doctorWireFixture, `"error":""}`, `"error":"unavailable"}`, 1),
		"missing recorded":       strings.Replace(doctorWireFixture, `"recorded":[],`, ``, 1),
		"null recorded":          strings.Replace(doctorWireFixture, `"recorded":[]`, `"recorded":null`, 1),
		"duplicate recorded":     strings.Replace(doctorWireFixture, `"recorded":[]`, `"recorded":["m1","m1"]`, 1),
		"unavailable recorded": strings.Replace(strings.Replace(strings.Replace(doctorWireFixture, `"recorded":[]`, `"recorded":["m1"]`, 1),
			`"present":["old_items"]`, `"present":[]`, 1), `"error":""}`, `"error":"unavailable"}`, 1),
		"landlord recorded": strings.Replace(strings.Replace(strings.Replace(doctorWireFixture, `"recorded":[]`, `"recorded":["m1"]`, 1),
			`"scope":"scoped"`, `"scope":"installation"`, 1), `"placement":"shared"`, `"placement":"installation"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := decodeDatabaseDoctorResponse(strings.NewReader(raw)); err == nil || strings.Contains(err.Error(), "SYNTHETIC_SECRET") {
				t.Fatalf("invalid response accepted or disclosed input: %v", err)
			}
		})
	}
}

func TestDatabaseDoctorWirePreservesPartialErrorsAndNormalizesEmptyArrays(t *testing.T) {
	want := []module.TableObservation{
		{Scope: module.InstallationStore, Connection: "central", Placement: "installation", Present: []string{"old_meta"}},
		{Scope: module.ScopedStore, Connection: "archive", Tenant: 12, TenantStatus: "archived", Placement: "cleanup", Err: errs.New(errs.Unavailable, "", "store unavailable")},
	}
	var out bytes.Buffer
	if err := WriteDatabaseDoctorResponse(&out, want, errs.New(errs.Unavailable, "", "enumeration incomplete")); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "null") {
		t.Fatalf("wire contains ambiguous null arrays: %s", out.String())
	}
	got, err := decodeDatabaseDoctorResponse(&out)
	if err == nil || err.Error() != "enumeration incomplete" || len(got) != 2 || got[0].Err != nil || got[1].Err == nil || got[1].Err.Error() != "store unavailable" || len(got[1].Missing) != 0 {
		t.Fatalf("partial result/errors lost: %#v; %v", got, err)
	}
	failure := errors.New("synthetic wire writer failure")
	if err := WriteDatabaseDoctorResponse(commandFailedWriter{failure}, nil, nil); !errors.Is(err, failure) {
		t.Fatalf("writer failure not propagated: %v", err)
	}
	want[1].Missing = []string{"old_items"}
	if err := WriteDatabaseDoctorResponse(io.Discard, want, nil); err == nil {
		t.Fatal("wire writer accepted missing-table claims from an unavailable store")
	}
}

func TestDatabaseDoctorCommandPreservesConfiguredEnvironmentAndExactDispatch(t *testing.T) {
	t.Setenv("GOFLAGS", "-p=2")
	t.Setenv("DB_DATABASE", "synthetic-configured.sqlite")
	t.Setenv("TENANT_SHARED_CONNECTION", "synthetic_shared")
	t.Setenv("APP_ENV", "production")
	root := t.TempDir()
	request := module.TableRequest{Installation: []string{}, Scoped: []string{"old_items"}, ScopedMigrations: []string{"20270101000000_create_old_items"}}
	cmd, err := databaseDoctorCommand(t.Context(), root, request)
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Dir != root || !reflect.DeepEqual(cmd.Args[1:], []string{"run", ".", "artisan", "module:doctor", "--database-stage"}) {
		t.Fatalf("child invocation = %q / %v", cmd.Dir, cmd.Args)
	}
	env := map[string]string{}
	for _, value := range cmd.Env {
		if key, value, ok := strings.Cut(value, "="); ok {
			env[key] = value
		}
	}
	if env["DB_DATABASE"] != "synthetic-configured.sqlite" || env["TENANT_SHARED_CONNECTION"] != "synthetic_shared" || env["APP_ENV"] != "production" || !strings.HasSuffix(env["GOFLAGS"], "-mod=readonly") {
		t.Fatal("doctor child replaced configured inputs or omitted readonly module resolution")
	}
	decoded, err := ReadDatabaseDoctorRequest(cmd.Stdin)
	if err != nil || !reflect.DeepEqual(decoded, request) {
		t.Fatalf("child request = %#v; %v", decoded, err)
	}
	for _, test := range []struct {
		args []string
		want bool
	}{
		{[]string{"app", "artisan", "module:doctor", "--database-stage"}, true},
		{[]string{"app", "artisan", "module:doctor"}, false},
		{[]string{"app", "artisan", "module:doctor", "--database-stage", "--json"}, false},
		{[]string{"app", "artisan", "--no-ansi", "module:doctor", "--database-stage"}, false},
		{[]string{"app", "artisan", "module:check", "--database-stage"}, false},
		{[]string{"app", "module:doctor", "--database-stage"}, false},
	} {
		if got := DatabaseDoctorRequested(test.args); got != test.want {
			t.Errorf("dispatch %v = %v, want %v", test.args, got, test.want)
		}
	}
}

func TestDatabaseDoctorChildFailureNeverIncludesRawStderrAndKeepsValidPartialOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("synthetic child uses a local POSIX shell")
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, partial := range []bool{false, true} {
		script := "#!/bin/sh\nprintf '%s\\n' 'SYNTHETIC_DSN_SECRET' >&2\n"
		if partial {
			script += "printf '%s\\n' '" + doctorWireFixture + "'\n"
		}
		script += "exit 2\n"
		if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		got, err := inspectDoctorDatabase(t.Context(), t.TempDir(), module.TableRequest{Installation: []string{}, Scoped: []string{"old_items"}})
		if err == nil || strings.Contains(err.Error(), "SYNTHETIC_DSN_SECRET") || (len(got) == 1) != partial {
			t.Fatalf("child failure leaked stderr or lost evidence: observations=%d, %v", len(got), err)
		}
	}
}
