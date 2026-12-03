package archtest

import (
	"strconv"
	"testing"
)

func TestPortEngineCatalogueSelectExemption(t *testing.T) {
	for _, tc := range []struct {
		name, sql string
		invalid   bool
	}{
		{"sqlite", "SELECT name FROM sqlite_schema", false},
		{"postgres", "select c.relname from pg_catalog.pg_class c join pg_catalog.pg_namespace n on n.oid = c.relnamespace", false},
		{"information schema", "SELECT table_name FROM information_schema.tables", false},
		{"whitespace and terminator", " \n\tSeLeCt name FROM sqlite_schema; \n", false},
		{"quoted identifiers", `SELECT name FROM "pg_catalog"."pg_class"`, false},
		{"quoted sqlite identifier", "SELECT name FROM `sqlite_schema`", false},
		{"quoted keyword and semicolon", "SELECT 'DROP; UPDATE' FROM sqlite_schema", false},
		{"literal terminator", "SELECT ';' FROM sqlite_schema", false},
		{"literal table syntax", "SELECT 'FROM other_items' FROM sqlite_schema", false},
		{"comments are not statements", "SELECT name FROM sqlite_schema /* UPDATE; */; -- DELETE\n", false},
		{"keyword suffix", "SELECT updated_at FROM information_schema.tables", false},
		{"unqualified postgres", "SELECT relname FROM pg_class", true},
		{"old sqlite catalogue", "SELECT name FROM sqlite_master", true},
		{"unqualified schema", "SELECT name FROM pg_catalog", true},
		{"different schema", "SELECT name FROM other.pg_class", true},
		{"similar schema", "SELECT name FROM pg_catalogue.pg_class", true},
		{"nested schema", "SELECT name FROM other.pg_catalog.pg_class", true},
		{"dot inside identifier", `SELECT name FROM "pg_catalog.pg_class"`, true},
		{"different quoted schema", `SELECT name FROM "PG_CATALOG".pg_class`, true},
		{"qualified sqlite", "SELECT name FROM app.sqlite_schema", true},
		{"other table", "SELECT name FROM other_items", true},
		{"mixed tables", "SELECT name FROM sqlite_schema JOIN other_items ON true", true},
		{"mixed comma tables", "SELECT name FROM sqlite_schema, other_items", true},
		{"quoted terminator alias", `SELECT name FROM sqlite_schema AS ";", other_items`, true},
		{"quoted parenthesis alias", `SELECT name FROM sqlite_schema AS ")", other_items`, true},
		{"nested comma tables", "SELECT name FROM (SELECT name FROM sqlite_schema) s, other_items", true},
		{"catalogue comma tables", "SELECT name FROM information_schema.tables, pg_catalog.pg_class", false},
		{"select column commas", "SELECT name, type FROM sqlite_schema ORDER BY name, type", false},
		{"single quoted sqlite table", "SELECT name FROM 'sqlite_schema'", false},
		{"single quoted foreign table", "SELECT name FROM sqlite_schema, 'other_items'", true},
		{"leading comment", "/* comment */ SELECT name FROM sqlite_schema", true},
		{"explain select", "EXPLAIN SELECT name FROM sqlite_schema", true},
		{"dollar quoted text", "SELECT $$DROP; FROM other_items$$ FROM pg_catalog.pg_class", false},
		{"write insert", "INSERT INTO sqlite_schema VALUES ('x')", true},
		{"write update", "UPDATE pg_catalog.pg_class SET relname = 'x'", true},
		{"write delete", "DELETE FROM information_schema.tables", true},
		{"write create", "CREATE TABLE sqlite_schema (name text)", true},
		{"write alter", "ALTER TABLE sqlite_schema ADD COLUMN value text", true},
		{"write drop", "DROP TABLE information_schema.tables", true},
		{"write truncate", "TRUNCATE TABLE pg_catalog.pg_class", true},
		{"write truncate without table", "TRUNCATE pg_catalog.pg_class", true},
		{"select update keyword", "SELECT name FROM pg_catalog.pg_class FOR UPDATE", true},
		{"second select", "SELECT name FROM sqlite_schema; SELECT 1", true},
		{"second statement", "SELECT name FROM sqlite_schema; DELETE FROM sqlite_schema", true},
		{"second terminator", "SELECT name FROM sqlite_schema;;", true},
		{"cte", "WITH names AS (SELECT name FROM sqlite_schema) SELECT * FROM names", true},
		{"unterminated comment", "SELECT name FROM sqlite_schema /*", true},
		{"unterminated string", "SELECT name FROM sqlite_schema WHERE name = '", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{"database/catalogue.go": "package database\nvar query = " + strconv.Quote(tc.sql)}, true)
			a.checkPorts()
			assertRuleFinding(t, a, "C-6", tc.invalid)
		})
	}
}

func TestPortCatalogueNamesOutsideSelectRemainTables(t *testing.T) {
	for _, code := range []string{
		`func TableName() string { return "sqlite_schema" }`,
		`type query interface{ Table(string) }; func read(q query) { q.Table("sqlite_schema") }`,
	} {
		a := parseFixture(t, map[string]string{"database/catalogue.go": "package database\n" + code}, true)
		a.checkPorts()
		assertRuleFinding(t, a, "C-6", true)
	}
}

func TestPortCatalogueConcatenationStillFailsSQLSafety(t *testing.T) {
	a := parseFixture(t, map[string]string{"database/catalogue.go": `package database
type query interface{ Raw(string) }
func read(q query, table string) { q.Raw("SELECT name FROM pg_catalog." + table) }
`}, true)
	a.checkPorts()
	a.checkSafety()
	assertRuleFinding(t, a, "H-4", true)
}

func TestPortCatalogueChecksCompleteConstantSQL(t *testing.T) {
	for _, tc := range []struct {
		name, expression string
		invalid          bool
	}{
		{"read", `"SELECT name FROM sqlite_schema" + " WHERE name = 'x'"`, false},
		{"second statement", `"SELECT name FROM sqlite_schema" + "; DELETE FROM sqlite_schema"`, true},
		{"foreign join", `"SELECT name FROM sqlite_schema" + " JOIN other_items ON true"`, true},
		{"foreign comma table", `"SELECT name FROM sqlite_schema" + ", other_items"`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{"database/catalogue.go": "package database\nvar query = " + tc.expression}, true)
			a.checkPorts()
			assertRuleFinding(t, a, "C-6", tc.invalid)
		})
	}
}
