package apppackages

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func filesWrite(t *testing.T, root, name, content string, mode os.FileMode) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, mode); err != nil {
		t.Fatal(err)
	}
}

func filesRead(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func filesMode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// expectedMode obtains the mode this filesystem actually exposes after chmod.
func expectedMode(t *testing.T, mode os.FileMode, directory bool) os.FileMode {
	t.Helper()
	reference := t.TempDir()
	if !directory {
		reference = filepath.Join(reference, "reference")
		if err := os.WriteFile(reference, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(reference, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(reference, 0700) })
	return filesMode(t, reference)
}

func TestFilesHashTreeIncludesGeneratedAndHiddenFiles(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{"module.go": "package sample", "resources/js/types/generated.ts": "export type ID = string", ".local": "note"}
	for path, data := range files {
		filesWrite(t, root, path, data, 0o644)
	}
	got, err := hashTree(root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for path, data := range files {
		want[path] = fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(data)))
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("hashes = %#v, want %#v", got, want)
	}
	filesWrite(t, root, "resources/js/types/generated.ts", "changed", 0o644)
	filesWrite(t, root, "untracked.txt", "new", 0o644)
	changed, err := hashTree(root)
	if err != nil || len(changed) != 4 || changed["resources/js/types/generated.ts"] == got["resources/js/types/generated.ts"] {
		t.Fatalf("generated edit or untracked file was lost: %#v, %v", changed, err)
	}
}

func TestFilesCopyTreeMakesReadonlySourceWritable(t *testing.T) {
	source, parent := t.TempDir(), t.TempDir()
	filesWrite(t, source, "module.go", "package sample", 0o444)
	filesWrite(t, source, "scripts/check", "#!/bin/sh\nexit 0\n", 0o555)
	filesWrite(t, source, "resources/js/types/generated.ts", "generated", 0o444)
	filesWrite(t, source, ".keep", "kept", 0o444)
	for _, junk := range []string{".git", ".gorazana", ".testbench", "node_modules", "vendor"} {
		filesWrite(t, source, junk+"/ignored", "junk", 0o644)
	}
	if err := os.Chmod(filepath.Join(source, "resources"), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(source, "resources"), 0o755) })
	sourceMode := filesMode(t, filepath.Join(source, "module.go"))
	sourceDirMode := filesMode(t, filepath.Join(source, "resources"))
	dest := filepath.Join(parent, "published")
	if err := copyTree(source, dest); err != nil {
		t.Fatal(err)
	}
	if got := filesRead(t, dest, "resources/js/types/generated.ts"); got != "generated" {
		t.Fatal(got)
	}
	if got := filesMode(t, filepath.Join(dest, "module.go")); got != expectedMode(t, 0o644, false) {
		t.Fatalf("file mode = %o", got)
	}
	if got := filesMode(t, filepath.Join(dest, "scripts/check")); got != expectedMode(t, 0o755, false) {
		t.Fatalf("executable mode = %o", got)
	}
	if got := filesMode(t, filepath.Join(dest, "resources")); got != expectedMode(t, 0o755, true) {
		t.Fatalf("directory mode = %o", got)
	}
	if got := filesMode(t, filepath.Join(source, "module.go")); got != sourceMode {
		t.Fatalf("source mode changed to %o", got)
	}
	if got := filesMode(t, filepath.Join(source, "resources")); got != sourceDirMode {
		t.Fatalf("source directory mode changed to %o", got)
	}
	hashes, err := hashTree(dest)
	if err != nil || len(hashes) != 4 {
		t.Fatalf("copied files = %#v, %v", hashes, err)
	}
}

func TestFilesCopyTreeRefusesExistingAndOverlappingDestinations(t *testing.T) {
	source, dest := t.TempDir(), t.TempDir()
	filesWrite(t, source, "module.go", "source", 0o644)
	filesWrite(t, dest, "custom.txt", "keep", 0o644)
	if err := copyTree(source, dest); err == nil {
		t.Fatal("merged into an existing destination")
	}
	if got := filesRead(t, dest, "custom.txt"); got != "keep" {
		t.Fatal(got)
	}
	if err := copyTree(source, filepath.Join(source, "published")); err == nil {
		t.Fatal("copied into the source tree")
	}
}

func TestFilesRejectSymlinks(t *testing.T) {
	outside, source, parent := t.TempDir(), t.TempDir(), t.TempDir()
	filesWrite(t, outside, "secret", "outside", 0o644)
	link := filepath.Join(source, "link")
	if err := os.Symlink(filepath.Join(outside, "secret"), link); err != nil {
		t.Skip(err)
	}
	if _, err := hashTree(source); err == nil {
		t.Fatal("hashed a symlink")
	}
	if err := copyTree(source, filepath.Join(parent, "published")); err == nil {
		t.Fatal("copied a symlink")
	}
	linkedRoot := filepath.Join(parent, "linked")
	if err := os.Symlink(outside, linkedRoot); err != nil {
		t.Fatal(err)
	}
	if _, err := newTransaction(linkedRoot); err == nil {
		t.Fatal("accepted a linked application root")
	}
	tx, err := newTransaction(parent)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Close()
	if err := tx.Watch("linked/secret"); err == nil {
		t.Fatal("watched through a linked parent")
	}
	if err := tx.Watch("linked"); err == nil {
		t.Fatal("watched a linked path")
	}
	if err := copyTree(outside, filepath.Join(linkedRoot, "published")); err == nil {
		t.Fatal("published through a linked parent")
	}
}

func TestFilesRejectSpecialFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("MSYS mkfifo creates a regular emulation file, not a Windows named pipe")
	}
	mkfifo, err := exec.LookPath("mkfifo")
	if err != nil {
		t.Skip("mkfifo unavailable")
	}
	source := t.TempDir()
	if err := exec.Command(mkfifo, filepath.Join(source, "pipe")).Run(); err != nil {
		t.Skip(err)
	}
	if _, err := hashTree(source); err == nil {
		t.Fatal("hashed a FIFO")
	}
	if err := copyTree(source, filepath.Join(t.TempDir(), "published")); err == nil {
		t.Fatal("copied a FIFO")
	}
	tx, err := newTransaction(source)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Close()
	if err := tx.Watch("pipe"); err == nil {
		t.Fatal("snapshotted a FIFO")
	}
}

func TestFilesTransactionRestoresContentModesAndAbsence(t *testing.T) {
	root := t.TempDir()
	filesWrite(t, root, "go.mod", "module before\n", 0o600)
	filesWrite(t, root, "modules/one/nested/original", "original", 0o400)
	filesWrite(t, root, "modules/one/.git/kept", "snapshot includes all files", 0o600)
	filesWrite(t, root, "modules/untouched/keep", "sibling", 0o644)
	if err := os.Chmod(filepath.Join(root, "modules/one/nested"), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "modules/one/nested"), 0o755) })
	moduleMode := filesMode(t, filepath.Join(root, "go.mod"))
	originalMode := filesMode(t, filepath.Join(root, "modules/one/nested/original"))
	nestedMode := filesMode(t, filepath.Join(root, "modules/one/nested"))
	tx, err := newTransaction(root)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Close()
	if rel, err := filepath.Rel(root, tx.backup); err != nil || rel == "." || !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Fatalf("backup is inside app: %s, %v", tx.backup, err)
	}
	for _, path := range []string{"go.mod", "modules/one", "modules/new/nested/module.go"} {
		if err := tx.Watch(path); err != nil {
			t.Fatal(err)
		}
	}
	filesWrite(t, root, "go.mod", "module after\n", 0o644)
	if err := tx.Watch("go.mod"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "modules/one/nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "modules/one")); err != nil {
		t.Fatal(err)
	}
	filesWrite(t, root, "modules/one/added", "remove me", 0o644)
	filesWrite(t, root, "modules/new/nested/module.go", "new", 0o644)
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got := filesRead(t, root, "go.mod"); got != "module before\n" {
		t.Fatal(got)
	}
	if got := filesMode(t, filepath.Join(root, "go.mod")); got != moduleMode {
		t.Fatalf("go.mod mode = %o", got)
	}
	if got := filesRead(t, root, "modules/one/nested/original"); got != "original" {
		t.Fatal(got)
	}
	if got := filesMode(t, filepath.Join(root, "modules/one/nested/original")); got != originalMode {
		t.Fatalf("original mode = %o", got)
	}
	if got := filesMode(t, filepath.Join(root, "modules/one/nested")); got != nestedMode {
		t.Fatalf("directory mode = %o", got)
	}
	if got := filesRead(t, root, "modules/one/.git/kept"); got != "snapshot includes all files" {
		t.Fatal(got)
	}
	if got := filesRead(t, root, "modules/untouched/keep"); got != "sibling" {
		t.Fatal(got)
	}
	for _, absent := range []string{"modules/one/added", "modules/new"} {
		if _, err := os.Lstat(filepath.Join(root, absent)); !os.IsNotExist(err) {
			t.Fatalf("%s still exists: %v", absent, err)
		}
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := tx.Close(); err != nil {
		t.Fatal(err)
	}
	if err := tx.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tx.backup); !os.IsNotExist(err) {
		t.Fatalf("backup remains: %v", err)
	}
}

func TestFilesTransactionRefusesEscapesAndOverlaps(t *testing.T) {
	root := t.TempDir()
	tx, err := newTransaction(root)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Close()
	for _, path := range []string{".", "..", "../outside", filepath.Join(root, "absolute"), "a/../../outside"} {
		if err := tx.Watch(path); err == nil {
			t.Errorf("accepted path %q", path)
		}
	}
	if err := tx.Watch("one"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Watch("one/child"); err == nil {
		t.Fatal("accepted a child overlap")
	}
	if err := tx.Watch("two/child"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Watch("two"); err == nil {
		t.Fatal("accepted a parent overlap")
	}
}

func TestFilesRollbackPreservesNewSiblings(t *testing.T) {
	root := t.TempDir()
	tx, err := newTransaction(root)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Close()
	if err := tx.Watch("generated/nested/output.ts"); err != nil {
		t.Fatal(err)
	}
	filesWrite(t, root, "generated/nested/output.ts", "generated", 0o644)
	filesWrite(t, root, "generated/nested/keep.txt", "unrelated", 0o644)
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got := filesRead(t, root, "generated/nested/keep.txt"); got != "unrelated" {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(root, "generated/nested/output.ts")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestFilesRollbackRefusesRedirectedParentsAndKeepsBackup(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	filesWrite(t, root, "safe/output", "before", 0o600)
	filesWrite(t, outside, "output", "outside", 0o644)
	tx, err := newTransaction(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Watch("safe/output"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "safe")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "safe")); err != nil {
		t.Skip(err)
	}
	if err := tx.Rollback(); err == nil {
		t.Fatal("restored through a symlink")
	}
	if got := filesRead(t, outside, "output"); got != "outside" {
		t.Fatal(got)
	}
	if err := tx.Close(); err == nil {
		t.Fatal("discarded a backup after incomplete rollback")
	}
	if _, err := os.Stat(tx.backup); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "safe")); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got := filesRead(t, root, "safe/output"); got != "before" {
		t.Fatal(got)
	}
	if err := tx.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestFilesRecoveryManifestSurvivesIncompleteRollback(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	filesWrite(t, root, "safe/nested/output", "original private file", 0o600)
	if err := os.Chmod(filepath.Join(root, "safe/nested"), 0o750); err != nil {
		t.Fatal(err)
	}
	originalDirectoryMode := filesMode(t, filepath.Join(root, "safe/nested"))
	originalFileMode := filesMode(t, filepath.Join(root, "safe/nested/output"))
	tx, err := newTransaction(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = filesRemoveTree(tx.backup) })
	if err := tx.Watch("safe/nested"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Watch("generated/nested/output.ts"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(tx.backup, "manifest.json"))
	if err != nil {
		t.Fatal("Watch returned without recovery metadata:", err)
	}
	var manifest struct {
		Schema    int
		Root      string
		Snapshots []struct {
			Relative, Backup string
			Existed          bool
			Entries          []struct {
				Name string
				Mode uint32
			}
			AbsentParents []string
		}
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Schema != 1 || manifest.Root != root || len(manifest.Snapshots) != 2 {
		t.Fatalf("incomplete recovery metadata: %s", raw)
	}
	first, absent := manifest.Snapshots[0], manifest.Snapshots[1]
	if first.Relative != "safe/nested" || first.Backup != "0" || !first.Existed {
		t.Fatalf("lost original mapping: %#v", first)
	}
	modes := map[string]os.FileMode{}
	for _, entry := range first.Entries {
		modes[entry.Name] = os.FileMode(entry.Mode)
	}
	if !modes["."].IsDir() || modes["."].Perm() != originalDirectoryMode || modes["output"].Perm() != originalFileMode {
		t.Fatalf("lost original file modes: %#v", modes)
	}
	if got := filesRead(t, tx.backup, first.Backup+"/output"); got != "original private file" {
		t.Fatalf("backup mapping does not resolve original bytes: %q", got)
	}
	if absent.Relative != "generated/nested/output.ts" || absent.Existed || len(absent.Entries) != 0 || !reflect.DeepEqual(absent.AbsentParents, []string{"generated/nested", "generated"}) {
		t.Fatalf("lost absent paths: %#v", absent)
	}
	info, err := os.Stat(filepath.Join(tx.backup, "manifest.json"))
	if err != nil || info.Mode().Perm() != expectedMode(t, 0o600, false) {
		t.Fatalf("recovery metadata is not private: %v, %v", info, err)
	}
	if err := os.RemoveAll(filepath.Join(root, "safe")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "safe")); err != nil {
		t.Skip(err)
	}
	if err := tx.Rollback(); err == nil {
		t.Fatal("expected unsafe-parent rollback refusal")
	}
	if err := tx.Close(); err == nil {
		t.Fatal("discarded incomplete recovery backup")
	}
	retained, err := os.ReadFile(filepath.Join(tx.backup, "manifest.json"))
	if err != nil || string(retained) != string(raw) {
		t.Fatalf("recovery metadata was discarded: %v", err)
	}
}

func TestFilesWatchRefusesIncompleteRecoveryMetadata(t *testing.T) {
	root := t.TempDir()
	filesWrite(t, root, "original", "unchanged", 0o600)
	tx, err := newTransaction(root)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Close()
	if err := os.Mkdir(filepath.Join(tx.backup, "manifest.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := tx.Watch("original"); err == nil {
		t.Fatal("Watch succeeded without persisting recovery metadata")
	}
	if len(tx.snapshots) != 0 {
		t.Fatal("failed snapshot became eligible for mutation")
	}
	if got := filesRead(t, root, "original"); got != "unchanged" {
		t.Fatal(got)
	}
}
