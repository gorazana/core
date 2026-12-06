package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/upgradepkg"
)

func packageReleaseRules() []upgradepkg.RuleSet {
	return []upgradepkg.RuleSet{
		{Release: "v0.7.0", Rules: []upgradepkg.Rule{{ID: "correlation", Kind: "call-rewrite", Package: "github.com/gorazana/core/http", Symbol: "CorrelationID", Change: "./http.CorrelationID: removed", Replacement: "scope.From(ctx).Correlation", Guide: "docs/guide/upgrade-v0.7.0.md#correlation", Step: 4}}},
		{Release: "v0.8.0", Rules: []upgradepkg.Rule{{ID: "locale", Kind: "remove", Package: "github.com/gorazana/core/contracts", Symbol: "WithLocale", Change: "./contracts.WithLocale: removed", Replacement: "preserve the other scope fields", Guide: "docs/guide/upgrade-v0.8.0.md#locale", Step: 5}}},
	}
}

func TestUpgradePackageRequiresExplicitTarget(t *testing.T) {
	if err := upgradePackage(nil); err == nil || !strings.Contains(err.Error(), "--to") || !strings.Contains(err.Error(), "required") {
		t.Fatalf("missing target did not explain the required choice: %v", err)
	}
}

func TestUpgradePackageReleaseStopsBeforeLaterRulesAndCanRetry(t *testing.T) {
	packageReleaseTool(t)
	t.Setenv("GORAZANA_UPGRADE_TOOL_MODE", "fail")
	dir := upgradePackageVerificationFixture(t)
	file := filepath.Join(dir, "migration.go")
	writeReleaseTestFile(t, file, "package inventory\nimport (h \"github.com/gorazana/core/http\"; \"github.com/gorazana/core/contracts\")\nfunc id(ctx any) string { return h.CorrelationID(ctx) }\nvar _ = contracts.WithLocale\n")
	err := migratePackageRelease(dir, "v0.8.0", "", packageReleaseRules())
	if err == nil || !strings.Contains(err.Error(), "v0.7.0") || !strings.Contains(err.Error(), "undefined: BrokenAPI") {
		t.Fatalf("first failure: %v", err)
	}
	if strings.Contains(err.Error(), "upgrade-v0.8.0") {
		t.Fatalf("later rules ran after a build failure: %v", err)
	}
	if got := readReleaseTestFile(t, dir, "stages.log"); got != "v0.7.0 build\n" {
		t.Fatalf("verification did not stop: %q", got)
	}
	if got := readReleaseTestFile(t, dir, "go.mod"); !strings.Contains(got, "github.com/gorazana/core v0.7.0") {
		t.Fatalf("failed stage pin lost:\n%s", got)
	}
	if got := readReleaseTestFile(t, dir, "migration.go"); !strings.Contains(got, "scope.From(ctx).Correlation") {
		t.Fatalf("safe edits not retained:\n%s", got)
	}
	t.Setenv("GORAZANA_UPGRADE_TOOL_MODE", "success")
	err = migratePackageRelease(dir, "v0.8.0", "", packageReleaseRules())
	if err == nil || !strings.Contains(err.Error(), "migration.go:") || !strings.Contains(err.Error(), "upgrade-v0.8.0.md#locale") {
		t.Fatalf("retry missed manual diagnostic: %v", err)
	}
	want := "v0.7.0 build\nv0.7.0 build\nv0.7.0 vet\nv0.7.0 test\nv0.8.0 build\n"
	if got := readReleaseTestFile(t, dir, "stages.log"); got != want {
		t.Fatalf("retry stages = %q; want %q", got, want)
	}
}

func TestUpgradePackageCurrentTargetRetriesRewriteAndVerification(t *testing.T) {
	packageReleaseTool(t)
	dir := upgradePackageVerificationFixture(t)
	mod := strings.ReplaceAll(readReleaseTestFile(t, dir, "go.mod"), "v0.6.0", "v0.7.0")
	writeReleaseTestFile(t, filepath.Join(dir, "go.mod"), mod)
	writeReleaseTestFile(t, filepath.Join(dir, "migration.go"), "package inventory\nimport \"github.com/gorazana/core/http\"\nfunc id(ctx any) string { return http.CorrelationID(ctx) }\n")
	if err := migratePackageRelease(dir, "v0.7.0", "", packageReleaseRules()); err != nil {
		t.Fatal(err)
	}
	if got := readReleaseTestFile(t, dir, "migration.go"); !strings.Contains(got, "scope.From(ctx).Correlation") {
		t.Fatalf("retry skipped source migration:\n%s", got)
	}
	if got := readReleaseTestFile(t, dir, "stages.log"); got != "v0.7.0 build\nv0.7.0 vet\nv0.7.0 test\n" {
		t.Fatalf("retry skipped verification: %q", got)
	}
	if got := readReleaseTestFile(t, dir, "module.json"); !strings.Contains(got, `"core": "^0.7.0"`) {
		t.Fatalf("retry did not align manifest:\n%s", got)
	}
}

func TestUpgradePackageReleaseStagesReachExactPatchAndDisableWorkspace(t *testing.T) {
	packageReleaseTool(t)
	t.Setenv("GOWORK", filepath.Join(t.TempDir(), "unexpected.work"))
	dir := upgradePackageVerificationFixture(t)
	writeReleaseTestFile(t, filepath.Join(dir, "go.mod"), readReleaseTestFile(t, dir, "go.mod")+"\nreplace example.org/unrelated => ../unrelated\n")
	if err := migratePackageRelease(dir, "v0.8.2", "", packageReleaseRules()); err != nil {
		t.Fatal(err)
	}
	want := "v0.7.0 build\nv0.7.0 vet\nv0.7.0 test\nv0.8.0 build\nv0.8.0 vet\nv0.8.0 test\nv0.8.2 build\nv0.8.2 vet\nv0.8.2 test\n"
	if got := readReleaseTestFile(t, dir, "stages.log"); got != want {
		t.Fatalf("ordered stages = %q", got)
	}
	if got := readReleaseTestFile(t, dir, "go.mod"); !strings.Contains(got, "github.com/gorazana/core v0.8.2") || !strings.Contains(got, "replace example.org/unrelated => ../unrelated") {
		t.Fatalf("incorrect module update:\n%s", got)
	}
}

func TestUpgradePackageReleaseRejectsCoreOverridesBeforeWriting(t *testing.T) {
	for _, replacement := range []string{"replace github.com/gorazana/core => ../core", "replace github.com/gorazana/core v0.7.0 => example.org/fork v0.7.0"} {
		t.Run(replacement, func(t *testing.T) {
			dir := upgradePackageVerificationFixture(t)
			before := readReleaseTestFile(t, dir, "go.mod") + "\n" + replacement + "\n"
			writeReleaseTestFile(t, filepath.Join(dir, "go.mod"), before)
			err := migratePackageRelease(dir, "v0.7.0", "", packageReleaseRules())
			if err == nil || !strings.Contains(err.Error(), "replace") {
				t.Fatalf("override accepted: %v", err)
			}
			if got := readReleaseTestFile(t, dir, "go.mod"); got != before {
				t.Fatal("override error changed go.mod")
			}
		})
	}
}

func TestUpgradePackageReleaseRetainsRetryPinWhenGoSelectsNewerCore(t *testing.T) {
	packageReleaseTool(t)
	t.Setenv("GORAZANA_UPGRADE_TOOL_MODE", "advance")
	dir := upgradePackageVerificationFixture(t)
	err := migratePackageRelease(dir, "v0.8.0", "", packageReleaseRules())
	if err == nil || !strings.Contains(err.Error(), "selected core v0.8.0 instead of v0.7.0") {
		t.Fatalf("wrong release accepted: %v", err)
	}
	if got := readReleaseTestFile(t, dir, "stages.log"); got != "v0.7.0 build\n" {
		t.Fatalf("verification continued at the wrong release: %q", got)
	}
	if got := readReleaseTestFile(t, dir, "go.mod"); !strings.Contains(got, "github.com/gorazana/core v0.7.0") {
		t.Fatalf("retry would skip unfinished v0.7.0 rules:\n%s", got)
	}
	if got := readReleaseTestFile(t, dir, "go.mod"); !strings.Contains(got, "require example.org/updated v1.2.3") {
		t.Fatalf("retry pin reset lost unrelated dependency edits:\n%s", got)
	}
}

func TestUpgradePackageReleaseRefusesAlternateModuleFromEffectiveGoFlags(t *testing.T) {
	for _, source := range []string{"environment", "saved preference"} {
		t.Run(source, func(t *testing.T) {
			generated := upgradePackageVerificationFixture(t)
			dir := t.TempDir()
			before := "module github.com/gorazana/inventory\ngo 1.26.11\nrequire github.com/gorazana/core v0.6.0\n"
			writeReleaseTestFile(t, filepath.Join(dir, "go.mod"), before)
			writeReleaseTestFile(t, filepath.Join(dir, "module.json"), readReleaseTestFile(t, generated, "module.json"))
			writeReleaseTestFile(t, filepath.Join(dir, "p.go"), "package inventory\n")
			// This alternate module can pass real build/vet/test while never
			// resolving the requested core release from the managed go.mod.
			writeReleaseTestFile(t, filepath.Join(dir, "alternate.mod"), "module github.com/gorazana/inventory\ngo 1.26.11\n")
			preference := filepath.Join(t.TempDir(), "goenv")
			t.Setenv("GOENV", preference)
			t.Setenv("GOFLAGS", "")
			if source == "environment" {
				t.Setenv("GOFLAGS", "-modfile=alternate.mod")
			} else {
				writeReleaseTestFile(t, preference, "GOFLAGS=-modfile=alternate.mod\n")
			}
			err := migratePackageRelease(dir, "v0.7.0", "", packageReleaseRules())
			if err == nil || !strings.Contains(err.Error(), "-modfile") || !strings.Contains(err.Error(), "remove") {
				t.Fatalf("alternate module was not refused: %v", err)
			}
			if got := readReleaseTestFile(t, dir, "go.mod"); got != before {
				t.Fatal("changed package before detecting alternate module")
			}
		})
	}
}

func TestUpgradePackageReleasePinsSafeEffectiveFlags(t *testing.T) {
	packageReleaseTool(t)
	for _, flags := range []string{"-tags=custom -trimpath", ""} {
		t.Run(flags, func(t *testing.T) {
			preference := filepath.Join(t.TempDir(), "goenv")
			writeReleaseTestFile(t, preference, "GOFLAGS="+flags+"\n")
			t.Setenv("GOENV", preference)
			t.Setenv("GOFLAGS", "")
			t.Setenv("GORAZANA_UPGRADE_TOOL_MODE", "changeflags")
			want := flags
			if want == "" {
				want = " "
			}
			t.Setenv("GORAZANA_UPGRADE_EXPECT_GOFLAGS", want)
			dir := upgradePackageVerificationFixture(t)
			if err := migratePackageRelease(dir, "v0.7.0", "", packageReleaseRules()); err != nil {
				t.Fatalf("safe flags were lost or reloaded after checking: %v", err)
			}
			if os.Getenv("GOFLAGS") != "" {
				t.Fatal("upgrade mutated the parent process environment")
			}
		})
	}
}

func TestUpgradePackageReleaseCancellationBeforeWrites(t *testing.T) {
	dir := upgradePackageVerificationFixture(t)
	before := readReleaseTestFile(t, dir, "go.mod")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	clioutput.Configure(&clioutput.Settings{Context: ctx})
	defer clioutput.Configure(nil)
	err := migratePackageRelease(dir, "v0.7.0", "", packageReleaseRules())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
	if got := readReleaseTestFile(t, dir, "go.mod"); got != before {
		t.Fatal("cancelled upgrade modified go.mod")
	}
}

func TestUpgradePackageReleaseVerificationOutput(t *testing.T) {
	packageReleaseTool(t)
	for _, verbosity := range []int{0, 1} {
		t.Run(string(rune('0'+verbosity)), func(t *testing.T) {
			t.Setenv("GORAZANA_UPGRADE_TOOL_MODE", "fail")
			dir := upgradePackageVerificationFixture(t)
			var out, diagnostic bytes.Buffer
			clioutput.Configure(&clioutput.Settings{Out: &out, Err: &diagnostic, NoColor: true, Verbosity: verbosity})
			defer clioutput.Configure(nil)
			err := migratePackageRelease(dir, "v0.7.0", "", packageReleaseRules())
			if err == nil || !strings.Contains(err.Error()+diagnostic.String(), "undefined: BrokenAPI") {
				t.Fatalf("compiler detail lost: %v %s", err, &diagnostic)
			}
			if verbosity == 0 && strings.Contains(out.String()+diagnostic.String(), "stdout") {
				t.Fatal("normal child output leaked")
			}
			if verbosity == 1 && (!strings.Contains(out.String(), "build stdout") || !strings.Contains(diagnostic.String(), "build stderr")) {
				t.Fatal("verbose child streams lost")
			}
			if strings.ContainsAny(err.Error()+out.String()+diagnostic.String(), "\x1b\x07") {
				t.Fatal("terminal controls leaked")
			}
		})
	}
}

func writeReleaseTestFile(t *testing.T, file, contents string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}

func readReleaseTestFile(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func packageReleaseTool(t *testing.T) {
	t.Helper()
	t.Setenv("GORAZANA_UPGRADE_CORE_SOURCE", upgradeCoreAuthorityFixture(t))
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GORAZANA_UPGRADE_REAL_GO", realGo)
	dir := t.TempDir()
	source := `package main
	import ("encoding/json"; "fmt"; "os"; "os/exec"; "path/filepath"; "strings")
func main() {
 if len(os.Args) == 3 && os.Args[1] == "env" && os.Args[2] == "GOFLAGS" {
  out, err := exec.Command(os.Getenv("GORAZANA_UPGRADE_REAL_GO"), "env", "GOFLAGS").Output(); if err != nil { panic(err) }
  if os.Getenv("GORAZANA_UPGRADE_TOOL_MODE") == "changeflags" { if err := os.WriteFile(os.Getenv("GOENV"), []byte("GOFLAGS=-modfile=changed.mod\n"), 0600); err != nil { panic(err) } }
  fmt.Print(string(out)); return
 }
 if len(os.Args) >= 4 && os.Args[1] == "mod" && os.Args[2] == "download" {
  if os.Getenv("GOWORK") != "off" || os.Getenv("GOTOOLCHAIN") != "local" { os.Exit(2) }
  spec := os.Args[len(os.Args)-1]; name, version, ok := strings.Cut(spec, "@"); if !ok { os.Exit(2) }
  managed := ""; for _, arg := range os.Args { if strings.HasPrefix(arg, "-modfile=") { managed = strings.TrimPrefix(arg, "-modfile=") } }
  if managed == "" { fmt.Fprintln(os.Stderr, "authority resolution must isolate module writes"); os.Exit(2) }
  if err := os.WriteFile(strings.TrimSuffix(managed, ".mod")+".sum", []byte("resolution changed only the temporary sum\n"), 0600); err != nil { panic(err) }
  json.NewEncoder(os.Stdout).Encode(map[string]string{"Path":name,"Version":version,"Dir":os.Getenv("GORAZANA_UPGRADE_CORE_SOURCE")}); return
 }
 if len(os.Args) >= 3 && os.Args[1] == "list" && os.Args[2] == "-m" {
  if os.Getenv("GOWORK") != "off" || os.Getenv("GOTOOLCHAIN") != "local" { os.Exit(2) }
  managed := false; for _, arg := range os.Args { if strings.HasPrefix(arg, "-modfile=") { managed = true } }; if !managed { os.Exit(2) }
  root, _ := os.Getwd(); json.NewEncoder(os.Stdout).Encode(map[string]any{"Path":"github.com/gorazana/inventory","Main":true,"Dir":root})
  if file := os.Getenv("GORAZANA_UPGRADE_PROVIDER_LIST"); file != "" { raw, err := os.ReadFile(file); if err != nil { panic(err) }; fmt.Print(string(raw)) }; return
 }
 if len(os.Args) != 4 || os.Args[2] != "-mod=mod" || os.Args[3] != "./..." || os.Getenv("GOWORK") != "off" { fmt.Fprintln(os.Stderr, "unexpected command/environment"); os.Exit(2) }
 if want := os.Getenv("GORAZANA_UPGRADE_EXPECT_GOFLAGS"); want != "" && os.Getenv("GOFLAGS") != want { fmt.Fprintln(os.Stderr, "checked GOFLAGS were not preserved"); os.Exit(2) }
 stage := os.Args[1]
 if stage != "build" && stage != "vet" && stage != "test" { os.Exit(2) }
 mod, err := os.ReadFile("go.mod"); if err != nil { panic(err) }
 version := ""
 for _, line := range strings.Split(string(mod), "\n") { fields := strings.Fields(line); for i, value := range fields { if value == "github.com/gorazana/core" && i+1 < len(fields) { version = fields[i+1] } } }
 log, err := os.OpenFile("stages.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600); if err != nil { panic(err) }; fmt.Fprintln(log, version, stage); log.Close()
 var metadata struct{ Schema int; Core string }; raw, err := os.ReadFile(filepath.Join(".", "module.json")); if err != nil { panic(err) }; if err = json.Unmarshal(raw, &metadata); err != nil { panic(err) }
 schemaLog, err := os.OpenFile("manifest-stages.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600); if err != nil { panic(err) }; fmt.Fprintln(schemaLog, version, stage, metadata.Schema, metadata.Core); schemaLog.Close()
 fmt.Printf("\x1b[36m%s stdout\x1b[0m\n", stage); fmt.Fprintf(os.Stderr, "\x1b[31m%s stderr\x1b[0m\n", stage)
 if os.Getenv("GORAZANA_UPGRADE_TOOL_MODE") == "fail" { fmt.Fprintln(os.Stderr, "migration.go:3: undefined: BrokenAPI"); os.Exit(2) }
 if os.Getenv("GORAZANA_UPGRADE_TOOL_MODE") == "advance" { if err := os.WriteFile("go.mod", []byte(strings.ReplaceAll(string(mod), "v0.7.0", "v0.8.0")+"\nrequire example.org/updated v1.2.3\n"), 0600); err != nil { panic(err) } }
}
`
	file := filepath.Join(dir, "main.go")
	writeReleaseTestFile(t, file, source)
	cmd := exec.Command("go", "build", "-o", filepath.Join(dir, executableName("go")), file)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOTOOLCHAIN=local")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile release verifier: %v\n%s", err, output)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
