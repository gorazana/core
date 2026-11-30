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
	for _, msg := range []string{"inventory", "^0.6", "v0.1.0", "install a compatible release"} {
		if err == nil || !strings.Contains(err.Error(), msg) {
			t.Fatalf("compatibility error: %v", err)
		}
	}
	after, err := hashTree(f.app)
	if err != nil || !reflect.DeepEqual(before, after) || f.migrations != 0 {
		t.Fatalf("changed app on refusal: %v", err)
	}
}
