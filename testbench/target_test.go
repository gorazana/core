package testbench

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBenchTargetUsesAppModuleAndRestoresTargetsOnFailure(t *testing.T) {
	for _, fail := range []bool{false, true} {
		app := benchApplicationFixture(t, "example.com/myapp")
		dir := benchSourceFixture(t, "native", nil, nil)
		put(t, dir, "module.json", `{"schema":2,"key":"native","package":"example.com/native","version":"1.0.0","core":"^0.8.0","title":"Native","summary":"Native target","kind":"target","ui":{"special":{"react":[]}},"target":{"modes":[{"name":"local","capabilities":["store.local","app.embedded"]}],"files":[{"source":"main.stub","destination":"cmd/native/main.go","template":true}]}}`)
		put(t, dir, "main.stub", "package main\nimport _ \"{{.AppModule}}/bootstrap\"\n")
		err := addPackages(app, []string{dir}, benchExecutor(t, func(cmd *exec.Cmd) error {
			if fail && len(cmd.Args) > 1 && cmd.Args[1] == "build" {
				return errors.New("build failure")
			}
			return nil
		}))
		if fail {
			if err == nil {
				t.Fatal("build failure hidden")
			}
			if _, err := os.Stat(filepath.Join(app, "cmd/native/main.go")); !os.IsNotExist(err) {
				t.Fatalf("failed bench left target: %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if raw := get(t, app, "cmd/native/main.go"); !strings.Contains(raw, `"example.com/myapp/bootstrap"`) {
			t.Fatalf("wrong app import: %s", raw)
		}
		put(t, app, "cmd/native/main.go", "local customization")
		err = addPackages(app, []string{dir}, benchExecutor(t, func(cmd *exec.Cmd) error { t.Fatalf("edited target ran mutating command %v", cmd.Args); return nil }))
		if err == nil || !strings.Contains(err.Error(), "local edits") {
			t.Fatalf("target ownership ignored: %v", err)
		}
	}
}
