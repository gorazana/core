package appui

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInstalledPackageRootAcceptsContainedDependencies(t *testing.T) {
	for _, test := range []struct {
		name            string
		linkedPackage   bool
		aliasedAncestor bool
	}{
		{name: "npm"},
		{name: "pnpm", linkedPackage: true},
		{name: "npm beneath aliased ancestor", aliasedAncestor: true},
		{name: "pnpm beneath aliased ancestor", linkedPackage: true, aliasedAncestor: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			base := t.TempDir()
			root := filepath.Join(base, "physical", "application")
			packagePath := "node_modules/@gorazana/ui-react"
			if test.linkedPackage {
				packagePath = "node_modules/.pnpm/@gorazana+ui-react@0.2.0/node_modules/@gorazana/ui-react"
			}
			writeFixture(t, root, packagePath+"/package.json", `{"name":"@gorazana/ui-react"}`)
			target := filepath.Join(root, filepath.FromSlash(packagePath))
			if test.linkedPackage {
				packageRootDirectoryLink(t, target, filepath.Join(root, "node_modules", "@gorazana", "ui-react"))
			}
			if test.aliasedAncestor {
				alias := filepath.Join(base, "alias")
				packageRootDirectoryLink(t, filepath.Join(base, "physical"), alias)
				root = filepath.Join(alias, "application")
			}
			got, err := installedPackageRoot(root, ReactPackage)
			if err != nil {
				t.Fatal(err)
			}
			want, err := filepath.EvalSymlinks(target)
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Fatalf("installed package root = %q, want %q", got, want)
			}
		})
	}
}

func TestInstalledPackageRootRejectsExternalDependencies(t *testing.T) {
	for _, ancestor := range []string{"physical", "alias"} {
		t.Run(ancestor, func(t *testing.T) {
			base := t.TempDir()
			root := filepath.Join(base, "physical", "application")
			outside := filepath.Join(root, "node_modules-external", "ui-react")
			writeFixture(t, outside, "package.json", `{"name":"@gorazana/ui-react"}`)
			packageRootDirectoryLink(t, outside, filepath.Join(root, "node_modules", "@gorazana", "ui-react"))
			if ancestor == "alias" {
				packageRootDirectoryLink(t, filepath.Join(base, "physical"), filepath.Join(base, "alias"))
				root = filepath.Join(base, "alias", "application")
			}
			if _, err := installedPackageRoot(root, ReactPackage); err == nil || !strings.Contains(err.Error(), "resolves outside staged node_modules") {
				t.Fatalf("external dependency was not rejected: %v", err)
			}
		})
	}
}

func TestInstalledPackageRootRejectsLinkedModulesDirectory(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeFixture(t, outside, "@gorazana/ui-react/package.json", `{"name":"@gorazana/ui-react"}`)
	packageRootDirectoryLink(t, outside, filepath.Join(root, "node_modules"))
	if _, err := installedPackageRoot(root, ReactPackage); err == nil || !strings.Contains(err.Error(), "node_modules must be a regular directory") {
		t.Fatalf("linked node_modules was not rejected: %v", err)
	}
}

func packageRootDirectoryLink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		// Directory junctions do not require the Developer Mode used for symlinks.
		output, err := exec.Command("cmd.exe", "/c", "mklink", "/J", link, target).CombinedOutput()
		if err != nil {
			t.Fatalf("create directory junction: %v\n%s", err, output)
		}
		return
	}
	relative, err := filepath.Rel(filepath.Dir(link), target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(relative, link); err != nil {
		t.Fatal(err)
	}
}
