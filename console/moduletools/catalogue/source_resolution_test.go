package catalogue

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorazana/core/module/manifest"
)

func TestSourceLookupRefusesInvalidModuleOperandBeforeIO(t *testing.T) {
	for _, operand := range []string{"-json", "all", "example.org/m@v1.0.0"} {
		_, err := lookupSourceModule(t.Context(), filepath.Join(t.TempDir(), "no-module"), operand)
		if err == nil || err.Error() != "invalid selected module path" {
			t.Fatalf("invalid operand %q must be refused before source lookup: %v", operand, err)
		}
	}
}

func TestSelectedCoreSourceUsesActualGoWithoutExecutingApplication(t *testing.T) {
	for _, application := range []string{"broken", "init panic"} {
		t.Run(application, func(t *testing.T) {
			coreResolutionEnvironment(t)
			root, source, raw := coreResolutionFixture(t)
			marker := filepath.Join(root, "application-executed")
			code := "this application deliberately does not compile\n"
			if application == "init panic" {
				code = fmt.Sprintf("package main\nimport \"os\"\nfunc init(){ _ = os.WriteFile(%q, []byte(\"ran\"), 0600); panic(\"must not execute\") }\nfunc main(){}\n", marker)
			}
			writeCoreDeclarationFile(t, root, "main.go", code)
			// A normal resource publication has neither source identity file.
			writeCoreDeclarationFile(t, root, "core/resources/lang/en.json", `{"app_name":"Copied resources"}`)
			before := coreResolutionSnapshot(t, root, source)
			got, err := readSelectedCoreManifest(t.Context(), root)
			if err != nil || got.Key != "core" || got.Version != "0.8.0" || len(got.Provides) != 6 {
				t.Fatalf("actual selected declaration = %#v, %v", got, err)
			}
			if after := coreResolutionSnapshot(t, root, source); !reflect.DeepEqual(before, after) {
				t.Fatal("selected-source lookup changed application or dependency bytes")
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("module metadata lookup executed application code: %v", err)
			}
			if selected, err := os.ReadFile(filepath.Join(source, "providers/module.json")); err != nil || !bytes.Equal(selected, raw) {
				t.Fatal("lookup rewrote the exact selected descriptor")
			}
		})
	}
}

func TestHostCheckOptionsUseSelectedCoreWithoutChangingTheApplication(t *testing.T) {
	coreResolutionEnvironment(t)
	root, source, _ := coreResolutionFixture(t)
	writeCoreDeclarationFile(t, root, "package.json", `{"dependencies":{}}`)
	selected, err := ReadCoreManifest(source)
	if err != nil {
		t.Fatal(err)
	}
	consumer := capabilityManifest(t, "consumer", "")
	consumer.Core = "=" + selected.Version
	consumer.Requires = []manifest.Requirement{{Capability: selected.Provides[0].Capability, Range: ">=0"}}
	before := coreResolutionSnapshot(t, root, source)
	for _, explicit := range []*manifest.Manifest{nil, &selected} {
		options, diagnostics := SourceCheckOptions(t.Context(), root, explicit)
		diagnostics = append(diagnostics, CheckManifests([]manifest.Manifest{consumer}, options)...)
		if len(diagnostics) != 0 {
			t.Fatalf("selected Core must satisfy the consumer from source, diagnostics: %v", diagnostics)
		}
	}
	if after := coreResolutionSnapshot(t, root, source); !reflect.DeepEqual(before, after) {
		t.Fatal("source options or capability checks changed host or selected Core bytes")
	}
}

func TestSelectedCoreSourceUsesRequestedRootInsteadOfCaller(t *testing.T) {
	coreResolutionEnvironment(t)
	caller, first, _ := coreResolutionFixture(t)
	target, second, raw := coreResolutionFixture(t)
	writeCoreDeclarationFile(t, second, "providers/module.json", strings.Replace(string(raw), `"title": "Core"`, `"title": "Selected target"`, 1))
	t.Chdir(caller)
	before := coreResolutionSnapshot(t, caller, first, target, second)
	got, err := readSelectedCoreManifest(t.Context(), target)
	if err != nil || got.Title != "Selected target" {
		t.Fatalf("target root borrowed caller metadata: %#v, %v", got, err)
	}
	if after := coreResolutionSnapshot(t, caller, first, target, second); !reflect.DeepEqual(before, after) {
		t.Fatal("root selection changed source bytes")
	}
	// The Core repository itself is also a valid selected main module.
	if got, err := readSelectedCoreManifest(t.Context(), first); err != nil || got.Package != "github.com/gorazana/core" {
		t.Fatalf("selected main Core source = %#v, %v", got, err)
	}
}

func TestSelectedCoreSourceDoesNotBorrowParentModule(t *testing.T) {
	coreResolutionEnvironment(t)
	parent, source, _ := coreResolutionFixture(t)
	child := filepath.Join(parent, "child")
	if err := os.Mkdir(child, 0755); err != nil {
		t.Fatal(err)
	}
	before := coreResolutionSnapshot(t, parent, source)
	for _, root := range []string{child, filepath.Join(parent, "absent"), ""} {
		got, err := readSelectedCoreManifest(t.Context(), root)
		if err == nil || got.Key != "" || got.Provides != nil {
			t.Fatalf("invalid target borrowed parent selection: %#v, %v", got, err)
		}
	}
	if after := coreResolutionSnapshot(t, parent, source); !reflect.DeepEqual(before, after) {
		t.Fatal("invalid target lookup changed application or source bytes")
	}
}

func TestSelectedCoreSourceRejectsInvalidEffectiveIdentityWithoutResourceFallback(t *testing.T) {
	for _, failure := range []string{"foreign go.mod", "missing module identity", "missing go.mod", "foreign descriptor", "missing descriptor", "metadata symlink", "unselected Core"} {
		t.Run(failure, func(t *testing.T) {
			coreResolutionEnvironment(t)
			root, source, raw := coreResolutionFixture(t)
			// Deliberately tempting but unauthorized copied metadata must never
			// rescue an invalid or unavailable selected dependency.
			writeCoreDeclarationFile(t, root, "core/go.mod", "module github.com/gorazana/core\n")
			writeCoreDeclarationFile(t, root, "core/providers/module.json", string(raw))
			switch failure {
			case "foreign go.mod":
				writeCoreDeclarationFile(t, source, "go.mod", "module example.test/fork\n\ngo 1.26.11\n")
			case "missing module identity":
				writeCoreDeclarationFile(t, source, "go.mod", "go 1.26.11\n")
			case "missing go.mod":
				if err := os.Remove(filepath.Join(source, "go.mod")); err != nil {
					t.Fatal(err)
				}
			case "foreign descriptor":
				writeCoreDeclarationFile(t, source, "providers/module.json", strings.Replace(string(raw), "github.com/gorazana/core", "example.test/fork", 1))
			case "missing descriptor":
				if err := os.Remove(filepath.Join(source, "providers/module.json")); err != nil {
					t.Fatal(err)
				}
			case "metadata symlink":
				outside := filepath.Join(t.TempDir(), "descriptor.json")
				file := filepath.Join(source, "providers/module.json")
				if err := os.Rename(file, outside); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, file); err != nil {
					t.Fatal(err)
				}
			case "unselected Core":
				writeCoreDeclarationFile(t, root, "go.mod", "module example.test/application\n\ngo 1.26.11\n")
			}
			got, err := readSelectedCoreManifest(t.Context(), root)
			if err == nil || got.Key != "" || got.Provides != nil {
				t.Fatalf("invalid effective source supplied a declaration: %#v, %v", got, err)
			}
		})
	}
}

func TestSelectedCoreSourceResolvesVersionedReplacementWithRealGo(t *testing.T) {
	coreResolutionEnvironment(t)
	root, _, raw := coreResolutionFixture(t)
	const replacement = "example.test/corefork"
	const version = "v1.4.0"
	proxy := t.TempDir()
	moduleFile := "module github.com/gorazana/core\n\ngo 1.26.11\n"
	coreResolutionProxyModule(t, proxy, replacement, version, map[string][]byte{
		"go.mod": []byte(moduleFile), "providers/module.json": raw,
		"core.go": []byte("package core\nfunc init(){panic(\"must not execute\")}\n"),
	})
	t.Setenv("GOPROXY", (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(proxy), "/")}).String())
	writeCoreDeclarationFile(t, root, "go.mod", "module example.test/application\n\ngo 1.26.11\n\nrequire github.com/gorazana/core v0.0.0\nreplace github.com/gorazana/core => "+replacement+" "+version+"\n")
	beforeUnavailable := coreResolutionSnapshot(t, root, proxy)
	if got, err := readSelectedCoreManifest(t.Context(), root); err == nil || got.Key != "" {
		t.Fatalf("unavailable replacement source was acquired or fabricated: %#v, %v", got, err)
	}
	if after := coreResolutionSnapshot(t, root, proxy); !reflect.DeepEqual(beforeUnavailable, after) {
		t.Fatal("unavailable source lookup changed application or proxy bytes")
	}
	// Download is fixture preparation, never part of the diagnostic. The
	// actual module-list lookup must use this effective selected source.
	command := exec.Command("go", "mod", "download", "-json", "github.com/gorazana/core")
	command.Dir = root
	// Only fixture preparation needs a removable cache. The diagnostic below
	// still runs with its original, independently inspected Go flags.
	command.Env = append(os.Environ(), "GOFLAGS=-modcacherw")
	output, err := command.Output()
	if err != nil {
		t.Fatalf("prepare local-proxy replacement: %v", err)
	}
	var downloaded struct{ Dir string }
	if err := json.Unmarshal(output, &downloaded); err != nil || downloaded.Dir == "" {
		t.Fatalf("fixture download has no source directory: %v", err)
	}
	before := coreResolutionSnapshot(t, root, downloaded.Dir)
	got, err := readSelectedCoreManifest(t.Context(), root)
	if err != nil || got.Key != "core" || got.Version != "0.8.0" || len(got.Provides) != 6 {
		t.Fatalf("versioned replacement declaration = %#v, %v", got, err)
	}
	if after := coreResolutionSnapshot(t, root, downloaded.Dir); !reflect.DeepEqual(before, after) {
		t.Fatal("versioned replacement lookup changed module or descriptor bytes")
	}
}

func TestSelectedCoreSourceRejectsEffectiveGoSourceRedirects(t *testing.T) {
	for _, location := range []string{"process", "persisted"} {
		for _, flag := range []string{"-modfile", "-overlay"} {
			for _, quoted := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/quoted=%t", location, flag, quoted), func(t *testing.T) {
					coreResolutionEnvironment(t)
					root, _, _ := coreResolutionFixture(t)
					name := "private-source-value"
					if quoted {
						name = "private source value"
					}
					private := filepath.Join(t.TempDir(), name)
					contents := "module example.test/redirected\n\ngo 1.26.11\n"
					if flag == "-overlay" {
						contents = `{"Replace":{}}`
					}
					if err := os.WriteFile(private, []byte(contents), 0600); err != nil {
						t.Fatal(err)
					}
					flags := flag + "=" + private
					if quoted {
						flags = fmt.Sprintf("%q", flags)
					}
					if location == "persisted" {
						config := filepath.Join(t.TempDir(), "goenv")
						if err := os.WriteFile(config, []byte("GOFLAGS="+flags+"\n"), 0600); err != nil {
							t.Fatal(err)
						}
						t.Setenv("GOENV", config)
						t.Setenv("GOFLAGS", "")
					} else {
						t.Setenv("GOFLAGS", flags)
					}
					got, err := readSelectedCoreManifest(t.Context(), root)
					if err == nil || got.Key != "" || !strings.Contains(err.Error(), flag) || strings.Contains(err.Error(), private) {
						t.Fatalf("source redirection was accepted or disclosed its private value: %#v, %v", got, err)
					}
				})
			}
		}
	}
}

func TestSelectedCoreSourcePinsEmptyFlagsAndIgnoresWorkspace(t *testing.T) {
	coreResolutionEnvironment(t)
	root, source, _ := coreResolutionFixture(t)
	redirect := filepath.Join(t.TempDir(), "private.mod")
	if err := os.WriteFile(redirect, []byte("module example.test/unselected\n\ngo 1.26.11\n"), 0600); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(t.TempDir(), "goenv")
	if err := os.WriteFile(config, []byte("GOFLAGS=-modfile="+redirect+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOENV", config)
	t.Setenv("GOFLAGS", " ") // Explicitly suppress the persisted redirect.
	workspace := filepath.Join(t.TempDir(), "go.work")
	if err := os.WriteFile(workspace, []byte("this unrelated workspace is invalid\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWORK", workspace)
	t.Setenv("GOTOOLCHAIN", "go99.0.0")
	before := coreResolutionSnapshot(t, root, source)
	got, err := readSelectedCoreManifest(t.Context(), root)
	if err != nil || got.Key != "core" {
		t.Fatalf("effective empty flags, workspace or toolchain changed selection: %#v, %v", got, err)
	}
	if after := coreResolutionSnapshot(t, root, source); !reflect.DeepEqual(before, after) {
		t.Fatal("selection changed module bytes")
	}
}

func TestSelectedCoreSourceOmitsPrivateGoFailureOutput(t *testing.T) {
	coreResolutionEnvironment(t)
	root, source, _ := coreResolutionFixture(t)
	const private = "private-configuration-value"
	writeCoreDeclarationFile(t, root, "go.mod", "module example.test/application\n"+private+"\n")
	before := coreResolutionSnapshot(t, root, source)
	got, err := readSelectedCoreManifest(t.Context(), root)
	if err == nil || got.Key != "" || !strings.Contains(err.Error(), "Go diagnostics are omitted") || strings.Contains(err.Error(), private) || strings.Contains(err.Error(), root) {
		t.Fatalf("Go lookup failure was accepted or disclosed private output: %#v, %v", got, err)
	}
	if after := coreResolutionSnapshot(t, root, source); !reflect.DeepEqual(before, after) {
		t.Fatal("failed lookup changed application or source bytes")
	}
}

func TestSelectedCoreSourceCancellationPreservesIdentity(t *testing.T) {
	coreResolutionEnvironment(t)
	root, _, _ := coreResolutionFixture(t)
	for _, deadline := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		want := context.Canceled
		if deadline {
			cancel()
			ctx, cancel = context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
			want = context.DeadlineExceeded
		} else {
			cancel()
		}
		got, err := readSelectedCoreManifest(ctx, filepath.Join(root, "missing"))
		cancel()
		if !errors.Is(err, want) || got.Key != "" {
			t.Fatalf("pre-cancellation was replaced by source I/O: %#v, %v", got, err)
		}
	}
	started := make(chan struct{})
	var once sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { close(started) })
		<-r.Context().Done()
	}))
	defer server.Close()
	t.Setenv("GOPROXY", server.URL)
	writeCoreDeclarationFile(t, root, "go.mod", "module example.test/application\n\ngo 1.26.11\n\nrequire github.com/gorazana/core v0.8.0\n")
	before := coreResolutionSnapshot(t, root)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := readSelectedCoreManifest(ctx, root); done <- err }()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("real Go lookup ended before the proxy observed it: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("real Go lookup did not reach the local proxy")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("in-flight Go cancellation lost identity: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled Go lookup did not stop")
	}
	if after := coreResolutionSnapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Fatal("cancelled lookup changed application bytes")
	}
}

func coreResolutionEnvironment(t *testing.T) {
	t.Helper()
	for name, value := range map[string]string{
		"GOWORK": "off", "GOTOOLCHAIN": "local", "GIT_TERMINAL_PROMPT": "0",
		"GOENV": "off", "GOFLAGS": " ", "GOPROXY": "off", "GOSUMDB": "off",
		"GOPRIVATE": "", "GONOPROXY": "", "GONOSUMDB": "*", "GOMODCACHE": t.TempDir(),
	} {
		t.Setenv(name, value)
	}
}

func coreResolutionFixture(t *testing.T) (string, string, []byte) {
	t.Helper()
	source, raw := coreDeclarationSource(t)
	root := t.TempDir()
	writeCoreDeclarationFile(t, source, "go.mod", "module github.com/gorazana/core\n\ngo 1.26.11\n")
	writeCoreDeclarationFile(t, root, "go.mod", fmt.Sprintf("module example.test/application\n\ngo 1.26.11\n\nrequire github.com/gorazana/core v0.0.0\nreplace github.com/gorazana/core => %q\n", filepath.ToSlash(source)))
	writeCoreDeclarationFile(t, root, "go.sum", "")
	return root, source, raw
}

func coreResolutionSnapshot(t *testing.T, roots ...string) map[string][32]byte {
	t.Helper()
	result := map[string][32]byte{}
	for _, root := range roots {
		if err := filepath.WalkDir(root, func(filename string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			if !entry.Type().IsRegular() {
				return fmt.Errorf("unexpected linked fixture file")
			}
			data, err := os.ReadFile(filename)
			if err == nil {
				result[filename] = sha256.Sum256(data)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	return result
}

func coreResolutionProxyModule(t *testing.T, root, module, version string, files map[string][]byte) {
	t.Helper()
	base := filepath.Join(root, filepath.FromSlash(module), "@v")
	if err := os.MkdirAll(base, 0755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		version + ".mod":  files["go.mod"],
		version + ".info": []byte(fmt.Sprintf(`{"Version":%q,"Time":"2026-12-03T00:00:00Z"}`, version)),
		"list":            []byte(version + "\n"),
	} {
		if err := os.WriteFile(filepath.Join(base, name), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for name, data := range files {
		entry, err := writer.Create(module + "@" + version + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, version+".zip"), archive.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}
