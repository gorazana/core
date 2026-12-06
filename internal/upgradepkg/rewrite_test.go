package upgradepkg

import (
	"bytes"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestCorrelationRewriteCompilesAndEvaluatesContextOnce(t *testing.T) {
	source := []byte(`package p
import ("context"; h "github.com/gorazana/core/http")
var calls int
func next() context.Context { calls++; return context.WithValue(context.Background(), "correlation", "request-42") }
func id() string { return h.CorrelationID(next()) }
`)
	edits, reports, err := Plan([]Source{{File: "p.go", Data: source}}, RuleSet{Release: "v0.7.0", Rules: []Rule{correlationRule()}})
	if err != nil || len(edits) != 1 || len(reports) != 0 {
		t.Fatalf("plan: %#v %#v %v", edits, reports, err)
	}
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":                "module github.com/gorazana/core\ngo 1.26.11\n",
		"p.go":                  string(edits[0].After),
		"kernel/scope/scope.go": "package scope\nimport \"context\"\ntype Scope struct { Correlation string }\nfunc From(ctx context.Context) Scope { return Scope{Correlation: ctx.Value(\"correlation\").(string)} }\n",
		"p_test.go":             "package p\nimport \"testing\"\nfunc TestID(t *testing.T) { if got := id(); got != \"request-42\" || calls != 1 { t.Fatalf(\"correlation=%q calls=%d\", got, calls) } }\n",
	}
	for name, contents := range files {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "test", "-count=1", "./...")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOTOOLCHAIN=local")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("rewritten source does not compile/run: %v\n%s", err, out)
	}
}

func TestCorrelationRewriteAvoidsNamesInOtherPackageFiles(t *testing.T) {
	sources := []Source{
		{File: "p.go", Data: []byte("package p\nimport h \"github.com/gorazana/core/http\"\nfunc f(ctx any) string { return h.CorrelationID(ctx) }\n")},
		{File: "names.go", Data: []byte("package p\nvar scope = 1\nvar scope2 = 2\n")},
	}
	edits, reports, err := Plan(sources, RuleSet{Release: "v0.7.0", Rules: []Rule{correlationRule()}})
	if err != nil || len(edits) != 1 || len(reports) != 0 || !strings.Contains(string(edits[0].After), `scope3 "github.com/gorazana/core/kernel/scope"`) {
		t.Fatalf("package-level name collision: %#v %#v %v", edits, reports, err)
	}
}

func TestCorrelationRewriteUsesImportBindingAndPreservesArgument(t *testing.T) {
	raw := []byte(`package p
import h "github.com/gorazana/core/http"
// h.CorrelationID is mentioned only in this comment.
const example = "h.CorrelationID(ctx)"
var scope = 1
func f() string { return h.CorrelationID(/* once */ next()) }
func shadow(h interface{ CorrelationID(any) string }) string { return h.CorrelationID(nil) }
`)
	edits, diagnostics, err := Plan([]Source{{File: "pkg.go", Data: raw}}, RuleSet{Release: "v0.7.0", Rules: []Rule{correlationRule()}})
	if err != nil || len(diagnostics) != 0 || len(edits) != 1 {
		t.Fatalf("plan = %#v, %#v, %v", edits, diagnostics, err)
	}
	got := string(edits[0].After)
	for _, want := range []string{`scope2 "github.com/gorazana/core/kernel/scope"`, `scope2.From(`, `/* once */ next()).Correlation`, `return h.CorrelationID(nil)`, `"h.CorrelationID(ctx)"`, `// h.CorrelationID is mentioned only in this comment.`} {
		if !strings.Contains(got, want) {
			t.Fatalf("rewritten source lacks %q:\n%s", want, got)
		}
	}
	if strings.Count(got, "next()") != 1 || strings.Contains(got, `"github.com/gorazana/core/http"`) {
		t.Fatalf("argument duplicated or unused old import retained:\n%s", got)
	}
	again, reports, err := Plan([]Source{{File: "pkg.go", Data: edits[0].After}}, RuleSet{Release: "v0.7.0", Rules: []Rule{correlationRule()}})
	if err != nil || len(again) != 0 || len(reports) != 0 {
		t.Fatalf("rewrite is not idempotent: %#v %#v %v", again, reports, err)
	}
}

func TestCorrelationRewriteKeepsOtherImportUsesAndReportsFunctionValues(t *testing.T) {
	raw := []byte("package p\nimport (h \"github.com/gorazana/core/http\"; s \"github.com/gorazana/core/kernel/scope\")\nvar value = h.CorrelationID\nfunc f(ctx any) string { _ = s.From(ctx); return h.CorrelationID(ctx) }\n")
	edits, reports, err := Plan([]Source{{File: "pkg.go", Data: raw}}, RuleSet{Release: "v0.7.0", Rules: []Rule{correlationRule()}})
	if err != nil || len(edits) != 1 || len(reports) != 1 {
		t.Fatalf("plan = %#v, %#v, %v", edits, reports, err)
	}
	got := string(edits[0].After)
	if !strings.Contains(got, "s.From(ctx).Correlation") || !strings.Contains(got, "h.CorrelationID") || !strings.Contains(got, `"github.com/gorazana/core/http"`) {
		t.Fatalf("incorrect imports/rewrite:\n%s", got)
	}
	lines := strings.Split(got, "\n")
	if reports[0].File != "pkg.go" || reports[0].Line < 1 || reports[0].Line > len(lines) || !strings.Contains(lines[reports[0].Line-1], "var value = h.CorrelationID") || reports[0].Guide != "docs/guide/upgrade-v0.7.0.md#correlation" {
		t.Fatalf("manual reference lacks location/guide: %#v", reports)
	}
}

func TestCorrelationDiscardedCallsAreManual(t *testing.T) {
	for _, statement := range []string{"http.CorrelationID(ctx)", "(http.CorrelationID(ctx))", "((http.CorrelationID(ctx)))", "go http.CorrelationID(ctx)", "defer http.CorrelationID(ctx)"} {
		t.Run(statement, func(t *testing.T) {
			raw := []byte("package p\nimport \"github.com/gorazana/core/http\"\nfunc f(ctx any) { " + statement + " }\n")
			edits, reports, err := Plan([]Source{{File: "p.go", Data: raw}}, RuleSet{Release: "v0.7.0", Rules: []Rule{correlationRule()}})
			if err != nil || len(edits) != 0 || len(reports) != 1 || reports[0].Line != 3 {
				t.Fatalf("discarded call was not reported safely: %#v %#v %v", edits, reports, err)
			}
		})
	}
}

func TestCorrelationRewriteRemovesOnlyTheUnusedImportAlias(t *testing.T) {
	raw := []byte("package p\nimport (first \"github.com/gorazana/core/http\"; second \"github.com/gorazana/core/http\")\nvar _ = second.IsOpenAPIArtifact\nfunc f(ctx any) string { return first.CorrelationID(ctx) }\n")
	edits, reports, err := Plan([]Source{{File: "p.go", Data: raw}}, RuleSet{Release: "v0.7.0", Rules: []Rule{correlationRule()}})
	if err != nil || len(edits) != 1 || len(reports) != 0 {
		t.Fatalf("alias plan: %#v %#v %v", edits, reports, err)
	}
	got := string(edits[0].After)
	if strings.Contains(got, `first "github.com/gorazana/core/http"`) || !strings.Contains(got, `second "github.com/gorazana/core/http"`) || !strings.Contains(got, "second.IsOpenAPIArtifact") {
		t.Fatalf("import cleanup did not distinguish package bindings:\n%s", got)
	}
}

func TestShadowedExistingScopeImportRequiresManualUpdate(t *testing.T) {
	raw := []byte("package p\nimport (h \"github.com/gorazana/core/http\"; \"github.com/gorazana/core/kernel/scope\")\nvar _ = scope.From\nfunc f(scope any, ctx any) string { return h.CorrelationID(ctx) }\n")
	edits, reports, err := Plan([]Source{{File: "pkg.go", Data: raw}}, RuleSet{Release: "v0.7.0", Rules: []Rule{correlationRule()}})
	if err != nil || len(edits) != 0 || len(reports) != 1 || reports[0].Line != 4 {
		t.Fatalf("shadowed import: %#v %#v %v", edits, reports, err)
	}
}

func TestManualRulesReportEveryReferenceWithoutChangingSource(t *testing.T) {
	for _, spec := range []struct {
		pkg     string
		symbols []string
	}{
		{"contracts", []string{"ErrUnavailable", "LocaleFrom", "TenantScope", "TenantScopeFrom", "WithLocale", "WithTenantScope"}},
		{"http", []string{"LogCorrelation", "LogField", "LogTenant"}},
		{"uihttp", []string{"ErrBadRequest", "ErrForbidden", "ErrUnavailable"}},
	} {
		for _, symbol := range spec.symbols {
			t.Run(spec.pkg+"/"+symbol, func(t *testing.T) {
				rule := Rule{ID: "manual", Kind: "remove", Package: "github.com/gorazana/core/" + spec.pkg, Symbol: symbol, Change: "./" + spec.pkg + "." + symbol + ": removed", Replacement: "choose the new owner and preserve behavior", Guide: "docs/guide/upgrade-v0.7.0.md#manual", Step: 4}
				raw := []byte("package p\nimport old \"" + rule.Package + "\"\nvar _ = old." + symbol + "\n")
				edits, reports, err := Plan([]Source{{File: "p.go", Data: raw}}, RuleSet{Release: "v0.7.0", Rules: []Rule{rule}})
				if err != nil || len(edits) != 0 || len(reports) != 1 {
					t.Fatalf("manual plan: %#v %#v %v", edits, reports, err)
				}
				if reports[0].Line != 3 || reports[0].File != "p.go" || reports[0].Guide != rule.Guide || reports[0].RuleID != "manual" {
					t.Fatalf("incomplete diagnostic: %#v", reports[0])
				}
				if !bytes.Equal(raw, []byte("package p\nimport old \""+rule.Package+"\"\nvar _ = old."+symbol+"\n")) {
					t.Fatal("input mutated")
				}
			})
		}
	}
}

func TestDotImportedRemovedNameIsReportedAtItsUse(t *testing.T) {
	raw := []byte("package p\nimport . \"github.com/gorazana/core/http\"\nvar value = CorrelationID\n")
	edits, reports, err := Plan([]Source{{File: "p.go", Data: raw}}, RuleSet{Release: "v0.7.0", Rules: []Rule{correlationRule()}})
	if err != nil || len(edits) != 0 || len(reports) != 1 || reports[0].Line != 3 {
		t.Fatalf("dot-import plan: %#v %#v %v", edits, reports, err)
	}
}

func packageRemovalRule() Rule {
	const pkg = "github.com/gorazana/core/retired"
	return Rule{ID: "remove-retired", Kind: "remove", Package: pkg, Symbol: "*", Change: "package " + pkg + ": removed", Replacement: "Review registration and migrate to the new owner.", Guide: "docs/guide/upgrade.md#retired", Step: 5}
}

func TestPackageRemovalReportsExactImportPaths(t *testing.T) {
	rule := packageRemovalRule()
	set := RuleSet{Release: "v0.8.0", Rules: []Rule{rule}}
	for _, alias := range []string{"", "_ ", ". ", "named "} {
		t.Run("alias_"+alias, func(t *testing.T) {
			line := "import " + alias + strconv.Quote(rule.Package)
			input := "package p\n" + line + "\nimport _ \"" + rule.Package + "/child\"\nimport _ \"" + rule.Package + "extra\"\nconst sample = " + strconv.Quote(rule.Package) + "\n"
			sources := []Source{{"z.go", []byte(input)}, {"a.go", []byte(input)}}
			edits, reports, err := Plan(sources, set)
			if err != nil || len(edits) != 0 || len(reports) != 2 {
				t.Fatalf("plan: edits=%v reports=%v err=%v", edits, reports, err)
			}
			for i, wantFile := range []string{"a.go", "z.go"} {
				got := reports[i]
				if got.File != wantFile || got.Line != 2 || got.Column != strings.Index(line, "\"")+1 || got.Release != set.Release || got.RuleID != rule.ID || got.Guide != rule.Guide || !strings.Contains(got.Message, rule.Package) {
					t.Fatalf("unexpected import diagnostic: %+v", got)
				}
			}
		})
	}
}

func TestPackageRemovalPositionAfterCorrelationRewrite(t *testing.T) {
	rule := packageRemovalRule()
	raw := "package p\nimport (h \"github.com/gorazana/core/http\"; _ \"" + rule.Package + "\")\nfunc id(ctx any) string { return h.CorrelationID(ctx) }\n"
	edits, reports, err := Plan([]Source{{"p.go", []byte(raw)}}, RuleSet{Release: "v0.8.0", Rules: []Rule{correlationRule(), rule}})
	if err != nil || len(edits) != 1 || len(reports) != 1 {
		t.Fatalf("plan: edits=%v reports=%v err=%v", edits, reports, err)
	}
	after := string(edits[0].After)
	if !strings.Contains(after, "scope.From(ctx).Correlation") || !strings.Contains(after, "_ "+strconv.Quote(rule.Package)) {
		t.Fatal(after)
	}
	lines := strings.Split(after, "\n")
	got := reports[0]
	if got.Line < 1 || got.Line > len(lines) || strings.Index(lines[got.Line-1], strconv.Quote(rule.Package))+1 != got.Column {
		t.Fatalf("stale location %+v:\n%s", got, after)
	}
}

func TestPackageRemovalHasNoSyntheticWildcardBinding(t *testing.T) {
	rule := packageRemovalRule()
	importer := bindingImporter{rules: []Rule{rule}, packages: map[string]*types.Package{}}
	pkg, err := importer.Import(rule.Package)
	if err != nil || pkg.Scope().Lookup("*") != nil {
		t.Fatalf("unexpected bindings %v: %v", pkg.Scope(), err)
	}
}

func TestPackageRemovalPreservesImportAlsoUsedByRewrite(t *testing.T) {
	rule := packageRemovalRule()
	rule.Package = correlationRule().Package
	rule.Change = "package " + rule.Package + ": removed"
	src := []byte("package p\nimport h \"github.com/gorazana/core/http\"\nfunc f(ctx any) string { return h.CorrelationID(ctx) }\n")
	edits, reports, err := Plan([]Source{{"p.go", src}}, RuleSet{Release: "v0.8.0", Rules: []Rule{correlationRule(), rule}})
	if err != nil || len(edits) != 1 || len(reports) != 1 || !strings.Contains(string(edits[0].After), "h "+strconv.Quote(rule.Package)) || !strings.Contains(string(edits[0].After), "scope.From(ctx).Correlation") {
		t.Fatalf("package import must remain for manual review: edits=%v reports=%v err=%v", edits, reports, err)
	}
}
