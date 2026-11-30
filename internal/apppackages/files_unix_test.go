//go:build unix

package apppackages

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestFilesRejectSpecialFiles(t *testing.T) {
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
