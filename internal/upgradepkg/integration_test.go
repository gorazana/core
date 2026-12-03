package upgradepkg

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func integrationTestRule() Rule {
	return Rule{
		ID: "v0.8.0-step5-provider-integration", Kind: "interface-rename",
		Package: "github.com/gorazana/core/module", Symbol: "OptionalProvider",
		Change:      "./module.OptionalProvider: removed",
		Replacement: "Use module.Integration and Integrates() []string; declare every listed capability in the owning manifest requires with optional: true.",
		Guide:       "docs/guide/upgrade-v0.8.0.md#integrations", Step: 5,
	}
}

func integrationTestPlan(t *testing.T, sources []Source) ([]Source, []Diagnostic) {
	t.Helper()
	before := make([]Source, len(sources))
	for i, source := range sources {
		before[i] = Source{source.File, bytes.Clone(source.Data)}
	}
	edits, reports, err := Plan(sources, RuleSet{Release: "v0.8.0", Rules: []Rule{integrationTestRule()}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, sources) {
		t.Fatal("planner mutated input sources")
	}
	after := append([]Source(nil), sources...)
	for _, edit := range edits {
		for i := range after {
			if edit.File == after[i].File {
				if !bytes.Equal(edit.Before, after[i].Data) {
					t.Fatal("edit has a different source preimage")
				}
				after[i].Data = edit.After
			}
		}
	}
	return after, reports
}

func TestIntegrationRenameConcreteProviderAndReferences(t *testing.T) {
	sources := []Source{
		{"providers.go", []byte(`package sample
import f "github.com/goravel/framework/contracts/foundation"
type Provider struct{}
func (*Provider) Register(f.Application) {}
func (*Provider) Boot(f.Application) {}
`)},
		{"integration.go", []byte(`package sample
// EnabledWithBindings remains in this comment.
const oldSpelling = "EnabledWithBindings"
func (*Provider) EnabledWithBindings() []string { return []string{"documents.reader"} }
`)},
		{"use.go", []byte(`package sample
import m "github.com/gorazana/core/module"
var _ m.OptionalProvider = (*Provider)(nil)
type Contract = m.OptionalProvider
func use(p *Provider, c Contract) {
	_ = p.EnabledWithBindings()
	_ = p.EnabledWithBindings
	_ = (*Provider).EnabledWithBindings
	_ = c.EnabledWithBindings()
}
`)},
	}
	after, reports := integrationTestPlan(t, sources)
	for _, index := range []int{1, 2} {
		got := string(after[index].Data)
		if !strings.Contains(got, "Integrates") || strings.Contains(got, "kernel/scope") {
			t.Fatalf("provider migration is absent or adds an unrelated import:\n%s", got)
		}
	}
	if !strings.Contains(string(after[1].Data), "// EnabledWithBindings remains") || !strings.Contains(string(after[1].Data), `"EnabledWithBindings"`) {
		t.Fatal("comments or strings changed")
	}
	if strings.Contains(string(after[2].Data), "OptionalProvider") || strings.Contains(string(after[2].Data), "EnabledWithBindings") {
		t.Fatalf("proven interface or method references remain:\n%s", after[2].Data)
	}
	if !bytes.Equal(after[0].Data, sources[0].Data) {
		t.Fatal("unaffected provider declarations were reformatted")
	}
	assertIntegrationAdvisories(t, after, reports, 2)
	again, nextReports := integrationTestPlan(t, after)
	if !reflect.DeepEqual(again, after) || !reflect.DeepEqual(nextReports, reports) {
		t.Fatalf("retry changed output or lost guidance: %#v %#v", reports, nextReports)
	}
}

func assertIntegrationAdvisories(t *testing.T, sources []Source, reports []Diagnostic, count int) {
	t.Helper()
	if len(reports) != count {
		t.Fatalf("want %d persistent advisories, got %#v", count, reports)
	}
	for _, report := range reports {
		if !report.Advisory || report.RuleID != integrationTestRule().ID || !strings.Contains(report.Message, "optional: true") || report.Guide != integrationTestRule().Guide {
			t.Fatalf("incomplete optional-requires guidance: %#v", report)
		}
		var data []byte
		for _, source := range sources {
			if source.File == report.File {
				data = source.Data
			}
		}
		lines := strings.Split(string(data), "\n")
		if report.Line < 1 || report.Line > len(lines) || report.Column < 1 || report.Column > len(lines[report.Line-1]) {
			t.Fatalf("invalid output location: %#v", report)
		}
		at := lines[report.Line-1][report.Column-1:]
		if !strings.HasPrefix(at, "Integration") && !strings.HasPrefix(at, "Integrates") {
			t.Fatalf("diagnostic did not follow the edited identifier: %#v at %q", report, at)
		}
	}
}

func TestIntegrationRenameImportIdentity(t *testing.T) {
	for _, form := range []struct{ name, imported, qualifier string }{
		{"ordinary", `"github.com/gorazana/core/module"`, "module."},
		{"alias", `old "github.com/gorazana/core/module"`, "old."},
		{"dot", `. "github.com/gorazana/core/module"`, ""},
	} {
		t.Run(form.name, func(t *testing.T) {
			raw := []byte("package sample\nimport " + form.imported + "\nfunc use(p " + form.qualifier + "OptionalProvider) []string { return p.EnabledWithBindings() }\n")
			after, reports := integrationTestPlan(t, []Source{{"use.go", raw}})
			if strings.Contains(string(after[0].Data), "OptionalProvider") || strings.Contains(string(after[0].Data), "EnabledWithBindings") || !strings.Contains(string(after[0].Data), "Integrates()") {
				t.Fatalf("exact import identity was not renamed:\n%s", after[0].Data)
			}
			assertIntegrationAdvisories(t, after, reports, 1)
		})
	}
}

func TestIntegrationRenamePreservesUnrelatedNames(t *testing.T) {
	for name, raw := range map[string]string{
		"foreign type": `package p
import m "example.com/module"
type Ref = m.OptionalProvider
`,
		"shadowed qualifier": `package p
import m "github.com/gorazana/core/module"
func f(m struct{OptionalProvider int}) { _ = m.OptionalProvider }
`,
		"unrelated receiver": `package p
type Other struct{}
func (Other) EnabledWithBindings() []string { return nil }
func f(p Other) { _ = p.EnabledWithBindings(); _ = Other.EnabledWithBindings }
`,
		"unrelated interface": `package p
type Other interface { EnabledWithBindings() []string }
func f(p Other) { _ = p.EnabledWithBindings() }
`,
		"function field": `package p
type Other struct{ EnabledWithBindings func() []string }
func f(p Other) { _ = p.EnabledWithBindings() }
`,
		"wrong provider signature": `package p
type Other struct{}
func (Other) Register(any) {}
func (Other) Boot(any) {}
func (Other) EnabledWithBindings() []string { return nil }
`,
		"wrong integration signature": `package p
import f "github.com/goravel/framework/contracts/foundation"
type Other struct{}
func (Other) Register(f.Application) {}
func (Other) Boot(f.Application) {}
func (Other) EnabledWithBindings(int) []string { return nil }
`,
		"known foreign application": `package p
type Application interface{}
type Other struct{}
func (Other) Register(Application) {}
func (Other) Boot(Application) {}
func (Other) EnabledWithBindings() []string { return nil }
`,
	} {
		t.Run(name, func(t *testing.T) {
			sources := []Source{{"other.go", []byte(raw)}}
			after, reports := integrationTestPlan(t, sources)
			if !reflect.DeepEqual(after, sources) || len(reports) != 0 {
				t.Fatalf("unrelated source was changed or reported: %#v\n%s", reports, after[0].Data)
			}
		})
	}
}

func TestIntegrationRenameReceiverForms(t *testing.T) {
	for _, receiver := range []string{"P", "*P", "*P[T]"} {
		t.Run(receiver, func(t *testing.T) {
			decl := "type P struct{}"
			if strings.Contains(receiver, "[") {
				decl = "type P[T any] struct{}"
			}
			raw := fmt.Sprintf(`package p
import . "github.com/goravel/framework/contracts/foundation"
%s
type App = Application
type Names = []string
func (%s) Register(App) {}
func (%s) Boot(App) {}
func (%s) EnabledWithBindings() Names { return nil }
`, decl, receiver, receiver, receiver)
			after, reports := integrationTestPlan(t, []Source{{"provider.go", []byte(raw)}})
			if !strings.Contains(string(after[0].Data), "Integrates() Names") {
				t.Fatalf("valid receiver was not renamed:\n%s\n%#v", after[0].Data, reports)
			}
			assertIntegrationAdvisories(t, after, reports, 1)
		})
	}
}

func TestIntegrationRenameBlockedEvidence(t *testing.T) {
	for name, extra := range map[string]string{
		"target method":    "func (*P) Integrates() []string { return nil }",
		"duplicate method": "func (*P) EnabledWithBindings() []string { return nil }",
	} {
		t.Run(name, func(t *testing.T) {
			raw := `package p
import f "github.com/goravel/framework/contracts/foundation"
type P struct{}
func (*P) Register(f.Application) {}
func (*P) Boot(f.Application) {}
func (*P) EnabledWithBindings() []string { return nil }
` + extra + "\n"
			assertIntegrationBlocked(t, raw)
		})
	}
	t.Run("unknown embedded provider", func(t *testing.T) {
		assertIntegrationBlocked(t, `package p
import other "example.com/provider"
type P struct{other.Base}
func (*P) EnabledWithBindings() []string { return nil }
`)
	})
	t.Run("local promoted integration", func(t *testing.T) {
		assertIntegrationBlocked(t, `package p
import f "github.com/goravel/framework/contracts/foundation"
type Base struct{}
func (Base) EnabledWithBindings() []string { return nil }
type P struct{Base}
func (*P) Register(f.Application) {}
func (*P) Boot(f.Application) {}
`)
	})
	t.Run("unresolved receiver", func(t *testing.T) {
		assertIntegrationBlocked(t, `package p
import other "example.com/provider"
func use(p other.Provider) { _ = p.EnabledWithBindings() }
`)
	})
}

func assertIntegrationBlocked(t *testing.T, raw string) {
	t.Helper()
	sources := []Source{{"provider.go", []byte(raw)}}
	after, reports := integrationTestPlan(t, sources)
	if !reflect.DeepEqual(after, sources) {
		t.Fatalf("ambiguous provider was rewritten:\n%s", after[0].Data)
	}
	blocked := false
	for _, report := range reports {
		if !report.Advisory && report.Line > 0 && report.Column > 0 && report.File == "provider.go" && report.Guide == integrationTestRule().Guide {
			blocked = true
		}
	}
	if !blocked {
		t.Fatalf("missing located blocking fallback: %#v", reports)
	}
}

func TestIntegrationRenameCombinesWithCorrelation(t *testing.T) {
	raw := []byte(`package p
import (m "github.com/gorazana/core/module"; h "github.com/gorazana/core/http")
func use(p m.OptionalProvider, ctx any) { _ = p.EnabledWithBindings(); _ = h.CorrelationID(ctx) }
`)
	set := RuleSet{Release: "v0.8.0", Rules: []Rule{correlationRule(), integrationTestRule()}}
	edits, reports, err := Plan([]Source{{"p.go", raw}}, set)
	if err != nil || len(edits) != 1 {
		t.Fatalf("combined plan: %#v %#v %v", edits, reports, err)
	}
	got := string(edits[0].After)
	if !strings.Contains(got, "scope.From(ctx).Correlation") || !strings.Contains(got, "p.Integrates()") || !strings.Contains(got, `"github.com/gorazana/core/module"`) || strings.Contains(got, `"github.com/gorazana/core/http"`) {
		t.Fatalf("combined rewrite/import handling failed:\n%s", got)
	}
	assertIntegrationAdvisories(t, []Source{{"p.go", edits[0].After}}, reports, 1)
}
