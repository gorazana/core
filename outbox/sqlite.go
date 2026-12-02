// Package outbox records tenant changes in the same transaction as the owning
// module's records. It does not perform replication, authorize remote writes,
// resolve conflicts, or transfer files.
package outbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	kernelscope "github.com/gorazana/core/kernel/scope"
)

type Operation string

const (
	Upsert          Operation = "upsert"
	Delete          Operation = "delete"
	MaxPayloadBytes           = 1 << 20
)

var (
	ErrTenantScope   = errors.New("outbox requires a trusted tenant scope")
	ErrInvalidChange = errors.New("invalid outbox change")
)

// Change is an immutable delivery unit. ID is a stable operation identifier;
// RecordID is a stable entity identifier. BaseRevision is the last authoritative
// revision known to the writer, with zero meaning a new record. The receiver
// must validate the module/entity opt-in and authorize the operation itself.
// Tenant and actor identifiers deliberately do not come from this payload.
type Change struct {
	ID           string          `json:"id"`
	Module       string          `json:"module"`
	Entity       string          `json:"entity"`
	RecordID     string          `json:"record_id"`
	BaseRevision int64           `json:"base_revision"`
	Operation    Operation       `json:"operation"`
	Payload      json.RawMessage `json:"payload"`
}

type Entry struct {
	Sequence int64
	Change   Change
}

// SQLite is the small local-storage adapter. The caller owns the connection,
// schema migration lifecycle, and transaction boundaries. It is not installed
// automatically in ordinary web applications.
type SQLite struct{ db *sql.DB }

func NewSQLite(db *sql.DB) (*SQLite, error) {
	if db == nil {
		return nil, errors.New("outbox requires a database")
	}
	return &SQLite{db: db}, nil
}

// Migrate creates the version-one SQLite outbox idempotently. Applications
// must serialize migrations with their other local database migrations.
func (s *SQLite) Migrate(ctx context.Context) error {
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS core_sync_outbox (
			sequence INTEGER PRIMARY KEY AUTOINCREMENT,
			tenant_id INTEGER NOT NULL CHECK (tenant_id > 0),
			change_id TEXT NOT NULL,
			module_key TEXT NOT NULL,
			entity_key TEXT NOT NULL,
			record_id TEXT NOT NULL,
			base_revision INTEGER NOT NULL CHECK (base_revision >= 0),
			operation TEXT NOT NULL CHECK (operation IN ('upsert','delete')),
			payload BLOB NOT NULL,
			UNIQUE (tenant_id, change_id)
		)`,
		`CREATE INDEX IF NOT EXISTS core_sync_outbox_pending ON core_sync_outbox (tenant_id,sequence)`,
	} {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

func Validate(change Change) error {
	for _, value := range []string{change.ID, change.Module, change.Entity, change.RecordID} {
		if value == "" || strings.TrimSpace(value) != value || len(value) > 128 {
			return fmt.Errorf("%w: identifiers must contain 1–128 bytes without surrounding whitespace", ErrInvalidChange)
		}
	}
	if change.BaseRevision < 0 || (change.Operation != Upsert && change.Operation != Delete) {
		return ErrInvalidChange
	}
	if len(change.Payload) > MaxPayloadBytes || (len(change.Payload) == 0 && change.Operation != Delete) || (len(change.Payload) != 0 && !json.Valid(change.Payload)) {
		return fmt.Errorf("%w: payload must be bounded JSON", ErrInvalidChange)
	}
	return nil
}

func tenant(ctx context.Context) (uint, error) {
	scope := kernelscope.From(ctx)
	ok := scope.Tenant != 0
	if !ok {
		return 0, ErrTenantScope
	}
	return uint(scope.Tenant), nil
}

// Append never starts or commits a transaction. tx must belong to this store's
// database and contain the module's record mutation. On ANY error the caller
// must roll back that transaction; ignoring an append error loses atomicity.
func (s *SQLite) Append(ctx context.Context, tx *sql.Tx, change Change) error {
	id, err := tenant(ctx)
	if err != nil {
		return err
	}
	if tx == nil {
		return errors.New("outbox append requires the record transaction")
	}
	if err := Validate(change); err != nil {
		return err
	}
	payload := change.Payload
	if len(payload) == 0 {
		payload = json.RawMessage("null")
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO core_sync_outbox
		(tenant_id,change_id,module_key,entity_key,record_id,base_revision,operation,payload)
		VALUES (?,?,?,?,?,?,?,?)`, id, change.ID, change.Module, change.Entity, change.RecordID, change.BaseRevision, change.Operation, []byte(payload))
	return err
}

// Pending returns a bounded FIFO page for the trusted tenant. Reading does not
// claim or delete entries: a sender can retry after a crash or lost response.
func (s *SQLite) Pending(ctx context.Context, limit int) ([]Entry, error) {
	id, err := tenant(ctx)
	if err != nil {
		return nil, err
	}
	if limit < 1 || limit > 1000 {
		return nil, errors.New("outbox page limit must be between 1 and 1000")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT sequence,change_id,module_key,entity_key,record_id,base_revision,operation,payload
		FROM core_sync_outbox WHERE tenant_id=? ORDER BY sequence LIMIT ?`, id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := make([]Entry, 0)
	for rows.Next() {
		var item Entry
		if err := rows.Scan(&item.Sequence, &item.Change.ID, &item.Change.Module, &item.Change.Entity, &item.Change.RecordID, &item.Change.BaseRevision, &item.Change.Operation, &item.Change.Payload); err != nil {
			return nil, err
		}
		entries = append(entries, item)
	}
	return entries, rows.Err()
}

// Acknowledge removes only the trusted tenant's operation, idempotently. The
// caller must first receive a durable server receipt, then commit this removal
// together with any local authoritative-record update in the supplied tx.
func (s *SQLite) Acknowledge(ctx context.Context, tx *sql.Tx, changeID string) error {
	id, err := tenant(ctx)
	if err != nil {
		return err
	}
	if tx == nil || changeID == "" {
		return errors.New("outbox acknowledgement requires a transaction and change ID")
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM core_sync_outbox WHERE tenant_id=? AND change_id=?", id, changeID)
	return err
}
