package archtest

import "testing"

func TestCycleBaselineAcceptsRepeatedAndMovedImports(t *testing.T) {
	known := finding{Rule: "A-5", Path: "http/old.go", Symbol: "imports", Detail: "top-level import participates in cycle: http -> contracts"}
	moved := known
	moved.Path = "http/nested/new_test.go"
	moved.Line = 20
	for _, baseline := range [][]finding{{known}, {known, known}} {
		if got := unbaselined([]finding{known, moved, moved}, baseline); len(got) != 0 {
			t.Fatalf("imports along a known pair must not add debt: %+v", got)
		}
	}
}

func TestCycleBaselineRejectsEachNewDirectedPair(t *testing.T) {
	known := finding{Rule: "A-5", Path: "http/old.go", Symbol: "imports", Detail: "top-level import participates in cycle: http -> contracts"}
	for _, pair := range []string{"contracts -> http", "http -> requestcontext"} {
		added := known
		added.Path = "http/new_test.go"
		added.Detail = "top-level import participates in cycle: " + pair
		got := unbaselined([]finding{known, added, added}, []finding{known, known})
		if len(got) != 1 || got[0].Detail != added.Detail {
			t.Fatalf("new directed pair %q must fail exactly once: %+v", pair, got)
		}
	}
}

func TestCycleBaselineCannotPromoteWarningToAcceptedError(t *testing.T) {
	known := finding{Rule: "A-5", Path: "http/old.go", Symbol: "imports", Detail: "top-level import participates in cycle: http -> contracts", Warning: true}
	current := known
	current.Path = "http/new.go"
	current.Warning = false
	if got := unbaselined([]finding{current}, []finding{known}); len(got) != 1 {
		t.Fatalf("warning baseline must not accept an enforced cycle: %+v", got)
	}
}

func TestCycleAggregationKeepsSeverityAndOtherRuleMultiplicity(t *testing.T) {
	cycle := finding{Rule: "A-5", Path: "http/a.go", Symbol: "imports", Detail: "top-level import participates in cycle: http -> contracts"}
	warning := cycle
	warning.Warning = true
	other := finding{Rule: "A-1", Path: "http/a.go", Symbol: "imports", Detail: "forbidden import"}
	a := &audit{findings: []finding{cycle, cycle, warning, other, other}}
	got := a.activeFindings()
	if len(got) != 4 {
		t.Fatalf("only same-severity A-5 duplicates may collapse: %+v", got)
	}
	if added := unbaselined(got, []finding{cycle, other}); len(added) != 2 {
		t.Fatalf("a new advisory and repeated non-cycle violation must remain new: %+v", added)
	}
}

func TestCycleFindingsCollapseNestedAndExternalTestImports(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"contracts/first/a_test.go": "package first_test\nimport _ \"github.com/gorazana/core/http/one\"\nimport _ \"github.com/gorazana/core/http/two\"\n",
		"contracts/first/z_test.go": "package first_test\nimport _ \"github.com/gorazana/core/http/three\"\n",
		"http/one/client.go":        "package one\nimport _ \"github.com/gorazana/core/contracts/first\"\n",
		"http/two/client.go":        "package two\n",
		"http/three/client.go":      "package three\n",
	}, true)
	a.abfTopLevelCycles()
	got := a.activeFindings()
	if len(got) != 1 {
		t.Fatalf("one finding per non-directional pair required: %+v", got)
	}
	item := got[0]
	if item.Detail != "top-level import participates in cycle: contracts -> http" || item.Path != "contracts/first/a_test.go" || item.Line != 2 {
		t.Fatalf("pair must retain a deterministic source location: %+v", item)
	}
}

func TestCyclePairDeduplicationDoesNotWidenPathException(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"contracts/a_test.go": "package contracts_test\nimport _ \"github.com/gorazana/core/http\"\n",
		"contracts/z_test.go": "package contracts_test\nimport _ \"github.com/gorazana/core/http\"\n",
		"http/client.go":      "package http\nimport _ \"github.com/gorazana/core/contracts\"\n",
	}, true)
	a.allow = []exception{{Rule: "A-5", Path: "contracts/a_test.go", Reason: "fixture exception", Owner: "C2", RemovalStep: "24"}}
	a.abfTopLevelCycles()
	got := a.activeFindings()
	if len(got) != 1 || got[0].Path != "contracts/z_test.go" || got[0].Detail != "top-level import participates in cycle: contracts -> http" {
		t.Fatalf("path exception must not hide the other import on its pair: %+v", got)
	}
}

func TestCyclePairsIncludeRootAndExternalTestOwnership(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"module.go":             "package core\nimport _ \"github.com/gorazana/core/http\"\n",
		"http/client.go":        "package http\n",
		"http/client_test.go":   "package http_test\nimport _ \"github.com/gorazana/core\"\n",
		"http/nested/x_test.go": "package nested_test\nimport _ \"github.com/gorazana/core\"\n",
	}, true)
	a.abfTopLevelCycles()
	got := a.activeFindings()
	if len(got) != 2 {
		t.Fatalf("root cycle must contain two directed ownership pairs: %+v", got)
	}
	for _, item := range got {
		if item.Detail != "top-level import participates in cycle: (root) -> http" && item.Detail != "top-level import participates in cycle: http -> (root)" {
			t.Fatalf("incorrect root or test-package ownership: %+v", item)
		}
	}
}
