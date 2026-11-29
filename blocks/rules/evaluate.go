package rules

import (
	"fmt"
	"slices"
)

// State is the result of a condition, a group or a rule.
type State string

const (
	// Met: the condition holds on the facts read.
	Met State = "met"
	// Unmet: the condition does not hold.
	Unmet State = "unmet"
	// Unknown: a fact could not be read, its source is not installed, or
	// the stored condition is not valid. Unknown never counts as met;
	// consumers decide whether a person may override it.
	Unknown State = "unknown"
)

// Reason codes of a condition result.
const (
	ReasonMet         = "met"
	ReasonUnmet       = "unmet"
	ReasonFactMissing = "fact_missing"     // the provider gave no value for the fact
	ReasonUnavailable = "fact_unavailable" // the fact is not registered: its module is not installed
	ReasonValueType   = "value_type"       // the fact's value is not of its declared type
	ReasonInvalid     = "invalid"          // the condition is not valid for the fact
)

// Reason explains one condition's result. Path locates it as in Problem;
// Value is the fact value it saw (empty when absent or unknown), so a
// consumer can snapshot "fact keys and states" without re-reading.
type Reason struct {
	Path   string   `json:"path"`
	Fact   string   `json:"fact"`
	Op     Operator `json:"op"`
	State  State    `json:"state"`
	Code   string   `json:"code"`
	Value  string   `json:"value,omitempty"`
	Absent bool     `json:"absent,omitempty"`
}

// Outcome is a rule's result with the reason for each condition, in the
// order the conditions appear.
type Outcome struct {
	State   State    `json:"state"`
	Reasons []Reason `json:"reasons"`
}

// Met reports whether the rule holds.
func (o Outcome) Met() bool { return o.State == Met }

// Evaluate runs a rule on the facts read for one subject. facts describes
// the registered facts (types and choices); values holds what the
// providers returned. Groups use three-valued logic: an and group is unmet
// when any member is unmet, else unknown when any is unknown, else met; an
// or group is met when any member is met, else unknown when any is unknown,
// else unmet. An empty and group is met and an empty or group unmet.
// Evaluate never fails: what it cannot judge is unknown.
func Evaluate(r Rule, facts Lookup, values Facts) Outcome {
	if r.Version != Version {
		return Outcome{State: Unknown, Reasons: []Reason{{Path: "version", State: Unknown, Code: ReasonInvalid}}}
	}
	return EvaluateGroup(r.When, facts, values)
}

// EvaluateGroup runs one group the way Evaluate runs a rule.
func EvaluateGroup(g Group, facts Lookup, values Facts) Outcome {
	var reasons []Reason
	state := evalGroup(g, "when", 1, facts, values, &reasons)
	return Outcome{State: state, Reasons: reasons}
}

func evalGroup(g Group, path string, depth int, facts Lookup, values Facts, reasons *[]Reason) State {
	if depth > MaxDepth || (g.Join != And && g.Join != Or) {
		*reasons = append(*reasons, Reason{Path: path, State: Unknown, Code: ReasonInvalid})
		return Unknown
	}
	var states []State
	for i, c := range g.Conditions {
		reason := evalCondition(c, fmt.Sprintf("%s.conditions[%d]", path, i), facts, values)
		*reasons = append(*reasons, reason)
		states = append(states, reason.State)
	}
	for i, sub := range g.Groups {
		states = append(states, evalGroup(sub, fmt.Sprintf("%s.groups[%d]", path, i), depth+1, facts, values, reasons))
	}
	return combine(g.Join, states)
}

func combine(join Join, states []State) State {
	decisive, otherwise := Unmet, Met // and
	if join == Or {
		decisive, otherwise = Met, Unmet
	}
	if slices.Contains(states, decisive) {
		return decisive
	}
	if slices.Contains(states, Unknown) {
		return Unknown
	}
	return otherwise
}

func evalCondition(c Condition, path string, facts Lookup, values Facts) Reason {
	reason := Reason{Path: path, Fact: c.Fact, Op: c.Op}
	result := func(state State, code string) Reason {
		reason.State, reason.Code = state, code
		return reason
	}
	var fact Fact
	var ok bool
	if facts != nil {
		fact, ok = facts.Lookup(c.Fact)
	}
	if !ok {
		return result(Unknown, ReasonUnavailable)
	}
	if problems := validateCondition(c, path, facts, ""); len(problems) > 0 {
		return result(Unknown, ReasonInvalid)
	}
	value, read := values[c.Fact]
	if !read {
		return result(Unknown, ReasonFactMissing)
	}
	reason.Value, reason.Absent = value.Text, value.Absent
	if value.Absent || value.Text == "" {
		reason.Value, reason.Absent = "", true
		switch c.Op {
		case OpAbsent, OpNe:
			return result(Met, ReasonMet)
		}
		return result(Unmet, ReasonUnmet)
	}
	have, ok := parse(fact.Type, fact.Choices, value.Text)
	if !ok {
		return result(Unknown, ReasonValueType)
	}
	holds := false
	switch c.Op {
	case OpPresent:
		holds = true
	case OpAbsent:
		holds = false
	case OpIn:
		for _, option := range c.Values {
			want, _ := parse(fact.Type, fact.Choices, option)
			if compare(fact.Type, have, want) == 0 {
				holds = true
				break
			}
		}
	default:
		want, _ := parse(fact.Type, fact.Choices, c.Value)
		cmp := compare(fact.Type, have, want)
		switch c.Op {
		case OpEq:
			holds = cmp == 0
		case OpNe:
			holds = cmp != 0
		case OpGt:
			holds = cmp > 0
		case OpGte:
			holds = cmp >= 0
		case OpLt:
			holds = cmp < 0
		case OpLte:
			holds = cmp <= 0
		}
	}
	if holds {
		return result(Met, ReasonMet)
	}
	return result(Unmet, ReasonUnmet)
}

func compare(t Type, a, b parsed) int {
	if t == TypeNumber || t == TypeDate {
		switch {
		case a.number < b.number:
			return -1
		case a.number > b.number:
			return 1
		}
		return 0
	}
	switch {
	case a.text < b.text:
		return -1
	case a.text > b.text:
		return 1
	}
	return 0
}
