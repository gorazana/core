package inspection

import (
	"context"
	"errors"
	"os"
	"slices"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	sqlite3 "github.com/ncruces/go-sqlite3"
	_ "github.com/ncruces/go-sqlite3/embed"
)

type singleStoreEvidence struct {
	present, recorded []string
}

func singleStoreSQLiteTables(ctx context.Context, settings singleStoreSettings, names, signatures []string) (singleStoreEvidence, error) {
	var evidence singleStoreEvidence
	if err := ctx.Err(); err != nil {
		return evidence, err
	}
	info, err := os.Stat(settings.database)
	if err != nil {
		return evidence, err
	}
	if !info.Mode().IsRegular() {
		return evidence, errors.New("database input is not a regular file")
	}
	conn, err := sqlite3.OpenFlags(settings.database, sqlite3.OPEN_READONLY)
	if err != nil {
		return evidence, err
	}
	defer conn.Close()
	conn.SetInterrupt(ctx)
	if readOnly, _ := conn.ReadOnly("main"); !readOnly {
		return evidence, errors.New("database inspection requires a read-only connection")
	}
	if err := conn.BusyTimeout(5 * time.Second); err != nil {
		return evidence, err
	}
	if err := conn.Exec("BEGIN"); err != nil {
		return evidence, err
	}
	defer conn.Exec("ROLLBACK")
	evidence.present, err = singleStoreSQLiteMatches(ctx, conn, `SELECT 1 FROM sqlite_schema WHERE name = ?1 AND type IN ('table', 'view') LIMIT 1`, names)
	if err != nil || !slices.Contains(evidence.present, settings.history) {
		return evidence, err
	}
	// The configured identifier is quoted; requested signatures remain bound
	// values. Exact comparison must not inherit a history column's collation.
	query, _, err := squirrel.Select("1").From(sqlite3.QuoteIdentifier(settings.history)).
		Where("migration COLLATE BINARY = ?1").Limit(1).ToSql()
	if err != nil {
		return evidence, err
	}
	evidence.recorded, err = singleStoreSQLiteMatches(ctx, conn, query, signatures)
	return evidence, err
}

func singleStoreSQLiteMatches(ctx context.Context, conn *sqlite3.Conn, query string, names []string) ([]string, error) {
	statement, _, err := conn.Prepare(query)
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

func singleStorePostgresTables(ctx context.Context, settings singleStoreSettings, names, signatures []string) (singleStoreEvidence, error) {
	var evidence singleStoreEvidence
	config, err := singleStorePostgresConfig(settings)
	if err != nil {
		return evidence, err
	}
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return evidence, err
	}
	defer conn.Close(ctx)
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return evidence, err
	}
	defer tx.Rollback(ctx)
	// pg_catalog also identifies retained relations owned by other roles.
	// Schema and table names are values, never interpolated SQL identifiers.
	rows, err := tx.Query(ctx, `SELECT c.relname::text FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname::text = ANY($2::text[])
		AND c.relkind IN ('r', 'p', 'f', 'v', 'm') ORDER BY c.relname`, settings.schema, names)
	if err != nil {
		return evidence, err
	}
	evidence.present, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || !slices.Contains(evidence.present, settings.history) {
		return evidence, err
	}
	// Use the same read-only transaction for history. The selected schema and
	// configured prefixed table are identifiers; signatures are one bound array.
	query, args, err := squirrel.Select(`migration COLLATE "C"`).Distinct().
		From(pgx.Identifier{settings.schema, settings.history}.Sanitize()).
		Where(`migration COLLATE "C" = ANY($1::text[])`, signatures).OrderBy("1").ToSql()
	if err != nil {
		return evidence, err
	}
	rows, err = tx.Query(ctx, query, args...)
	if err != nil {
		return evidence, err
	}
	evidence.recorded, err = pgx.CollectRows(rows, pgx.RowTo[string])
	return evidence, err
}
