package session

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/goravel/framework/contracts/database/orm"
	contractssession "github.com/goravel/framework/contracts/session"
)

var _ contractssession.Driver = (*Database)(nil)

// Database stores Goravel's opaque session payloads in the shared sessions table.
// The framework owns serialization, session IDs, cookies and ID regeneration.
type Database struct {
	pool                                 *sql.DB
	lifetime                             time.Duration
	readSQL, writeSQL, destroySQL, gcSQL string
}

// NewDatabase uses Goravel's shared SQL pool without ORM query logging, which
// could otherwise log bearer session IDs and private payloads in debug mode.
// Construction does not access the sessions table, so Artisan can migrate it.
func NewDatabase(database orm.Orm, lifetime time.Duration) (*Database, error) {
	if database == nil {
		return nil, errors.New("session database connection is unavailable")
	}
	if lifetime < time.Second {
		return nil, errors.New("session lifetime must be at least one second")
	}
	config := database.Config()
	placeholders := []string{"?", "?", "?"}
	switch config.Driver {
	case "SQLite":
	case "PostgreSQL":
		placeholders = []string{"$1", "$2", "$3"}
	default:
		return nil, fmt.Errorf("unsupported session database driver %q", config.Driver)
	}
	pool, err := database.DB()
	if err != nil {
		return nil, fmt.Errorf("resolve session database pool: %w", err)
	}
	table := `"` + strings.ReplaceAll(config.Prefix+"sessions", `"`, `""`) + `"`
	return &Database{
		pool: pool, lifetime: lifetime,
		readSQL: fmt.Sprintf("SELECT payload FROM %s WHERE id = %s AND last_activity > %s", table, placeholders[0], placeholders[1]),
		writeSQL: fmt.Sprintf(`INSERT INTO %s (id, payload, last_activity) VALUES (%s, %s, %s)
 ON CONFLICT (id) DO UPDATE SET payload = excluded.payload, last_activity = excluded.last_activity`, table, placeholders[0], placeholders[1], placeholders[2]),
		destroySQL: fmt.Sprintf("DELETE FROM %s WHERE id = %s", table, placeholders[0]),
		gcSQL:      fmt.Sprintf("DELETE FROM %s WHERE last_activity <= %s", table, placeholders[0]),
	}, nil
}

func (*Database) Open(string, string) error { return nil }

// Close leaves the framework-owned database pool available to other services.
func (*Database) Close() error { return nil }

// UnavailableKey is the session attribute a failed Read leaves in the
// request's session instead of an error (PERF-F2). Goravel's StartSession
// ignores a Read error and continues with an empty session, which would sign
// the user out, regenerate the CSRF token and, at the end of the request,
// save the empty session over the stored one. With this attribute
// core/http.SessionUnavailable answers 503 with Retry-After right after
// StartSession, and Write refuses to save a payload that carries it, so the
// stored session is kept unchanged. Its value is the read error's text.
const UnavailableKey = "_ui_session_unavailable"

// unavailableErrorMax bounds the error text kept in the attribute.
const unavailableErrorMax = 200

// Read returns the stored payload, "" for an unknown or expired session, and
// for a failed read a payload holding only UnavailableKey (never an error).
func (d *Database) Read(id string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var payload string
	err := d.pool.QueryRowContext(ctx, d.readSQL, id, time.Now().Add(-d.lifetime).Unix()).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return unavailablePayload(fmt.Errorf("read database session: %w", err)), nil
	}
	return payload, nil
}

func unavailablePayload(err error) string {
	text := err.Error()
	if len(text) > unavailableErrorMax {
		text = text[:unavailableErrorMax]
	}
	payload, _ := json.Marshal(map[string]string{UnavailableKey: text})
	return string(payload)
}

// unreadable reports whether data is the payload of a session whose Read
// failed (it carries UnavailableKey at the top level).
func unreadable(data string) bool {
	if !strings.Contains(data, UnavailableKey) {
		return false
	}
	var attributes map[string]json.RawMessage
	if err := json.Unmarshal([]byte(data), &attributes); err != nil {
		return false
	}
	_, ok := attributes[UnavailableKey]
	return ok
}

// Write stores data under id. A session whose Read failed is never saved:
// its attributes are not the stored ones.
func (d *Database) Write(id, data string) error {
	if unreadable(data) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Atomic upsert avoids a select-then-insert race between concurrent requests.
	_, err := d.pool.ExecContext(ctx, d.writeSQL, id, data, time.Now().Unix())
	if err != nil {
		return fmt.Errorf("write database session: %w", err)
	}
	return nil
}

func (d *Database) Destroy(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := d.pool.ExecContext(ctx, d.destroySQL, id)
	if err != nil {
		return fmt.Errorf("destroy database session: %w", err)
	}
	return nil
}

// Gc receives a lifetime in seconds from Goravel's session manager.
func (d *Database) Gc(maxLifetime int) error {
	if maxLifetime <= 0 {
		return errors.New("session garbage collection lifetime must be positive")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := d.pool.ExecContext(ctx, d.gcSQL, time.Now().Unix()-int64(maxLifetime))
	if err != nil {
		return fmt.Errorf("collect database sessions: %w", err)
	}
	return nil
}
