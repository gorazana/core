package rules

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func registry(t *testing.T) *Registry {
	t.Helper()
	r, err := NewRegistry(
		Fact{Key: "receivables.item.paid", Type: TypeBool, Description: "Deposit paid", Subjects: []string{"pipelines.entry"}},
		Fact{Key: "assessment.score", Type: TypeNumber, Description: "Assessment score"},
		Fact{Key: "person.birth_date", Type: TypeDate, Description: "Date of birth"},
		Fact{Key: "pipelines.source", Type: TypeChoice, Description: "Source", Choices: []string{"website", "referral", "walk_in"}},
		Fact{Key: "files.received.report", Type: TypeText, Description: "Report received"},
	)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRegistryRefusesInvalidAndDuplicateFacts(t *testing.T) {
	for _, f := range []Fact{
		{Key: "paid", Type: TypeBool, Description: "x"},
		{Key: "Receivables.paid", Type: TypeBool, Description: "x"},
		{Key: "receivables.paid", Type: "money", Description: "x"},
		{Key: "receivables.paid", Type: TypeBool},
		{Key: "receivables.paid", Type: TypeChoice, Description: "x"},
		{Key: "receivables.paid", Type: TypeChoice, Description: "x", Choices: []string{"a", "a"}},
		{Key: "receivables.paid", Type: TypeText, Description: "x", Choices: []string{"a"}},
		{Key: "receivables.paid", Type: TypeBool, Description: "x", Subjects: []string{"entry"}},
	} {
		if err := f.Validate(); err == nil {
			t.Errorf("accepted %+v", f)
		}
	}
	r := registry(t)
	if err := r.Register(Fact{Key: "assessment.score", Type: TypeNumber, Description: "again"}); err == nil {
		t.Fatal("accepted a duplicate fact")
	}
	if got := len(r.Facts()); got != 5 {
		t.Fatalf("facts = %d", got)
	}
	if facts := r.ForSubject("services.participant"); len(facts) != 4 || facts[0].Key != "assessment.score" {
		t.Fatalf("ForSubject = %+v", facts)
	}
	if Owner("receivables.item.paid") != "receivables" {
		t.Fatal("owner")
	}
}

func TestParseIsStrictAndRoundTrips(t *testing.T) {
	rule := Rule{Version: Version, When: Group{Join: And,
		Conditions: []Condition{{Fact: "receivables.item.paid", Op: OpEq, Value: "true"}},
		Groups:     []Group{{Join: Or, Conditions: []Condition{{Fact: "assessment.score", Op: OpGte, Value: "50"}, {Fact: "pipelines.source", Op: OpIn, Values: []string{"referral"}}}}},
	}}
	data, err := rule.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	back, err := Parse(data)
	if err != nil || len(back.When.Groups[0].Conditions) != 2 || back.When.Groups[0].Conditions[1].Values[0] != "referral" {
		t.Fatalf("round trip: %+v %v", back, err)
	}
	if keys := back.FactKeys(); strings.Join(keys, ",") != "receivables.item.paid,assessment.score,pipelines.source" {
		t.Fatalf("keys = %v", keys)
	}
	for _, bad := range []string{
		`{"version":2,"when":{"join":"and"}}`,
		`{"version":1,"when":{"join":"and"},"extra":1}`,
		`{"version":1,"when":{"join":"and","script":"x"}}`,
		`{"version":1,"when":{"join":"and"}} {}`,
		`not json`,
		`{"version":1,"when":{"join":"and","conditions":[{"fact":"a.b","op":"eq","value":"` + strings.Repeat("x", MaxRuleBytes) + `"}]}}`,
	} {
		if _, err := Parse([]byte(bad)); !errors.Is(err, ErrInvalidJSON) {
			t.Errorf("Parse(%.60s) = %v", bad, err)
		}
	}
}

func TestValidateReportsEveryProblem(t *testing.T) {
	r := registry(t)
	rule := Rule{Version: Version, When: Group{Join: And, Conditions: []Condition{
		{Fact: "receivables.item.paid", Op: OpEq, Value: "true"},     // ok
		{Fact: "", Op: OpEq, Value: "x"},                             // fact_required
		{Fact: "assessment.score", Op: "between", Value: "1"},        // operator
		{Fact: "intake.test.score", Op: OpGt, Value: "1"},            // unavailable
		{Fact: "pipelines.source", Op: OpGt, Value: "referral"},      // operator_type
		{Fact: "assessment.score", Op: OpGt},                         // value_required
		{Fact: "assessment.score", Op: OpGt, Value: "high"},          // value_type
		{Fact: "person.birth_date", Op: OpLt, Value: "01/02/2010"},   // value_type
		{Fact: "pipelines.source", Op: OpIn},                         // values_required
		{Fact: "pipelines.source", Op: OpIn, Values: []string{"tv"}}, // value_type
		{Fact: "files.received.report", Op: OpPresent, Value: "x"},   // value_unused
		{Fact: "receivables.item.paid", Op: OpEq, Value: "yes"},      // value_type
	}, Groups: []Group{{Join: "xor"}, {Join: And, Groups: []Group{{Join: And, Groups: []Group{{Join: And, Conditions: []Condition{{Fact: "assessment.score", Op: OpPresent}}}}}}}}}}
	problems := Validate(rule, r, "pipelines.entry")
	var codes []string
	for _, p := range problems {
		codes = append(codes, p.Code)
	}
	want := "fact_required,operator,fact_unavailable,operator_type,value_required,value_type,value_type,values_required,value_type,value_unused,value_type,join,empty_group,too_deep"
	if strings.Join(codes, ",") != want {
		t.Fatalf("codes\n got %s\nwant %s", strings.Join(codes, ","), want)
	}
	if problems.Err() == nil || !strings.Contains(problems.Error(), "when.conditions[1]") {
		t.Fatal(problems.Error())
	}
	if p := Validate(All(Condition{Fact: "receivables.item.paid", Op: OpEq, Value: "true"}), r, "services.participant"); len(p) != 1 || p[0].Code != ProblemSubject {
		t.Fatalf("subject: %v", p)
	}
	if p := Validate(All(Condition{Fact: "intake.test.score", Op: OpGt, Value: "1"}), r, ""); !p.OnlyUnavailable() {
		t.Fatalf("unavailable only: %v", p)
	}
	many := All()
	for range MaxConditions + 1 {
		many.When.Conditions = append(many.When.Conditions, Condition{Fact: "assessment.score", Op: OpPresent})
	}
	if p := Validate(many, r, ""); len(p) != 1 || p[0].Code != ProblemTooMany {
		t.Fatalf("too many: %v", p)
	}
	if p := Validate(Rule{Version: 9, When: Group{Join: And, Conditions: []Condition{{Fact: "assessment.score", Op: OpPresent}}}}, r, ""); len(p) != 1 || p[0].Code != ProblemVersion {
		t.Fatalf("version: %v", p)
	}
}

func TestOperatorsByType(t *testing.T) {
	r := registry(t)
	birth := time.Date(2015, 3, 1, 15, 0, 0, 0, time.UTC)
	values := Facts{
		"receivables.item.paid": Bool(true),
		"assessment.score":      Number(62.5),
		"person.birth_date":     Date(birth),
		"pipelines.source":      Text("referral"),
		"files.received.report": Absent(),
	}
	cases := []struct {
		c    Condition
		want State
	}{
		{Condition{Fact: "receivables.item.paid", Op: OpEq, Value: "true"}, Met},
		{Condition{Fact: "receivables.item.paid", Op: OpNe, Value: "true"}, Unmet},
		{Condition{Fact: "assessment.score", Op: OpGt, Value: "62"}, Met},
		{Condition{Fact: "assessment.score", Op: OpGte, Value: "62.5"}, Met},
		{Condition{Fact: "assessment.score", Op: OpLt, Value: "62.5"}, Unmet},
		{Condition{Fact: "assessment.score", Op: OpLte, Value: "100"}, Met},
		{Condition{Fact: "assessment.score", Op: OpEq, Value: "62.50"}, Met}, // numeric, not text
		{Condition{Fact: "assessment.score", Op: OpIn, Values: []string{"50", "62.5"}}, Met},
		{Condition{Fact: "person.birth_date", Op: OpLt, Value: "2015-03-02"}, Met},
		{Condition{Fact: "person.birth_date", Op: OpEq, Value: "2015-03-01"}, Met},
		{Condition{Fact: "person.birth_date", Op: OpGt, Value: "2015-03-01"}, Unmet},
		{Condition{Fact: "pipelines.source", Op: OpIn, Values: []string{"website", "referral"}}, Met},
		{Condition{Fact: "pipelines.source", Op: OpIn, Values: []string{"website"}}, Unmet},
		{Condition{Fact: "pipelines.source", Op: OpPresent}, Met},
		{Condition{Fact: "pipelines.source", Op: OpAbsent}, Unmet},
		// A known empty value: absent and ne hold, everything else is unmet.
		{Condition{Fact: "files.received.report", Op: OpAbsent}, Met},
		{Condition{Fact: "files.received.report", Op: OpPresent}, Unmet},
		{Condition{Fact: "files.received.report", Op: OpNe, Value: "x"}, Met},
		{Condition{Fact: "files.received.report", Op: OpEq, Value: "x"}, Unmet},
		{Condition{Fact: "files.received.report", Op: OpIn, Values: []string{"x"}}, Unmet},
	}
	for _, tc := range cases {
		got := Evaluate(All(tc.c), r, values)
		if got.State != tc.want || len(got.Reasons) != 1 || got.Reasons[0].State != tc.want {
			t.Errorf("%+v: got %+v want %s", tc.c, got, tc.want)
		}
	}
}

func TestUnknownAndMissingFacts(t *testing.T) {
	r := registry(t)
	paid := Condition{Fact: "receivables.item.paid", Op: OpEq, Value: "true"}
	// The provider gave nothing for the fact: unknown, for every operator.
	for _, op := range []Condition{paid, {Fact: "receivables.item.paid", Op: OpAbsent}, {Fact: "receivables.item.paid", Op: OpNe, Value: "true"}} {
		out := Evaluate(All(op), r, Facts{})
		if out.State != Unknown || out.Reasons[0].Code != ReasonFactMissing {
			t.Errorf("missing %+v: %+v", op, out)
		}
	}
	// The fact's module is not installed.
	out := Evaluate(All(Condition{Fact: "intake.test.score", Op: OpGt, Value: "1"}), r, Facts{"intake.test.score": Number(9)})
	if out.State != Unknown || out.Reasons[0].Code != ReasonUnavailable {
		t.Fatalf("unavailable: %+v", out)
	}
	// A provider returned a value that is not of the fact's type.
	out = Evaluate(All(Condition{Fact: "assessment.score", Op: OpGt, Value: "1"}), r, Facts{"assessment.score": Text("high")})
	if out.State != Unknown || out.Reasons[0].Code != ReasonValueType {
		t.Fatalf("value type: %+v", out)
	}
	// A stored condition that is no longer valid is unknown, never met.
	out = Evaluate(All(Condition{Fact: "pipelines.source", Op: OpGt, Value: "x"}), r, Facts{"pipelines.source": Text("website")})
	if out.State != Unknown || out.Reasons[0].Code != ReasonInvalid {
		t.Fatalf("invalid: %+v", out)
	}
	if out := Evaluate(Rule{Version: 7, When: Group{Join: And}}, r, nil); out.State != Unknown {
		t.Fatalf("version: %+v", out)
	}
	if out := Evaluate(All(paid), nil, Facts{"receivables.item.paid": Bool(true)}); out.State != Unknown {
		t.Fatalf("nil lookup: %+v", out)
	}
}

func TestGroupsUseThreeValuedLogic(t *testing.T) {
	r := registry(t)
	met := Condition{Fact: "assessment.score", Op: OpGt, Value: "1"}
	unmet := Condition{Fact: "assessment.score", Op: OpLt, Value: "1"}
	unknown := Condition{Fact: "receivables.item.paid", Op: OpEq, Value: "true"}
	values := Facts{"assessment.score": Number(5)}
	cases := []struct {
		join Join
		cs   []Condition
		want State
	}{
		{And, []Condition{met, met}, Met},
		{And, []Condition{met, unknown}, Unknown},
		{And, []Condition{unknown, unmet}, Unmet},
		{Or, []Condition{unmet, unknown}, Unknown},
		{Or, []Condition{unknown, met}, Met},
		{Or, []Condition{unmet, unmet}, Unmet},
		{And, nil, Met},
		{Or, nil, Unmet},
	}
	for _, tc := range cases {
		out := Evaluate(Rule{Version: Version, When: Group{Join: tc.join, Conditions: tc.cs}}, r, values)
		if out.State != tc.want || len(out.Reasons) != len(tc.cs) {
			t.Errorf("%s %v: %+v want %s", tc.join, tc.cs, out, tc.want)
		}
	}
	// "documents received AND (deposit paid OR score >= 50)"
	rule := Rule{Version: Version, When: Group{Join: And,
		Conditions: []Condition{{Fact: "files.received.report", Op: OpPresent}},
		Groups:     []Group{{Join: Or, Conditions: []Condition{unknown, {Fact: "assessment.score", Op: OpGte, Value: "50"}}}},
	}}
	out := Evaluate(rule, r, Facts{"files.received.report": Text("doc-1"), "assessment.score": Number(70)})
	if !out.Met() || len(out.Reasons) != 3 || out.Reasons[1].Path != "when.groups[0].conditions[0]" || out.Reasons[1].State != Unknown {
		t.Fatalf("nested: %+v", out)
	}
	if out.Reasons[2].Value != "70" {
		t.Fatalf("reason keeps the value seen: %+v", out.Reasons[2])
	}
	if out := Evaluate(Rule{Version: Version, When: Group{Join: "xor", Conditions: []Condition{met}}}, r, values); out.State != Unknown {
		t.Fatalf("bad join: %+v", out)
	}
}

func TestLookupsCompose(t *testing.T) {
	r := registry(t)
	form, _ := NewRegistry(Fact{Key: "form.previous_school", Type: TypeText, Description: "Previous school"})
	both := Lookups{nil, r, form}
	if _, ok := both.Lookup("form.previous_school"); !ok {
		t.Fatal("form fact not found")
	}
	if p := Validate(All(Condition{Fact: "form.previous_school", Op: OpPresent}, Condition{Fact: "assessment.score", Op: OpPresent}), both, ""); len(p) != 0 {
		t.Fatal(p)
	}
	if !(Subject{Kind: "pipelines.entry", ID: "e1"}).Valid() || (Subject{Kind: "entry", ID: "e1"}).Valid() || (Subject{Kind: "pipelines.entry"}).Valid() {
		t.Fatal("subject validity")
	}
}
