package apppackages

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackageRollbackRestoresGeneratedUIContracts(t *testing.T) {
	for _, manager := range []string{"npm", "pnpm"} {
		for _, operation := range []string{"add", "remove"} {
			t.Run(manager+"/"+operation, func(t *testing.T) {
				f := newPackageFixture(t)
				ref := f.source("github.com/acme/inventory", "inventory", "features")
				writeTestFile(t, f.app, "package.json", fmt.Sprintf(`{"packageManager":%q,"dependencies":{},"devDependencies":{}}`, manager+"@10.11.0"))
				if operation == "remove" {
					if err := Add(f.options(), []string{ref}); err != nil {
						t.Fatal(err)
					}
				}
				existing := []string{"gorazana.ui.lock.json", "ui/generated/wire.ts", "ui/generated/registry.ts", "internal/uiassets/wire/wire_gen.go"}
				original := map[string]string{}
				for _, name := range existing {
					original[name] = "// original UI contract\n"
					if strings.HasSuffix(name, ".go") {
						original[name] = "package wire\n" + original[name]
					}
					writeTestFile(t, f.app, name, original[name])
				}
				added := "ui/generated/new-module.ts"
				before, err := hashTree(f.app)
				if err != nil {
					t.Fatal(err)
				}
				f.fail = "go build -o"
				generated := false
				options := f.options()
				options.Run = func(cmd *exec.Cmd) error {
					if strings.Join(fixtureArgs(cmd.Args), " ") == manager+" run types" {
						generated = true
						for _, name := range append(existing, added) {
							writeTestFile(t, f.app, name, "contracts for the changed module graph\n")
						}
					}
					return f.run(cmd)
				}
				if operation == "add" {
					err = Add(options, []string{ref})
				} else {
					err = Remove(options, []string{"inventory"})
				}
				if err == nil || !strings.Contains(err.Error(), "source changes restored") || !generated {
					t.Fatalf("expected verification failure and rollback, got %v", err)
				}
				for _, name := range existing {
					content, readErr := os.ReadFile(filepath.Join(f.app, name))
					if readErr != nil || string(content) != original[name] {
						t.Errorf("rollback did not restore %s: %q (%v)", name, content, readErr)
					}
				}
				if _, err := os.Stat(filepath.Join(f.app, added)); !os.IsNotExist(err) {
					t.Errorf("rollback retained newly generated UI contract: %v", err)
				}
				after, err := hashTree(f.app)
				if err != nil || !maps.Equal(before, after) {
					t.Errorf("failed package operation did not restore the source tree: %v", err)
				}
			})
		}
	}
}
