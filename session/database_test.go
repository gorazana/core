package session

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
)

func sqliteSessions(t *testing.T) *Database {
	t.Helper()
	pool, err := sql.Open("sqlite3", "file:"+t.TempDir()+"/sessions.sqlite")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	if _, err := pool.Exec(`CREATE TABLE "sessions" (id TEXT PRIMARY KEY, payload TEXT NOT NULL, last_activity INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	return &Database{pool: pool, lifetime: time.Hour,
		readSQL:  `SELECT payload FROM "sessions" WHERE id = ? AND last_activity > ?`,
		writeSQL: `INSERT INTO "sessions" (id, payload, last_activity) VALUES (?, ?, ?) ON CONFLICT (id) DO UPDATE SET payload = excluded.payload, last_activity = excluded.last_activity`,
	}
}

// A failed read neither signs the user out nor loses the stored session:
// Read answers a payload carrying UnavailableKey (Goravel would swallow an
// error and start an empty session), and Write never saves such a payload
// over the stored row.
func TestFailedReadKeepsTheStoredSession(t *testing.T) {
	d := sqliteSessions(t)
	id := strings.Repeat("A", 40)
	stored := `{"_token":"t","login_user":"7"}`
	if err := d.Write(id, stored); err != nil {
		t.Fatal(err)
	}
	if got, err := d.Read(id); err != nil || got != stored {
		t.Fatalf("read = %q, %v", got, err)
	}

	// The store stops answering (a closed pool fails every statement).
	broken := *d
	broken.pool, _ = sql.Open("sqlite3", "file:"+t.TempDir()+"/other.sqlite")
	_ = broken.pool.Close()
	payload, err := broken.Read(id)
	if err != nil {
		t.Fatalf("read error reached Goravel: %v", err)
	}
	var attributes map[string]any
	if err := json.Unmarshal([]byte(payload), &attributes); err != nil || attributes[UnavailableKey] == nil {
		t.Fatalf("payload = %q", payload)
	}

	// Goravel saves the session it started (the marker plus a new token):
	// nothing is written, so the stored session survives the outage.
	attributes["_token"] = "regenerated"
	saved, _ := json.Marshal(attributes)
	if err := d.Write(id, string(saved)); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Read(id); got != stored {
		t.Fatalf("stored session overwritten: %q", got)
	}

	// A value that merely mentions the key is saved as usual.
	mention := `{"_token":"t","note":"_ui_session_unavailable"}`
	if err := d.Write(id, mention); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.Read(id); got != mention {
		t.Fatalf("ordinary payload not saved: %q", got)
	}
}
