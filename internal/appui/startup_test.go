package appui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module"
)

func TestGeneratedApplicationStartup(t *testing.T) {
	root, goTool := generatedApplicationForBootstrap(t)
	if err := os.CopyFS(filepath.Join(root, "modules/startup"), os.DirFS("testdata/startup")); err != nil {
		t.Fatal(err)
	}
	providerFile := "bootstrap/providers.go"
	providers, err := os.ReadFile(filepath.Join(root, providerFile))
	if err != nil {
		t.Fatal(err)
	}
	const framework = "providers := []foundation.ServiceProvider{"
	if !bytes.Contains(providers, []byte(framework)) {
		t.Fatal("framework provider list missing")
	}
	providers = bytes.Replace(providers, []byte("import ("), []byte("import (\n\"example.test/uiapp/modules/startup\""), 1)
	providers = bytes.Replace(providers, []byte(framework), []byte(framework+"\nstartup.First{},"), 1)
	writeHostTestFile(t, root, providerFile, providers)
	original, err := os.ReadFile(filepath.Join(root, "bootstrap/modules.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, descriptors, keys string
		broken                  bool
	}{
		{"first contextual logs", "startup.Logging()", `"startup"`, false},
		{"broken composition", `startup.Choice("one"), startup.Choice("two"), startup.ForeignWrite(), startup.BadKey()`, `"one", "two", "writer", "sensitive"`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			modules := bytes.Replace(original, []byte("import ("), []byte("import (\n\"example.test/uiapp/modules/startup\""), 1)
			modules = bytes.Replace(modules, []byte("fixture.Module(),"), []byte("fixture.Module(),\n"+tc.descriptors+","), 1)
			modules = bytes.Replace(modules, []byte(`[]string{"core"}`), []byte(`[]string{"core", "described_fixture", `+tc.keys+"}"), 1)
			writeHostTestFile(t, root, "bootstrap/modules.go", modules)
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
			defer cancel()
			binary := filepath.Join(t.TempDir(), "starter.exe")
			build := exec.CommandContext(ctx, goTool, "build", "-mod=mod", "-o", binary, ".")
			build.Dir = root
			build.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOSUMDB=off")
			if output, err := build.CombinedOutput(); err != nil {
				t.Fatalf("build the generated application: %v\n%s", err, output)
			}
			run := func(args ...string) ([]byte, string, error) {
				cmd := exec.CommandContext(ctx, binary, append([]string{"artisan"}, args...)...)
				cmd.Dir = root
				cmd.Env = append(os.Environ(), "APP_ENV=local", "CACHE_STORE=memory", "DB_CONNECTION=sqlite", "DB_DATABASE=storage/database.sqlite", "APP_KEY=0123456789abcdef0123456789abcdef")
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				output, err := cmd.Output()
				return output, stderr.String(), err
			}
			if !tc.broken {
				checkIsolatedObservation(t, ctx, root)
			}
			stdout, diagnostics, err := run("module:describe", "--json", "--observed")
			if tc.broken {
				var exit *exec.ExitError
				if !errors.As(err, &exit) || exit.ExitCode() != 1 {
					t.Fatalf("expected exit 1: %v\n%s", err, diagnostics)
				}
				for _, code := range []string{"core.capability.ambiguous", "core.config.foreign_write", "core.module.sensitive_key"} {
					if !strings.Contains(diagnostics, code) {
						t.Errorf("stderr lacks %s:\n%s", code, diagnostics)
					}
				}
				if strings.Contains(diagnostics, "FRAMEWORK_REGISTER_STARTED") || strings.Contains(diagnostics, "UNEXPECTED_PROVIDER_REGISTER") || strings.Contains(diagnostics, "SYNTHETIC_REJECTED_VALUE") {
					t.Error("broken composition registered a fixture provider or exposed its rejected value")
				}
				return
			}
			if err != nil {
				t.Fatalf("boot the generated application: %v\n%s\n%s", err, diagnostics, stdout)
			}
			if !strings.Contains(diagnostics, "FRAMEWORK_REGISTER_STARTED") {
				t.Fatal("framework registration witness was not exercised")
			}
			checkStartupObservations(t, stdout)
			declared, stderr, err := run("module:describe", "--json")
			if err != nil {
				t.Fatalf("describe installed manifests: %v\n%s", err, stderr)
			}
			descriptions, err := catalogue.DecodeDescriptions(bytes.NewReader(declared))
			if err != nil {
				t.Fatalf("invalid declared manifests: %v\n%s", err, declared)
			}
			var keys []string
			for _, m := range descriptions {
				keys = append(keys, m.Key)
			}
			if !slices.Equal(keys, []string{"described_fixture", "startup"}) {
				t.Fatalf("declared modules = %v", keys)
			}
			native, stderr, err := run("startup:registrations")
			if err != nil {
				t.Fatalf("inspect native registrations: %v\n%s", err, stderr)
			}
			checkNativeRegistrations(t, native)
			for _, phase := range []string{"Register", "Boot"} {
				if !strings.Contains(diagnostics, "startup probe "+phase) || !strings.Contains(diagnostics, "SYNTHETIC_PUBLIC_"+phase) || strings.Contains(diagnostics, "SYNTHETIC_PRIVATE_"+phase) {
					t.Errorf("%s log did not retain its public context and redact its declared private key", phase)
				}
			}
		})
	}
}

func checkStartupObservations(t *testing.T, output []byte) {
	t.Helper()
	var observed []module.Observation
	if err := json.Unmarshal(output, &observed); err != nil {
		t.Fatalf("invalid finalized registry observation: %v\n%s", err, output)
	}
	owners := map[string]map[string][]string{}
	for _, o := range observed {
		owners[o.Module] = o.Points
	}
	for _, owner := range []string{"core", "described_fixture", "startup"} {
		if _, ok := owners[owner]; !ok {
			t.Errorf("missing finalized observation for %q", owner)
		}
	}
	for point, key := range map[string]string{"core.commands": "startup:registrations", "core.migrations": "startup_install", "core.migrations.scoped": "startup_scoped", "core.seeders": "startup_seed", "core.seeders.demo": "startup.demo"} {
		if !slices.Equal(owners["startup"][point], []string{key}) {
			t.Errorf("observed startup %s = %v; want %q", point, owners["startup"][point], key)
		}
	}
}

func checkNativeRegistrations(t *testing.T, output []byte) {
	t.Helper()
	var signatures map[string][]string
	if err := json.Unmarshal(output, &signatures); err != nil {
		t.Fatalf("invalid native facade signatures: %v\n%s", err, output)
	}
	for bucket, expected := range map[string][]string{"migrations": {"20261107020000_create_sessions_table", "startup_install"}, "seeders": {"startup_seed"}} {
		names := signatures[bucket]
		for _, name := range expected {
			at := slices.Index(names, name)
			if at < 0 || slices.Contains(names[at+1:], name) {
				t.Errorf("expected exactly one native %s registration for %s in %v", bucket, name, names)
			}
		}
	}
	if slices.Contains(signatures["migrations"], "startup_scoped") || slices.Contains(signatures["seeders"], "startup.demo") {
		t.Errorf("scoped migrations or demonstration seeders reached the ordinary Goravel facades: %v", signatures)
	}
}

func checkIsolatedObservation(t *testing.T, ctx context.Context, root string) {
	t.Helper()
	operational := filepath.Join(t.TempDir(), "operational.sqlite")
	t.Setenv("DB_DATABASE", operational)
	t.Setenv("GOWORK", filepath.Join(t.TempDir(), "foreign.work"))
	t.Setenv("GOTOOLCHAIN", "go99.0.0")
	t.Setenv("GOFLAGS", "-toolexec=unconfigured-wrapper -overlay=foreign.json")
	actual, err := catalogue.ObserveLive(ctx, root, nil)
	if err != nil {
		t.Fatalf("capture real application in private storage: %v", err)
	}
	facts, ok := actual["startup"]
	if !ok || !slices.Equal(facts.Migrations.Installation, []string{"startup_install"}) ||
		!slices.Equal(facts.Migrations.Tenant, []string{"startup_scoped"}) ||
		!slices.Equal(facts.Seeders, []string{"startup_seed"}) ||
		!slices.Equal(facts.Names, []string{"startup.demo", "startup:registrations", "startup_seed"}) {
		t.Fatalf("isolated application produced incomplete lock observations: %#v", facts)
	}
	if _, err := os.Stat(operational); !os.IsNotExist(err) {
		t.Fatalf("isolated capture opened the host's configured SQLite file: %v", err)
	}
}
