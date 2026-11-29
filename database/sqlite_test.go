package database

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPrepareSQLiteCreatesTheMissingDirectoryOutsideProduction(t *testing.T) {
	root := t.TempDir()
	database := filepath.Join(root, "storage", "nested", "database.sqlite")
	created, err := PrepareSQLite(database, "local", false)
	if err != nil || !created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	if info, err := os.Stat(filepath.Dir(database)); err != nil || !info.IsDir() {
		t.Fatalf("directory missing: %v", err)
	}
	if _, err := os.Stat(database); !os.IsNotExist(err) {
		t.Fatal("the database file itself is SQLite's to create")
	}
	if created, err := PrepareSQLite(database, "local", false); created || err != nil {
		t.Fatalf("second run: created=%v err=%v", created, err)
	}
}

func TestPrepareSQLiteLeavesProductionAndSpecialDatabasesAlone(t *testing.T) {
	root := t.TempDir()
	missing := filepath.Join(root, "absent", "database.sqlite")
	for _, c := range []struct{ database, env string }{
		{missing, "production"},
		{missing, " Production "},
		{"", "local"},
		{":memory:", "local"},
		{"file:" + missing + "?mode=memory", "local"},
	} {
		if created, err := PrepareSQLite(c.database, c.env, false); created || err != nil {
			t.Errorf("%q in %q: created=%v err=%v", c.database, c.env, created, err)
		}
	}
	if _, err := os.Stat(filepath.Dir(missing)); !os.IsNotExist(err) {
		t.Fatal("production created a directory")
	}
	// A fresh checkout defaults to production but is not configured yet.
	if created, err := PrepareSQLite(missing, "production", true); !created || err != nil {
		t.Fatalf("fresh checkout: created=%v err=%v", created, err)
	}
}

func TestPrepareSQLiteLeavesAnImpossiblePathToTheDriver(t *testing.T) {
	root := t.TempDir()
	blocker := filepath.Join(root, "storage")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// storage is a file, so storage/db/x.sqlite cannot get a directory; the
	// driver's own warning then names the problem.
	if created, _ := PrepareSQLite(filepath.Join(blocker, "db", "x.sqlite"), "local", false); created {
		t.Fatal("created a directory under a file")
	}
}

func TestDefaultSQLiteDatabaseOnlyForTheSQLiteConnection(t *testing.T) {
	config := map[string]string{"database.connections.sqlite.database": "data/app"}
	get := func(key string) string { return config[key] }
	for _, connection := range []string{"postgres", "", "SQLITE "} {
		config["database.default"] = connection
		if got := DefaultSQLiteDatabase(get); got != "" {
			t.Errorf("default %q: got %q, want nothing to prepare", connection, got)
		}
	}
	config["database.default"] = " sqlite "
	if got := DefaultSQLiteDatabase(get); got != "data/app" {
		t.Fatalf("got %q", got)
	}
}
