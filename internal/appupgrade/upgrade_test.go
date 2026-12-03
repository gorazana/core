package appupgrade

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/corepublication"
	"github.com/gorazana/core/module/manifest"
)

type fixture struct {
	root             string
	previous, target release
	out              bytes.Buffer
	commands         []string
	fail             string
	retainedCore     string
}

func put(t *testing.T, dir, name, data string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}
func get(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func goMod(v string) string {
	return fmt.Sprintf("module example.org/app\n\ngo 1.26.11\n\nrequire (\n %s %s\n github.com/goravel/framework v1.18.0\n)\n", modulePath(v), v)
}
func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{root: t.TempDir(), previous: release{corePath, "v0.5.0", t.TempDir()}, target: release{corePath, "v0.6.0", t.TempDir()}}
	for _, v := range []release{f.previous, f.target} {
		put(t, v.dir, "go.mod", "module "+v.path+"\n\ngo 1.26.11\nrequire "+framework+" v1.18.0\n")
		putCoreManifest(t, v)
		put(t, v.dir, "stubs/bootstrap/modules.go.stub", "package bootstrap\n\n// "+v.version+"\n\n\n\nfunc Modules() []module.Module {return nil}\n")
		put(t, v.dir, "stubs/config/app.go.stub", "package config\n\n// "+v.version+"\n\n\n\nconst title = \"starter\"\n")
		put(t, v.dir, "resources/js/app.ts", "// "+v.version+"\n\n\n\nexport const title = 'starter'\n")
		put(t, v.dir, "resources/js/unchanged", "unchanged")
	}
	files, err := f.previous.files("example.org/app")
	if err != nil {
		t.Fatal(err)
	}
	for p, data := range files {
		put(t, f.root, p, string(data))
	}
	put(t, f.root, "go.mod", goMod(f.previous.version))
	put(t, f.root, "modules.lock.json", `{"schema":1,"source":{"url":"https://github.com/gorazana/core","ref":"v0.5.0"},"modulePath":"example.org/app","modules":{},"retired":{}}`)
	return f
}
func putCoreManifest(t *testing.T, source release) {
	t.Helper()
	version := strings.TrimPrefix(source.version, "v")
	put(t, source.dir, "providers/module.json", fmt.Sprintf(`{"schema":2,"key":"core","package":%q,"version":%q,"core":%q,"title":"Core","summary":"Core fixture"}`, manifest.CorePackage, version, "^"+version))
}

func installedManifest(key, coreRange string) string {
	return fmt.Sprintf(`{"schema":2,"key":%q,"package":%q,"version":"1.0.0","core":%q,"title":"Installed package","summary":"Upgrade fixture"}`, key, "example.test/"+key, coreRange)
}

func (f *fixture) invoke(t *testing.T, to string, dry bool) error {
	t.Helper()
	f.out.Reset()
	return upgrade(context.Background(), Options{Root: f.root, To: to, DryRun: dry, Out: &f.out}, services{
		resolve: func(_ context.Context, p, v string) (release, error) {
			if v == f.previous.version {
				return f.previous, nil
			}
			if v == "latest" || v == f.target.version {
				return f.target, nil
			}
			return release{}, fmt.Errorf("unknown %s", v)
		},
		changelog: func(_ context.Context, a, b release, w io.Writer) {
			fmt.Fprintf(w, "Changelog %s to %s\n", a.version, b.version)
		},
		run: func(_ context.Context, dir string, w io.Writer, args ...string) error {
			cmd := strings.Join(args, " ")
			f.commands = append(f.commands, cmd)
			if strings.HasPrefix(cmd, "go get ") {
				put(t, dir, "go.mod", goMod(f.target.version))
				put(t, dir, "go.sum", "new sum")
			}
			if cmd == "go mod tidy" && f.retainedCore != "" {
				put(t, dir, "go.mod", get(t, dir, "go.mod")+"\nrequire "+f.retainedCore+"\n")
			}
			if cmd == f.fail {
				return fmt.Errorf("simulated failure")
			}
			return nil
		},
	})
}
func TestUpgradePreviousMinorAndKeepAppEdits(t *testing.T) {
	f := setup(t)
	custom := map[string][2]string{"bootstrap/modules.go": {"return nil", "return []module.Module{accounts.Descriptor()}"}, "config/app.go": {`"starter"`, `"My app"`}, "core/resources/js/app.ts": {"'starter'", "'my app'"}}
	for p, r := range custom {
		put(t, f.root, p, strings.ReplaceAll(get(t, f.root, p), r[0], r[1]))
	}
	put(t, f.target.dir, "stubs/tools/new.go.stub", `package main; import "starter/bootstrap"`)
	if err := f.invoke(t, "v0.6.0", false); err != nil {
		t.Fatal(err)
	}
	for p, r := range custom {
		got := get(t, f.root, p)
		if !strings.Contains(got, r[1]) || !strings.Contains(got, "v0.6.0") {
			t.Errorf("%s = %s", p, got)
		}
	}
	if !strings.Contains(get(t, f.root, "tools/new.go"), "example.org/app/bootstrap") {
		t.Fatal("stub not rendered")
	}
	want := []string{"go get github.com/gorazana/core@v0.6.0 github.com/goravel/framework@v1.18.0 go@1.26.11", "go mod tidy", "npm run types", "npm run glyphs", "npm run build", "go run . artisan migrate"}
	if !slices.Equal(f.commands, want) {
		t.Fatal(f.commands)
	}
	lock, err := catalogue.DecodeLock(strings.NewReader(get(t, f.root, "modules.lock.json")))
	if err != nil || lock.Publication.Version != "v0.6.0" || lock.Publication.Pending != "" {
		t.Fatalf("invalid publication lock: %v", err)
	}
}
func TestDryRunAndConflictLeaveAppUntouched(t *testing.T) {
	f := setup(t)
	p := "core/resources/js/app.ts"
	put(t, f.root, p, "// application replaces this file\n")
	before := get(t, f.root, "modules.lock.json")
	if err := f.invoke(t, "", true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.out.String(), "conflict "+p) {
		t.Fatal(f.out.String())
	}
	if _, err := os.Stat(filepath.Join(f.root, p+".rej")); !os.IsNotExist(err) {
		t.Fatal("dry run wrote sidecar")
	}
	if err := f.invoke(t, "", false); err == nil {
		t.Fatal("expected conflict")
	}
	if get(t, f.root, p) != get(t, f.root, p+".orig") || get(t, f.root, p+".rej") != get(t, f.target.dir, "resources/js/app.ts") {
		t.Fatal("conflict bytes lost")
	}
	if get(t, f.root, "modules.lock.json") != before || get(t, f.root, "go.mod") != goMod(f.previous.version) || len(f.commands) > 0 {
		t.Fatal("conflict mutated dependencies or lock")
	}
}
func TestMajorGuardAndInstalledPackageBlockBeforeMutation(t *testing.T) {
	f := setup(t)
	f.target.version = "v1.0.0"
	putCoreManifest(t, f.target)
	if err := f.invoke(t, "", false); err == nil || !strings.Contains(err.Error(), "--to v1.0.0") {
		t.Fatalf("guard: %v", err)
	}
	p := "modules.lock.json"
	raw := strings.Replace(get(t, f.root, p), `"modules":{}`, `"modules":{"orders":{"origin":"local","group":"sales"}}`, 1)
	put(t, f.root, p, raw)
	put(t, f.root, "modules/sales/orders/module.json", installedManifest("orders", "^0.5.0"))
	if err := f.invoke(t, "v1.0.0", false); err == nil || !strings.Contains(err.Error(), "orders") || !strings.Contains(err.Error(), "^0.5.0") {
		t.Fatalf("blocker: %v", err)
	}
	if len(f.commands) > 0 || get(t, f.root, p) != raw || get(t, f.root, "go.mod") != goMod(f.previous.version) {
		t.Fatal("blocked upgrade changed app")
	}
	put(t, f.root, "modules/sales/orders/module.json", installedManifest("orders", "^1.0.0"))
	if err := f.invoke(t, "v1.0.0", false); err != nil {
		t.Fatal(err)
	}
}
func TestDependencyFailureRollsBackAndLateFailureResumes(t *testing.T) {
	f := setup(t)
	f.fail = "go mod tidy"
	p := "core/resources/js/app.ts"
	orig := get(t, f.root, p)
	if err := f.invoke(t, "", false); err == nil {
		t.Fatal("expected tidy failure")
	}
	if get(t, f.root, p) != orig || get(t, f.root, "go.mod") != goMod(f.previous.version) {
		t.Fatal("rollback lost original inputs")
	}
	if _, err := os.Stat(filepath.Join(f.root, "go.sum")); !os.IsNotExist(err) {
		t.Fatal("restored absent sum incorrectly")
	}
	f.fail = "npm run build"
	if err := f.invoke(t, "", false); err == nil {
		t.Fatal("expected build error")
	}
	f.commands = nil
	f.fail = ""
	if err := f.invoke(t, "", false); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.commands, []string{"npm run build", "go run . artisan migrate"}) {
		t.Fatal(f.commands)
	}
}
func TestResolveConflictAcceptsAppCopy(t *testing.T) {
	f := setup(t)
	p := "core/resources/js/app.ts"
	put(t, f.root, p, "original app edits\n")
	if err := f.invoke(t, "", false); err == nil {
		t.Fatal("expected conflict")
	}
	put(t, f.root, p, "resolved edits\n")
	if err := os.Remove(filepath.Join(f.root, p+".rej")); err != nil {
		t.Fatal(err)
	}
	if err := f.invoke(t, "", false); err != nil {
		t.Fatal(err)
	}
	if get(t, f.root, p) != "resolved edits\n" || get(t, f.root, p+".orig") != "original app edits\n" {
		t.Fatal("resolution lost")
	}
}

func TestRecordedHashesWhenOldSourceCannotBeReconstructed(t *testing.T) {
	f := setup(t)
	old, err := f.previous.files("example.org/app")
	if err != nil {
		t.Fatal(err)
	}
	p := "core/resources/js/app.ts"
	base := corepublication.Record(f.previous.version, old)
	next, err := f.target.files("example.org/app")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := prepare(context.Background(), f.root, base, nil, next, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(plan.updated, p) || len(plan.conflicts) > 0 {
		t.Fatal("clean recorded bytes must update")
	}
	put(t, f.root, p, "my modified file")
	plan, err = prepare(context.Background(), f.root, base, nil, next, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(plan.conflicts, p) {
		t.Fatal("missing historical bytes overwrote local edits")
	}
}
func TestExistingConflictSidecarAndSymlinkArePreserved(t *testing.T) {
	f := setup(t)
	p := "core/resources/js/app.ts"
	put(t, f.root, p, "my edits")
	put(t, f.root, p+".orig", "previous notes")
	if err := f.invoke(t, "", false); err == nil || !strings.Contains(err.Error(), "move it aside") {
		t.Fatal(err)
	}
	if get(t, f.root, p+".orig") != "previous notes" {
		t.Fatal("replaced existing sidecar")
	}
	if err := os.Remove(filepath.Join(f.root, p)); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	put(t, outside, "external", "outside edits")
	if err := os.Symlink(filepath.Join(outside, "external"), filepath.Join(f.root, p)); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := f.invoke(t, "", false); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatal(err)
	}
	if get(t, outside, "external") != "outside edits" {
		t.Fatal("followed symlink")
	}
}
