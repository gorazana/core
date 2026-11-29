package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// hideUntracked sets status.showUntrackedFiles=no for every git child, as a
// user's configuration may.
func hideUntracked(t *testing.T) {
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "status.showUntrackedFiles")
	t.Setenv("GIT_CONFIG_VALUE_0", "no")
}

func TestCleanTreeCountsUntrackedFilesWhateverTheConfiguration(t *testing.T) {
	hideUntracked(t)
	root := fixture(t)
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(root, hotel); !errors.Is(err, ErrDirtyTree) {
		t.Fatalf("untracked file hidden by configuration: %v", err)
	}
	if f := (System{Root: root}).Probe(context.Background()); f.GitClean {
		t.Fatal("preflight reports a clean tree with an untracked file")
	}
}

func TestRestoreKeepsFilesThatWereUntrackedBeforeTheRun(t *testing.T) {
	hideUntracked(t)
	root := fixture(t)
	// Suppose the clean check were bypassed: the undo must still keep them.
	os.MkdirAll(filepath.Join(root, "notes"), 0o755)
	os.WriteFile(filepath.Join(root, "notes", "todo.txt"), []byte("mine\n"), 0o644)
	if err := SaveRun(root, "oldco", "github.com/acme/hotelhub", nil); err != nil {
		t.Fatal(err)
	}
	// The run renames, deletes a tracked file and creates an untracked one.
	os.WriteFile(filepath.Join(root, "go.mod"), []byte("module github.com/acme/hotelhub\n"), 0o644)
	os.Remove(filepath.Join(root, "AGENTS.md"))
	os.MkdirAll(filepath.Join(root, "made", "by"), 0o755)
	os.WriteFile(filepath.Join(root, "made", "by", "run.txt"), []byte("run\n"), 0o644)
	if err := (System{Root: root}).RestoreTree(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := read(t, root, "notes/todo.txt"); got != "mine\n" {
		t.Fatal("a user's untracked file was changed")
	}
	if read(t, root, "go.mod") != "module oldco\n\ngo 1.26.1\n" || read(t, root, "AGENTS.md") == "" {
		t.Fatal("tracked files were not restored")
	}
	if _, err := os.Stat(filepath.Join(root, "made")); !os.IsNotExist(err) {
		t.Fatal("the run's own untracked files were kept")
	}
	if _, err := os.Stat(recordFile(root)); !os.IsNotExist(err) {
		t.Fatal("the run record outlived the undo")
	}
}

func TestRunRecordBindsToItsRun(t *testing.T) {
	root := fixture(t)
	plan := &ModulePlan{Keep: []string{"health"}, Remove: []string{"cms"}}
	if err := SaveRun(root, "oldco", "github.com/acme/hotelhub", plan); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(recordFile(root)); err != nil {
		t.Fatal("no record")
	}
	// On the un-renamed tree the record does not apply and is deleted.
	if got, _ := LoadIntent(root); got != nil {
		t.Fatal("a record applied to an un-renamed tree")
	}
	if _, err := os.Stat(recordFile(root)); !os.IsNotExist(err) {
		t.Fatal("a stale record survived")
	}
	// The same run's renamed tree completes it.
	SaveRun(root, "oldco", "github.com/acme/hotelhub", plan)
	os.WriteFile(filepath.Join(root, "go.mod"), []byte("module github.com/acme/hotelhub\n"), 0o644)
	if got, _ := LoadIntent(root); got == nil || got.Remove[0] != "cms" {
		t.Fatalf("own record = %+v", got)
	}
	// After a commit (another HEAD) it no longer belongs to this tree.
	git(t, root, "-c", "user.email=f@example.test", "-c", "user.name=F", "commit", "-qam", "renamed")
	if got, _ := LoadIntent(root); got != nil {
		t.Fatal("a record applied after HEAD moved")
	}
	// Another target module path does not match either.
	SaveRun(root, "oldco", "github.com/other/x", plan)
	if got, _ := LoadIntent(root); got != nil {
		t.Fatal("a record for another module path applied")
	}
}
