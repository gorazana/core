package inspection

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	sqlite3 "github.com/ncruces/go-sqlite3"
	_ "github.com/ncruces/go-sqlite3/embed"
)

func TestSingleStoreAcceptanceConstructionDefersConfiguration(t *testing.T) {
	singleStoreAcceptanceClearEnvironment(t)
	parent := t.TempDir()
	root := filepath.Join(parent, "application-not-created")
	t.Setenv("DB_CONNECTION", "invalid-before-construction")
	t.Setenv("DB_DATABASE", "must-not-be-created.sqlite")
	before := singleStoreAcceptanceSnapshot(t, parent)
	inspector := newSingleStoreInspector(root)
	if inspector == nil {
		t.Fatal("construction did not return an inspector")
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("construction changed the absent application root: %v", err)
	}
	singleStoreAcceptanceUnchanged(t, parent, before)

	// The same inspector must observe configuration supplied after construction,
	// and then a different database selected before its next invocation.
	singleStoreAcceptanceSQLite(t, filepath.Join(root, "first.sqlite"), `CREATE TABLE first_only (id INTEGER);`)
	singleStoreAcceptanceSQLite(t, filepath.Join(root, "second.sqlite"), `CREATE TABLE second_only (id INTEGER);`)
	t.Setenv("DB_CONNECTION", "sqlite")
	req := module.TableRequest{Installation: []string{"second_only", "first_only"}}
	for _, tc := range []struct{ file, present, missing string }{
		{"first.sqlite", "first_only", "second_only"},
		{"second.sqlite", "second_only", "first_only"},
	} {
		singleStoreTestSQLiteConfiguration(t, tc.file)
		before = singleStoreAcceptanceSnapshot(t, root)
		observations, err := singleStoreAcceptanceInspect(t, inspector, t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		got := singleStoreAcceptanceObservation(t, observations, "sqlite")
		if got.Err != nil {
			t.Fatalf("configured SQLite store is not inspectable: %v", got.Err)
		}
		singleStoreAcceptanceNames(t, got.Present, []string{tc.present})
		singleStoreAcceptanceNames(t, got.Missing, []string{tc.missing})
		singleStoreAcceptanceUnchanged(t, root, before)
	}
}

func TestSingleStoreAcceptanceMissingDatabaseAndParentRemainAbsent(t *testing.T) {
	singleStoreAcceptanceClearEnvironment(t)
	root := t.TempDir()
	database := filepath.Join(root, "uncreated", "nested", "private-database.sqlite")
	singleStoreTestSQLiteConfiguration(t, database)
	before := singleStoreAcceptanceSnapshot(t, root)
	observations, err := singleStoreAcceptanceInspect(t, newSingleStoreInspector(root), t.Context(), module.TableRequest{Installation: []string{"expected_rows"}})
	if err != nil {
		t.Fatalf("one absent store should be a per-store observation: %v", err)
	}
	got := singleStoreAcceptanceObservation(t, observations, "sqlite")
	singleStoreAcceptanceUninspectable(t, got)
	singleStoreAcceptanceRedacted(t, got, database, "private-database.sqlite")
	if _, err := os.Stat(filepath.Dir(database)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("inspection created a missing database parent: %v", err)
	}
	singleStoreAcceptanceUnchanged(t, root, before)
}

func TestSingleStoreAcceptanceReadsExactNamesWithoutChangingSQLite(t *testing.T) {
	singleStoreAcceptanceClearEnvironment(t)
	root := t.TempDir()
	database := filepath.Join(root, "storage", "observed.sqlite")
	singleStoreAcceptanceSQLite(t, database, `
CREATE TABLE present_rows (id INTEGER PRIMARY KEY, payload TEXT);
INSERT INTO present_rows VALUES (1, 'preserve this row');
CREATE TABLE present_rows_archive (id INTEGER);
CREATE TABLE absentXrows (id INTEGER);
CREATE TABLE "odd""name" (id INTEGER);
CREATE TABLE "semi;colon" (id INTEGER);
CREATE TABLE unrelated (id INTEGER);
PRAGMA user_version=17;
`)
	singleStoreTestSQLiteConfiguration(t, "storage/observed.sqlite")
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("DB_CONNECTION=sqlite\nDB_DATABASE=storage/observed.sqlite\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(database, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(database, 0o600); err != nil {
			t.Error(err)
		}
	})
	before := singleStoreAcceptanceSnapshot(t, root)
	const statementName = "present_rows'; DROP TABLE present_rows; --"
	const predicateName = "present_rows' OR 1=1 --"
	req := module.TableRequest{Installation: []string{"semi;colon", "absent_rows", statementName, "present_rows", "Present_rows", "present", `odd"name`, predicateName}}
	observations, err := singleStoreAcceptanceInspect(t, newSingleStoreInspector(root), t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	got := singleStoreAcceptanceObservation(t, observations, "sqlite")
	if got.Err != nil {
		t.Fatalf("literal punctuation in table names prevented inspection: %v", got.Err)
	}
	singleStoreAcceptanceNames(t, got.Present, []string{"present_rows", `odd"name`, "semi;colon"})
	singleStoreAcceptanceNames(t, got.Missing, []string{"absent_rows", "Present_rows", "present", statementName, predicateName})
	if len(got.Recorded) != 0 {
		t.Fatalf("inspection invented migration observations: %#v", got.Recorded)
	}
	singleStoreAcceptanceUnchanged(t, root, before)

	// Independently read the persistent row through SQLite after the SQL-shaped
	// table requests; no inspector internals or mock query expectations are used.
	conn, err := sqlite3.OpenFlags(database, sqlite3.OPEN_READONLY)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	stmt, _, err := conn.Prepare(`SELECT payload FROM present_rows WHERE id=1`)
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()
	if !stmt.Step() || stmt.ColumnText(0) != "preserve this row" {
		t.Fatalf("inspection changed the persistent sentinel row: %v", stmt.Err())
	}
}

func TestSingleStoreAcceptanceInvalidRequestDoesNotInspectAStore(t *testing.T) {
	for _, tc := range []struct {
		name   string
		tables []string
	}{
		{"empty", []string{""}},
		{"leading-space", []string{" rows"}},
		{"trailing-space", []string{"rows "}},
		{"control", []string{"rows\nsecret"}},
		{"nul", []string{"rows\x00suffix"}},
		{"duplicate", []string{"rows", "rows"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			singleStoreAcceptanceClearEnvironment(t)
			root := t.TempDir()
			// Configuration itself cannot produce a valid observation. Invalid
			// request validation must still win before store discovery begins.
			singleStoreTestConfiguration(t, "unavailable", nil)
			before := singleStoreAcceptanceSnapshot(t, root)
			observations, err := singleStoreAcceptanceInspect(t, newSingleStoreInspector(root), t.Context(), module.TableRequest{Installation: tc.tables})
			var typed *errs.Error
			if !errors.As(err, &typed) || typed.Kind != errs.Invalid || len(observations) != 0 {
				t.Fatalf("invalid request = %#v, %v; want a typed Invalid method error without observations", observations, err)
			}
			singleStoreAcceptanceUnchanged(t, root, before)
		})
	}
}

func TestSingleStoreAcceptanceCancellationPreservesErrorIdentity(t *testing.T) {
	for _, expired := range []bool{false, true} {
		name := "canceled"
		if expired {
			name = "deadline"
		}
		t.Run(name, func(t *testing.T) {
			singleStoreAcceptanceClearEnvironment(t)
			root := t.TempDir()
			singleStoreTestConfiguration(t, "unavailable", nil)
			ctx, cancel := context.WithCancel(t.Context())
			want := context.Canceled
			if expired {
				cancel()
				ctx, cancel = context.WithDeadline(t.Context(), time.Unix(1, 0))
				want = context.DeadlineExceeded
			}
			cancel()
			before := singleStoreAcceptanceSnapshot(t, root)
			observations, err := singleStoreAcceptanceInspect(t, newSingleStoreInspector(root), ctx, module.TableRequest{Installation: []string{"rows"}})
			if !errors.Is(err, want) || len(observations) != 0 {
				t.Fatalf("cancellation = %#v, %v; want errors.Is(..., %v) and no observations", observations, err, want)
			}
			singleStoreAcceptanceUnchanged(t, root, before)
		})
	}
}

func TestSingleStoreAcceptanceRedactsUninspectableStores(t *testing.T) {
	for _, tc := range []struct{ name, connection, label string }{
		{"corrupt-sqlite", "sqlite", "sqlite"},
		{"invalid-connection", "postgres://user:synthetic-credential-for-inspection-test@invalid.example/store", "<invalid>"},
		{"incomplete-postgres", "postgres", "postgres"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			singleStoreAcceptanceClearEnvironment(t)
			root := t.TempDir()
			const secret = "synthetic-credential-for-inspection-test"
			database := filepath.Join(root, secret+".sqlite")
			if err := os.WriteFile(database, []byte("not a SQLite database: "+secret), 0o600); err != nil {
				t.Fatal(err)
			}
			singleStoreTestConfiguration(t, tc.connection, map[string]any{"diagnostic_driver": tc.connection, "database": database, "prefix": ""})
			before := singleStoreAcceptanceSnapshot(t, root)
			observations, err := singleStoreAcceptanceInspect(t, newSingleStoreInspector(root), t.Context(), module.TableRequest{Installation: []string{"requested_rows"}})
			if err != nil {
				t.Fatalf("store failure escaped the per-store observation: %v", err)
			}
			got := singleStoreAcceptanceObservation(t, observations, tc.label)
			singleStoreAcceptanceUninspectable(t, got)
			singleStoreAcceptanceRedacted(t, got, secret, database, "postgres://", "invalid.example")
			singleStoreAcceptanceUnchanged(t, root, before)
		})
	}
}

func singleStoreAcceptanceClearEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{"DB_CONNECTION", "DB_DATABASE", "DB_HOST", "DB_PORT", "DB_USERNAME", "DB_PASSWORD", "DB_SCHEMA", "DB_SSLMODE"} {
		// Setenv preserves the caller's original environment for cleanup and
		// prevents this test from accidentally running in a parallel context.
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func singleStoreAcceptanceSQLite(t *testing.T, path, schema string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	conn, err := sqlite3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.Exec(schema); err != nil {
		t.Fatal(err)
	}
}

func singleStoreAcceptanceInspect(t *testing.T, inspector module.StoreInspector, ctx context.Context, req module.TableRequest) ([]module.TableObservation, error) {
	t.Helper()
	before := module.TableRequest{Installation: slices.Clone(req.Installation), Scoped: slices.Clone(req.Scoped), ScopedMigrations: slices.Clone(req.ScopedMigrations)}
	got, err := inspector.InspectTables(ctx, req)
	if !reflect.DeepEqual(req, before) {
		t.Error("InspectTables changed the caller's request slices")
	}
	return got, err
}

func singleStoreAcceptanceObservation(t *testing.T, got []module.TableObservation, label string) module.TableObservation {
	t.Helper()
	if len(got) != 1 {
		t.Fatalf("observations = %#v; want exactly one installation store", got)
	}
	observation := got[0]
	if observation.Scope != module.InstallationStore || observation.Connection != label || observation.Tenant != 0 || observation.Placement != "installation" || observation.TenantStatus != "" {
		t.Fatalf("single-store identity = %#v", observation)
	}
	return observation
}

func singleStoreAcceptanceUninspectable(t *testing.T, got module.TableObservation) {
	t.Helper()
	if got.Err == nil || got.Err.Code == "" || len(got.Present) != 0 || len(got.Missing) != 0 || len(got.Recorded) != 0 {
		t.Fatalf("uninspectable store claims table knowledge or lacks a typed coded error: %#v", got)
	}
}

func singleStoreAcceptanceRedacted(t *testing.T, got module.TableObservation, private ...string) {
	t.Helper()
	if errors.Unwrap(got.Err) != nil {
		t.Fatal("uninspectable-store error retains a raw driver or configuration cause")
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	public := string(raw) + " " + got.Err.Error()
	for _, value := range private {
		if strings.Contains(public, value) {
			t.Fatalf("store observation exposes configuration or driver details: %s", public)
		}
	}
}

func singleStoreAcceptanceNames(t *testing.T, got, want []string) {
	t.Helper()
	a, b := slices.Clone(got), slices.Clone(want)
	slices.Sort(a)
	slices.Sort(b)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("observed names = %#v; want exactly %#v", got, want)
	}
}

type singleStoreAcceptanceEntry struct {
	Mode     fs.FileMode
	Size     int64
	Modified time.Time
	Content  [sha256.Size]byte
}

// Use fresh handle metadata, not the directory enumeration cache. Keep the
// timestamp assertions meaningful on filesystems that defer directory metadata
// updates. Nonregular entries are never followed.
func singleStoreSnapshotInfo(name string) (fs.FileInfo, error) {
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

func singleStoreAcceptanceSnapshot(t *testing.T, root string) map[string]singleStoreAcceptanceEntry {
	t.Helper()
	result := map[string]singleStoreAcceptanceEntry{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := singleStoreSnapshotInfo(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		snapshot := singleStoreAcceptanceEntry{Mode: info.Mode(), Size: info.Size(), Modified: info.ModTime()}
		if info.Mode().IsRegular() {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			snapshot.Content = sha256.Sum256(raw)
		}
		result[name] = snapshot
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func singleStoreAcceptanceUnchanged(t *testing.T, root string, before map[string]singleStoreAcceptanceEntry) {
	t.Helper()
	if after := singleStoreAcceptanceSnapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("inspection changed files, directories, contents, modes, or modification times\nbefore: %#v\nafter: %#v", before, after)
	}
}

func TestSingleStoreAcceptanceSnapshotDetectsDirectoryAndContentChanges(t *testing.T) {
	root := t.TempDir()
	name := filepath.Join(root, "observed.sqlite")
	if err := os.WriteFile(name, []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	before := singleStoreAcceptanceSnapshot(t, root)
	changed := before["."].Modified.Add(-2 * time.Hour)
	if err := os.Chtimes(root, changed, changed); err != nil {
		t.Fatal(err)
	}
	after := singleStoreAcceptanceSnapshot(t, root)
	if after["."].Modified.Equal(before["."].Modified) {
		t.Fatal("snapshot missed a directory timestamp change")
	}
	if err := os.WriteFile(name, []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := singleStoreAcceptanceSnapshot(t, root); got["observed.sqlite"].Content == before["observed.sqlite"].Content {
		t.Fatal("snapshot missed a same-length content change")
	}
}
