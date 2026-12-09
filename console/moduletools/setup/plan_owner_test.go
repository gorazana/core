package setup

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// ADR-23 R64.3 §1: the wizard names the operator with --operator-email and
// never passes an owner flag, in either organisation mode.
func TestBuildPlanCreatesTheTenantWithTheOperator(t *testing.T) {
	for _, mode := range []string{"multi", "single"} {
		t.Run(mode, func(t *testing.T) {
			a := Answers{OrganisationMode: mode, Tenant: true, TenantName: "Grand Hotel", TenantDomain: "Grand.Localhost", AdminEmail: "admin@example.test"}
			a.Identity.TenantLabel = "Hotel"
			var create []string
			for _, action := range BuildPlan(a, Facts{}) {
				if action.Kind == ActionCommand && len(action.Command.Args) > 0 && action.Command.Args[0] == "tenant:create" {
					create = action.Command.Args[1:]
				}
			}
			want := []string{"--name=Grand Hotel", "--slug=grand-hotel", "--domain=grand.localhost", "--operator-email=admin@example.test"}
			if !slices.Equal(create, want) {
				t.Fatalf("tenant:create args = %q, want %q", create, want)
			}
			for _, arg := range create {
				if strings.HasPrefix(arg, "--owner-") {
					t.Fatalf("tenant:create passes %s", arg)
				}
			}
			for _, value := range EnvValues(a) {
				if value.Key == "TENANT_DEFAULT_OWNER_EMAIL" {
					t.Fatal("EnvValues writes TENANT_DEFAULT_OWNER_EMAIL")
				}
			}
		})
	}
}

// No non-test file under console/ passes an owner flag (ADR-23 R64.3 §1).
func TestConsoleNamesNoOwnerFlag(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, flag := range []string{"--owner-email", "--owner-name"} {
			if strings.Contains(string(raw), flag) {
				t.Errorf("%s contains %s", path, flag)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
