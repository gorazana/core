package catalogue

import (
	"encoding/json"
	"strings"
	"testing"
)

const storageWireLock = `{"schema":1,"source":{"url":"https://example.test/core.git","ref":"v0.8.0"},"modulePath":"example.test/app","modules":{},"retired":{"old":{"removedAt":"2026-12-04","tables":{"landlord":["old_parent","old_child"],"tenant":["old_scoped"]},"migrations":{"landlord":["second","first"],"tenant":["scoped_second","scoped_first"]}}},"purged":{"gone":{"purgedAt":"2026-12-04","tables":["gone_child","gone_parent"]}}}`

func TestLockStoragePreservesExistingWireBytesAndOrder(t *testing.T) {
	lock, err := DecodeLock(strings.NewReader(storageWireLock))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	if lock.Schema != 1 || LockSchemaVersion != 1 || string(encoded) != storageWireLock {
		t.Fatalf("Go field names changed the existing lock wire bytes or order: %s", encoded)
	}
	for _, replacement := range []string{`"installation":`, `"Installation":`} {
		raw := strings.Replace(storageWireLock, `"landlord":`, replacement, 1)
		if _, err := DecodeLock(strings.NewReader(raw)); err == nil {
			t.Fatalf("unpublished replacement wire key was accepted: %s", raw)
		}
	}
}

func TestLockStorageValidationKeepsWireDiagnosticPaths(t *testing.T) {
	cases := []struct{ name, raw, want string }{
		{"observed names first", observedLockJSON(`{"names":["same","same"],"migrations":{"landlord":["again","again"],"tenant":[]}}`), `lock.modules["local_notes"].observed.names repeats "same"`},
		{"observed installation", observedLockJSON(`{"names":[],"migrations":{"landlord":["same","same"],"tenant":[]}}`), `lock.modules["local_notes"].observed.migrations.landlord repeats "same"`},
		{"observed tenant", observedLockJSON(`{"names":[],"migrations":{"landlord":[],"tenant":["same","same"]}}`), `lock.modules["local_notes"].observed.migrations.tenant repeats "same"`},
		{"retired installation tables", strings.Replace(storageWireLock, `"old_parent","old_child"`, `"same","same"`, 1), `lock.retired["old"].tables.landlord repeats "same"`},
		{"retired tenant tables", strings.Replace(storageWireLock, `"old_scoped"`, `"same","same"`, 1), `lock.retired["old"].tables.tenant repeats "same"`},
		{"retired installation migrations", strings.Replace(storageWireLock, `"second","first"`, `"same","same"`, 1), `lock.retired["old"].migrations.landlord repeats "same"`},
		{"retired tenant migrations", strings.Replace(storageWireLock, `"scoped_second","scoped_first"`, `"same","same"`, 1), `lock.retired["old"].migrations.tenant repeats "same"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeLock(strings.NewReader(tc.raw))
			if err == nil || err.Error() != tc.want {
				t.Fatalf("wire diagnostic = %v; want %q", err, tc.want)
			}
		})
	}
}
