package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gorazana/core/cmd/gorazana/internal/cliterm"
	"github.com/gorazana/core/internal/clioutput"
)

func executeCLI(t *testing.T, input string, terminal bool, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	c := &console{in: strings.NewReader(input), out: &out, err: &out, version: "v0.6.0", terminal: terminal, interactive: terminal}
	t.Cleanup(func() { clioutput.Configure(nil) })
	root := c.root()
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), err
}

func TestCLIHelpGolden(t *testing.T) {
	for name, args := range map[string][]string{"root": {"--help"}, "new": {"help", "new"}} {
		want, err := os.ReadFile(filepath.Join("testdata", name+"-help.golden"))
		if err != nil {
			t.Fatal(err)
		}
		// Git may check fixtures out with CRLF on Windows; fmt writes LF.
		// Normalize only expected line endings, preserving every other byte.
		want = bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))
		for _, mode := range []string{"pipe", "flag", "environment"} {
			t.Run(name+"/"+mode, func(t *testing.T) {
				argv := append([]string(nil), args...)
				if mode == "flag" {
					argv = append([]string{"--no-ansi"}, args...)
				}
				if mode == "environment" {
					t.Setenv("NO_COLOR", "1")
				}
				got, err := executeCLI(t, "", mode != "pipe", argv...)
				if err != nil {
					t.Fatal(err)
				}
				if got != string(want) {
					t.Fatalf("help mismatch:\n%s\nwant:\n%s", got, want)
				}
			})
		}
	}
}

func TestCLIGlobalVersionAndCompletion(t *testing.T) {
	for _, args := range [][]string{{"-V"}, {"install", "-V"}, {"new", "-V"}, {"testbench", "init", "-V"}, {"version", "-vvv"}, {"-V", "install"}, {"--version", "install"}, {"-V", "testbench", "init"}, {"-V", "new"}, {"-V", "artisan", "migrate"}, {"-V", "build", "server"}} {
		out, err := executeCLI(t, "", false, args...)
		if err != nil || !strings.HasPrefix(out, "Gorazana CLI v0.6.0") {
			t.Fatalf("%v: %q, %v", args, out, err)
		}
	}
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		out, err := executeCLI(t, "", false, "completion", shell)
		if err != nil || !strings.Contains(out, "gorazana") || strings.Contains(out, "Gorazana CLI") {
			t.Fatalf("%s completion: %v", shell, err)
		}
	}
}

func TestCLINewPromptsOnlyOnAnUnflaggedTerminal(t *testing.T) {
	for _, args := range [][]string{{"new", "-n"}, {"new", "--no-ansi"}, {"-vvv", "new"}, {"new", "--skip-frontend"}} {
		got, err := executeCLI(t, "", true, args...)
		if err == nil || strings.Contains(got, "Application directory [") {
			t.Fatalf("%v prompted or accepted missing directory: %q %v", args, got, err)
		}
	}
	got, err := executeCLI(t, "", false, "new")
	if err == nil || got != "" {
		t.Fatalf("piped new: %q %v", got, err)
	}
	got, err = executeCLI(t, "example\nbare\ninvalid\nskip\n\n\n", true, "new")
	for _, p := range []string{"Application directory", "Package profile", "Database", "Frontend", "Package manager", "Additional packages"} {
		if !strings.Contains(got, p) {
			t.Fatalf("missing prompt %s", p)
		}
	}
	if err == nil || !strings.Contains(err.Error(), "sqlite or postgres") {
		t.Fatalf("wizard selection: %v", err)
	}
	for _, args := range [][]string{{"new", "one", "two"}, {"new", "app", "--core="}, {"new", "--core", "--skip-frontend", "demo"}, {"new", "app", "--unknown"}, {"new", "app", "--pm", "bun"}, {"new", "app", "--frontend", "build", "--skip-frontend"}} {
		if _, err := executeCLI(t, "", false, args...); err == nil {
			t.Fatalf("accepted %q", args)
		}
	}
}

func TestCLIQuietAndTimedSteps(t *testing.T) {
	var out bytes.Buffer
	c := console{out: &out}
	want := errors.New("fixture")
	if err := c.step("Compiling", func() error { return want }); err != want || !strings.Contains(out.String(), "✗ Compiling (") {
		t.Fatalf("failed step: %s %v", out.String(), err)
	}
	out.Reset()
	c.quiet = true
	if err := c.step("Compiling", func() error { return nil }); err != nil || out.Len() != 0 {
		t.Fatalf("quiet step: %s %v", out.String(), err)
	}
}

func TestCLIDoctorDiagnostics(t *testing.T) {
	values := map[string]string{"go env GOVERSION": "go1.26.11", "node --version": "v22.23.5", "npm --version": "10.9.4", "git --version": "git version 2.45", "tygo": "/tools/tygo", "go env GOPRIVATE": "corp.invalid/*,github.com/gorazana/*", "git ls-remote --exit-code https://github.com/gorazana/core.git HEAD": "private response", "reg query HKLM\\SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\AppModelUnlock /v AllowDevelopmentWithoutDevLicense": "AllowDevelopmentWithoutDevLicense REG_DWORD 0x1"}
	run := func(name string, args ...string) (string, bool) {
		v, ok := values[strings.Join(append([]string{name}, args...), " ")]
		return v, ok
	}
	var out bytes.Buffer
	c := console{out: &out}
	if err := c.diagnose(run, "windows"); err != nil || strings.Count(out.String(), "✓") != 8 || strings.Contains(out.String(), "private response") {
		t.Fatalf("healthy checks: %v\n%s", err, &out)
	}
	// Go and Node.js are minimums: newer releases on PATH are healthy.
	for _, newer := range [][2]string{{"go1.26.12", "v22.0.0"}, {"go1.27.0", "v24.1.0"}} {
		out.Reset()
		values["go env GOVERSION"], values["node --version"] = newer[0], newer[1]
		if err := c.diagnose(run, "windows"); err != nil || strings.Count(out.String(), "✓") != 8 {
			t.Fatalf("newer Go %s and Node.js %s must pass: %v\n%s", newer[0], newer[1], err, &out)
		}
	}
	out.Reset()
	values["go env GOVERSION"] = "go1.26.10"
	values["node --version"] = "v20.19.0"
	values["go env GOPRIVATE"] = "corp.invalid/*"
	delete(values, "tygo")
	delete(values, "git ls-remote --exit-code https://github.com/gorazana/core.git HEAD")
	err := c.diagnose(run, "linux")
	if err == nil || !strings.Contains(err.Error(), "4 environment checks") {
		t.Fatalf("expected failures: %v\n%s", err, &out)
	}
	for _, fix := range []string{"Install Go 1.26.11 or newer", "Node.js 22 or newer", "go install github.com/gzuidhof/tygo@v0.2.21", `GOPRIVATE="corp.invalid/*,github.com/gorazana/*"`, "gh auth setup-git"} {
		if !strings.Contains(out.String(), fix) {
			t.Errorf("missing fix %q in %s", fix, &out)
		}
	}
}

func TestCLIDoctorRepositoryAccess(t *testing.T) {
	for _, test := range []struct {
		name      string
		private   string
		envOK     bool
		accessOK  bool
		wantFixes []string
	}{
		{name: "public repository with unset GOPRIVATE", envOK: true, accessOK: true},
		{name: "public repository with unrelated GOPRIVATE", private: "corp.invalid/*", envOK: true, accessOK: true},
		{name: "configured private access", private: "corp.invalid/*,github.com/gorazana/*", envOK: true, accessOK: true},
		{name: "inaccessible repository", envOK: true, wantFixes: []string{"network", "If the repository is private", `GOPRIVATE="github.com/gorazana/*"`, "gh auth setup-git"}},
		{name: "inaccessible repository preserves private patterns", private: "corp.invalid/*", envOK: true, wantFixes: []string{"network", "If the repository is private", `GOPRIVATE="corp.invalid/*,github.com/gorazana/*"`, "gh auth setup-git"}},
		{name: "inaccessible repository retains matching pattern", private: "corp.invalid/*,github.com/gorazana/*", envOK: true, wantFixes: []string{`GOPRIVATE="corp.invalid/*,github.com/gorazana/*"`}},
		{name: "Go environment cannot be read", accessOK: true, wantFixes: []string{"go env GOPRIVATE"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			values := map[string]string{
				"go env GOVERSION": "go1.26.11", "node --version": "v22.23.5", "npm --version": "10.9.4",
				"git --version": "git version 2.45", "tygo": "/tools/tygo",
			}
			run := func(name string, args ...string) (string, bool) {
				key := strings.Join(append([]string{name}, args...), " ")
				switch key {
				case "go env GOPRIVATE":
					return test.private, test.envOK
				case "git ls-remote --exit-code https://github.com/gorazana/core.git HEAD":
					return "repository response", test.accessOK
				default:
					value, ok := values[key]
					return value, ok
				}
			}
			var out bytes.Buffer
			c := console{out: &out}
			err := c.diagnose(run, "linux")
			if len(test.wantFixes) == 0 {
				if err != nil || strings.Contains(out.String(), "Fix:") {
					t.Fatalf("working repository access must pass: %v\n%s", err, &out)
				}
				if test.private == "" && !strings.Contains(out.String(), "optional for public repositories") {
					t.Fatalf("unset GOPRIVATE must be explained as optional: %s", &out)
				}
			} else {
				if err == nil || !strings.Contains(err.Error(), "1 environment checks") {
					t.Fatalf("expected one failed environment check: %v\n%s", err, &out)
				}
				for _, fix := range test.wantFixes {
					if !strings.Contains(out.String(), fix) {
						t.Errorf("missing fix %q in %s", fix, &out)
					}
				}
			}
			if !strings.Contains(out.String(), "Repository access") || !strings.Contains(out.String(), "github.com/gorazana/core") {
				t.Errorf("repository access is not identified: %s", &out)
			}
			for _, stale := range []string{"GitHub credentials", "private core repository access", "repository response"} {
				if strings.Contains(out.String(), stale) {
					t.Errorf("unexpected access detail %q in %s", stale, &out)
				}
			}
		})
	}
}

func TestCLISelfUpdateProtectsOtherExecutables(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOBIN", dir)
	path := filepath.Join(dir, "gorazana")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	if err := os.WriteFile(path, []byte("another program"), 0755); err != nil {
		t.Fatal(err)
	}
	_, err := executeCLI(t, "", false, "self-update", "v0.6.0")
	if err == nil || !strings.Contains(err.Error(), "refusing to replace") {
		t.Fatalf("unsafe update: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "another program" {
		t.Fatalf("target changed: %q, %v", data, err)
	}
}

func TestMain(m *testing.M) { cliterm.Restore(); os.Exit(m.Run()) }
