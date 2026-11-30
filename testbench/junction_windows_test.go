//go:build windows

package testbench

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsJunctionWithShellMetacharacters(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "source & %PATH% !")
	link := filepath.Join(dir, "live & %TEMP% !")
	put(t, target, "sentinel.txt", "keep")
	if err := junction(target, link); err != nil {
		t.Fatal(err)
	}
	if got := get(t, link, "sentinel.txt"); got != "keep" {
		t.Fatal(got)
	}
	if err := os.RemoveAll(link); err != nil {
		t.Fatal(err)
	}
	if got := get(t, target, "sentinel.txt"); got != "keep" {
		t.Fatal(got)
	}
}
