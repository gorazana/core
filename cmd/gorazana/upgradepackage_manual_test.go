package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/upgradepkg"
)

func TestUpgradePackageAdvisoryRunsRealVerification(t *testing.T) {
	manualRuleGoEnvironment(t)
	const adapted = "package inventory\nimport \"github.com/gorazana/core/module/manifest\"\nvar capability = manifest.Capability{Capability: \"inventory.items\", Version: manifest.APIVersion{Major: 1, Minor: 0}}\n"
	rule := upgradepkg.Rule{
		ID: "v0.8.0-step5-capability-api-version", Kind: "manual", Package: "github.com/gorazana/core/module/manifest", Symbol: "Capability.Version",
		Change: "./module/manifest.Capability.Version: changed from string to APIVersion", Replacement: "Construct manifest.APIVersion with the existing Major and Minor values (for example, manifest.APIVersion{Major: 1, Minor: 0}); replace string splitting with direct Version.Major and Version.Minor reads. Form provider requirements with fmt.Sprintf(\"^%d\", provider.Version.Major). Decode textual JSON versions with json.Unmarshal into manifest.APIVersion; no exported parser or String helper exists. The JSON major.minor string and interface-version authorities are unchanged.",
		Guide: "docs/guide/upgrade-v0.8.0.md#capability-api-version", Step: 5,
	}
	for _, stage := range []string{"complete", "build", "vet", "test"} {
		t.Run(stage, func(t *testing.T) {
			generated := upgradePackageVerificationFixture(t)
			root := t.TempDir()
			writeReleaseTestFile(t, filepath.Join(root, "go.mod"), "module github.com/gorazana/inventory\n\ngo 1.26.11\n\nrequire github.com/gorazana/core v0.7.0\n")
			writeReleaseTestFile(t, filepath.Join(root, "module.json"), readReleaseTestFile(t, generated, "module.json"))
			source := adapted
			if stage == "build" {
				source = strings.Replace(source, "manifest.APIVersion{Major: 1, Minor: 0}", `"1.0"`, 1)
			}
			writeReleaseTestFile(t, filepath.Join(root, "version.go"), source)
			if stage == "vet" {
				writeReleaseTestFile(t, filepath.Join(root, "format.go"), "package inventory\nimport \"fmt\"\nfunc printVersion() { fmt.Printf(\"%d\", \"wrong\") }\n")
			}
			testBody := ""
			if stage == "test" {
				testBody = `t.Fatal("application invariant failed")`
			}
			writeReleaseTestFile(t, filepath.Join(root, "version_test.go"), "package inventory\nimport (\"os\"; \"testing\")\nfunc TestAdaptedCapability(t *testing.T) { if err := os.WriteFile(\"actual-test-ran\", nil, 0600); err != nil { t.Fatal(err) }; "+testBody+" }\n")
			var out, diagnostic bytes.Buffer
			clioutput.Configure(&clioutput.Settings{Out: &out, Err: &diagnostic, NoColor: true})
			defer clioutput.Configure(nil)
			sets := []upgradepkg.RuleSet{{Release: "v0.8.0", Rules: []upgradepkg.Rule{rule}}}
			err := migratePackageRelease(root, "v0.8.0", "", sets)
			if stage == "complete" {
				if err != nil || !strings.Contains(out.String(), "Package migrated") {
					t.Fatalf("advisory blocked a verified caller: %v\n%s", err, &out)
				}
			} else if err == nil || !strings.Contains(err.Error(), "go "+stage+":") || strings.Contains(out.String(), "Package migrated") {
				t.Fatalf("failed %s was recorded as complete: %v\n%s", stage, err, &out)
			}
			for _, want := range []string{"advisory", "version.go:2:8", rule.ID, rule.Change, rule.Replacement, rule.Guide} {
				if !strings.Contains(out.String(), want) {
					t.Errorf("guidance lacks %q:\n%s", want, &out)
				}
			}
			if got := readReleaseTestFile(t, root, "version.go"); got != source {
				t.Fatalf("manual guidance rewrote source:\n%s", got)
			}
			_, testErr := os.Stat(filepath.Join(root, "actual-test-ran"))
			if stage == "complete" || stage == "test" {
				if testErr != nil {
					t.Fatalf("real test never executed: %v", testErr)
				}
			} else if !os.IsNotExist(testErr) {
				t.Fatalf("verification continued past failed %s: %v", stage, testErr)
			}
			if stage == "build" {
				// The attempted pin is already v0.8.0. A corrected caller still
				// imports the changed package and must be able to finish a retry.
				writeReleaseTestFile(t, filepath.Join(root, "version.go"), adapted)
				out.Reset()
				if err := migratePackageRelease(root, "v0.8.0", "", sets); err != nil || !strings.Contains(out.String(), "advisory") || !strings.Contains(out.String(), "Package migrated") {
					t.Fatalf("fixed caller could not finish retry: %v\n%s", err, &out)
				}
			}
		})
	}
}

func manualRuleGoEnvironment(t *testing.T) {
	t.Helper()
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	proxy, cache := t.TempDir(), t.TempDir()
	for key, value := range map[string]string{
		"GOENV": "off", "GOWORK": "off", "GOTOOLCHAIN": "local", "GOFLAGS": "-modcacherw -p=2",
		"GOSUMDB": "off", "GOPRIVATE": "", "GONOPROXY": "", "GONOSUMDB": "", "GOINSECURE": "", "GOVCS": "*:off",
		"GOPROXY": (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(proxy), "/")}).String(), "GOMODCACHE": cache, "GOPATH": t.TempDir(),
	} {
		t.Setenv(key, value)
	}
	version, err := exec.Command(realGo, "version").CombinedOutput()
	if err != nil || !strings.HasPrefix(string(version), "go version go1.26.11 ") {
		t.Fatalf("real verification requires Go 1.26.11: %s (%v)", version, err)
	}
	const module = "github.com/gorazana/core"
	const release = "v0.8.0"
	const mod = "module github.com/gorazana/core\n\ngo 1.26.11\n"
	dir := filepath.Join(proxy, filepath.FromSlash(module), "@v")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	writeReleaseTestFile(t, filepath.Join(dir, release+".mod"), mod)
	writeReleaseTestFile(t, filepath.Join(dir, release+".info"), fmt.Sprintf(`{"Version":%q,"Time":"2026-01-01T00:00:00Z"}`, release))
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for name, data := range map[string]string{
		"go.mod":                      mod,
		"module/manifest/manifest.go": "package manifest\ntype APIVersion struct { Major, Minor int }\ntype Capability struct { Capability string; Version APIVersion }\n",
	} {
		entry, err := writer.Create(module + "@" + release + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(entry, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, release+".zip"), archive.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}
