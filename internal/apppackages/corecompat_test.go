package apppackages

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"io"
)

func TestAddCoreCompatibilityBeforePublication(t *testing.T) {
	f := newPackageFixture(t)
	path := f.source("github.com/acme/inventory", "inventory", "features")
	file := filepath.Join(f.available[path].Dir, "module.json")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	fields["core"] = json.RawMessage(`"^0.6"`)
	raw, err = json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(file, 0644); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, raw, 0644); err != nil {
		t.Fatal(err)
	}
	before, err := hashTree(f.app)
	if err != nil {
		t.Fatal(err)
	}
	options := f.options()
	hostModule := filepath.Join(f.app, "go.mod")
	original, err := os.ReadFile(hostModule)
	if err != nil {
		t.Fatal(err)
	}
	options.Run = func(cmd *exec.Cmd) error {
		err := f.run(cmd)
		got, readErr := os.ReadFile(hostModule)
		if readErr != nil || !bytes.Equal(original, got) {
			t.Fatalf("command %s modified host go.mod before compatibility was checked", cmd)
		}
		return err
	}
	err = Add(options, []string{path})
	for _, msg := range []string{"inventory", "^0.6", "0.8.0", "core.module.incompatible_core"} {
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("compatibility error: %v", err)
		}
	}
	after, err := hashTree(f.app)
	if err != nil || !reflect.DeepEqual(before, after) || f.migrations != 0 {
		t.Fatalf("changed app on refusal: %v", err)
	}
}

func TestPackagePreflightUsesPublishedLocalCoreAfterMVS(t *testing.T) {
	f := newPackageFixture(t)
	path := f.source("github.com/acme/inventory", "inventory", "features")
	pkg, err := readPackage(f.available[path])
	if err != nil {
		t.Fatal(err)
	}
	pkg.Manifest.Core = "^0.6"
	selectedCore := f.selected[corePath]
	writeTestFile(t, selectedCore.Dir, "providers/module.json", `{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"0.6.0","core":"^0.6","title":"Core","summary":"Selected replacement"}`)

	file := filepath.Join(f.app, "go.mod")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, []byte("\nreplace github.com/gorazana/core => ../candidate\n")...)
	if err = os.WriteFile(file, raw, 0644); err != nil {
		t.Fatal(err)
	}
	core := f.selected[corePath]
	core.Version = "v0.5.0"
	core.Replace = &goModule{Path: "../candidate", Dir: core.Dir}
	if err = preflightPackages(f.app, core, map[string]Package{"inventory": pkg}, io.Discard); err != nil {
		t.Fatalf("MVS nominal version hid the selected descriptor version: %v", err)
	}
}
