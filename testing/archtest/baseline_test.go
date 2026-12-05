package archtest

import "testing"

func TestBaselineRejectsNewAndRepeatedViolations(t *testing.T) {
	known := finding{Rule: "B-2", Path: "http/auth.go", Symbol: "Login", Detail: "foreign auth path", Line: 10}
	baseline := []finding{known}
	moved := known
	moved.Line = 20
	if got := unbaselined([]finding{moved}, baseline); len(got) != 0 {
		t.Fatalf("line-only changes must keep baseline identity: %v", got)
	}
	if got := unbaselined([]finding{moved, moved}, baseline); len(got) != 1 {
		t.Fatalf("a second identical violation must fail: got %d", len(got))
	}
	added := known
	added.Symbol = "Logout"
	if got := unbaselined([]finding{moved, added}, baseline); len(got) != 1 || got[0].Symbol != "Logout" {
		t.Fatalf("new violation must fail: %v", got)
	}
	if got := unbaselined(nil, baseline); len(got) != 0 {
		t.Fatalf("fixed baseline must not fail: %v", got)
	}
}

func TestExceptionRequiresAccountableMetadata(t *testing.T) {
	for _, item := range []exception{
		{Rule: "B-1", Path: "x.go", Owner: "C2", RemovalStep: "24"},
		{Rule: "B-1", Path: "x.go", Reason: "compatibility", RemovalStep: "24"},
		{Rule: "B-1", Path: "x.go", Reason: "compatibility", Owner: "C2"},
	} {
		if err := validateException(item); err == nil {
			t.Fatalf("accepted incomplete exception: %+v", item)
		}
	}
	if err := validateException(exception{Rule: "B-1", Path: "x.go", Reason: "compatibility", Owner: "C2", RemovalStep: "24"}); err != nil {
		t.Fatal(err)
	}
}

func TestAdvisoryBaselineCannotSuppressAnEnforcedViolation(t *testing.T) {
	old := finding{Rule: "H-6", Path: "sample.go", Symbol: "Now", Detail: "direct clock use", Warning: true}
	current := old
	current.Warning = false
	if got := unbaselined([]finding{current}, []finding{old}); len(got) != 1 {
		t.Fatal("a warning baseline cannot suppress an enforced error")
	}
}

func TestExactPairedImportExceptionDoesNotHideOtherFindings(t *testing.T) {
	const target = "github.com/gorazana/core/contracts/security"
	e := exception{
		Rules: [2]string{"A-1", "A-3"}, Path: "contracts/access.go",
		Symbol: "imports", Import: target,
		Reason: "R31.2", Owner: "C5", RemovalStep: "14",
	}
	if err := validateException(e); err != nil {
		t.Fatal(err)
	}
	a := &audit{allow: []exception{e}}
	for _, tc := range []struct {
		rule, path, symbol, detail string
		want                       bool
	}{
		{"A-1", e.Path, "imports", "layer direction forbids import " + target, true},
		{"A-3", e.Path, "imports", "port dependency is outside L0: " + target, true},
		{"A-1", "contracts/other.go", "imports", "layer direction forbids import " + target, false},
		{"A-3", e.Path, "imports", "port dependency is outside L0: github.com/gorazana/core/contracts/audit", false},
		{"A-3", e.Path, "Port", "exported port declaration exposes a Goravel type: Port", false},
		{"A-5", e.Path, "imports", "top-level import participates in cycle: contracts -> security", false},
	} {
		item := finding{Rule: tc.rule, Path: tc.path, Symbol: tc.symbol, Detail: tc.detail}
		if got := a.exempt(item); got != tc.want {
			t.Fatalf("exempt(%+v) = %v, want %v", item, got, tc.want)
		}
	}
	for _, change := range []func(*exception){
		func(x *exception) { x.Path = "contracts/*.go" },
		func(x *exception) { x.Import = "" },
		func(x *exception) { x.Rules = [2]string{"A-1", "A-5"} },
		func(x *exception) { x.Symbol = "" },
		func(x *exception) { x.Rule = "A-1" },
	} {
		invalid := e
		change(&invalid)
		if err := validateException(invalid); err == nil {
			t.Fatalf("accepted broad or invalid paired exception: %+v", invalid)
		}
	}
}
