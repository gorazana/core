package appinit

import (
	"github.com/subosito/gotenv"
	"strings"
	"testing"
)

func TestPostgresEnvironment(t *testing.T) {
	t.Setenv("DB_HOST", "db.example")
	t.Setenv("DB_DATABASE", "school")
	t.Setenv("DB_USERNAME", "user")
	t.Setenv("DB_PASSWORD", "secret $NAME #value")
	t.Setenv("DB_PORT", "5433")
	data, err := postgresEnvironment([]byte("# Keep comments\nAPP_KEY=\nDB_CONNECTION=sqlite\nDB_DATABASE=storage/database.sqlite\n"))
	if err != nil {
		t.Fatal(err)
	}
	env, err := gotenv.Unmarshal(string(data))
	if err != nil || env["DB_CONNECTION"] != "postgres" || env["DB_DATABASE"] != "school" || env["DB_PASSWORD"] != "secret $NAME #value" || env["DB_PORT"] != "5433" || !strings.Contains(string(data), "# Keep comments") {
		t.Fatal("generated PostgreSQL environment did not round-trip")
	}
	t.Setenv("DB_HOST", "")
	if _, err = postgresEnvironment(nil); err == nil {
		t.Fatal("missing host accepted")
	}
}
