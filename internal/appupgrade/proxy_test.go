package appupgrade

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/mod/module"
	"golang.org/x/mod/zip"
)

// Offline module proxy exercises the production release resolver and real Go,
// npm and migration commands without needing a private release or credentials.
func TestUpgradeThroughGoProxy(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm unavailable")
	}
	proxy := t.TempDir()
	serve := func(mod, version, dir string) {
		folder := filepath.Join(proxy, mod, "@v")
		put(t, folder, version+".mod", get(t, dir, "go.mod"))
		put(t, folder, version+".info", fmt.Sprintf(`{"Version":%q,"Time":"2026-01-01T00:00:00Z"}`, version))
		file, err := os.Create(filepath.Join(folder, version+".zip"))
		if err != nil {
			t.Fatal(err)
		}
		if err := zip.CreateFromDir(file, module.Version{Path: mod, Version: version}, dir); err != nil {
			t.Fatal(err)
		}
		if err = file.Close(); err != nil {
			t.Fatal(err)
		}
	}
	dep := t.TempDir()
	put(t, dep, "go.mod", "module "+framework+"\n\ngo 1.26.11\n")
	put(t, dep, "framework.go", "package framework\n")
	serve(framework, "v1.18.0", dep)
	f := setup(t)
	for _, rel := range []release{f.previous, f.target} {
		put(t, rel.dir, "go.mod", "module "+corePath+"\n\ngo 1.26.11\nrequire "+framework+" v1.18.0\n")
		put(t, rel.dir, "core.go", "package core\nimport _ \""+framework+"\"\n")
		// Substitute executable tiny stubs for the merge-only unit fixtures.
		put(t, rel.dir, "stubs/bootstrap/modules.go.stub", "package bootstrap\n")
		put(t, rel.dir, "stubs/config/app.go.stub", "package config\n")
		put(t, rel.dir, "stubs/main.go.stub", "package main\nimport (_ \""+corePath+"\"; \"fmt\")\nfunc main(){fmt.Println(\"Running: fixture_001\")}\n")
		put(t, rel.dir, "stubs/package.json", `{"scripts":{"types":"node -e \"0\"","glyphs":"node -e \"0\"","build":"node -e \"0\""}}`)
		serve(corePath, rel.version, rel.dir)
	}
	for _, mod := range []string{framework, corePath} {
		versions := "v1.18.0\n"
		if mod == corePath {
			versions = "v0.5.0\nv0.6.0\n"
		}
		put(t, filepath.Join(proxy, mod, "@v"), "list", versions)
	}
	srv := httptest.NewServer(http.FileServer(http.Dir(proxy)))
	defer srv.Close()
	for name, value := range map[string]string{"GOPROXY": srv.URL, "GOSUMDB": "off", "GONOSUMDB": "*", "GONOPROXY": "none", "GOMODCACHE": t.TempDir(), "GOWORK": "off", "GOTOOLCHAIN": "local", "GOFLAGS": os.Getenv("GOFLAGS") + " -modcacherw"} {
		t.Setenv(name, value)
	}
	files, err := f.previous.files("example.org/app")
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		put(t, f.root, name, string(data))
	}
	env, err := readGoEnvironment(context.Background(), f.root)
	if err != nil {
		t.Fatal(err)
	}
	s := services{observe: observe, resolve: env.resolve, run: env.run, changelog: func(context.Context, release, release, io.Writer) {}}
	if err := upgrade(context.Background(), Options{Root: f.root, To: "v0.6.0", Out: &f.out}, s); err != nil {
		t.Fatalf("%v\n%s", err, f.out.String())
	}
	if !strings.Contains(f.out.String(), "Migrations run: 1 (fixture_001)") || !strings.Contains(get(t, f.root, "core/resources/js/app.ts"), "v0.6.0") {
		t.Fatal(f.out.String())
	}
}
