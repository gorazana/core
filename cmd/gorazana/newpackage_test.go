package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/scaffold"
	"golang.org/x/mod/modfile"
	"gopkg.in/yaml.v3"
)

func TestNewPackageRunsOnCoreTestbench(t *testing.T) {
	target := filepath.Join(t.TempDir(), "inventory")
	if err := newPackage([]string{"inventory", "--org", "example", "--dir", target}); err != nil {
		t.Fatal(err)
	}
	baseline, err := os.ReadFile(filepath.Join(target, "testing", "archtest", "baseline", "P-3.json"))
	if err != nil || string(baseline) != "[]\n" {
		t.Fatalf("new package must start with an empty table baseline: %q, %v", baseline, err)
	}
	raw, err := os.ReadFile(filepath.Join(target, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	mod, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if mod.Module.Mod.Path != "github.com/example/inventory" {
		t.Fatalf("unexpected module path: %s", mod.Module.Mod.Path)
	}
	found, foundCore := false, false
	for _, requirement := range mod.Require {
		if requirement.Mod.Path == "github.com/goravel/framework" {
			found = true
			if requirement.Mod.Version != "v1.18.0" {
				t.Fatalf("Goravel changed: %s", requirement.Mod.Version)
			}
		}
		if requirement.Mod.Path == "github.com/gorazana/core" {
			foundCore = true
			if requirement.Mod.Version != "v0.9.0" {
				t.Fatalf("development generator must require core with its schema-2 module API: %s", requirement.Mod.Version)
			}
		}
	}
	if !found {
		t.Fatal("generated package must require Goravel")
	}
	if !foundCore {
		t.Fatal("generated package must require core")
	}
	raw, err = os.ReadFile(filepath.Join(target, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "windows-latest") || !strings.Contains(string(raw), "ubuntu-24.04") {
		t.Fatal("generated workflow must cover Windows and Linux")
	}
	var workflow struct {
		Jobs map[string]struct {
			Steps []struct {
				Uses string            `yaml:"uses"`
				Run  string            `yaml:"run"`
				With map[string]string `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(raw, &workflow); err != nil {
		t.Fatal(err)
	}
	checkout := map[string]string{}
	commands := []string{}
	for _, step := range workflow.Jobs["testbench"].Steps {
		if strings.HasPrefix(step.Uses, "actions/checkout@") {
			checkout[step.With["repository"]] = step.With["path"]
		}
		if strings.Contains(step.Run, " testbench ") {
			commands = append(commands, step.Run)
		}
	}
	if _, old := checkout["gorazana/testbench"]; old {
		t.Error("CI still checks out separate testbench")
	}
	for _, dependency := range []string{"gorazana/defender", "gorazana/tenancy"} {
		if checkout[dependency] != "" {
			t.Errorf("CI must test the generated package without %s", dependency)
		}
	}
	if len(commands) != 3 {
		t.Fatalf("want init, add, test through core CLI; got %v", commands)
	}
	cli := "go run github.com/gorazana/core/cmd/gorazana@v0.9.0 testbench "
	for i, operation := range []string{"init", "add", "test"} {
		if !strings.HasPrefix(commands[i], cli+operation) {
			t.Errorf("step %d: %s", i, commands[i])
		}
	}
	if commands[0] != cli+"init --version v0.9.0" {
		t.Errorf("CI must install the same released core as its tool: %s", commands[0])
	}
	if commands[1] != cli+"add package" {
		t.Errorf("only this package should be added: %s", commands[1])
	}
	if !strings.HasSuffix(commands[2], "test package") {
		t.Errorf("CI must test generated checkout: %s", commands[2])
	}
	readme, err := os.ReadFile(filepath.Join(target, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), "\ngorazana testbench init --version v0.9.0\n") {
		t.Error("development generator README must install the same compatible core")
	}
}

func TestNewPackageRejectsRemovedGroupBeforeCreatingFiles(t *testing.T) {
	target := filepath.Join(t.TempDir(), "inventory")
	if err := newPackage([]string{"inventory", "--group", "records", "--dir", target}); err == nil || !strings.Contains(err.Error(), "group") {
		t.Fatalf("removed group flag was accepted: %v", err)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("invalid command created package files: %v", err)
	}
}

func TestPackageCoreVersionKeepsDependencyWorkflowAndREADMEAligned(t *testing.T) {
	for _, version := range []string{"v0.4.0", "v0.2.1-0.20261130010203-abcdef012345"} {
		t.Run(version, func(t *testing.T) {
			files, err := scaffold.RenderPackage("inventory", "github.com/example/inventory", false)
			if err != nil {
				t.Fatal(err)
			}
			setPackageCoreVersion(files, "github.com/example/inventory", version)
			mod, err := modfile.Parse("go.mod", files["go.mod"], nil)
			if err != nil {
				t.Fatal(err)
			}
			foundCore := false
			for _, requirement := range mod.Require {
				if requirement.Mod.Path == "github.com/gorazana/core" {
					foundCore = true
					if requirement.Mod.Version != version {
						t.Errorf("core dependency = %s, want %s", requirement.Mod.Version, version)
					}
				}
			}
			if !foundCore {
				t.Fatal("generated package must require core")
			}
			if !strings.Contains(string(files[".github/workflows/ci.yml"]), "windows-latest") || !strings.Contains(string(files[".github/workflows/ci.yml"]), "ubuntu-24.04") {
				t.Fatal("generated workflow must cover Windows and Linux")
			}
			var workflow struct {
				Jobs map[string]struct {
					Steps []struct {
						Run string `yaml:"run"`
					} `yaml:"steps"`
				} `yaml:"jobs"`
			}
			if err := yaml.Unmarshal(files[".github/workflows/ci.yml"], &workflow); err != nil {
				t.Fatal(err)
			}
			var commands []string
			for _, step := range workflow.Jobs["testbench"].Steps {
				if strings.Contains(step.Run, " testbench ") {
					commands = append(commands, step.Run)
				}
			}
			cli := "go run github.com/gorazana/core/cmd/gorazana@" + version + " testbench "
			want := []string{cli + "init --version " + version, cli + "add package", cli + "test package"}
			if strings.Join(commands, "\n") != strings.Join(want, "\n") {
				t.Errorf("CI must use the generated dependency version: got %v, want %v", commands, want)
			}
			if !strings.Contains(string(files["README.md"]), "\ngorazana testbench init --version "+version+"\n") {
				t.Errorf("standalone README must install core %s", version)
			}
		})
	}
}

func TestPackageCoreVersionPinsCRLFREADME(t *testing.T) {
	files := map[string][]byte{
		"README.md": []byte("# Inventory\r\n\r\n```sh\r\ngorazana testbench init\r\ngorazana testbench add inventory\r\n```\r\n"),
	}
	setPackageCoreVersion(files, "github.com/example/inventory", "v0.2.1-0.20261130010203-abcdef012345")
	want := "# Inventory\n\n```sh\ngorazana testbench init --version v0.2.1-0.20261130010203-abcdef012345\ngorazana testbench add inventory\n```\n"
	if got := string(files["README.md"]); got != want {
		t.Errorf("generated README must pin core even when the template uses CRLF: got %q, want %q", got, want)
	}
}
