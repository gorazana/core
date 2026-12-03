package testbench

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddPackagesChecksEveryUIBeforeAnyLinkOrCommand(t *testing.T) {
	for _, declaration := range []string{`{"vue":[]}`, `{}`, `{"react":["Designer"]}`, `{"react":null}`} {
		t.Run(declaration, func(t *testing.T) {
			app := t.TempDir()
			put(t, app, "go.mod", "module example.com/bench\n")
			benchLinkedLockFixture(t, app)
			put(t, app, "bootstrap/modules.go", bare)
			access := dependencyFixture(t, "access", "identity")
			tenancy := dependencyFixture(t, "tenancy", "platform", "access")
			raw := get(t, tenancy, "module.json")
			put(t, tenancy, "module.json", strings.TrimSuffix(raw, "}")+`,"ui":`+declaration+`}`)
			put(t, tenancy, "ui/react/Other.tsx", "export default null\n")
			err := addPackages(app, []string{access, tenancy}, func(cmd *exec.Cmd) error {
				t.Fatalf("incompatible selection executed %q", cmd.Args)
				return nil
			})
			if err == nil {
				t.Fatal("accepted unsupported kit or missing declared page")
			}
			if get(t, app, "bootstrap/modules.go") != bare || get(t, app, "go.mod") != "module example.com/bench\n" {
				t.Fatal("UI refusal changed application source")
			}
			if _, err := os.Lstat(filepath.Join(app, "modules")); !os.IsNotExist(err) {
				t.Fatal("an earlier package was linked before later UI refusal")
			}
		})
	}
}

func TestReadPackageRejectsMalformedUIInCompactMetadata(t *testing.T) {
	for _, fields := range []string{
		`"ui":null`, `"ui":{"react":null}`, `"ui":{"react":["../Designer"]}`,
		`"ui":{"react":[],"react":["Designer"]}`, `"ui":{"react":["Designer","Designer"]}`,
		`"UI":{"react":[]}`, `"ui":{"react":[]},"ui":{"vue":[]}`,
	} {
		t.Run(fields, func(t *testing.T) {
			dir := dependencyFixture(t, "access", "identity")
			raw := get(t, dir, "module.json")
			put(t, dir, "module.json", strings.TrimSuffix(raw, "}")+`,`+fields+`}`)
			if _, err := readPackage(dir); err == nil {
				t.Fatal("compact manifest bypassed strict UI validation")
			}
		})
	}
}

func TestAddPackagesAcceptsExplicitReactSupportAndNestedSpecialPage(t *testing.T) {
	for _, special := range []bool{false, true} {
		app := t.TempDir()
		put(t, app, "go.mod", "module example.com/bench\n")
		benchLinkedLockFixture(t, app)
		put(t, app, "bootstrap/modules.go", bare)
		dir := dependencyFixture(t, "access", "identity")
		declaration := `{"react":[]}`
		if special {
			declaration = `{"react":["admin/Designer"]}`
			put(t, dir, "ui/react/admin/Designer.tsx", "export default null\n")
		}
		raw := get(t, dir, "module.json")
		put(t, dir, "module.json", strings.TrimSuffix(raw, "}")+`,"ui":`+declaration+`}`)
		if err := addPackages(app, []string{dir}, func(*exec.Cmd) error { return nil }); err != nil {
			t.Fatal(err)
		}
		if target, err := os.Readlink(filepath.Join(app, "modules/identity/access")); err != nil || !sameDirectory(target, dir) {
			t.Fatalf("valid React package not linked: %q, %v", target, err)
		}
	}
}
