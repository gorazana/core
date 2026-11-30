package appinit

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type frontendWorkflow struct {
	On          map[string]any    `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Env         map[string]string `yaml:"env"`
	Jobs        map[string]struct {
		RunsOn string `yaml:"runs-on"`
		Steps  []struct {
			Uses string            `yaml:"uses"`
			With map[string]string `yaml:"with"`
			If   string            `yaml:"if"`
			Run  string            `yaml:"run"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

func TestWriteFrontendCIUsesRecordedManager(t *testing.T) {
	for _, tc := range []struct {
		name, declaration, manager, lockfile, install string
	}{
		{"default", "", "npm", "package-lock.json", "npm ci --no-audit --no-fund"},
		{"npm", "npm@10.9.4", "npm", "package-lock.json", "npm ci --no-audit --no-fund"},
		{"pnpm", "pnpm@10.11.0", "pnpm", "pnpm-lock.yaml", "pnpm install --frozen-lockfile"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := writeFrontendCI(root, tc.declaration); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "gorazana.yml"))
			if err != nil {
				t.Fatal(err)
			}
			var workflow frontendWorkflow
			if err := yaml.Unmarshal(raw, &workflow); err != nil {
				t.Fatalf("invalid generated workflow: %v", err)
			}
			for _, trigger := range []string{"push", "pull_request"} {
				if _, ok := workflow.On[trigger]; !ok {
					t.Errorf("missing %s trigger", trigger)
				}
			}
			if workflow.Permissions["contents"] != "read" {
				t.Errorf("checkout permissions = %v", workflow.Permissions)
			}
			for key, want := range map[string]string{
				"GOPRIVATE": "github.com/gorazana/*",
				"GH_TOKEN":  "${{ secrets.GORAZANA_CI_TOKEN || secrets.GORAZANA_READ_TOKEN }}",
				"GOWORK":    "off", "GOTOOLCHAIN": "local",
			} {
				if workflow.Env[key] != want {
					t.Errorf("%s = %q, want %q", key, workflow.Env[key], want)
				}
			}
			job, ok := workflow.Jobs["verify"]
			if !ok || job.RunsOn != "ubuntu-24.04" {
				t.Fatalf("missing verification job: %+v", workflow.Jobs)
			}
			cacheAt, managerAt, dependenciesAt, buildAt, testAt := -1, -1, -1, -1, -1
			checkout, goSetup, auth, cli, tygo, appKey := false, false, false, false, false, false
			for i, step := range job.Steps {
				switch step.Uses {
				case "actions/checkout@11d5960a326750d5838078e36cf38b85af677262":
					checkout = step.With["persist-credentials"] == "false"
				case "actions/setup-go@40f1582b2485089dde7abd97c1529aa768e1baff":
					goSetup = step.With["go-version"] == "1.26.11"
				case "actions/setup-node@49933ea5288caeca8642d1e84afbd3f7d6820020":
					if step.With["node-version"] != "22" {
						t.Errorf("Node version = %q", step.With["node-version"])
					}
					if step.With["cache"] != "" {
						if step.With["cache"] != tc.manager || step.With["cache-dependency-path"] != tc.lockfile {
							t.Errorf("cache configuration = %v", step.With)
						}
						cacheAt = i
					}
				case "":
				default:
					t.Errorf("unreviewed action reference %q", step.Uses)
				}
				if step.Run == "gh auth setup-git --hostname github.com" {
					auth = step.If == "env.GH_TOKEN != ''"
				}
				if strings.Contains(step.Run, "npm install --global ") {
					if tc.declaration == "" || !strings.Contains(step.Run, "'"+tc.declaration+"'") {
						t.Errorf("manager install = %q", step.Run)
					}
					managerAt = i
				}
				if step.Run == tc.install {
					dependenciesAt = i
				}
				if strings.Contains(step.Run, `go build -o "$RUNNER_TEMP/gorazana-bin/gorazana" github.com/gorazana/core/cmd/gorazana`) {
					cli = strings.Contains(step.Run, `echo "$RUNNER_TEMP/gorazana-bin" >> "$GITHUB_PATH"`)
				}
				if strings.Contains(step.Run, `GOBIN="$RUNNER_TEMP/gorazana-bin" go install github.com/gzuidhof/tygo@v0.2.21`) {
					tygo = true
				}
				if strings.Contains(step.Run, "go install github.com/gorazana/core") {
					t.Error("CLI install bypasses application's selected core dependency")
				}
				if strings.Contains(step.Run, "gorazana artisan key:generate") {
					appKey = true
				}
				if step.Run == "gorazana build" {
					buildAt = i
				}
				if step.Run == "go test ./..." {
					testAt = i
				}
			}
			if !checkout || !goSetup || !auth || !cli || !tygo || !appKey {
				t.Errorf("required setup: checkout=%t Go=%t auth=%t CLI=%t tygo=%t appKey=%t", checkout, goSetup, auth, cli, tygo, appKey)
			}
			if cacheAt < 0 || dependenciesAt <= cacheAt || buildAt <= dependenciesAt || testAt <= buildAt {
				t.Errorf("step order: cache=%d dependencies=%d build=%d test=%d", cacheAt, dependenciesAt, buildAt, testAt)
			}
			if tc.declaration == "" {
				if managerAt != -1 {
					t.Error("default npm unexpectedly installs a different version")
				}
			} else if managerAt < 0 || managerAt >= cacheAt {
				t.Errorf("exact manager must be installed before cache: manager=%d cache=%d", managerAt, cacheAt)
			}
		})
	}
}

func TestWriteFrontendCIPreservesExistingWorkflows(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "ci.yml")
	if err := os.WriteFile(other, []byte("existing skeleton workflow\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeFrontendCI(root, "pnpm@10.11.0"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "gorazana.yml")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFrontendCI(root, "npm@10.9.4"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing gorazana.yml should fail without overwriting: %v", err)
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(before) {
		t.Fatalf("overwrote gorazana.yml: %v", err)
	}
	if after, err := os.ReadFile(other); err != nil || string(after) != "existing skeleton workflow\n" {
		t.Fatalf("changed skeleton workflow: %q, %v", after, err)
	}
}

func TestWriteFrontendCIRejectsInvalidDeclarationBeforeWrites(t *testing.T) {
	for _, declaration := range []string{"bun@1.2.0", "pnpm@^10.11.0", "npm@latest", "pnpm@10.11.0'; echo bad"} {
		t.Run(declaration, func(t *testing.T) {
			root := t.TempDir()
			if err := writeFrontendCI(root, declaration); err == nil {
				t.Fatal("invalid declaration accepted")
			}
			if _, err := os.Stat(filepath.Join(root, ".github")); !os.IsNotExist(err) {
				t.Fatalf("invalid declaration caused filesystem changes: %v", err)
			}
		})
	}
}
