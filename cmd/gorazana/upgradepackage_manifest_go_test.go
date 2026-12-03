package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/corecompat"
	"github.com/gorazana/core/internal/upgradepkg"
	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/sumdb/dirhash"
)

func TestPackageManifestAuthoritiesRealGo(t *testing.T) {
	for _, replacement := range []bool{false, true} {
		name := "cached provider"
		if replacement {
			name = "relative replacement"
		}
		t.Run(name, func(t *testing.T) {
			realGo, traceFile, proxy, cache := manifestRealGoEnvironment(t)
			const packagePath = "github.com/gorazana/inventory"
			const providerPath = "example.test/directory/v31"
			const providerVersion = "v31.9.0"
			const table = "{\n  \"schema\": 1, \"release\": \"v0.8.0\",\n  \"capabilities\": [{\"name\":\"core.clock\",\"version\":\"7.4\",\"previous_names\":[]}]\n}\n"
			const provider = `{"schema":2,"key":"directory","package":"example.test/directory/v31","version":"31.9.0","core":"^0.8.0","title":"Directory","summary":"A separate interface authority.","provides":[{"capability":"directory.people","version":"5.6"}]}` + "\n"
			coreMod := "module " + corecompat.ModulePath + "\n\ngo 1.26.11\n"
			providerMod := "module " + providerPath + "\n\ngo 1.26.11\n"
			writeManifestProxyModule(t, proxy, corecompat.ModulePath, "v0.7.0", map[string]string{
				"go.mod":                            coreMod,
				"module/manifest/capabilities.json": strings.ReplaceAll(strings.ReplaceAll(table, "v0.8.0", "v0.7.0"), "7.4", "2.1"),
			})
			writeManifestProxyModule(t, proxy, corecompat.ModulePath, "v0.8.0", map[string]string{
				"go.mod": coreMod, "module/manifest/capabilities.json": table,
			})
			proxyProvider := provider
			if replacement {
				// The cached module is a decoy: the local replacement alone has
				// interface 5.6, even though both package versions are 31.9.0.
				proxyProvider = strings.Replace(provider, `"version":"5.6"`, `"version":"9.2"`, 1)
			}
			writeManifestProxyModule(t, proxy, providerPath, providerVersion, map[string]string{
				"go.mod": providerMod, "module.json": proxyProvider,
			})
			seed := t.TempDir()
			writeReleaseTestFile(t, filepath.Join(seed, "go.mod"), "module example.test/cacheseed\n\ngo 1.26.11\n")
			command := exec.Command(realGo, "mod", "download", "-json", corecompat.ModulePath+"@v0.7.0", providerPath+"@"+providerVersion)
			command.Dir = seed
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("populate installed module cache: %v\n%s", err, output)
			}

			workspace := t.TempDir()
			root := filepath.Join(workspace, "inventory")
			if err := os.Mkdir(root, 0700); err != nil {
				t.Fatal(err)
			}
			mod := "// Preserve this source formatting.\nmodule " + packagePath + "\n\ngo 1.26.11\n\nrequire (\n\t" + corecompat.ModulePath + " v0.7.0\n\t" + providerPath + " " + providerVersion + "\n)\n"
			providerDir := filepath.Join(cache, filepath.FromSlash(providerPath)+"@"+providerVersion)
			if replacement {
				providerDir = filepath.Join(workspace, "directory")
				if err := os.Mkdir(providerDir, 0700); err != nil {
					t.Fatal(err)
				}
				writeReleaseTestFile(t, filepath.Join(providerDir, "go.mod"), providerMod)
				writeReleaseTestFile(t, filepath.Join(providerDir, "module.json"), provider)
				mod += "\nreplace " + providerPath + " => ../directory\n"
			}
			modHash, err := dirhash.Hash1([]string{"go.mod"}, func(string) (io.ReadCloser, error) {
				return io.NopCloser(strings.NewReader(coreMod)), nil
			})
			if err != nil {
				t.Fatal(err)
			}
			// Keep an older valid checksum. Resolving the current graph must
			// add its v0.7.0 checksum to stage.sum, never to this source file.
			sum := corecompat.ModulePath + " v0.6.0/go.mod " + modHash + "\n\n"
			raw, err := os.ReadFile(filepath.Join("testdata", "upgrades", "schema1", "module.json"))
			if err != nil {
				t.Fatal(err)
			}
			raw = bytes.Replace(raw, []byte(`"bindings": []`), []byte(`"bindings": ["core.clock", "directory.people"]`), 1)
			writeReleaseTestFile(t, filepath.Join(root, "go.mod"), mod)
			writeReleaseTestFile(t, filepath.Join(root, "go.sum"), sum)
			writeReleaseTestFile(t, filepath.Join(root, "module.json"), string(raw))
			for _, file := range []string{filepath.Join(root, "go.mod"), filepath.Join(root, "go.sum"), filepath.Join(root, "module.json"), filepath.Join(providerDir, "go.mod"), filepath.Join(providerDir, "module.json")} {
				assertManifestSourceUnchanged(t, file)
			}

			authority, providers, err := packageManifestAuthorities(root, packagePath, "v0.8.0", "")
			if err != nil {
				t.Fatalf("real Go capability authority lookup: %v", err)
			}
			wantTablePath := filepath.Join(cache, "github.com", "gorazana", "core@v0.8.0", "module", "manifest", "capabilities.json")
			if authority.File != wantTablePath || string(authority.Data) != table {
				t.Fatalf("authority was not the exact target-release source: %#v", authority)
			}
			if len(providers) != 1 || providers[0].Package != providerPath || providers[0].Source.File != filepath.Join(providerDir, "module.json") || string(providers[0].Source.Data) != provider {
				t.Fatalf("independently identified provider = %#v", providers)
			}
			plan, err := upgradepkg.PlanManifest(upgradepkg.Source{File: filepath.Join(root, "module.json"), Data: raw}, upgradepkg.ManifestOptions{
				Release: "v0.8.0", Package: packagePath, CoreTable: authority, Providers: providers,
			})
			if err != nil || len(plan.Diagnostics) != 0 || len(plan.Edits) != 1 {
				t.Fatalf("plan using real Go authority = %#v, %v", plan, err)
			}
			converted, err := manifest.Decode(bytes.NewReader(plan.Edits[0].After))
			if err != nil {
				t.Fatal(err)
			}
			want := []manifest.Requirement{{Capability: "core.clock", Range: "^7"}, {Capability: "directory.people", Range: "^5"}}
			if converted.Core != "^0.8.0" || !reflect.DeepEqual(converted.Requires, want) {
				t.Fatalf("interface versions were not resolved from authority: core=%q requires=%#v", converted.Core, converted.Requires)
			}
			assertManifestGoCommands(t, traceFile, root, mod, sum)
		})
	}
}

type manifestGoTrace struct {
	Args                                     []string
	Dir, ModFile, Work, Toolchain, Flags     string
	ModBefore, ModAfter, SumBefore, SumAfter []byte
}

func assertManifestGoCommands(t *testing.T, file, root, sourceMod, sourceSum string) {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var calls []manifestGoTrace
	for {
		var call manifestGoTrace
		if err := decoder.Decode(&call); err != nil {
			if err == io.EOF {
				break
			}
			t.Fatal(err)
		}
		calls = append(calls, call)
	}
	if len(calls) != 2 {
		t.Fatalf("real Go calls = %#v; want download then list", calls)
	}
	modFile := calls[0].ModFile
	if filepath.Base(modFile) != "stage.mod" || filepath.Dir(modFile) == root || modFile != calls[1].ModFile {
		t.Fatalf("commands did not share one private stage.mod: %#v", calls)
	}
	for i, want := range [][]string{
		{"mod", "download", "-json", "-modfile=" + modFile, corecompat.ModulePath + "@v0.8.0"},
		{"list", "-m", "-json", "-mod=mod", "-modfile=" + modFile, "all"},
	} {
		if !slices.Equal(calls[i].Args, want) || calls[i].Dir != root || calls[i].Work != "off" || calls[i].Toolchain != "local" || calls[i].Flags != "" {
			t.Fatalf("real Go command %d = %#v; want %q in %s", i, calls[i], want, root)
		}
	}
	if string(calls[0].ModBefore) != sourceMod || string(calls[0].SumBefore) != sourceSum {
		t.Fatal("Go did not start with exact private copies of source go.mod and go.sum")
	}
	if bytes.Equal(calls[0].SumBefore, calls[0].SumAfter) && bytes.Equal(calls[1].SumBefore, calls[1].SumAfter) {
		t.Fatal("fixture did not exercise real Go checksum writes in the private copy")
	}
	if _, err := os.Stat(filepath.Dir(modFile)); !os.IsNotExist(err) {
		t.Fatalf("private metadata directory was not removed: %v", err)
	}
}

func assertManifestSourceUnchanged(t *testing.T, file string) {
	t.Helper()
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		after, err := os.ReadFile(file)
		if err != nil || !bytes.Equal(before, after) {
			t.Errorf("authority lookup changed source %s: %v", file, err)
		}
	})
}

func writeManifestProxyModule(t *testing.T, proxy, module, version string, files map[string]string) {
	t.Helper()
	dir := filepath.Join(proxy, filepath.FromSlash(module), "@v")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	writeReleaseTestFile(t, filepath.Join(dir, version+".mod"), files["go.mod"])
	writeReleaseTestFile(t, filepath.Join(dir, version+".info"), fmt.Sprintf(`{"Version":%q,"Time":"2026-01-01T00:00:00Z"}`, version))
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		entry, err := writer.Create(module + "@" + version + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(entry, files[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, version+".zip"), archive.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}

func manifestRealGoEnvironment(t *testing.T) (realGo, traceFile, proxy, cache string) {
	t.Helper()
	var err error
	realGo, err = exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	proxy, cache = t.TempDir(), t.TempDir()
	t.Cleanup(func() {
		// Go extracts modules into read-only directories by default.
		// Make only this disposable cache removable by TempDir cleanup.
		if err := filepath.Walk(cache, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return os.Chmod(path, 0700)
			}
			return nil
		}); err != nil {
			t.Errorf("make temporary module cache removable: %v", err)
		}
	})
	for key, value := range map[string]string{
		"GOENV": "off", "GOWORK": "off", "GOTOOLCHAIN": "local", "GOFLAGS": "",
		"GOSUMDB": "off", "GOPRIVATE": "", "GONOPROXY": "", "GONOSUMDB": "", "GOINSECURE": "", "GOVCS": "*:off",
		"GOPROXY":    (&url.URL{Scheme: "file", Path: filepath.ToSlash(proxy)}).String(),
		"GOMODCACHE": cache, "GOPATH": t.TempDir(), "GOOS": runtime.GOOS, "GOARCH": runtime.GOARCH,
	} {
		t.Setenv(key, value)
	}
	version, err := exec.Command(realGo, "version").CombinedOutput()
	if err != nil || !strings.HasPrefix(string(version), "go version go1.26.11 ") {
		t.Fatalf("real-Go integration requires exact Go 1.26.11: %s (%v)", version, err)
	}
	t.Logf("real authority resolver: %s (%s)", realGo, strings.TrimSpace(string(version)))
	dir := t.TempDir()
	traceFile = filepath.Join(dir, "commands.jsonl")
	source := filepath.Join(dir, "forward.go")
	writeReleaseTestFile(t, source, manifestGoForwarder)
	command := exec.Command(realGo, "build", "-o", filepath.Join(dir, executableName("go")), source)
	command.Dir = dir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile real-Go forwarding recorder: %v\n%s", err, output)
	}
	t.Setenv("GORAZANA_MANIFEST_REAL_GO", realGo)
	t.Setenv("GORAZANA_MANIFEST_GO_TRACE", traceFile)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return realGo, traceFile, proxy, cache
}

// This recorder always delegates to the exact real toolchain; it supplies no
// fabricated module metadata and only observes the loader's temporary files.
const manifestGoForwarder = `package main
import ("encoding/json"; "fmt"; "os"; "os/exec"; "strings")
func main() {
 trace := struct {
  Args []string
  Dir, ModFile, Work, Toolchain, Flags string
  ModBefore, ModAfter, SumBefore, SumAfter []byte
 }{Args: os.Args[1:], Work: os.Getenv("GOWORK"), Toolchain: os.Getenv("GOTOOLCHAIN"), Flags: os.Getenv("GOFLAGS")}
 trace.Dir, _ = os.Getwd()
 for _, arg := range trace.Args { if strings.HasPrefix(arg, "-modfile=") { trace.ModFile = strings.TrimPrefix(arg, "-modfile=") } }
 sumFile := strings.TrimSuffix(trace.ModFile, ".mod")+".sum"
 trace.ModBefore, _ = os.ReadFile(trace.ModFile); trace.SumBefore, _ = os.ReadFile(sumFile)
 command := exec.Command(os.Getenv("GORAZANA_MANIFEST_REAL_GO"), trace.Args...)
 command.Stdout, command.Stderr = os.Stdout, os.Stderr
 err := command.Run()
 trace.ModAfter, _ = os.ReadFile(trace.ModFile); trace.SumAfter, _ = os.ReadFile(sumFile)
 file, logErr := os.OpenFile(os.Getenv("GORAZANA_MANIFEST_GO_TRACE"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
 if logErr != nil { panic(logErr) }; if logErr = json.NewEncoder(file).Encode(trace); logErr != nil { panic(logErr) }; file.Close()
 if err != nil { fmt.Fprintln(os.Stderr, err); if exit, ok := err.(*exec.ExitError); ok { os.Exit(exit.ExitCode()) }; os.Exit(1) }
}
`
