package apppackages

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func schema2TargetFixture(t *testing.T) TargetPackage {
	t.Helper()
	raw := `{
		"schema":2,"key":"native","package":"example.com/acme/native","version":"0.4.0","core":"^0.8.0",
		"title":"Native","summary":"Native target","kind":"target",
		"target":{
			"files":[
				{"source":"stubs/config.txt","destination":"build/native/config.txt","template":true},
				{"source":"stubs/tool","destination":"build/native/tool","executable":true}
			],
			"modes":[
				{"name":"local","capabilities":["store.local","app.embedded","background","device"]},
				{"name":"client","capabilities":["device"]}
			]
		}
	}`
	m, err := manifest.Decode(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	filesWrite(t, dir, "stubs/config.txt", "{{.AppModule}}\n{{.AppName}}\n{{.AppID}}\n", 0444)
	filesWrite(t, dir, "stubs/tool", "\x00\xffbinary\r\n{{.AppModule}}", 0444)
	filesWrite(t, dir, "stubs/unlisted", "not published", 0444)
	return TargetPackage{Dir: dir, Manifest: m}
}

func TestSchema2TargetPublishesDeclaredFilesWithoutChangingModesOrSource(t *testing.T) {
	for _, commit := range []bool{false, true} {
		t.Run(map[bool]string{false: "rollback", true: "commit"}[commit], func(t *testing.T) {
			pkg := schema2TargetFixture(t)
			beforeManifest, _ := json.Marshal(pkg.Manifest)
			beforeSource, err := hashTree(pkg.Dir)
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			filesWrite(t, root, "custom.txt", "keep", 0600)
			beforeApp, err := hashTree(root)
			if err != nil {
				t.Fatal(err)
			}
			finish, err := PublishBenchTargets(root, "example.com/acme/app", []TargetPackage{pkg})
			if err != nil {
				t.Fatal(err)
			}
			config := filesRead(t, root, "build/native/config.txt")
			if !strings.HasPrefix(config, "example.com/acme/app\napp\nexample.com.acme.app-") || strings.Contains(config, "{{") {
				t.Fatalf("wrong target context: %q", config)
			}
			if got := filesRead(t, root, "build/native/tool"); got != "\x00\xffbinary\r\n{{.AppModule}}" {
				t.Fatalf("non-template bytes changed: %q", got)
			}
			for name, mode := range map[string]os.FileMode{"build/native/config.txt": 0644, "build/native/tool": 0755} {
				if got := filesMode(t, filepath.Join(root, filepath.FromSlash(name))); got != expectedMode(t, mode, false) {
					t.Fatalf("%s mode = %o, want %o", name, got, mode)
				}
			}
			var ownership map[string]map[string]string
			if err := json.Unmarshal([]byte(filesRead(t, root, benchTargetsPath)), &ownership); err != nil {
				t.Fatal(err)
			}
			want := map[string]map[string]string{"native": {
				"build/native/config.txt": targetHash([]byte(config)),
				"build/native/tool":       targetHash([]byte("\x00\xffbinary\r\n{{.AppModule}}")),
			}}
			if !reflect.DeepEqual(ownership, want) {
				t.Fatalf("ownership does not match exactly the declared output: %#v", ownership)
			}
			if err := finish(commit); err != nil {
				t.Fatal(err)
			}
			if err := finish(commit); err == nil {
				t.Fatal("finished target transaction twice")
			}
			if !commit {
				afterApp, err := hashTree(root)
				if err != nil || !reflect.DeepEqual(beforeApp, afterApp) {
					t.Fatalf("target rollback changed original app files or metadata: %v", err)
				}
			}
			afterManifest, _ := json.Marshal(pkg.Manifest)
			afterSource, err := hashTree(pkg.Dir)
			if err != nil || !reflect.DeepEqual(beforeSource, afterSource) || !bytes.Equal(beforeManifest, afterManifest) {
				t.Fatalf("publication changed source, declarations, or target modes: %v", err)
			}
		})
	}
}

func TestSchema2TargetRefusesOwnershipAndPathCollisions(t *testing.T) {
	for _, scenario := range []string{"unowned file", "local edit", "other owner", "case collision", "duplicate package"} {
		t.Run(scenario, func(t *testing.T) {
			pkg := schema2TargetFixture(t)
			root := t.TempDir()
			if scenario == "unowned file" {
				filesWrite(t, root, "build/native/tool", "user file", 0600)
			} else {
				finish, err := PublishBenchTargets(root, "example.com/app", []TargetPackage{pkg})
				if err != nil {
					t.Fatal(err)
				}
				if err := finish(true); err != nil {
					t.Fatal(err)
				}
			}
			packages := []TargetPackage{pkg}
			switch scenario {
			case "local edit":
				filesWrite(t, root, "build/native/config.txt", "user change", 0644)
			case "other owner":
				packages[0].Manifest.Key = "desktop"
			case "case collision":
				packages[0].Manifest.Target.Files[0].Destination = "build/native/Config.txt"
			case "duplicate package":
				packages = append(packages, pkg)
			}
			before, err := hashTree(root)
			if err != nil {
				t.Fatal(err)
			}
			if finish, err := PublishBenchTargets(root, "example.com/app", packages); err == nil || finish != nil {
				t.Fatalf("accepted %s: %v", scenario, err)
			}
			after, err := hashTree(root)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatalf("refusal changed app files: %v", err)
			}
		})
	}
}

func TestSchema2TargetValidatesWholeManifestBeforeOpeningSources(t *testing.T) {
	for name, change := range map[string]func(*TargetPackage){
		"schema1":               func(p *TargetPackage) { p.Manifest.Schema = 1 },
		"missing package":       func(p *TargetPackage) { p.Manifest.Package = "" },
		"missing target":        func(p *TargetPackage) { p.Manifest.Target = nil },
		"missing modes":         func(p *TargetPackage) { p.Manifest.Target.Modes = nil },
		"invalid mode":          func(p *TargetPackage) { p.Manifest.Target.Modes[0].Name = "../outside" },
		"unknown capability":    func(p *TargetPackage) { p.Manifest.Target.Modes[0].Capabilities[0] = "store.guessed" },
		"destination traversal": func(p *TargetPackage) { p.Manifest.Target.Files[0].Destination = "../outside" },
		"destination absolute":  func(p *TargetPackage) { p.Manifest.Target.Files[0].Destination = "/outside" },
		"destination hidden":    func(p *TargetPackage) { p.Manifest.Target.Files[0].Destination = "build/.hidden" },
		"destination root":      func(p *TargetPackage) { p.Manifest.Target.Files[0].Destination = "go.mod" },
		"source traversal":      func(p *TargetPackage) { p.Manifest.Target.Files[0].Source = "../outside" },
		"source absolute":       func(p *TargetPackage) { p.Manifest.Target.Files[0].Source = "/outside" },
		"source backslash":      func(p *TargetPackage) { p.Manifest.Target.Files[0].Source = `stubs\config.txt` },
	} {
		t.Run(name, func(t *testing.T) {
			pkg := schema2TargetFixture(t)
			pkg.Dir = filepath.Join(t.TempDir(), "absent")
			change(&pkg)
			if _, err := renderTarget(pkg, "example.com/app"); err == nil || !strings.Contains(err.Error(), "manifest.") {
				t.Fatalf("invalid manifest reached source IO: %v", err)
			}
			if _, err := os.Lstat(pkg.Dir); !os.IsNotExist(err) {
				t.Fatalf("validation changed absent source: %v", err)
			}
		})
	}
	ordinary, err := manifest.Decode(strings.NewReader(`{"schema":2,"key":"orders","package":"example.com/orders","version":"0.1.0","core":"^0.8.0","title":"Orders","summary":"Orders module"}`))
	if err != nil {
		t.Fatal(err)
	}
	if files, err := renderTarget(TargetPackage{Dir: filepath.Join(t.TempDir(), "absent"), Manifest: ordinary}, "example.com/app"); err != nil || len(files) != 0 {
		t.Fatalf("ordinary package acquired a target: %v", err)
	}
}

func TestSchema2TargetRefusesLinkedSourcesAndMetadata(t *testing.T) {
	for _, link := range []string{"source leaf", "source parent", "metadata parent"} {
		t.Run(link, func(t *testing.T) {
			pkg := schema2TargetFixture(t)
			root, outside := t.TempDir(), t.TempDir()
			filesWrite(t, outside, "config.txt", "outside", 0644)
			var target, name string
			switch link {
			case "source leaf":
				target, name = filepath.Join(outside, "config.txt"), filepath.Join(pkg.Dir, "linked.txt")
				pkg.Manifest.Target.Files[0].Source = "linked.txt"
			case "source parent":
				target, name = outside, filepath.Join(pkg.Dir, "linked")
				pkg.Manifest.Target.Files[0].Source = "linked/config.txt"
			case "metadata parent":
				target, name = outside, filepath.Join(root, ".gorazana")
			}
			if err := os.Symlink(target, name); err != nil {
				t.Skip(err)
			}
			if finish, err := PublishBenchTargets(root, "example.com/app", []TargetPackage{pkg}); err == nil || finish != nil {
				t.Fatalf("followed %s: %v", link, err)
			}
			if got := filesRead(t, outside, "config.txt"); got != "outside" {
				t.Fatalf("external file changed: %q", got)
			}
			if _, err := os.Stat(filepath.Join(root, "build/native/config.txt")); !os.IsNotExist(err) {
				t.Fatalf("target written after refusal: %v", err)
			}
		})
	}
}

func TestTargetAppDataIdentityIsStableBoundedAndDistinguishesModules(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "id.stub"), []byte("{{.AppID}}"), 0644); err != nil {
		t.Fatal(err)
	}
	metadata, err := manifest.Decode(strings.NewReader(`{"schema":2,"key":"native","package":"example.com/acme/native","version":"0.4.0","core":"^0.8.0","title":"Native","summary":"Native target","kind":"target","target":{"files":[{"source":"id.stub","destination":"build/native/id","template":true}],"modes":[{"name":"client","capabilities":["device"]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	pkg := TargetPackage{Dir: dir, Manifest: metadata}
	seen := map[string]string{}
	for _, module := range []string{"myapp", "example.com/foo/bar", "example.com/foo.bar", "example.com/" + strings.Repeat("long/", 40) + "app"} {
		files, err := renderTarget(pkg, module)
		if err != nil {
			t.Fatal(err)
		}
		id := string(files[0].data)
		if len(id) > 128 || len(id) == 0 || strings.ContainsAny(id, "/\\:") {
			t.Fatalf("invalid app data identity %q", id)
		}
		if previous, duplicate := seen[id]; duplicate {
			t.Fatalf("%s and %s share app data identity %s", module, previous, id)
		}
		again, err := renderTarget(pkg, module)
		if err != nil || string(again[0].data) != id {
			t.Fatalf("unstable app data identity: %v", err)
		}
		seen[id] = module
	}
}
