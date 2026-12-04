package catalogue

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

const sourceLock = `{
  "schema": 1,
  "source": {"url": "https://github.com/elcomware/enterprise-starter.git", "ref": "8ad70ebe8b7454a77c4c013d9c1dc28e5dce3f9d"},
  "modulePath": "example.test/product",
  "modules": {
    "alpha": {"origin": "base", "version": "1.0.0", "group": "records", "from": "modules/records/alpha", "files": {"module.go": "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"}},
    "beta": {"origin": "catalogue", "version": "1.2.0", "group": "work", "from": "catalogue/records/beta", "installedAt": "2026-11-18"},
    "local_notes": {"origin": "local"}
  },
  "retired": {
    "retired_notes": {"removedAt": "2026-10-31", "tables": {"landlord": [], "tenant": ["retired_notes_items"]}, "migrations": {"landlord": [], "tenant": ["20260101000000_create_retired_notes_items"]}}
  }
}`

func TestDecodeLockPreservesSourceAndModuleProvenance(t *testing.T) {
	lock, err := DecodeLock(strings.NewReader(sourceLock))
	if err != nil {
		t.Fatal(err)
	}
	want := Lock{
		Schema:     1,
		Source:     LockSource{URL: "https://github.com/elcomware/enterprise-starter.git", Ref: "8ad70ebe8b7454a77c4c013d9c1dc28e5dce3f9d"},
		ModulePath: "example.test/product",
		Modules: map[string]LockedModule{
			"alpha":       {Origin: "base", Version: "1.0.0", Group: "records", From: "modules/records/alpha", Files: map[string]string{"module.go": "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"}},
			"beta":        {Origin: "catalogue", Version: "1.2.0", Group: "work", From: "catalogue/records/beta", InstalledAt: "2026-11-18"},
			"local_notes": {Origin: "local"},
		},
		Retired: map[string]RetiredModule{
			"retired_notes": {RemovedAt: "2026-10-31", Tables: ScopedNames{Installation: []string{}, Tenant: []string{"retired_notes_items"}}, Migrations: ScopedNames{Installation: []string{}, Tenant: []string{"20260101000000_create_retired_notes_items"}}},
		},
	}
	if !reflect.DeepEqual(lock, want) {
		t.Fatalf("decoded lock differs:\n got: %#v\nwant: %#v", lock, want)
	}
	if err := lock.Validate(); err != nil {
		t.Fatalf("valid decoded lock rejected: %v", err)
	}
	encoded, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	again, err := DecodeLock(strings.NewReader(string(encoded)))
	if err != nil || !reflect.DeepEqual(again, want) {
		t.Fatalf("lock round-trip lost provenance: %#v, %v", again, err)
	}
}

func TestDecodeLockAllowsMinimalLocalAndEmptyMaps(t *testing.T) {
	for _, modules := range []string{
		`{}`,
		`{"notes":{"origin":"local"}}`,
		`{"notes":{"origin":"local","group":""}}`,
		`{"notes":{"origin":"local","group":"records"}}`,
		`{"notes":{"origin":"local","version":"0.1.0","files":{}}}`,
	} {
		t.Run(modules, func(t *testing.T) {
			input := `{"schema":1,"source":{"url":"git@github.com:elcomware/enterprise-starter.git","ref":"v1.0.0"},"modulePath":"product","modules":` + modules + `,"retired":{}}`
			lock, err := DecodeLock(strings.NewReader(input))
			if err != nil {
				t.Fatal(err)
			}
			if lock.Modules == nil || lock.Retired == nil {
				t.Fatal("empty lock collections must remain objects")
			}
			if err := lock.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLockKeepsAnExplicitlyEmptyFileBaseline(t *testing.T) {
	input := strings.Replace(sourceLock, `"files": {"module.go": "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"}`, `"files": {}`, 1)
	lock, err := DecodeLock(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"files":{}`) {
		t.Fatalf("explicit empty file baseline was omitted: %s", encoded)
	}
	again, err := DecodeLock(strings.NewReader(string(encoded)))
	if err != nil || again.Modules["alpha"].Files == nil {
		t.Fatalf("empty file baseline did not survive round-trip: %#v, %v", again, err)
	}
}

func TestDecodeLockRejectsAmbiguousJSON(t *testing.T) {
	replace := func(old, replacement string) string {
		t.Helper()
		if !strings.Contains(sourceLock, old) {
			t.Fatalf("fixture does not contain %q", old)
		}
		return strings.Replace(sourceLock, old, replacement, 1)
	}
	cases := map[string]string{
		"empty":                  "",
		"null":                   "null",
		"array":                  "[]",
		"truncated":              strings.TrimSuffix(sourceLock, "}"),
		"second document":        sourceLock + ` {}`,
		"trailing garbage":       sourceLock + ` broken`,
		"unknown field":          replace(`"schema": 1`, `"schema": 1, "future": true`),
		"case variant":           replace(`"modulePath":`, `"ModulePath":`),
		"duplicate field":        replace(`"schema": 1`, `"schema": 1, "schema": 1`),
		"unknown source field":   replace(`"source": {`, `"source": {"branch": "main",`),
		"duplicate source field": replace(`"source": {`, `"source": {"ref": "other",`),
		"case variant source":    replace(`"url":`, `"URL":`),
		"missing source field":   replace(`"url": "https://github.com/elcomware/enterprise-starter.git", `, ``),
		"unknown module field":   replace(`"alpha": {`, `"alpha": {"enabled": true,`),
		"case variant module":    replace(`"origin": "base"`, `"Origin": "base"`),
		"duplicate module key":   replace(`"alpha": {`, `"alpha": {"origin":"local"}, "alpha": {`),
		"duplicate file key":     replace(`"files": {`, `"files": {"module.go": "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",`),
		"unknown retired field":  replace(`"removedAt":`, `"dropped": false, "removedAt":`),
		"duplicate retired key":  replace(`"retired_notes": {`, `"retired_notes": {"removedAt":"2026-01-01","tables":{"landlord":[],"tenant":[]},"migrations":{"landlord":[],"tenant":[]}}, "retired_notes": {`),
		"case variant retired":   replace(`"removedAt":`, `"RemovedAt":`),
		"unknown table field":    replace(`"landlord": []`, `"landlord": [], "other": []`),
		"null file map":          replace(`"files": {"module.go": "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"}`, `"files": null`),
		"null optional string":   replace(`"group": "records"`, `"group": null`),
		"null table array":       replace(`"landlord": []`, `"landlord": null`),
		"non-string file hash":   replace(`"sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"`, `17`),
		"non-string migration":   replace(`"20260101000000_create_retired_notes_items"`, `false`),
		"fractional schema":      replace(`"schema": 1`, `"schema": 1.5`),
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeLock(strings.NewReader(input)); err == nil {
				t.Fatal("ambiguous lock accepted")
			}
		})
	}
	for _, field := range []string{"source", "modules", "retired"} {
		for _, invalid := range []any{nil, []any{}} {
			t.Run(field+" must be an object", func(t *testing.T) {
				var document map[string]any
				if err := json.Unmarshal([]byte(sourceLock), &document); err != nil {
					t.Fatal(err)
				}
				document[field] = invalid
				encoded, err := json.Marshal(document)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := DecodeLock(strings.NewReader(string(encoded))); err == nil {
					t.Fatal("non-object lock field accepted")
				}
			})
		}
	}
}

func TestLockRejectsInvalidMetadata(t *testing.T) {
	cases := []struct {
		name   string
		change func(*Lock)
	}{
		{"schema version", func(l *Lock) { l.Schema = 2 }},
		{"blank URL", func(l *Lock) { l.Source.URL = " " }},
		{"blank source ref", func(l *Lock) { l.Source.Ref = "" }},
		{"blank module path", func(l *Lock) { l.ModulePath = "" }},
		{"nil installed map", func(l *Lock) { l.Modules = nil }},
		{"nil retired map", func(l *Lock) { l.Retired = nil }},
		{"reserved key", func(l *Lock) { l.Modules["core"] = LockedModule{Origin: "local"} }},
		{"invalid key", func(l *Lock) { l.Modules["bad-key"] = LockedModule{Origin: "local"} }},
		{"unknown origin", func(l *Lock) { l.Modules["local_notes"] = LockedModule{Origin: "remote"} }},
		{"missing base version", func(l *Lock) { m := l.Modules["alpha"]; m.Version = ""; l.Modules["alpha"] = m }},
		{"missing source path", func(l *Lock) { m := l.Modules["beta"]; m.From = ""; l.Modules["beta"] = m }},
		{"invalid version", func(l *Lock) { m := l.Modules["alpha"]; m.Version = "1.0"; l.Modules["alpha"] = m }},
		{"reserved group", func(l *Lock) { m := l.Modules["alpha"]; m.Group = "core"; l.Modules["alpha"] = m }},
		{"group equals own key", func(l *Lock) { m := l.Modules["alpha"]; m.Group = "alpha"; l.Modules["alpha"] = m }},
		{"group equals installed key", func(l *Lock) { m := l.Modules["alpha"]; m.Group = "beta"; l.Modules["alpha"] = m }},
		{"wrong source key", func(l *Lock) { m := l.Modules["alpha"]; m.From = "modules/records/beta"; l.Modules["alpha"] = m }},
		{"invalid retired key", func(l *Lock) { l.Retired["core"] = l.Retired["retired_notes"] }},
		{"installed and retired key", func(l *Lock) { l.Retired["alpha"] = l.Retired["retired_notes"] }},
		{"missing retirement date", func(l *Lock) { m := l.Retired["retired_notes"]; m.RemovedAt = ""; l.Retired["retired_notes"] = m }},
		{"nil retired table array", func(l *Lock) { m := l.Retired["retired_notes"]; m.Tables.Tenant = nil; l.Retired["retired_notes"] = m }},
		{"nil retired migration array", func(l *Lock) {
			m := l.Retired["retired_notes"]
			m.Migrations.Tenant = nil
			l.Retired["retired_notes"] = m
		}},
		{"duplicate retired table", func(l *Lock) {
			m := l.Retired["retired_notes"]
			m.Tables.Tenant = append(m.Tables.Tenant, m.Tables.Tenant[0])
			l.Retired["retired_notes"] = m
		}},
		{"invalid retired table name", func(l *Lock) {
			m := l.Retired["retired_notes"]
			m.Tables.Tenant = []string{"Retired Notes"}
			l.Retired["retired_notes"] = m
		}},
		{"table retained by two modules", func(l *Lock) {
			other := l.Retired["retired_notes"]
			other.Tables = ScopedNames{Installation: []string{"retired_notes_items"}, Tenant: []string{}}
			l.Retired["retired_other"] = other
		}},
		{"duplicate retired migration", func(l *Lock) {
			m := l.Retired["retired_notes"]
			m.Migrations.Tenant = append(m.Migrations.Tenant, m.Migrations.Tenant[0])
			l.Retired["retired_notes"] = m
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lock, err := DecodeLock(strings.NewReader(sourceLock))
			if err != nil {
				t.Fatal(err)
			}
			tc.change(&lock)
			assertInvalidLock(t, lock)
		})
	}
}

func TestLockPathsAndHashesStayPortable(t *testing.T) {
	for _, name := range []string{"", ".", "../outside", "/outside", "nested/../../outside", "nested//file", `nested\file`, "C:/file", "nested/./file", "nested/\x00file", "nested/\nfile"} {
		t.Run(name, func(t *testing.T) {
			lock, err := DecodeLock(strings.NewReader(sourceLock))
			if err != nil {
				t.Fatal(err)
			}
			m := lock.Modules["alpha"]
			m.Files = map[string]string{name: "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"}
			lock.Modules["alpha"] = m
			assertInvalidLock(t, lock)
			m.Files = nil
			m.From = name + "/alpha"
			lock.Modules["alpha"] = m
			assertInvalidLock(t, lock)
		})
	}
	for _, digest := range []string{"", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad", "sha256:bad", "sha256:" + strings.Repeat("G", 64), "sha256:" + strings.Repeat("A", 64), "sha512:" + strings.Repeat("a", 64)} {
		t.Run(digest, func(t *testing.T) {
			lock, err := DecodeLock(strings.NewReader(sourceLock))
			if err != nil {
				t.Fatal(err)
			}
			m := lock.Modules["alpha"]
			m.Files["module.go"] = digest
			lock.Modules["alpha"] = m
			assertInvalidLock(t, lock)
		})
	}
}

func TestLockDatesUseRealCalendarDays(t *testing.T) {
	for _, date := range []string{"2026-2-01", "2026-02-29", "2026-04-31", "2026-11-18T00:00:00Z", "2026-11-18 ", "yesterday"} {
		t.Run(date, func(t *testing.T) {
			lock, err := DecodeLock(strings.NewReader(sourceLock))
			if err != nil {
				t.Fatal(err)
			}
			m := lock.Modules["beta"]
			m.InstalledAt = date
			lock.Modules["beta"] = m
			assertInvalidLock(t, lock)
			m.InstalledAt = "2024-02-29"
			lock.Modules["beta"] = m
			if err := lock.Validate(); err != nil {
				t.Fatalf("valid leap day rejected: %v", err)
			}
			r := lock.Retired["retired_notes"]
			r.RemovedAt = date
			lock.Retired["retired_notes"] = r
			assertInvalidLock(t, lock)
		})
	}
}

func TestDecodeLockPreservesReaderErrors(t *testing.T) {
	want := errors.New("lock read failed")
	_, err := DecodeLock(failingReader{want})
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want wrapped reader error", err)
	}
}

func TestLockValidationReportsInvalidMapEntriesDeterministically(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Lock)
		want   string
	}{
		{"installed", func(lock *Lock) {
			lock.Modules["alpha"] = LockedModule{Origin: "unknown"}
			lock.Modules["beta"] = LockedModule{Origin: "unknown"}
		}, `lock.modules["alpha"]`},
		{"retired", func(lock *Lock) {
			lock.Retired = map[string]RetiredModule{
				"aaa": {RemovedAt: "invalid", Tables: ScopedNames{Installation: []string{}, Tenant: []string{}}, Migrations: ScopedNames{Installation: []string{}, Tenant: []string{}}},
				"zzz": {RemovedAt: "invalid", Tables: ScopedNames{Installation: []string{}, Tenant: []string{}}, Migrations: ScopedNames{Installation: []string{}, Tenant: []string{}}},
			}
		}, `lock.retired["aaa"]`},
		{"files", func(lock *Lock) {
			m := lock.Modules["alpha"]
			m.Files = map[string]string{"aaa.go": "invalid", "zzz.go": "invalid"}
			lock.Modules["alpha"] = m
		}, `files["aaa.go"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lock, err := DecodeLock(strings.NewReader(sourceLock))
			if err != nil {
				t.Fatal(err)
			}
			tc.change(&lock)
			encoded, err := json.Marshal(lock)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 32; i++ {
				if err := lock.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("non-deterministic validation error: %v, want %s", err, tc.want)
				}
				if _, err := DecodeLock(strings.NewReader(string(encoded))); err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("non-deterministic decode error: %v, want %s", err, tc.want)
				}
			}
		})
	}
}

func assertInvalidLock(t *testing.T, lock Lock) {
	t.Helper()
	if err := lock.Validate(); err == nil {
		t.Fatal("invalid programmatic lock accepted")
	}
	encoded, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeLock(strings.NewReader(string(encoded))); err == nil {
		t.Fatal("invalid serialized lock accepted")
	}
}
