package upgradepkg

import (
	"bytes"
	"strings"
	"testing"
)

func memberRemovalRule(owner string) Rule {
	return Rule{ID: "remove-" + owner, Kind: "remove", Package: "example.test/catalogue", Symbol: owner + ".Gone",
		Change: "./catalogue." + owner + ".Gone: removed", Replacement: "Migrate the removed member explicitly.",
		Guide: "docs/guide/upgrade.md#member", Step: 5}
}

func TestMemberRemovalResolvesDeclaredTypeIdentity(t *testing.T) {
	rule := memberRemovalRule("Options")
	for _, test := range []struct{ name, imports, body string }{
		{"package literal", `"example.test/catalogue"`, `var _ = catalogue.Options{/*use*/Gone: nil}`},
		{"import alias", `c "example.test/catalogue"`, `var _ = c.Options{/*use*/Gone: nil}`},
		{"dot import", `. "example.test/catalogue"`, `var _ = Options{/*use*/Gone: nil}`},
		{"pointer literal", `c "example.test/catalogue"`, `var _ = &c.Options{/*use*/Gone: nil}`},
		{"typed parameter", `c "example.test/catalogue"`, `func f(o c.Options) { _ = o./*use*/Gone }`},
		{"pointer parameter", `c "example.test/catalogue"`, `func f(o *c.Options) { _ = o./*use*/Gone }`},
		{"typed declaration", `c "example.test/catalogue"`, `var o c.Options; var _ = o./*use*/Gone`},
		{"inferred declaration", `c "example.test/catalogue"`, `func f() { o := c.Options{}; _ = o./*use*/Gone }`},
		{"parenthesized receiver", `c "example.test/catalogue"`, `func f(o *c.Options) { _ = ((*o))./*use*/Gone }`},
		{"local alias", `c "example.test/catalogue"`, `type Alias = c.Options; var _ = Alias{/*use*/Gone: nil}`},
		{"local defined type", `c "example.test/catalogue"`, `type Local c.Options; func f(o Local) { _ = o./*use*/Gone }`},
		{"generic alias", `c "example.test/catalogue"`, `type Alias[T any] = c.Options; var _ = Alias[int]{/*use*/Gone: nil}`},
		{"generic defined type", `c "example.test/catalogue"`, `type Local[T any] c.Options; func f(o Local[int]) { _ = o./*use*/Gone }`},
		{"promoted value field", `c "example.test/catalogue"`, `type Wrapped struct { c.Options }; func f(o Wrapped) { _ = o./*use*/Gone }`},
		{"promoted pointer field", `c "example.test/catalogue"`, `type Wrapped struct { *c.Options }; func f(o Wrapped) { _ = o./*use*/Gone }`},
		{"unrelated unresolved field", `c "example.test/catalogue"`, `type Wrapped struct { c.Options; Unrelated c.Unknown }; func f(o Wrapped) { _ = o./*use*/Gone }`},
		{"known unrelated interface", `c "example.test/catalogue"`, `type Contract interface { Unrelated() }; type Wrapped struct { c.Options; Contract }; func f(o Wrapped) { _ = o./*use*/Gone }`},
		{"local function result", `c "example.test/catalogue"`, `func next() c.Options { return c.Options{} }; var _ = next()./*use*/Gone`},
		{"elided slice value", `c "example.test/catalogue"`, `var _ = []c.Options{{/*use*/Gone: nil}}`},
		{"elided map value", `c "example.test/catalogue"`, `var _ = map[string]c.Options{"one": {/*use*/Gone: nil}}`},
		{"indexed value", `c "example.test/catalogue"`, `func f(values []c.Options) { _ = values[0]./*use*/Gone }`},
		{"receive value", `c "example.test/catalogue"`, `func f(values chan c.Options) { _ = (<-values)./*use*/Gone }`},
		{"multiple references", `c "example.test/catalogue"`, `func f(o c.Options) { _ = o./*use*/Gone; _ = o./*use*/Gone }; var _ = c.Options{/*use*/Gone: nil}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw := []byte("package p\nimport " + test.imports + "\n" + test.body + "\n")
			before := bytes.Clone(raw)
			edits, reports, err := Plan([]Source{{"p.go", raw}}, RuleSet{Release: "v0.8.0", Rules: []Rule{rule}})
			if err != nil || len(edits) != 0 || !bytes.Equal(before, raw) {
				t.Fatalf("member removal changed source or failed: edits=%v err=%v", edits, err)
			}
			assertMemberRemovalLocations(t, string(raw), "p.go", rule, reports)
		})
	}
}

func TestMemberRemovalIgnoresUnrelatedOrShadowedMembers(t *testing.T) {
	rule := memberRemovalRule("Options")
	for name, body := range map[string]string{
		"local same-named type":    `type Options struct { Gone any }; var _ = Options{Gone: nil}; func f(o Options) { _ = o.Gone }`,
		"local alias":              `type Other struct { Gone any }; type Options = Other; var _ = Options{Gone: nil}`,
		"other imported type":      `var _ = c.Other{Gone: nil}; func f(o c.Other) { _ = o.Gone }`,
		"wrong member":             `func f(o c.Options) { _ = o.Other }`,
		"unknown receiver":         `func f(o any) { _ = o.Gone }`,
		"shadowed import":          `func f(c struct { Options struct { Gone any } }) { _ = c.Options.Gone }`,
		"near import path":         `var _ = other.Options{Gone: nil}; func f(o other.Options) { _ = o.Gone }`,
		"direct field shadows":     `type Wrapped struct { c.Options; Gone any }; var _ = Wrapped{Gone: nil}; func f(o Wrapped) { _ = o.Gone }`,
		"method shadows":           `type Wrapped struct { c.Options }; func (Wrapped) Gone() {}; func f(o Wrapped) { o.Gone() }`,
		"ambiguous promotion":      `type Other struct { Gone any }; type Wrapped struct { c.Options; Other }; func f(o Wrapped) { _ = o.Gone }`,
		"unknown embedding":        `type Wrapped struct { c.Options; other.Unknown }; func f(o Wrapped) { _ = o.Gone }`,
		"unknown shallow field":    `type Nested struct { c.Options }; type Wrapped struct { Nested; other.Unknown }; func f(o Wrapped) { _ = o.Gone }`,
		"unknown nested interface": `type Unknown = other.Unknown; type Contract interface { Unknown }; type Outer interface { Contract }; type Wrapped struct { c.Options; Outer }; func f(o Wrapped) { _ = o.Gone }`,
		"text only":                `const text = "c.Options.Gone" // c.Options{Gone: nil}`,
	} {
		t.Run(name, func(t *testing.T) {
			raw := []byte("package p\nimport (c \"example.test/catalogue\"; other \"example.test/catalogueextra\")\n" + body + "\n")
			edits, reports, err := Plan([]Source{{"p.go", raw}}, RuleSet{Release: "v0.8.0", Rules: []Rule{rule}})
			if err != nil || len(edits) != 0 || len(reports) != 0 {
				t.Fatalf("unrelated member was reported: edits=%v reports=%v err=%v", edits, reports, err)
			}
		})
	}
	for _, body := range []string{
		`func f() { type Options struct { Gone any }; _ = Options{Gone: nil} }`,
		`func f(Options struct { Gone any }) { _ = Options.Gone }`,
	} {
		raw := []byte("package p\nimport . \"example.test/catalogue\"\n" + body + "\n")
		_, reports, err := Plan([]Source{{"p.go", raw}}, RuleSet{Release: "v0.8.0", Rules: []Rule{rule}})
		if err != nil || len(reports) != 0 {
			t.Fatalf("shadowed dot-import member was reported: %v %v", reports, err)
		}
	}
}

func TestMemberRemovalSharesTypeIdentityAcrossFilesOnlyWithinThePackage(t *testing.T) {
	rule := memberRemovalRule("Options")
	sources := []Source{
		{"pkg/type.go", []byte("package p\nimport c \"example.test/catalogue\"\ntype Alias = c.Options\n")},
		{"pkg/use.go", []byte("package p\nfunc f(o Alias) { _ = o./*use*/Gone }\n")},
		{"other/use.go", []byte("package p\ntype Alias struct { Gone any }; func f(o Alias) { _ = o.Gone }\n")},
	}
	edits, reports, err := Plan(sources, RuleSet{Release: "v0.8.0", Rules: []Rule{rule}})
	if err != nil || len(edits) != 0 {
		t.Fatalf("package plan: edits=%v err=%v", edits, err)
	}
	assertMemberRemovalLocations(t, string(sources[1].Data), "pkg/use.go", rule, reports)
}

func TestMemberRemovalDistinguishesOwnersAndPackageSymbols(t *testing.T) {
	first, second := memberRemovalRule("Options"), memberRemovalRule("Other")
	plain := memberRemovalRule("plain")
	plain.Symbol, plain.Change = "Gone", "./catalogue.Gone: removed"
	raw := []byte("package p\nimport c \"example.test/catalogue\"\nvar _ = c.Options{Gone: nil}\nvar _ = c.Other{Gone: nil}\nvar _ = c.Gone\n")
	edits, reports, err := Plan([]Source{{"p.go", raw}}, RuleSet{Release: "v0.8.0", Rules: []Rule{first, second, plain}})
	if err != nil || len(edits) != 0 || len(reports) != 3 {
		t.Fatalf("distinct member reports: edits=%v reports=%v err=%v", edits, reports, err)
	}
	for i, rule := range []Rule{first, second, plain} {
		if reports[i].RuleID != rule.ID || reports[i].Line != i+3 || reports[i].Advisory {
			t.Fatalf("wrong member identity or multiplicity: %v", reports)
		}
	}
}

func TestMemberRemovalDoesNotInferMembersOfOtherImportedOwners(t *testing.T) {
	rule, other := memberRemovalRule("Options"), memberRemovalRule("Other")
	other.Symbol, other.Change = "Other.Unrelated", "./catalogue.Other.Unrelated: removed"
	raw := []byte("package p\nimport c \"example.test/catalogue\"\ntype Nested struct { c.Options }; type Wrapped struct { Nested; c.Other }; func f(o Wrapped) { _ = o.Gone }\n")
	// The rules establish Other.Unrelated, not the absence of Other.Gone.
	// A partial imported owner cannot prove which embedded member wins.
	edits, reports, err := Plan([]Source{{"p.go", raw}}, RuleSet{Release: "v0.8.0", Rules: []Rule{rule, other}})
	if err != nil || len(edits) != 0 || len(reports) != 0 {
		t.Fatalf("unknown imported members were treated as absent: edits=%v reports=%v err=%v", edits, reports, err)
	}
}

func TestMemberRemovalLocationsFollowOtherRewrites(t *testing.T) {
	rule := memberRemovalRule("Options")
	raw := []byte("package p\nimport (c \"example.test/catalogue\"; h \"github.com/gorazana/core/http\")\nfunc f(ctx any, options c.Options) { _ = h.CorrelationID(ctx); _ = options./*use*/Gone }\n")
	edits, reports, err := Plan([]Source{{"p.go", raw}}, RuleSet{Release: "v0.8.0", Rules: []Rule{rule, correlationRule()}})
	if err != nil || len(edits) != 1 {
		t.Fatalf("mixed plan: edits=%v reports=%v err=%v", edits, reports, err)
	}
	assertMemberRemovalLocations(t, string(edits[0].After), "p.go", rule, reports)
}

func assertMemberRemovalLocations(t *testing.T, source, filename string, rule Rule, reports []Diagnostic) {
	t.Helper()
	const marker = "/*use*/"
	if len(reports) != strings.Count(source, marker) {
		t.Fatalf("want one report per member reference, got %v", reports)
	}
	remaining, consumed := source, 0
	for _, report := range reports {
		at := strings.Index(remaining, marker) + len(marker)
		at += strings.Index(remaining[at:], "Gone")
		prefix := source[:consumed+at]
		line, column := strings.Count(prefix, "\n")+1, len(prefix)-strings.LastIndex(prefix, "\n")
		if report.RuleID != rule.ID || report.Release != "v0.8.0" || report.Guide != rule.Guide || report.Advisory ||
			report.File != filename || report.Line != line || report.Column != column || !strings.Contains(report.Message, rule.Replacement) {
			t.Fatalf("wrong located blocking guidance: %+v; want %s:%d:%d", report, filename, line, column)
		}
		remaining, consumed = remaining[at:], consumed+at
	}
}
