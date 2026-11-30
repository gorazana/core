package testbench

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJunctionFallbackOnlyAfterWindowsSymlinkFailure(t *testing.T) {
	denied := errors.New("symlink privilege unavailable")
	for _, platform := range []string{"windows", "linux"} {
		for _, fail := range []bool{false, true} {
			called := false
			err := makeDirectoryLink("target", "link", platform, func(src, dst string) error {
				if fail {
					return denied
				}
				return nil
			}, func(src, dst string) error {
				called = true
				if src != "target" || dst != "link" {
					t.Fatal(src, dst)
				}
				return nil
			})
			if called != (platform == "windows" && fail) || (err != nil) != (platform == "linux" && fail) {
				t.Fatal(platform, fail, called, err)
			}
		}
	}
}
func TestMissingCheckoutExplainsRelativePaths(t *testing.T) {
	parent := t.TempDir()
	for _, name := range []string{"notes", "defender"} {
		put(t, filepath.Join(parent, name), "module.json", "{}")
	}
	t.Chdir(filepath.Join(parent, "notes"))
	for dir, hint := range map[string]string{"notes": "use .", "defender": filepath.Join("..", "defender")} {
		_, err := resolveCheckout(dir)
		if err == nil || !strings.Contains(err.Error(), hint) || !strings.Contains(err.Error(), filepath.Join(parent, "notes")) {
			t.Fatal(dir, err)
		}
	}
	got, err := resolveCheckout(".")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(got, "module.json")); err != nil {
		t.Fatal(err)
	}
}
