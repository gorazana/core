package appui

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGeneratedBrowserTestsCompile(t *testing.T) {
	root, goTool := generatedApplicationForBootstrap(t)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, goTool, "test", "-mod=mod", "-run=^$", "./tests/browser")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile the generated browser tests: %v\n%s", err, output)
	} else if !strings.Contains(string(output), "[no tests to run]") {
		t.Fatalf("browser test package was not loaded: %s", output)
	}
}

func TestGeneratedBrowserProviderLifecycle(t *testing.T) {
	root, goTool := generatedApplicationForBootstrap(t)
	if err := os.CopyFS(filepath.Join(root, "modules/browserprobes"), os.DirFS("testdata/browser-probes")); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(filepath.Join(root, "tests/browser"), os.DirFS("testdata/browser-runtime")); err != nil {
		t.Fatal(err)
	}
	modulesPath := filepath.Join(root, "bootstrap/modules.go")
	original, err := os.ReadFile(modulesPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, descriptors, keys, run string
		failures                     []string
		withoutPermissionKeeper      bool
	}{
		{"schedule absent control", "", "", "TestRegistryRunnerSelection", []string{"schedule missing before runner configuration"}, false},
		{"schedule from provider Boot", "browserprobes.Scheduler(),", `"runner_fixture",`, "TestRegistryRunnerSelection", nil, false},
		{"documentation present control", "browserprobes.Documentation(),", `"documentation",`, "TestDocumentationRemoval", []string{"removed module route", "removed module migration"}, false},
		{"documentation removed", "", "", "TestDocumentationRemoval", nil, false},
		{"scoped schema metadata", "browserprobes.ForeignKeys(),", `"fk_fixture",`, "TestScopedRegistryMetadata", nil, true},
		{"reversed table declaration control", "browserprobes.ReversedTables(),", `"fk_fixture",`, "TestScopedRegistryMetadata", []string{"before registry parent"}, true},
		{"unscoped foreign key control", "browserprobes.UnscopedForeignKeys(),", `"fk_fixture",`, "TestScopedRegistryMetadata", []string{"unscoped relation"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			descriptors, keys := tc.descriptors, tc.keys
			if !tc.withoutPermissionKeeper {
				descriptors += "browserprobes.PermissionKeeper(),"
				keys += `"access",`
			}
			modules := bytes.Replace(original, []byte("import ("), []byte("import (\n\"example.test/uiapp/modules/browserprobes\""), 1)
			modules = bytes.Replace(modules, []byte("fixture.Module(),"), []byte("fixture.Module(),\n"+descriptors), 1)
			modules = bytes.Replace(modules, []byte(`[]string{"core"}`), []byte(`[]string{"core", "described_fixture", `+keys+`}`), 1)
			writeHostTestFile(t, root, "bootstrap/modules.go", modules)
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, goTool, "test", "-mod=mod", "-count=1", "-run=^"+tc.run+"$", "./tests/browser")
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off")
			output, err := cmd.CombinedOutput()
			if len(tc.failures) == 0 {
				if err != nil {
					t.Fatalf("generated application %s: %v\n%s", tc.name, err, output)
				}
				return
			}
			if err == nil {
				t.Fatalf("invalid fixture passed %s: %s", tc.name, output)
			}
			for _, message := range tc.failures {
				if !strings.Contains(string(output), message) {
					t.Errorf("control failed without %q: %s", message, output)
				}
			}
		})
	}
}
