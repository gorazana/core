package archtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// tenancyEnvironmentFiles are the non-test files that may still name a
// TENANT_* setting, each until the step that deletes the whole file (ADR-23
// R60.11). Each such step deletes its entries; nothing is added.
var tenancyEnvironmentFiles = []string{
	"console/moduletools/setup/README.md",        // step 23
	"console/moduletools/setup/init.go",          // step 23
	"console/moduletools/setup/plan.go",          // step 23
	"console/moduletools/setup/wizard.go",        // step 23
	"console/starter_init.go",                    // step 23
	"stubs/bootstrap/module_description.go.stub", // step 23
	"stubs/tests/e2e/audit/crawl.spec.ts",        // step 18
	"stubs/tests/e2e/fixtures.ts",                // step 18
}

var tenancyEnvironmentName = regexp.MustCompile(`\bTENANT_[A-Z0-9_]+`)

func TestTenancyEnvironmentNamesOnlyInListedFiles(t *testing.T) {
	root, err := moduleRoot("")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "ls-files", "--cached", "-z")
	cmd.Dir = root
	listed, err := cmd.Output()
	if err != nil {
		t.Skipf("git ls-files: %v", err)
	}
	var found []string
	for _, name := range strings.Split(string(listed), "\x00") {
		if name == "" || strings.HasPrefix(name, "docs/") || strings.Contains("/"+name, "/testdata/") || strings.Contains(filepath.Base(name), "_test.") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			t.Fatal(err)
		}
		if tenancyEnvironmentName.Match(raw) {
			found = append(found, name)
		}
	}
	for _, name := range found {
		if !slices.Contains(tenancyEnvironmentFiles, name) {
			t.Errorf("%s names a TENANT_* setting; tenancy documents and sets its own (ADR-23 R60.11)", name)
		}
	}
	for _, name := range tenancyEnvironmentFiles {
		if !slices.Contains(found, name) {
			t.Errorf("%s no longer names a TENANT_* setting; delete its entry (ADR-23 R60.11)", name)
		}
	}
}

// ADR-23 R60.4: the account foreign-key detach left database's API; core's
// private copy serves only its workspace migrations until step 20.
func TestAccountKeysStayPrivateToWorkspace(t *testing.T) {
	root, err := moduleRoot("")
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := os.ReadFile(filepath.Join(root, "testing", "archtest", "api", "database.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(snapshot), "DetachAccountForeignKeys") {
		t.Fatal("the database API snapshot still has DetachAccountForeignKeys")
	}
	const private = `"github.com/gorazana/core/workspace/internal/accountkeys"`
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			if rel == "workspace" || strings.HasPrefix(entry.Name(), ".") && rel != "." || entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(raw), private) {
			t.Errorf("%s imports workspace/internal/accountkeys", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
