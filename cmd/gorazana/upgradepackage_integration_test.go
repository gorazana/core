package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/upgradepkg"
)

// These are controlled file-GOPROXY modules, not the unpublished coordinated
// Core/Goravel build. Every verification command still runs real Go 1.26.11.
func TestUpgradePackageIntegrationRunsRealGoAndRetries(t *testing.T) {
	_, trace, proxy, _ := manifestRealGoEnvironment(t)
	t.Log("controlled target API fixture: Integration/Integrates only, no runtime old-name aliases")
	writeManifestProxyModule(t, proxy, "github.com/gorazana/core", "v0.8.0", map[string]string{
		"go.mod":                "module github.com/gorazana/core\n\ngo 1.26.11\n",
		"module/integration.go": "package module\ntype Integration interface { Integrates() []string }\n",
	})
	writeManifestProxyModule(t, proxy, "github.com/goravel/framework", "v1.18.0", map[string]string{
		"go.mod": "module github.com/goravel/framework\n\ngo 1.26.11\n",
		"contracts/foundation/provider.go": `package foundation
type Application interface { FixtureApplication() }
type ServiceProvider interface { Register(Application); Boot(Application) }
`,
	})
	sets, err := upgradepkg.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	var rule upgradepkg.Rule
	for _, set := range sets {
		for _, candidate := range set.Rules {
			if candidate.ID == "v0.8.0-step5-provider-integration" {
				rule = candidate
			}
		}
	}
	if rule.ID == "" {
		t.Fatal("missing executable integration rule")
	}
	selected := []upgradepkg.RuleSet{{Release: "v0.8.0", Rules: []upgradepkg.Rule{rule}}}
	const provider = `package inventory
import f "github.com/goravel/framework/contracts/foundation"
type Provider struct{}
func (*Provider) Register(f.Application) {}
func (*Provider) Boot(f.Application) {}
func (*Provider) EnabledWithBindings() []string { return []string{"documents.reader"} }
`
	const use = `package inventory
import m "github.com/gorazana/core/module"
var _ m.OptionalProvider = (*Provider)(nil)
func capabilities(p m.OptionalProvider) []string { return p.EnabledWithBindings() }
`
	const unrelated = `package inventory
type Other struct{}
func (Other) EnabledWithBindings() string { return "unchanged" }
`
	for _, stage := range []string{"complete", "build_retry", "conflict_retry"} {
		t.Run(stage, func(t *testing.T) {
			root := t.TempDir()
			writeReleaseTestFile(t, filepath.Join(root, "go.mod"), "module example.com/inventory\n\ngo 1.26.11\n\nrequire (\n github.com/gorazana/core v0.7.0\n github.com/goravel/framework v1.18.0\n)\n")
			writeReleaseTestFile(t, filepath.Join(root, "module.json"), `{"schema":2,"key":"inventory","package":"example.com/inventory","version":"3.2.1","core":"^0.7.0","title":"Inventory","summary":"Controlled integration migration fixture.","requires":[{"capability":"documents.reader","range":"^2","optional":true}]}`)
			source := provider
			if stage == "conflict_retry" {
				source += "func (*Provider) Integrates() []string { return nil }\n"
			}
			writeReleaseTestFile(t, filepath.Join(root, "provider.go"), source)
			writeReleaseTestFile(t, filepath.Join(root, "use.go"), use)
			writeReleaseTestFile(t, filepath.Join(root, "other.go"), unrelated)
			writeReleaseTestFile(t, filepath.Join(root, "provider_test.go"), `package inventory
import ("os"; "testing"; f "github.com/goravel/framework/contracts/foundation"; m "github.com/gorazana/core/module")
func TestMigratedIntegration(t *testing.T) {
	var provider f.ServiceProvider = &Provider{}
	integration, ok := provider.(m.OptionalProvider)
	if !ok { t.Fatal("provider no longer implements the integration contract") }
	names := integration.EnabledWithBindings()
	if len(names) != 1 || names[0] != "documents.reader" { t.Fatalf("capabilities changed: %v", names) }
	if (Other{}).EnabledWithBindings() != "unchanged" { t.Fatal("unrelated method changed") }
	if err := os.WriteFile("actual-test-ran", nil, 0600); err != nil { t.Fatal(err) }
}
`)
			if stage == "build_retry" {
				writeReleaseTestFile(t, filepath.Join(root, "failure.go"), "package inventory\nvar failure int = \"wrong\"\n")
			}
			var output, diagnostic bytes.Buffer
			clioutput.Configure(&clioutput.Settings{Out: &output, Err: &diagnostic, NoColor: true})
			defer clioutput.Configure(nil)
			err := migratePackageRelease(root, "v0.8.0", "", selected)
			if stage == "complete" {
				if err != nil || !strings.Contains(output.String(), "Package migrated") {
					t.Fatalf("proved rename failed real verification: %v\n%s", err, &output)
				}
			} else {
				if err == nil || strings.Contains(output.String(), "Package migrated") {
					t.Fatalf("failed stage reported completion: %v\n%s", err, &output)
				}
				if _, err := os.Stat(filepath.Join(root, "actual-test-ran")); !os.IsNotExist(err) {
					t.Fatalf("tests ran after a blocking stage: %v", err)
				}
				if !strings.Contains(readReleaseTestFile(t, root, "go.mod"), "github.com/gorazana/core v0.8.0") {
					t.Fatal("failed stage lost its attempted pin")
				}
				if stage == "build_retry" {
					if !strings.Contains(err.Error(), "go build:") || !strings.Contains(readReleaseTestFile(t, root, "provider.go"), "Integrates()") {
						t.Fatalf("real build failure did not preserve prepared migration: %v", err)
					}
					if err := os.Remove(filepath.Join(root, "failure.go")); err != nil {
						t.Fatal(err)
					}
				} else {
					if !strings.Contains(err.Error(), rule.ID) || readReleaseTestFile(t, root, "provider.go") != source || readReleaseTestFile(t, root, "use.go") != use {
						t.Fatalf("ambiguous rename was partial or unreported: %v", err)
					}
					// Resolve only the conflict. The old concrete method and
					// old interface references still need the retry's rewrite.
					writeReleaseTestFile(t, filepath.Join(root, "provider.go"), provider)
				}
				output.Reset()
				if err := migratePackageRelease(root, "v0.8.0", "", selected); err != nil || !strings.Contains(output.String(), "Package migrated") {
					t.Fatalf("target-pin retry failed: %v\n%s", err, &output)
				}
			}
			for _, want := range []string{"advisory", rule.ID, "optional: true", rule.Guide} {
				if !strings.Contains(output.String(), want) {
					t.Fatalf("completed verification lost %q guidance:\n%s", want, &output)
				}
			}
			if _, err := os.Stat(filepath.Join(root, "actual-test-ran")); err != nil {
				t.Fatalf("real test did not execute: %v", err)
			}
			if got := readReleaseTestFile(t, root, "other.go"); got != unrelated {
				t.Fatalf("unrelated same-name method was rewritten:\n%s", got)
			}
			for _, name := range []string{"provider.go", "use.go"} {
				raw := readReleaseTestFile(t, root, name)
				if strings.Contains(raw, "OptionalProvider") || strings.Contains(raw, "EnabledWithBindings") || strings.Contains(raw, "kernel/scope") {
					t.Fatalf("incomplete integration-only source migration in %s:\n%s", name, raw)
				}
			}
		})
	}
	raw, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
		var command struct{ Args []string }
		if err := json.Unmarshal(line, &command); err != nil {
			t.Fatal(err)
		}
		if len(command.Args) > 0 {
			counts[command.Args[0]]++
		}
	}
	if counts["build"] != 5 || counts["vet"] != 3 || counts["test"] != 3 {
		t.Fatalf("actual subprocess verification sequence = %#v", counts)
	}
	t.Logf("real Go commands: build=%d vet=%d test=%d; three successful controlled runs, two blocked attempts", counts["build"], counts["vet"], counts["test"])
}
