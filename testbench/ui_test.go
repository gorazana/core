package testbench

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddPackagesChecksEveryUIBeforeAnyLinkOrCommand(t *testing.T) {
	for _, declaration := range []string{`{"special":{"vue":[]}}`, `{"special":{}}`, `{"special":{"react":["Designer"]}}`, `{"special":{"react":["../Designer"]}}`, `{"special":{"react":null}}`} {
		t.Run(declaration, func(t *testing.T) {
			app := benchApplicationFixture(t, "example.com/bench")
			beforeMod := get(t, app, "go.mod")
			access := benchSourceFixture(t, "access", nil, nil)
			tenancy := benchSourceFixture(t, "tenancy", nil, nil)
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
			if get(t, app, "bootstrap/modules.go") != bare || get(t, app, "go.mod") != beforeMod {
				t.Fatal("UI refusal changed application source")
			}
			if _, err := os.Lstat(filepath.Join(app, "modules")); !os.IsNotExist(err) {
				t.Fatal("an earlier package was linked before later UI refusal")
			}
		})
	}
}

func TestReadPackageSourceRejectsMalformedUI(t *testing.T) {
	for _, fields := range []string{
		`"ui":null`, `"ui":{"special":{"react":null}}`,
		`"ui":{"special":{"react":[],"react":["Designer"]}}`, `"ui":{"special":{"react":["Designer","Designer"]}}`,
		`"UI":{"special":{"react":[]}}`, `"ui":{"special":{"react":[]}},"ui":{"special":{"vue":[]}}`,
	} {
		t.Run(fields, func(t *testing.T) {
			dir := benchSourceFixture(t, "access", nil, nil)
			raw := get(t, dir, "module.json")
			put(t, dir, "module.json", strings.TrimSuffix(raw, "}")+`,`+fields+`}`)
			if _, err := readPackageSource(dir); err == nil {
				t.Fatal("source manifest bypassed strict UI validation")
			}
		})
	}
}

func TestAddPackagesAcceptsExplicitReactSupportAndNestedSpecialPage(t *testing.T) {
	for _, special := range []bool{false, true} {
		app := benchApplicationFixture(t, "example.com/bench")
		dir := benchSourceFixture(t, "access", nil, nil)
		declaration := `{"special":{"react":[]}}`
		if special {
			declaration = `{"special":{"react":["admin/Designer"]}}`
			put(t, dir, "ui/react/admin/Designer.tsx", "export default null\n")
		}
		raw := get(t, dir, "module.json")
		put(t, dir, "module.json", strings.TrimSuffix(raw, "}")+`,"ui":`+declaration+`}`)
		if err := addPackages(app, []string{dir}, benchExecutor(t, nil)); err != nil {
			t.Fatal(err)
		}
		if target, err := os.Readlink(filepath.Join(app, "modules/access")); err != nil || !sameDirectory(target, dir) {
			t.Fatalf("valid React package not linked: %q, %v", target, err)
		}
	}
}
