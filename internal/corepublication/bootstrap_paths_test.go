package corepublication

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/gorazana/core"
)

func TestBootstrapPackagePathsPublication(t *testing.T) {
	files, err := Render(core.Stubs, core.Resources, "example.test/product")
	if err != nil {
		t.Fatal(err)
	}
	paths := files["bootstrap/package_paths.generated.go"]
	if len(paths) == 0 {
		t.Fatal("installer publication is missing explicit package paths")
	}
	formatted, err := format.Source(paths)
	if err != nil || !bytes.Equal(paths, formatted) {
		t.Fatalf("published paths must be formatted Go: %v", err)
	}
	modules := string(files["bootstrap/modules.go"])
	if strings.Count(modules, "providers.Module(providers.Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: Retained()})") != 1 {
		t.Fatalf("Core descriptor does not receive the explicit source/publication inventories and retained facts:\n%s", modules)
	}
	root := t.TempDir()
	bootstrapPathsPut(t, root, "go.mod", "module example.test/product\n")
	bootstrapPathsPut(t, root, "tsconfig.json", "{}")
	bootstrapPathsPut(t, root, "bootstrap/package_paths.generated.go", string(paths))
	bootstrapPathsSync(t, root)
	after, err := os.ReadFile(filepath.Join(root, "bootstrap/package_paths.generated.go"))
	if err != nil || !bytes.Equal(after, paths) {
		t.Fatalf("fresh installer paths drift on first sync: %v\n%s", err, after)
	}
}

func TestBootstrapPackagePathsRunRealGo(t *testing.T) {
	root := t.TempDir()
	bootstrapPathsPut(t, root, "go.mod", "module example.test/product\n")
	bootstrapPathsPut(t, root, "tsconfig.json", "{}")
	bootstrapPathsPut(t, root, "modules/records/alpha/module.go", "package alpha\n")
	bootstrapPathsPut(t, root, "modules/zeta/module.go", "package zeta\n")
	bootstrapPathsSync(t, root)
	source, err := os.ReadFile(filepath.Join(root, "bootstrap/package_paths.generated.go"))
	if err != nil {
		t.Fatal(err)
	}
	// Execute only the emitted accessors against the actual pinned Goravel
	// path implementation. This does not compile the unfinished app bootstrap.
	program := t.TempDir()
	bootstrapPathsPut(t, program, "paths.go", string(source))
	const checks = `package bootstrap
import (
 "path/filepath"
 "reflect"
 "testing"
)
func TestGeneratedPaths(t *testing.T) {
 for _, root := range []string{%q, t.TempDir()} {
  t.Chdir(root)
  want := map[string]string{
   "core": filepath.Join(root,"core"),
   "alpha": filepath.Join(root,"modules","records","alpha"),
   "zeta": filepath.Join(root,"modules","zeta"),
  }
  sources, publications := PackageSources(), PublicationDirectories()
  if !reflect.DeepEqual(sources,want) || !reflect.DeepEqual(publications,want) {
   t.Fatalf("paths at %%s: sources=%%v publications=%%v want=%%v",root,sources,publications,want)
  }
  sources["alpha"] = "changed"
  delete(publications,"core")
  if !reflect.DeepEqual(PackageSources(),want) || !reflect.DeepEqual(PublicationDirectories(),want) {
   t.Fatal("accessors share mutable map state")
  }
 }
}
`
	bootstrapPathsPut(t, program, "paths_test.go", fmt.Sprintf(checks, root))
	command := exec.Command("go", "test", "-race", "-count=1", filepath.Join(program, "paths.go"), filepath.Join(program, "paths_test.go"))
	command.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("actual generated accessor test: %v\n%s", err, output)
	}
}

func bootstrapPathsSync(t *testing.T, root string) {
	t.Helper()
	script, err := filepath.Abs("../../stubs/scripts/module-discovery.mjs")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("node", "--input-type=module", "-e", `import {pathToFileURL} from 'node:url'; const {syncModules} = await import(pathToFileURL(process.argv[1])); syncModules(process.argv[2]);`, script, root)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("real modules:sync: %v\n%s", err, output)
	}
}

func bootstrapPathsPut(t *testing.T, root, relative, content string) {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
