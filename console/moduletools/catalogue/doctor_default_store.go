package catalogue

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	sqlite3 "github.com/ncruces/go-sqlite3"
	_ "github.com/ncruces/go-sqlite3/embed"
)

func singleStoreSQLiteTables(ctx context.Context, path string, names []string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("database input is not a regular file")
	}
	conn, err := sqlite3.OpenFlags(path, sqlite3.OPEN_READONLY)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	conn.SetInterrupt(ctx)
	if readOnly, _ := conn.ReadOnly("main"); !readOnly {
		return nil, errors.New("database inspection requires a read-only connection")
	}
	if err := conn.BusyTimeout(5 * time.Second); err != nil {
		return nil, err
	}
	statement, _, err := conn.Prepare(`SELECT 1 FROM sqlite_schema WHERE name = ?1 AND type IN ('table', 'view') LIMIT 1`)
	if err != nil {
		return nil, err
	}
	defer statement.Close()
	var present []string
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := statement.BindText(1, name); err != nil {
			return nil, err
		}
		if statement.Step() {
			present = append(present, name)
		}
		if err := statement.Err(); err != nil {
			return nil, err
		}
		if err := statement.Reset(); err != nil {
			return nil, err
		}
	}
	return present, ctx.Err()
}

func singleStorePostgresTables(ctx context.Context, settings singleStoreSettings, names []string) ([]string, error) {
	config, err := singleStorePostgresConfig(settings)
	if err != nil {
		return nil, err
	}
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	// pg_catalog also identifies retained relations owned by other roles.
	// Schema and table names are values, never interpolated SQL identifiers.
	rows, err := tx.Query(ctx, `SELECT c.relname::text FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname::text = ANY($2::text[])
		AND c.relkind IN ('r', 'p', 'f', 'v', 'm') ORDER BY c.relname`, settings.schema, names)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
