package rules

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// Operator compares a fact with a condition's value.
type Operator string

// The operators are those of Workflow guards (core/contracts/workflow.go)
// without the workflow-only actor operator requester_can.
const (
	OpEq      Operator = "eq"
	OpNe      Operator = "ne"
	OpGt      Operator = "gt"
	OpGte     Operator = "gte"
	OpLt      Operator = "lt"
	OpLte     Operator = "lte"
	OpIn      Operator = "in"
	OpPresent Operator = "present"
	OpAbsent  Operator = "absent"
)

// Operators lists every operator in a stable order.
func Operators() []Operator {
	return []Operator{OpEq, OpNe, OpGt, OpGte, OpLt, OpLte, OpIn, OpPresent, OpAbsent}
}

// OperatorsFor lists the operators a fact type allows.
func OperatorsFor(t Type) []Operator {
	switch t {
	case TypeNumber, TypeDate:
		return Operators()
	case TypeText, TypeChoice:
		return []Operator{OpEq, OpNe, OpIn, OpPresent, OpAbsent}
	case TypeBool:
		return []Operator{OpEq, OpNe, OpPresent, OpAbsent}
	}
	return nil
}

// Join combines a group's members.
type Join string

const (
	// And is met when every member is met.
	And Join = "and"
	// Or is met when any member is met.
	Or Join = "or"
)

// Condition compares one fact. Value is the operand of eq, ne, gt, gte, lt
// and lte; Values the options of in; present and absent take neither.
type Condition struct {
	Fact   string   `json:"fact"`
	Op     Operator `json:"op"`
	Value  string   `json:"value,omitempty"`
	Values []string `json:"values,omitempty"`
}

// Group joins conditions and nested groups with and or or.
type Group struct {
	Join       Join        `json:"join"`
	Conditions []Condition `json:"conditions,omitempty"`
	Groups     []Group     `json:"groups,omitempty"`
}

// Version is the current version of the Rule JSON shape. A change to the
// shape bumps it; Parse accepts the versions it knows.
const Version = 1

// Limits on one rule, so a stored rule stays readable and cheap to evaluate.
const (
	MaxDepth      = 3   // nesting levels of groups, the top group included
	MaxConditions = 50  // conditions in the whole rule
	MaxValues     = 100 // options of one in condition
	MaxRuleBytes  = 64 << 10
)

// Rule is the stored, versioned form of a condition set:
//
//	{"version":1,"when":{"join":"and","conditions":[{"fact":"receivables.item.paid","op":"eq","value":"true"}]}}
//
// Version is the JSON shape's version, not the consumer's revision: a
// consumer that versions its rules keeps its own revision number beside
// the stored document.
type Rule struct {
	Version int   `json:"version"`
	When    Group `json:"when"`
}

// All is a rule whose conditions must all hold.
func All(conditions ...Condition) Rule {
	return Rule{Version: Version, When: Group{Join: And, Conditions: conditions}}
}

// AnyOf is a rule of which one condition must hold.
func AnyOf(conditions ...Condition) Rule {
	return Rule{Version: Version, When: Group{Join: Or, Conditions: conditions}}
}

// ErrInvalidJSON reports a rule document that cannot be read.
var ErrInvalidJSON = errors.New("the rule is not a valid rule document")

// Parse reads a stored rule strictly: unknown fields, trailing data, an
// unknown version and oversized documents are refused. It does not check
// facts or operators; call Validate for that.
func Parse(data []byte) (Rule, error) {
	if len(data) > MaxRuleBytes {
		return Rule{}, fmt.Errorf("%w: larger than %d bytes", ErrInvalidJSON, MaxRuleBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r Rule
	if err := dec.Decode(&r); err != nil {
		return Rule{}, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	if dec.More() {
		return Rule{}, fmt.Errorf("%w: trailing data", ErrInvalidJSON)
	}
	if r.Version != Version {
		return Rule{}, fmt.Errorf("%w: unknown version %d", ErrInvalidJSON, r.Version)
	}
	return r, nil
}

// Marshal writes the rule in its stored form.
func (r Rule) Marshal() ([]byte, error) {
	if r.Version == 0 {
		r.Version = Version
	}
	return json.Marshal(r)
}

// FactKeys lists the distinct facts the rule reads, in first-use order: what
// a consumer asks providers for, and which change events concern it.
func (r Rule) FactKeys() []string { return r.When.FactKeys() }

// FactKeys lists the distinct facts the group reads, in first-use order.
func (g Group) FactKeys() []string {
	var keys []string
	var walk func(Group)
	walk = func(g Group) {
		for _, c := range g.Conditions {
			if !slices.Contains(keys, c.Fact) {
				keys = append(keys, c.Fact)
			}
		}
		for _, sub := range g.Groups {
			walk(sub)
		}
	}
	walk(g)
	return keys
}

// Empty reports whether the group has no members.
func (g Group) Empty() bool { return len(g.Conditions) == 0 && len(g.Groups) == 0 }
