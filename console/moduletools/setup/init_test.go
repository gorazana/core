package setup

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":                  "module oldco\n\ngo 1.26.1\n",
		"main.go":                 "package main\n\nimport (\n\t\"oldco/core/http\"\n\t\"oldcorp/other\"\n)\n\n// oldco is the module; oldcoish is not. Run oldco:init; oldco's history.\nfunc main() { _ = http.X; _ = other.Y }\n",
		"config/app.go":           "package config\n\nvar _ = map[string]any{\n\t\"name\": config.Env(\"APP_NAME\", \"Starter\"),\n\t\"tenant_label\": config.Env(\"APP_TENANT_LABEL\", \"Organisation\"),\n\t\"tenant_label_plural\": config.Env(\"APP_TENANT_LABEL_PLURAL\", \"Organisations\"),\n}\n",
		".env.example":            "APP_NAME=Starter\nAPP_ENV=local\n",
		"package.json":            "{\n  \"name\": \"starter\",\n  \"private\": true,\n  \"dependencies\": {\n    \"x\": {\n      \"name\": \"keep\"\n    }\n  }\n}\n",
		"package-lock.json":       "{\n  \"name\": \"starter\",\n  \"packages\": {\n    \"\": {\n      \"name\": \"starter\"\n    },\n    \"node_modules/x\": {\n      \"name\": \"keep\"\n    }\n  }\n}\n",
		"public/site.webmanifest": "{\n  \"name\": \"Starter\",\n  \"short_name\": \"Starter\"\n}\n",
		"AGENTS.md":               "The Go module is `oldco`; import oldco/core.\n",
		"docs/starter/log.md":     "History mentions oldco and Starter.\n",
		"core/console/moduletools/scaffold/x.go.tmpl": "import \"oldco/core/module\"\n",
		"catalogue/go.mod":                            "module oldco/catalogue\n\ngo 1.26.1\n\nrequire oldco v0.0.0\n\nrequire (\n\toldcorp/other v1.0.0\n)\n\nreplace oldco => ../\n",
	}
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, root, "init", "-q")
	git(t, root, "config", "core.autocrlf", "false")
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=fixture@example.test", "-c", "user.name=Fixture", "commit", "-qm", "fixture")
	return root
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func read(t *testing.T, root, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var hotel = Options{Name: "Hotel Hub", Module: "github.com/acme/hotelhub", Slug: "hotelhub", TenantLabel: "Hotel", TenantLabelPlural: "Hotels"}

func TestInitRenamesTheProduct(t *testing.T) {
	root := fixture(t)
	report, err := Init(root, hotel)
	if err != nil {
		t.Fatal(err)
	}
	if report.OldModule != "oldco" {
		t.Fatalf("old module = %q", report.OldModule)
	}
	checks := map[string][]string{
		"go.mod":                  {"module github.com/acme/hotelhub\n"},
		"main.go":                 {`"github.com/acme/hotelhub/core/http"`, `"oldcorp/other"`, "// oldco is the module; oldcoish is not. Run oldco:init; oldco's history."},
		"config/app.go":           {`config.Env("APP_NAME", "Hotel Hub")`, `config.Env("APP_TENANT_LABEL", "Hotel")`, `config.Env("APP_TENANT_LABEL_PLURAL", "Hotels")`},
		".env.example":            {"APP_NAME=\"Hotel Hub\"\n", "APP_ENV=local\n", "APP_TENANT_LABEL=Hotel\n", "APP_TENANT_LABEL_PLURAL=Hotels\n"},
		"package.json":            {`  "name": "hotelhub"`, `"name": "keep"`},
		"package-lock.json":       {`  "name": "hotelhub"`, "\"\": {\n      \"name\": \"hotelhub\"", `"name": "keep"`},
		"public/site.webmanifest": {`"name": "Hotel Hub"`, `"short_name": "Hotel Hub"`},
		"AGENTS.md":               {"`github.com/acme/hotelhub`", "import github.com/acme/hotelhub/core."},
		"core/console/moduletools/scaffold/x.go.tmpl": {`"github.com/acme/hotelhub/core/module"`},
		"catalogue/go.mod":                            {"module github.com/acme/hotelhub/catalogue\n", "require github.com/acme/hotelhub v0.0.0\n", "\toldcorp/other v1.0.0\n", "replace github.com/acme/hotelhub => ../\n"},
		"docs/starter/log.md":                         {"History mentions oldco and Starter."},
	}
	for file, wants := range checks {
		got := read(t, root, file)
		for _, want := range wants {
			if !strings.Contains(got, want) {
				t.Errorf("%s missing %q:\n%s", file, want, got)
			}
		}
	}
	// Idempotent: a second run on the committed result changes nothing.
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=fixture@example.test", "-c", "user.name=Fixture", "commit", "-qm", "renamed")
	again, err := Init(root, hotel)
	if err != nil || len(again.Changed) != 0 || again.OldModule != hotel.Module {
		t.Fatalf("second run changed %v (old %q): %v", again.Changed, again.OldModule, err)
	}
}

func TestInitRefusesADirtyTree(t *testing.T) {
	root := fixture(t)
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Init(root, hotel); !errors.Is(err, ErrDirtyTree) {
		t.Fatalf("dirty tree: %v", err)
	}
	if got := read(t, root, "go.mod"); !strings.Contains(got, "module oldco") {
		t.Fatal("a refused run wrote files")
	}
}

func TestOptionsAreValidated(t *testing.T) {
	for name, change := range map[string]func(*Options){
		"empty name":     func(o *Options) { o.Name = " " },
		"quoted name":    func(o *Options) { o.Name = `Bad"Name` },
		"module spaces":  func(o *Options) { o.Module = "github.com/acme/hotel hub" },
		"module upper":   func(o *Options) { o.Module = "Github.com/Acme" },
		"slug upper":     func(o *Options) { o.Slug = "HotelHub" },
		"label digits":   func(o *Options) { o.TenantLabel = "Hotel1" },
		"plural missing": func(o *Options) { o.TenantLabelPlural = "" },
	} {
		o := hotel
		change(&o)
		if err := o.Validate(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if err := hotel.Validate(); err != nil {
		t.Fatal(err)
	}
}

// TestReplaceModuleLeavesProse: only import paths and the code span naming
// the module change; "the starter", commit subjects, command categories and
// other words spelled like the module stay (LOAD-REVIEW).
func TestReplaceModuleLeavesProse(t *testing.T) {
	// Built from OriginalModule so the product rename leaves the test as is.
	m := OriginalModule
	in := "The Go module is `" + m + "`; import \"" + m + "/core/http\".\n" +
		"Accepted when the starter was released. A product built from the starter inherits them.\n" +
		"Fixed in starter(SEC-019); see docs/starter/ and run starter:init; the starter's log.\n" +
		"command.Extend{Category: \"starter\"} and the \"starter\" pack; `starter` binary.\n"
	want := "The Go module is `github.com/acme/hotelhub`; import \"github.com/acme/hotelhub/core/http\".\n" +
		"Accepted when the starter was released. A product built from the starter inherits them.\n" +
		"Fixed in starter(SEC-019); see docs/starter/ and run starter:init; the starter's log.\n" +
		"command.Extend{Category: \"starter\"} and the \"starter\" pack; `starter` binary.\n"
	if got := replaceModule(in, m, "github.com/acme/hotelhub"); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
