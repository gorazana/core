package database

import "testing"

func TestPostgresPlaceholdersSkipQuotedText(t *testing.T) {
	for query, want := range map[string]string{
		"SELECT * FROM t WHERE a = ? AND b = ?":             "SELECT * FROM t WHERE a = $1 AND b = $2",
		"SELECT '?' AS q, x FROM t WHERE y = ?":             "SELECT '?' AS q, x FROM t WHERE y = $1",
		`SELECT "odd?col" FROM t WHERE z IN (?,?)`:          `SELECT "odd?col" FROM t WHERE z IN ($1,$2)`,
		"SELECT 'it''s ?' FROM t WHERE a = ?":               "SELECT 'it''s ?' FROM t WHERE a = $1",
		`SELECT * FROM t WHERE n LIKE ? ESCAPE '\' AND m=?`: `SELECT * FROM t WHERE n LIKE $1 ESCAPE '\' AND m=$2`,
	} {
		if got := PostgresPlaceholders(query); got != want {
			t.Errorf("PostgresPlaceholders(%q)\n got %q\nwant %q", query, got, want)
		}
	}
}
