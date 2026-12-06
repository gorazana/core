package bootstrap

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/module"
	sqlite3 "github.com/ncruces/go-sqlite3"
	_ "github.com/ncruces/go-sqlite3/embed"
)

func clearDatabaseEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{"DB_CONNECTION", "DB_DATABASE", "DB_HOST", "DB_PORT", "DB_USERNAME", "DB_PASSWORD", "DB_SCHEMA", "DB_SSLMODE", "PGSERVICE", "PGSERVICEFILE", "PGPASSFILE", "PGSSLCERT", "PGSSLKEY", "PGSSLROOTCERT", "PGTARGETSESSIONATTRS", "PGOPTIONS"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func configureSQLite(t *testing.T, path string) {
	t.Helper()
	cfg := facades.Config()
	previous := cfg.Get("database")
	t.Cleanup(func() { cfg.Add("database", previous) })
	cfg.Add("database", map[string]any{
		"default": "sqlite",
		"connections": map[string]any{"sqlite": map[string]any{
			"diagnostic_driver": "sqlite", "database": path, "prefix": "",
			"via": func() { panic(privateDetail) },
		}},
	})
}

func writeApplicationFile(t *testing.T, root, name, data string) {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

type fileEvidence struct {
	Mode     fs.FileMode
	Size     int64
	Modified time.Time
	Digest   [sha256.Size]byte
}

// Use fresh handle metadata, not the directory enumeration cache. Keep the
// timestamp assertions meaningful on filesystems that defer directory metadata
// updates. Nonregular entries are never followed.
func snapshotInfo(name string) (fs.FileInfo, error) {
	info, err := os.Lstat(name)
	if err != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
		return info, err
	}
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	current, statErr := file.Stat()
	if err := errors.Join(statErr, file.Close()); err != nil {
		return nil, err
	}
	if !os.SameFile(info, current) {
		return nil, errors.New("snapshot entry changed while opening")
	}
	return current, nil
}

func snapshot(t *testing.T, root string) map[string]fileEvidence {
	t.Helper()
	files := map[string]fileEvidence{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := snapshotInfo(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		value := fileEvidence{Mode: info.Mode(), Size: info.Size(), Modified: info.ModTime()}
		if info.Mode().IsRegular() {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			value.Digest = sha256.Sum256(raw)
		}
		files[relative] = value
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestBootstrapNoOwnerUsesRealReadOnlySQLiteInspector(t *testing.T) {
	clearDatabaseEnvironment(t)
	root := t.TempDir()
	t.Chdir(root)
	writeApplicationFile(t, root, ".env", "DB_CONNECTION=sqlite\nDB_DATABASE=storage/observed.sqlite\nDB_PASSWORD="+privateDetail+"\n")
	if err := os.Mkdir(filepath.Join(root, "storage"), 0700); err != nil {
		t.Fatal(err)
	}
	database := filepath.Join(root, "storage", "observed.sqlite")
	connection, err := sqlite3.Open(database)
	if err != nil {
		t.Fatal(err)
	}
	createErr := connection.Exec("CREATE TABLE present_rows (id INTEGER PRIMARY KEY, value TEXT); INSERT INTO present_rows VALUES (1, 'unchanged'); CREATE TABLE unrelated (id INTEGER); PRAGMA user_version=19;")
	closeErr := connection.Close()
	if err := errors.Join(createErr, closeErr); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(database, 0444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(database, 0600); err != nil {
			t.Error(err)
		}
	})
	configureSQLite(t, "storage/observed.sqlite")
	before := snapshot(t, root)
	count := track(t)
	response := invoke(t, t.Context(), installationRequest, []module.Module{passiveModule{count: count}, configuredModule{passiveModule{count: count}}}, true)
	if response.Error != "" || len(response.Observations) != 1 {
		t.Fatalf("default store was not inspected: %#v", response)
	}
	got := response.Observations[0]
	if got.Scope != "installation" || got.Connection != "sqlite" || got.Placement != "installation" || got.TenantID != 0 || got.Error != "" || !reflect.DeepEqual(got.Present, []string{"present_rows"}) || !reflect.DeepEqual(got.Missing, []string{"missing_rows"}) {
		t.Fatalf("real SQLite evidence = %#v", got)
	}
	if after := snapshot(t, root); !reflect.DeepEqual(after, before) {
		t.Fatalf("default inspection changed application/database files: before %#v, after %#v", before, after)
	}
	if _, ok := os.LookupEnv("DB_PASSWORD"); ok {
		t.Fatal("diagnostics loaded deployment settings into process environment")
	}
}

func TestBootstrapNoOwnerMissingDatabaseDoesNotCreateFiles(t *testing.T) {
	clearDatabaseEnvironment(t)
	root := t.TempDir()
	t.Chdir(root)
	writeApplicationFile(t, root, ".env", "DB_CONNECTION=sqlite\nDB_DATABASE=uncreated/nested/"+privateDetail+".sqlite\n")
	configureSQLite(t, "uncreated/nested/"+privateDetail+".sqlite")
	before := snapshot(t, root)
	response := invoke(t, t.Context(), installationRequest, nil, true)
	if response.Error != "" || len(response.Observations) != 1 {
		t.Fatalf("missing store lost its per-store observation: %#v", response)
	}
	got := response.Observations[0]
	if got.Scope != "installation" || got.Connection != "sqlite" || got.Placement != "installation" || got.Error == "" || len(got.Present)+len(got.Missing)+len(got.Recorded) != 0 {
		t.Fatalf("missing store reported presence/absence claims: %#v", got)
	}
	if after := snapshot(t, root); !reflect.DeepEqual(after, before) {
		t.Fatalf("inspection created/changed files: before %#v, after %#v", before, after)
	}
	if _, err := os.Lstat(filepath.Join(root, "uncreated")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("inspection created missing database parent: %v", err)
	}
}
