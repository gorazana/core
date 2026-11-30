package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
	"gopkg.in/yaml.v3"
)

func TestNewPackageRunsOnCoreTestbench(t *testing.T) {
	target := filepath.Join(t.TempDir(), "inventory")
	if err := newPackage([]string{"inventory", "--group", "records", "--org", "example", "--dir", target}); err != nil {
		t.Fatal(err)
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
			if requirement.Mod.Version != "v0.2.0" {
				t.Fatalf("development generator must require core with its UI metadata API: %s", requirement.Mod.Version)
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
		if checkout[dependency] == "" {
			t.Errorf("CI has no checkout for required dependency %s", dependency)
		}
	}
	if len(commands) != 3 {
		t.Fatalf("want init, add, test through core CLI; got %v", commands)
	}
	cli := "go run github.com/gorazana/core/cmd/gorazana@main testbench "
	for i, operation := range []string{"init", "add", "test"} {
		if !strings.HasPrefix(commands[i], cli+operation) {
			t.Errorf("step %d: %s", i, commands[i])
		}
	}
	if !strings.Contains(commands[1], "defender tenancy package") {
		t.Errorf("dependencies must precede package in CI add: %s", commands[1])
	}
	if !strings.HasSuffix(commands[2], "test package") {
		t.Errorf("CI must test generated checkout: %s", commands[2])
	}
	readme, err := os.ReadFile(filepath.Join(target, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), "gorazana testbench") {
		t.Error("standalone README must explain core testbench")
	}
}
