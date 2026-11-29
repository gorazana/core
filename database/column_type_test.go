package database

import "testing"

func TestValidColumnType(t *testing.T) {
	for _, kind := range []string{"", "bigint", "INTEGER", "character varying(255)", "varchar(80)", "numeric(10,2)", "timestamp(0) without time zone",
		"timestamp with time zone", "double precision", "text[]", "jsonb", "tinyint(1)", "unsigned big int", "datetime",
		// SQLite prints the declaration verbatim.
		"NUMERIC(10, 2)", "VARCHAR (80)", "  Decimal ( 8 , 2 )  ", "timestamp (3) with time zone"} {
		if !ValidColumnType(kind) {
			t.Errorf("refused %q (normalised %q)", kind, NormalizeColumnType(kind))
		}
	}
	for _, kind := range []string{"bigint REFERENCES users (id)", "bigint references users", "bigint CHECK (txid_current() > 0)", "text, extra text",
		"bigint GENERATED ALWAYS AS (1) STORED", "text DEFAULT 1", "text collate c", `"char"`, "text) ; DROP TABLE notes; --", "numeric(10,2,3)",
		"bigint not null", "text primary key", "int unique", "a b c d e", "1abc", "text()", "varchar(255)(1)", "myschema.mood"} {
		if ValidColumnType(kind) {
			t.Errorf("accepted %q", kind)
		}
	}
	if got := NormalizeColumnType("NUMERIC (10 , 2)"); got != "numeric(10,2)" {
		t.Errorf("normalised = %q", got)
	}
}
