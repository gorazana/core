package module

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gorazana/core/blocks/fields"
	"github.com/gorazana/core/blocks/rules"
	"github.com/gorazana/core/contracts/facts"
)

// fakeFacts is a synthetic receivables fact source.
type fakeFacts struct {
	asked [][]string
	err   error
}

func (f *fakeFacts) ReadFacts(_ context.Context, subject rules.Subject, keys []string) (rules.Facts, error) {
	f.asked = append(f.asked, keys)
	if f.err != nil {
		return nil, f.err
	}
	out := rules.Facts{"receivables.not_asked": rules.Bool(true)}
	for _, k := range keys {
		switch k {
		case "receivables.item.paid":
			out[k] = rules.Bool(subject.ID == "entry-paid")
		case "receivables.balance":
			out[k] = rules.Absent()
		}
	}
	return out, nil
}

func receivablesSource(p facts.RuleFacts) RuleFactSource {
	return RuleFactSource{Provider: p, ChangeEvents: []string{"receivables.payment.applied"}, Facts: []rules.Fact{
		{Key: "receivables.item.paid", Type: rules.TypeBool, Description: "receivables.facts.item_paid", Subjects: []string{"pipelines.entry"}},
		{Key: "receivables.balance", Type: rules.TypeNumber, Description: "receivables.facts.balance"},
	}}
}

func TestRuleFactsAreOwnedValidatedAndRead(t *testing.T) {
	provider := &fakeFacts{}
	r := New("core", "receivables", "assessment")
	r.RuleFacts("receivables", receivablesSource(provider))
	r.RuleFacts("assessment", RuleFactSource{Provider: facts.RuleFactsFunc(func(context.Context, rules.Subject, []string) (rules.Facts, error) {
		return nil, errors.New("store unavailable")
	}), Facts: []rules.Fact{{Key: "assessment.score", Type: rules.TypeNumber, Description: "assessment.facts.score"}}})
	reader, err := r.RuleFactReader()
	if err != nil {
		t.Fatal(err)
	}
	if got := len(reader.Facts("")); got != 3 {
		t.Fatalf("facts = %d", got)
	}
	if got := reader.Facts("services.participant"); len(got) != 2 {
		t.Fatalf("subject facts = %v", got)
	}
	if ev := reader.ChangeEvents("receivables.item.paid", "receivables.balance", "assessment.score"); len(ev) != 1 || ev[0] != "receivables.payment.applied" {
		t.Fatalf("events = %v", ev)
	}
	subject := rules.Subject{Kind: "pipelines.entry", ID: "entry-paid"}
	values, err := reader.Read(context.Background(), subject, []string{"receivables.item.paid", "receivables.item.paid", "intake.test.score", "assessment.score"})
	if err == nil || !strings.Contains(err.Error(), "assessment") {
		t.Fatalf("a failing source is reported: %v", err)
	}
	if len(values) != 1 || values["receivables.item.paid"] != rules.Bool(true) {
		t.Fatalf("values = %v (keys not asked are dropped)", values)
	}
	if len(provider.asked) != 1 || len(provider.asked[0]) != 1 {
		t.Fatalf("asked = %v", provider.asked)
	}
	// A fact registered for another subject kind is not read.
	if values, err := reader.Read(context.Background(), rules.Subject{Kind: "services.participant", ID: "p1"}, []string{"receivables.item.paid"}); err != nil || len(values) != 0 {
		t.Fatalf("other kind: %v %v", values, err)
	}
	if _, err := reader.Read(context.Background(), rules.Subject{Kind: "entry"}, nil); err == nil {
		t.Fatal("invalid subject accepted")
	}

	// "deposit paid AND form answered", with the consumer's own form fact.
	local, _ := rules.NewRegistry(rules.Fact{Key: "form.previous_school", Type: rules.TypeText, Description: "Previous school"})
	rule := rules.All(
		rules.Condition{Fact: "receivables.item.paid", Op: rules.OpEq, Value: "true"},
		rules.Condition{Fact: "form.previous_school", Op: rules.OpPresent},
	)
	out, err := reader.Evaluate(context.Background(), rule, subject, local, rules.Facts{"form.previous_school": rules.Text("Old School")})
	if err != nil || !out.Met() {
		t.Fatalf("evaluate: %+v %v", out, err)
	}
	out, _ = reader.Evaluate(context.Background(), rule, rules.Subject{Kind: "pipelines.entry", ID: "entry-unpaid"}, local, nil)
	if out.State != rules.Unmet {
		t.Fatalf("unpaid: %+v", out)
	}
	// The source fails: its facts are unknown, never met.
	out, err = reader.Evaluate(context.Background(), rules.All(rules.Condition{Fact: "assessment.score", Op: rules.OpGte, Value: "50"}), subject, nil, nil)
	if err == nil || out.State != rules.Unknown || out.Reasons[0].Code != rules.ReasonFactMissing {
		t.Fatalf("failing source: %+v %v", out, err)
	}
	// The source's module is not installed.
	out, _ = reader.Evaluate(context.Background(), rules.All(rules.Condition{Fact: "intake.test.score", Op: rules.OpGte, Value: "50"}), subject, nil, nil)
	if out.State != rules.Unknown || out.Reasons[0].Code != rules.ReasonUnavailable {
		t.Fatalf("not installed: %+v", out)
	}
}

func TestRuleFactRegistrationsAreRefused(t *testing.T) {
	provider := &fakeFacts{}
	for name, register := range map[string]func(*Registry){
		"another owner's fact": func(r *Registry) {
			s := receivablesSource(provider)
			s.Facts[0].Key = "fees.item.paid"
			r.RuleFacts("receivables", s)
		},
		"invalid fact": func(r *Registry) {
			s := receivablesSource(provider)
			s.Facts[0].Type = "money"
			r.RuleFacts("receivables", s)
		},
		"duplicate fact": func(r *Registry) {
			s := receivablesSource(provider)
			s.Facts[1] = s.Facts[0]
			r.RuleFacts("receivables", s)
		},
		"no provider": func(r *Registry) {
			s := receivablesSource(nil)
			r.RuleFacts("receivables", s)
		},
		"no facts": func(r *Registry) { r.RuleFacts("receivables", RuleFactSource{Provider: provider}) },
		"twice": func(r *Registry) {
			r.RuleFacts("receivables", receivablesSource(provider))
			r.RuleFacts("receivables", receivablesSource(provider))
		},
		"bad event": func(r *Registry) {
			s := receivablesSource(provider)
			s.ChangeEvents = []string{"paid"}
			r.RuleFacts("receivables", s)
		},
		"unknown owner": func(r *Registry) { r.RuleFacts("ledger", receivablesSource(provider)) },
	} {
		r := New("core", "receivables")
		register(r)
		if r.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The consumer seam: a module attaches custom fields to its own record
// type. "alpha.widget" is a fake record type.
func TestCustomFieldTargets(t *testing.T) {
	r := New("core", "alpha", "beta")
	r.CustomFields("alpha", fields.Target{Key: "alpha.widget", Label: "alpha.labels.widget"})
	r.CustomFields("beta", fields.Target{Key: "beta.gadget", Label: "beta.labels.gadget"})
	list, err := r.CustomFieldTargets()
	if err != nil || len(list) != 2 || list[0].Key != "alpha.widget" {
		t.Fatalf("targets = %v %v", list, err)
	}
	if target, ok := r.CustomFieldTarget("beta.gadget"); !ok || target.Owner() != "beta" {
		t.Fatal("lookup")
	}
	for name, register := range map[string]func(*Registry){
		"another owner's record": func(r *Registry) { r.CustomFields("alpha", fields.Target{Key: "beta.widget", Label: "x"}) },
		"invalid key":            func(r *Registry) { r.CustomFields("alpha", fields.Target{Key: "widget", Label: "x"}) },
		"no label":               func(r *Registry) { r.CustomFields("alpha", fields.Target{Key: "alpha.widget"}) },
		"duplicate": func(r *Registry) {
			r.CustomFields("alpha", fields.Target{Key: "alpha.widget", Label: "x"})
			r.CustomFields("alpha", fields.Target{Key: "alpha.widget", Label: "x"})
		},
	} {
		r := New("core", "alpha", "beta")
		register(r)
		if r.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
