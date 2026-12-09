package archtest

import (
	"testing"
)

func assertRuleFinding(t *testing.T, a *audit, rule string, want bool) {
	t.Helper()
	for _, got := range a.findings {
		if got.Rule == rule {
			if !want {
				t.Fatalf("unexpected %s: %+v", rule, got)
			}
			return
		}
	}
	if want {
		t.Fatalf("missing %s; findings: %+v", rule, a.findings)
	}
}

func TestPortRulesRejectViolationsAndAcceptTypedPorts(t *testing.T) {
	cases := []struct{ rule, bad, good string }{
		{"C-1", "type Port interface { A(); B(); C(); D(); E(); F() }", "type Port interface { A(); B(); C(); D(); E() }"},
		{"C-2", "type Port interface { Put(value string) error }", "type Port interface { Put(ctx context.Context, value string) error; Name() string }"},
		{"C-3", "type Value struct { Data map[string]any }; type Port interface { Read(context.Context) (any, error) }", "type Value struct { Data map[string]string }; type Port interface { Read(context.Context) (Value, error) }"},
		{"C-7", "func Read(tenantID uint64, userID uint) {}", "func Read(ctx context.Context, tenantID scope.TenantID, userID scope.ActorID) {}"},
	}
	for _, tc := range cases {
		for _, good := range []bool{false, true} {
			t.Run(tc.rule+map[bool]string{true: "/valid", false: "/violation"}[good], func(t *testing.T) {
				body := tc.bad
				if good {
					body = tc.good
				}
				a := parseFixture(t, map[string]string{"contracts/example/port.go": "package example\nimport (\"context\"; \"github.com/gorazana/core/kernel/scope\")\n" + body}, true)
				a.checkPorts()
				assertRuleFinding(t, a, tc.rule, !good)
			})
		}
	}
}

// ADR-23 R59.1: a keyed accessor is allowed only in a view interface.
func TestPortKeyedAccessorsOnlyInViews(t *testing.T) {
	for _, tc := range []struct {
		body   string
		report bool
	}{
		{"type Request interface { Host() string; Header(name string) string }", false},
		{"type P interface { Find(ctx context.Context, id string) error; Header(name string) string }", true},
		{"type V interface { Get(a, b string) string }", true},
		{"type V interface { Get(n int) string }", true},
		{"type V interface { Get(n string) []byte }", true},
		{"type V interface { Get(n string) (string, bool) }", true},
		{"type Port interface { Put(ctx context.Context, value string) error; Name() string }", false},
	} {
		t.Run(tc.body, func(t *testing.T) {
			a := parseFixture(t, map[string]string{"contracts/example/port.go": "package example\nimport \"context\"\nvar _ context.Context\n" + tc.body}, true)
			a.checkPorts()
			assertRuleFinding(t, a, "C-2", tc.report)
		})
	}
}

func TestPortAnyRuleIncludesNamedAliasesAndInterfaceMethods(t *testing.T) {
	a := parseFixture(t, map[string]string{"contracts/example/port.go": "package example\ntype Bag = map[string]any\ntype Port interface { Values() Bag }"}, true)
	a.checkPorts()
	assertRuleFinding(t, a, "C-3", true)
}

func TestPortReducedMethodDebtKeepsBaselineIdentity(t *testing.T) {
	var versions [][]finding
	for _, methods := range []string{"A(); B(); C(); D(); E(); F(); G()", "A(); B(); C(); D(); E(); F()"} {
		a := parseFixture(t, map[string]string{"contracts/example/port.go": "package example\ntype Port interface { " + methods + " }"}, true)
		a.checkPorts()
		var debt []finding
		for _, f := range a.findings {
			if f.Rule == "C-1" {
				debt = append(debt, f)
			}
		}
		if len(debt) == 0 {
			t.Fatal("oversized port must still report C-1")
		}
		versions = append(versions, debt)
	}
	if added := unbaselined(versions[1], versions[0]); len(added) != 0 {
		t.Fatalf("reducing a port from seven to six methods introduced debt: %+v", added)
	}
}

func TestEmbeddedPortMethodsNeedContext(t *testing.T) {
	a := parseFixture(t, map[string]string{"contracts/files/port.go": "package files\nimport \"io\"\ntype Reader interface { io.Reader }"}, true)
	a.checkPorts()
	assertRuleFinding(t, a, "C-2", true)
}

func TestPortDefaultAnyExceptionIsNarrow(t *testing.T) {
	a := parseFixture(t, map[string]string{"contracts/settings/port.go": "package settings\ntype Definition struct { Default any }"}, true)
	a.checkPorts()
	assertRuleFinding(t, a, "C-3", false)
	b := parseFixture(t, map[string]string{"contracts/settings/port.go": "package settings\ntype Value struct { Default any }"}, true)
	b.checkPorts()
	assertRuleFinding(t, b, "C-3", true)
}

func TestPortFakesNeedExecutableContractEvidence(t *testing.T) {
	files := map[string]string{
		"contracts/security/port.go":               "package security\ntype Identity interface { Name() string }",
		"contracts/security/fake/fake.go":          "package fake\nfunc New() string { return \"fake\" }",
		"contracts/security/contracttest/suite.go": "package contracttest\nimport \"testing\"\nfunc Identity(t *testing.T, value string) { if value == \"\" { t.Fatal(\"empty\") } }",
	}
	a := parseFixture(t, files, true)
	a.checkPorts()
	assertRuleFinding(t, a, "C-4", true)
	files["contracts/security/fake/fake_test.go"] = "package fake\nimport (\"testing\"; \"github.com/gorazana/core/contracts/security/contracttest\")\nfunc TestIdentityContract(t *testing.T) { contracttest.Identity(t, New()) }"
	b := parseFixture(t, files, true)
	b.checkPorts()
	assertRuleFinding(t, b, "C-4", false)
}

func TestPortToPortAssertionsAreReported(t *testing.T) {
	files := map[string]string{
		"contracts/example/port.go": "package example\ntype Reader interface { Read() string }; type Batch interface { All() []string }",
		"database/optional.go":      "package database\nimport \"github.com/gorazana/core/contracts/example\"\nfunc Optional(v example.Reader) { _, _ = v.(example.Batch) }",
	}
	a := parseFixture(t, files, true)
	a.checkPorts()
	assertRuleFinding(t, a, "C-5", true)
	files["database/optional.go"] = "package database\nimport \"github.com/gorazana/core/contracts/example\"\nfunc Optional(v any) { _, _ = v.(example.Reader) }"
	b := parseFixture(t, files, true)
	b.checkPorts()
	assertRuleFinding(t, b, "C-5", false)
}

func TestPortSQLUsesOnlyMigratedTables(t *testing.T) {
	files := map[string]string{
		"database/migrations/items.go": "package migrations\ntype schema struct{}\nfunc (schema) Create(string) {}\nfunc Up(s schema) { s.Create(\"core_items\") }",
		"database/items.go":            "package database\nfunc TableName() string { return \"other_items\" }\nvar query = \"SELECT id FROM other_items\"",
	}
	a := parseFixture(t, files, true)
	a.checkPorts()
	assertRuleFinding(t, a, "C-6", true)
	files["database/items.go"] = "package database\nfunc TableName() string { return \"core_items\" }\nvar query = \"SELECT id FROM core_items\""
	b := parseFixture(t, files, true)
	b.checkPorts()
	assertRuleFinding(t, b, "C-6", false)
}
