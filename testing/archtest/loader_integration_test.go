package archtest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadAuditRejectsIllTypedCompanion(t *testing.T) {
	loaderOfflineEnvironment(t)
	dir := writeLoaderModule(t, t.TempDir(), map[string]string{
		"go.mod":      "module example.test/broken\n\ngo 1.26.11\n",
		"module.json": `{"schema":2,"key":"broken","package":"example.test/broken","version":"0.1.0","core":"^0.9.0","title":"Broken","summary":"Ill-typed source control."}`,
		"broken.go":   "package broken\nvar Value string = 42\n",
	})
	a, err := loadAudit(Options{Dir: dir, Key: "broken"}, false)
	if err == nil || a != nil {
		t.Fatalf("ill-typed module must fail loading: audit=%v err=%v", a != nil, err)
	}
	if !strings.Contains(err.Error(), "never baselined") || !strings.Contains(err.Error(), "broken.go") {
		t.Fatalf("expected a source diagnostic that cannot be baselined, got: %v", err)
	}
}

func TestLoadAuditIncludesExternalTestModuleMetadata(t *testing.T) {
	loaderOfflineEnvironment(t)
	dir, dependency := loaderTestOnlyDependency(t)
	a, err := loadAudit(Options{Dir: dir, Key: "sample"}, false)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, f := range a.files {
		if f.path != "sample_test.go" {
			continue
		}
		found = true
		if f.production || f.pkg.Name != "sample_test" || f.pkg.ForTest != "example.test/sample" {
			t.Fatalf("external test identity lost: production=%v name=%q ForTest=%q", f.production, f.pkg.Name, f.pkg.ForTest)
		}
		imported := f.pkg.Imports["example.test/foreign/usecases"]
		if imported == nil || imported.Module == nil {
			t.Fatal("external test-only dependency has no module metadata")
		}
		if imported.Module.Path != "example.test/foreign" || filepath.Clean(imported.Module.Dir) != filepath.Clean(dependency) {
			t.Fatalf("wrong dependency module: %+v", imported.Module)
		}
	}
	if !found {
		t.Fatal("loader omitted the external test file")
	}
	a.checkPackage()
	for _, finding := range a.findings {
		if finding.Rule == "P-1" && finding.Path == "sample_test.go" && strings.Contains(finding.Detail, "example.test/foreign/usecases") {
			return
		}
	}
	t.Fatalf("third-party module implementation import in external test escaped P-1: %+v", a.findings)
}

func TestPackageEntrypointAcceptsMinimalCompanion(t *testing.T) {
	loaderOfflineEnvironment(t)
	dir := writeLoaderModule(t, t.TempDir(), map[string]string{
		"go.mod":      "module example.test/sample\n\ngo 1.26.11\n",
		"module.json": `{"schema":2,"key":"sample","package":"example.test/sample","version":"0.1.0","core":"^0.9.0","title":"Sample","summary":"Minimal companion."}`,
		"sample.go":   "package sample\nfunc Value() int { return 42 }\n",
	})
	Package(t, Options{Key: "sample", Dir: dir})
}

func TestPackageEntrypointRejectsTestOnlyViolation(t *testing.T) {
	const fixtureEnvironment = "GORAZANA_ARCHTEST_LOADER_FAILURE_DIR"
	if dir := os.Getenv(fixtureEnvironment); dir != "" {
		Package(t, Options{Key: "sample", Dir: dir})
		return
	}
	loaderOfflineEnvironment(t)
	dir, _ := loaderTestOnlyDependency(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, executable, "-test.run=^TestPackageEntrypointRejectsTestOnlyViolation$", "-test.v")
	command.Env = append(os.Environ(), fixtureEnvironment+"="+dir)
	output, err := command.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("bounded entrypoint subprocess did not finish: %v\n%s", ctx.Err(), output)
	}
	if err == nil {
		t.Fatalf("Package accepted an unbaselined test-only module violation:\n%s", output)
	}
	if !strings.Contains(string(output), "P-1 sample_test.go") || !strings.Contains(string(output), "example.test/foreign/usecases") {
		t.Fatalf("entrypoint failed for a reason other than the intended P-1 violation: %v\n%s", err, output)
	}
}

func TestPackageEntrypointRejectsSchema1(t *testing.T) {
	const fixtureEnvironment = "GORAZANA_ARCHTEST_SCHEMA1_FAILURE_DIR"
	if dir := os.Getenv(fixtureEnvironment); dir != "" {
		Package(t, Options{Key: "sample", Dir: dir})
		return
	}
	loaderOfflineEnvironment(t)
	dir := writeLoaderModule(t, t.TempDir(), map[string]string{
		"go.mod":      "module example.com/sample\n\ngo 1.26.11\n",
		"module.json": strings.Replace(packageSchema2(""), `"schema":2`, `"schema":1`, 1),
		"sample.go":   "package sample\nfunc Value() int { return 42 }\n",
	})
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, executable, "-test.run=^TestPackageEntrypointRejectsSchema1$", "-test.v")
	command.Env = append(os.Environ(), fixtureEnvironment+"="+dir)
	output, err := command.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("bounded entrypoint subprocess did not finish: %v\n%s", ctx.Err(), output)
	}
	if err == nil || !strings.Contains(string(output), "P-4 module.json") || !strings.Contains(string(output), "invalid schema-2 manifest") {
		t.Fatalf("Package did not reject schema 1 through the strict parser: %v\n%s", err, output)
	}
}

func loaderOfflineEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOTOOLCHAIN", "local")
}

func loaderTestOnlyDependency(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	dependency := writeLoaderModule(t, filepath.Join(root, "foreign"), map[string]string{
		"go.mod":            "module example.test/foreign\n\ngo 1.26.11\n",
		"module.json":       `{"schema":2,"key":"foreign","package":"example.test/foreign","version":"0.1.0","core":"^0.9.0","title":"Foreign","summary":"External dependency control."}`,
		"usecases/value.go": "package usecases\nfunc Value() int { return 42 }\n",
	})
	dir := writeLoaderModule(t, filepath.Join(root, "sample"), map[string]string{
		"go.mod":      "module example.test/sample\n\ngo 1.26.11\n\nrequire example.test/foreign v0.0.0\nreplace example.test/foreign => ../foreign\n",
		"module.json": `{"schema":2,"key":"sample","package":"example.test/sample","version":"0.1.0","core":"^0.9.0","title":"Sample","summary":"External test control."}`,
		"sample.go":   "package sample\nfunc Value() int { return 42 }\n",
		"sample_test.go": `package sample_test
import (
    "testing"
    "example.test/foreign/usecases"
)
func TestValue(t *testing.T) { if usecases.Value() != 42 { t.Fatal("wrong value") } }
`,
	})
	return dir, dependency
}

func writeLoaderModule(t *testing.T, root string, files map[string]string) string {
	t.Helper()
	for name, contents := range files {
		filename := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
