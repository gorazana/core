package appui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	core "github.com/gorazana/core"
	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/corepublication"
	"golang.org/x/mod/modfile"
)

const fixtureGoVersion = "v0.2.2-0.20261207075022-d45370263ce1"

func installFixture(t *testing.T, manager string) string {
	t.Helper()
	root := t.TempDir()
	files, err := corepublication.Render(core.Stubs, core.Resources, "example.com/store")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bootstrap/app.go", "bootstrap/ui.go", "core/resources/js/app.tsx", "core/resources/js/lib/ui/contract.ts", "package.json", "vite.config.ts", "tsconfig.json"} {
		writeFixture(t, root, name, string(files[name]))
	}
	var pkg map[string]any
	if err := json.Unmarshal(files["package.json"], &pkg); err != nil {
		t.Fatal(err)
	}
	pkg["packageManager"] = manager + "@10.0.0"
	raw, _ := encodeJSON(pkg)
	writeFixture(t, root, "package.json", string(raw))
	writeFixture(t, root, "go.mod", "module example.com/store\n\ngo 1.26.11\n\nrequire (\n github.com/gorazana/core v0.8.0\n github.com/goravel/framework v1.18.0\n)\n")
	lock := catalogue.Lock{Schema: catalogue.LockSchemaVersion, Source: catalogue.LockSource{URL: "https://github.com/gorazana/core", Ref: "v0.8.0"}, ModulePath: "example.com/store", Modules: map[string]catalogue.LockedModule{}, Retired: map[string]catalogue.RetiredModule{}, Publication: corepublication.Record("v0.8.0", files)}
	raw, _ = encodeJSON(lock)
	writeFixture(t, root, "modules.lock.json", string(raw))
	writeFixture(t, root, "storage/sentinel", "preserve operational data")
	return root
}

func fixtureRunner(t *testing.T, manager string, calls *[]string, fail string) func(*exec.Cmd) error {
	t.Helper()
	return func(cmd *exec.Cmd) error {
		args := cmd.Args
		if len(args) > 4 && strings.EqualFold(filepath.Base(args[0]), "cmd.exe") {
			args = args[4:]
		}
		name := filepath.Base(args[0])
		argv := args[1:]
		label := name + " " + strings.Join(argv, " ")
		*calls = append(*calls, label)
		if fail != "" && strings.HasPrefix(label, fail) {
			return errors.New("controlled preparation failure")
		}
		output := func(s string) error { _, err := io.WriteString(cmd.Stdout, s); return err }
		switch {
		case label == "go env GOVERSION":
			return output("go1.26.11\n")
		case label == "go env GOFLAGS":
			return output("\n")
		case label == "node --version":
			return output("v22.12.0\n")
		case label == manager+" --version":
			return output("10.0.0\n")
		case strings.HasPrefix(label, "go get "):
			raw, err := os.ReadFile(filepath.Join(cmd.Dir, "go.mod"))
			if err != nil {
				return err
			}
			f, err := modfile.Parse("go.mod", raw, nil)
			if err != nil {
				return err
			}
			if err = f.AddRequire(ReactModule, fixtureGoVersion); err != nil {
				return err
			}
			for _, arg := range argv[1:] {
				if version, ok := strings.CutPrefix(arg, "github.com/gorazana/core@"); ok {
					if err = f.AddRequire("github.com/gorazana/core", version); err != nil {
						return err
					}
				}
			}
			raw, err = f.Format()
			if err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(cmd.Dir, "go.mod"), raw, 0644)
		case label == "go list -m -json -mod=readonly github.com/gorazana/core":
			source, err := filepath.Abs(filepath.Join("..", ".."))
			if err != nil {
				return err
			}
			raw, err := json.Marshal(map[string]string{"Path": "github.com/gorazana/core", "Version": "v0.8.0", "Dir": source})
			if err != nil {
				return err
			}
			return output(string(raw))
		case strings.HasPrefix(label, "go list -m -json "):
			return output(`{"Path":"` + ReactModule + `","Version":"` + fixtureGoVersion + `","Origin":{"VCS":"git","URL":"` + ReactRepository + `","Hash":"` + ReactCommit + `"}}`)
		case name == manager && len(argv) > 0 && (argv[0] == "ci" || argv[0] == "install"):
			ref := "git+" + ReactRepository + "#" + ReactCommit
			if manager == "npm" {
				writeFixture(t, cmd.Dir, "package-lock.json", `{"lockfileVersion":3,"packages":{"":{"dependencies":{"@gorazana/ui-react":"`+ref+`"}},"node_modules/@gorazana/ui-react":{"version":"0.3.0","resolved":"`+ref+`"},"node_modules/@inertiajs/react":{"version":"3.3.1","dependencies":{"@inertiajs/core":"3.3.1"}},"node_modules/@inertiajs/core":{"version":"3.3.1"}}}`)
			} else {
				writeFixture(t, cmd.Dir, "pnpm-lock.yaml", "lockfileVersion: '9.0'\nimporters:\n  .:\n    dependencies:\n      '@gorazana/ui-react':\n        specifier: "+ref+"\n        version: "+ref+"\n      '@inertiajs/react':\n        specifier: ^3.3.1\n        version: 3.3.1\npackages:\n  '@inertiajs/core@3.3.1': {}\nsnapshots:\n  '@inertiajs/react@3.3.1':\n    dependencies:\n      '@inertiajs/core': 3.3.1\n")
			}
			if strings.Contains(label, "lockfile-only") {
				return nil
			}
			packageRoot := filepath.Join(cmd.Dir, "node_modules", "@gorazana", "ui-react")
			err := filepath.WalkDir("testdata/react", func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if entry.IsDir() {
					return nil
				}
				relative, _ := filepath.Rel("testdata/react", path)
				raw, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				writeFixture(t, packageRoot, filepath.ToSlash(relative), string(raw))
				return nil
			})
			if err != nil {
				return err
			}
			raw, client := fixtureManifest(t)
			manifest, err := decodeManifest(raw, client)
			if err != nil {
				return err
			}
			for _, asset := range manifest.Assets {
				writeFixture(t, packageRoot, asset.Source, "prepared asset "+asset.Source)
			}
			for peer, version := range map[string]string{"react": "19.2.0", "react-dom": "19.2.0", "@inertiajs/react": "3.3.1"} {
				writeFixture(t, cmd.Dir, "node_modules/"+peer+"/package.json", `{"version":"`+version+`"}`)
			}
			return nil
		case name == "node" && len(argv) > 0 && argv[0] == "--input-type=module":
			raw, _ := fixtureManifest(t)
			return output(string(raw))
		case label == manager+" run types":
			for _, path := range generatedContractPaths {
				writeFixture(t, cmd.Dir, path, "generated application contract\n")
			}
			return nil
		case label == manager+" run glyphs" || label == manager+" run typecheck":
			return nil
		case label == manager+" run build":
			writeFixture(t, cmd.Dir, "public/build/manifest.json", `{"app":{"file":"assets/app.js"}}`)
			writeFixture(t, cmd.Dir, "public/build/assets/app.js", "prepared build")
			return nil
		case label == "go mod tidy" || label == "go build ./...":
			return nil
		default:
			return fmt.Errorf("unexpected staged command: %s", label)
		}
	}
}

func TestUseStagesOneManagerAndIsIdempotent(t *testing.T) {
	for _, manager := range []string{"npm", "pnpm"} {
		t.Run(manager, func(t *testing.T) {
			root := installFixture(t, manager)
			bareUI, err := os.ReadFile(filepath.Join(root, "bootstrap/ui.go"))
			if err != nil {
				t.Fatal(err)
			}
			var calls []string
			options := Options{Dir: root, Kit: "react", Run: fixtureRunner(t, manager, &calls, ""), Output: io.Discard}
			result, err := Use(context.Background(), options)
			if err != nil {
				t.Fatal(err)
			}
			if !result.Changed || result.Commit != ReactCommit {
				t.Fatalf("wrong install result: %+v", result)
			}
			packageRaw, err := os.ReadFile(filepath.Join(root, "package.json"))
			if err != nil {
				t.Fatal(err)
			}
			packageFields, err := jsonObject(packageRaw, "package.json")
			if err != nil {
				t.Fatal(err)
			}
			if packageFields["dependencies"].(map[string]any)["@inertiajs/core"] != "3.3.1" {
				t.Fatal("missing direct Inertia Core dependency selected from the manager lock")
			}
			lock, err := readLock(root)
			if err != nil {
				t.Fatal(err)
			}
			if lock == nil || lock.Go.Commit != ReactCommit || lock.NPM.Commit != ReactCommit || lock.PackageManager != manager {
				t.Fatalf("wrong immutable lock: %+v", lock)
			}
			for _, name := range []string{"core/resources/js/app.tsx", "bootstrap/ui.go", "internal/uiassets/client-manifest.json", "ui/generated/application.tsx"} {
				if lock.ManagedFiles[name] == "" {
					t.Fatalf("missing ownership of %s", name)
				}
			}
			installedUI, err := os.ReadFile(filepath.Join(root, "bootstrap/ui.go"))
			if err != nil || string(installedUI) == string(bareUI) || !strings.Contains(string(installedUI), "uihttp.Configure(app,") || lock.ManagedFiles["bootstrap/ui.go"] != corepublication.Digest(installedUI) {
				t.Fatalf("kit did not replace and claim the published no-kit hook: %v", err)
			}
			for _, call := range calls {
				if strings.HasPrefix(call, "bun ") || manager == "pnpm" && strings.HasPrefix(call, "npm ") {
					t.Fatalf("wrong manager command: %s", call)
				}
			}
			count := len(calls)
			result, err = Use(context.Background(), options)
			if err != nil {
				t.Fatal(err)
			}
			if result.Changed || !reflect.DeepEqual(calls[count:], coreLookupCommands()) {
				t.Fatal("same selected revision performed another install")
			}
			data, _ := os.ReadFile(filepath.Join(root, "storage/sentinel"))
			if string(data) != "preserve operational data" {
				t.Fatal("changed operational data")
			}
		})
	}
}

func TestUseFailureLeavesAppAndDependencyLocksIntact(t *testing.T) {
	root := installFixture(t, "npm")
	writeFixture(t, root, "package-lock.json", `{"existing":"lock"}`)
	before, err := sourceTree(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	_, err = Use(context.Background(), Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "npm", &calls, "npm ci"), Output: io.Discard})
	if err == nil || !strings.Contains(err.Error(), "controlled") {
		t.Fatalf("expected preparation failure: %v", err)
	}
	after, readErr := sourceTree(root, nil)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("failed preparation changed source or lockfiles")
	}
	if _, err := os.Stat(filepath.Join(root, LockName)); !os.IsNotExist(err) {
		t.Fatal("published a failed UI lock")
	}
}

func coreLookupCommands() []string {
	return []string{"go env GOFLAGS", "go list -m -json -mod=readonly github.com/gorazana/core"}
}

func TestUseRefusesUnsupportedSelectedCoreBeforePreparation(t *testing.T) {
	for _, version := range []string{"v0.3.0", "v0.6.3", "v0.7.0", "v0.8.1", "v0.10.0"} {
		t.Run(version, func(t *testing.T) {
			root := installFixture(t, "npm")
			// The tag and publication baseline deliberately remain compatible. The
			// effective selected source is the only authority for this refusal.
			selected := t.TempDir()
			writeFixture(t, selected, "go.mod", "module github.com/gorazana/core\n\ngo 1.26.11\n")
			actualVersion := strings.TrimPrefix(version, "v")
			writeFixture(t, selected, "providers/module.json", fmt.Sprintf(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":%q,"core":">=0","title":"Core","summary":"Selected source fixture"}`, actualVersion))
			before, err := sourceTree(root, nil)
			if err != nil {
				t.Fatal(err)
			}
			var calls []string
			run := fixtureRunner(t, "npm", &calls, "")
			result, err := Use(t.Context(), Options{Dir: root, Kit: "react", Output: io.Discard, Run: func(cmd *exec.Cmd) error {
				if strings.Join(cmd.Args[1:], " ") != "list -m -json -mod=readonly github.com/gorazana/core" {
					return run(cmd)
				}
				calls = append(calls, coreLookupCommands()[1])
				return json.NewEncoder(cmd.Stdout).Encode(map[string]string{"Path": "github.com/gorazana/core", "Version": "v0.9.0", "Dir": selected})
			}})
			if err == nil || !strings.Contains(err.Error(), "requires ^0.9.0") || !strings.Contains(err.Error(), "selected version is "+actualVersion) {
				t.Fatalf("missing unsupported selected Core refusal: %v", err)
			}
			if result.Changed || !reflect.DeepEqual(calls, coreLookupCommands()) {
				t.Fatalf("unsupported Core started preparation: %+v, calls %v", result, calls)
			}
			after, err := sourceTree(root, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(before, after) {
				t.Fatal("unsupported Core changed application files")
			}
		})
	}
}

func TestUseRefusesAppOwnedEntryBeforeCommands(t *testing.T) {
	root := installFixture(t, "npm")
	writeFixture(t, root, "core/resources/js/app.tsx", "// app-owned entry\n")
	var calls []string
	_, err := Use(context.Background(), Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "npm", &calls, ""), Output: io.Discard})
	if err == nil || !strings.Contains(err.Error(), "app.tsx") {
		t.Fatalf("missing entry ownership refusal: %v", err)
	}
	if len(calls) != 0 {
		t.Fatalf("started tools before ownership check: %v", calls)
	}
	_, err = Use(context.Background(), Options{Dir: root, Kit: "vue", Run: fixtureRunner(t, "npm", &calls, ""), Output: io.Discard})
	if err == nil || !strings.Contains(err.Error(), "available kit: react") {
		t.Fatalf("unsupported selector diagnostic: %v", err)
	}
}

func TestUseRefusesIdentityChangedByBuildScript(t *testing.T) {
	root := installFixture(t, "npm")
	var calls []string
	runner := fixtureRunner(t, "npm", &calls, "")
	run := func(cmd *exec.Cmd) error {
		if err := runner(cmd); err != nil {
			return err
		}
		if len(cmd.Args) >= 3 && cmd.Args[1] == "build" && cmd.Args[2] == "./..." {
			file, err := readModule(cmd.Dir)
			if err != nil {
				return err
			}
			if err = file.AddRequire(ReactModule, "v0.2.2"); err != nil {
				return err
			}
			raw, err := file.Format()
			if err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(cmd.Dir, "go.mod"), raw, 0644)
		}
		return nil
	}
	_, err := Use(context.Background(), Options{Dir: root, Kit: "react", Run: run, Output: io.Discard})
	if err == nil || !strings.Contains(err.Error(), "React module") {
		t.Fatalf("build changed selected identity unnoticed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, LockName)); !os.IsNotExist(err) {
		t.Fatal("published inconsistent UI lock")
	}
}
