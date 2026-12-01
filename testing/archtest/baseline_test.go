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
	old := finding{Rule: "P-7", Path: "sample.go", Symbol: "Legacy", Detail: "deprecated core name", Warning: true}
	current := old
	current.Warning = false
	if got := unbaselined([]finding{current}, []finding{old}); len(got) != 1 {
		t.Fatal("an additive-phase warning baseline cannot suppress the frozen error")
	}
}
