package appinit

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	core "github.com/gorazana/core"
)

// TestBrowserStubsNameNoIdentityPackage keeps defender's code and paths out
// of core's browser stubs: the identity package ships its own browser
// sign-in (ADR-23 R59.6).
func TestBrowserStubsNameNoIdentityPackage(t *testing.T) {
	forbidden := []*regexp.Regexp{
		regexp.MustCompile(`/login`), regexp.MustCompile(`(?i)password`), regexp.MustCompile(`"access"`),
		regexp.MustCompile(`/admin/`), regexp.MustCompile(`github\.com/gorazana/defender`),
	}
	checked := 0
	err := fs.WalkDir(core.Stubs, "stubs", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !strings.HasPrefix(name, "stubs/tests/") && !strings.HasPrefix(name, "stubs/scripts/") && name != "stubs/playwright.config.ts" {
			return nil
		}
		data, err := fs.ReadFile(core.Stubs, name)
		if err != nil {
			return err
		}
		checked++
		for _, pattern := range forbidden {
			if location := pattern.FindIndex(data); location != nil {
				line := strings.Count(string(data[:location[0]]), "\n") + 1
				t.Errorf("%s:%d matches %s", name, line, pattern)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no browser stub was checked")
	}
}
