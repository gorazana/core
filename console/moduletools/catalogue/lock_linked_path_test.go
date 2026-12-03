package catalogue

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestLinkedSourcePath(t *testing.T) {
	valid := []string{"../checkout", "../../work/notes", "checkout", filepath.Join(t.TempDir(), "notes")}
	invalid := []string{"", " ../notes", "../notes ", "../notes/", "../notes\\", "../notes\n", "../notes\x00", "../notes/../other", "./checkout"}
	if runtime.GOOS == "windows" {
		valid = append(valid, `C:\work\notes`, `C:/work/notes`, `\\host\share\notes`)
		invalid = append(invalid, `C:notes`, `C:`, `\notes`)
	}
	for _, value := range valid {
		if !linkedSourcePath(value) {
			t.Errorf("clean checkout path %q was refused", value)
		}
	}
	for _, value := range invalid {
		if linkedSourcePath(value) {
			t.Errorf("ambiguous checkout path %q was accepted", value)
		}
	}
}
