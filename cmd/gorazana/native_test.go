package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPinnedWailsRequiresUnreplacedCommandIdentity(t *testing.T) {
	const release = "path\tgithub.com/wailsapp/wails/v3/cmd/wails3\nmod\tgithub.com/wailsapp/wails/v3\tv3.0.0\th1:fixture\n"
	for _, tc := range []struct {
		name, info string
		want       bool
	}{
		{"release", release, true},
		{"go tool output", "/tools/wails3: go1.26.11\n\tpath\tgithub.com/wailsapp/wails/v3/cmd/wails3\n\tmod\tgithub.com/wailsapp/wails/v3\tv3.0.0\th1:fixture\n\tbuild\tGOOS=linux\n", true},
		{"Windows line endings", strings.ReplaceAll(release, "\n", "\r\n"), true},
		{"different command", strings.Replace(release, "/cmd/wails3", "/cmd/other", 1), false},
		{"missing command", strings.SplitN(release, "\n", 2)[1], false},
		{"local replacement", release + "\t=>\t./replaced\t(devel)\t\n", false},
		{"version replacement", release + "\t=>\texample.org/wails\tv3.0.1\th1:fixture\n", false},
		{"prerelease", strings.Replace(release, "v3.0.0", "v3.0.0-alpha.1", 1), false},
		{"modified version", strings.Replace(release, "v3.0.0", "v3.0.0+dirty", 1), false},
		{"another dependency", release + "dep\texample.org/dependency\tv1.0.0\n\t=>\t./dependency\t(devel)\t\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := pinnedWails(tc.info); got != tc.want {
				t.Fatalf("pinnedWails = %t, want %t for %s", got, tc.want, tc.info)
			}
		})
	}
}

func TestNativeDoctorRequiresLinuxBuildLibraries(t *testing.T) {
	values := map[string]string{
		"go env GOVERSION": "go1.26.11", "node --version": "v22.23.5", "npm --version": "10.9.4",
		"wails3": "/tools/wails3", "go version -m /tools/wails3": "path\tgithub.com/wailsapp/wails/v3/cmd/wails3\nmod\tgithub.com/wailsapp/wails/v3\tv3.0.0\th1:fixture",
		"go env CGO_ENABLED": "1", "pkg-config --modversion gtk4": "4.14.5", "pkg-config --modversion webkitgtk-6.0": "2.44.2",
		"git --version": "git version 2.45", "tygo": "/tools/tygo", "go env GOPRIVATE": "github.com/gorazana/*",
		"git ls-remote --exit-code https://github.com/gorazana/core.git HEAD": "private response",
	}
	for _, test := range []struct{ name, missing, fix string }{
		{name: "ready"},
		{name: "GTK 4", missing: "pkg-config --modversion gtk4", fix: "libgtk-4-dev"},
		{name: "WebKitGTK 6", missing: "pkg-config --modversion webkitgtk-6.0", fix: "libwebkitgtk-6.0-dev"},
		{name: "CGO", missing: "go env CGO_ENABLED", fix: "CGO_ENABLED=1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var out bytes.Buffer
			c := console{out: &out}
			run := func(name string, args ...string) (string, bool) {
				key := strings.Join(append([]string{name}, args...), " ")
				value, ok := values[key]
				return value, ok && key != test.missing
			}
			err := c.diagnoseFor(run, "linux", "npm", true)
			if test.missing == "" {
				if err != nil {
					t.Fatalf("valid native environment: %v\n%s", err, &out)
				}
				return
			}
			if err == nil || !strings.Contains(out.String(), test.fix) {
				t.Fatalf("missing native prerequisite must fail with a fix: %v\n%s", err, &out)
			}
		})
	}
}

// Real child executables make this a command-boundary regression: neither
// native entry point may invoke Wails after a failed toolchain check.
func TestNativeCommandsRequirePinnedTools(t *testing.T) {
	toolsDir := nativeProbeTools(t)
	t.Setenv("PATH", toolsDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, command := range [][]string{{"dev", "--native"}, {"build", "native"}} {
		for _, tool := range []string{"go", "wails"} {
			t.Run(strings.Join(command, " ")+"/"+tool, func(t *testing.T) {
				t.Setenv("GORAZANA_PROBE_GO", "go1.26.11")
				t.Setenv("GORAZANA_PROBE_WAILS", "v3.0.0")
				if tool == "go" {
					t.Setenv("GORAZANA_PROBE_GO", "go1.26.10")
				} else {
					t.Setenv("GORAZANA_PROBE_WAILS", "v3.0.0-alpha.1")
				}
				dir := t.TempDir()
				for path, value := range map[string]string{
					"go.mod":       "module example.org/native-fixture\n\ngo 1.26.11\n",
					"package.json": "{}", "Taskfile.native.yml": "version: '3'\n",
				} {
					if err := os.WriteFile(filepath.Join(dir, path), []byte(value), 0644); err != nil {
						t.Fatal(err)
					}
				}
				args := append(append([]string(nil), command...), "--dir", dir, "--no-ansi", "-n")
				out, err := executeCLI(t, "", false, args...)
				if err == nil || !strings.Contains(err.Error(), "environment checks") {
					t.Fatalf("unsupported %s was not rejected by native preflight: %v\n%s", tool, err, out)
				}
				if _, err := os.Stat(filepath.Join(dir, "native-invoked")); !os.IsNotExist(err) {
					t.Fatalf("native task ran after a failed preflight: %v", err)
				}
			})
		}
	}
	t.Run("application directory", func(t *testing.T) {
		dir := t.TempDir()
		got, ok := systemProbeIn(context.Background(), dir)("go", "env", "GORAZANA_TEST_PWD")
		if !ok || filepath.Clean(got) != filepath.Clean(dir) {
			t.Fatalf("probe used %q instead of application directory %q", got, dir)
		}
	})
}

func nativeProbeTools(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	source := `package main
import ("fmt"; "os"; "path/filepath"; "strings")
func main() {
 name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
 args := strings.Join(os.Args[1:], " ")
 switch name {
 case "go":
  switch args {
  case "env GOVERSION": fmt.Println(os.Getenv("GORAZANA_PROBE_GO"))
  case "env CGO_ENABLED": fmt.Println("1")
  case "env GOPRIVATE": fmt.Println("github.com/gorazana/*")
  case "env GORAZANA_TEST_PWD": dir, _ := os.Getwd(); fmt.Println(dir)
  default:
   if len(os.Args) > 2 && os.Args[1] == "version" && os.Args[2] == "-m" {
    fmt.Printf("path\tgithub.com/wailsapp/wails/v3/cmd/wails3\nmod\tgithub.com/wailsapp/wails/v3\t%s\th1:fixture\n", os.Getenv("GORAZANA_PROBE_WAILS"))
   } else { os.Exit(2) }
  }
 case "node": fmt.Println("v22.23.5")
 case "npm", "pnpm": fmt.Println("10.11.0")
 case "git": fmt.Println("git fixture")
 case "pkg-config": fmt.Println("6.0")
 case "reg": fmt.Println("AllowDevelopmentWithoutDevLicense REG_DWORD 0x1")
 case "wails3":
  if err := os.WriteFile("native-invoked", []byte(args), 0644); err != nil { panic(err) }
 case "tygo":
 default: os.Exit(2)
 }
}
`
	path := filepath.Join(dir, "main.go")
	if err := os.WriteFile(path, []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(dir, executableName("probe"))
	build := exec.Command("go", "build", "-o", helper, path)
	build.Dir = dir
	build.Env = append(build.Environ(), "GOWORK=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build probe helper: %v\n%s", err, output)
	}
	data, err := os.ReadFile(helper)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"go", "node", "npm", "pnpm", "git", "tygo", "wails3", "pkg-config", "reg"} {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0755); err != nil {
			t.Fatal(fmt.Errorf("write probe %s: %w", name, err))
		}
	}
	return dir
}
