package rules

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Problem codes reported by Validate. They are stable: consumers translate
// them and store them with setup checks.
const (
	ProblemVersion        = "version"          // unknown Rule.Version
	ProblemJoin           = "join"             // a group's join is not and/or
	ProblemEmptyGroup     = "empty_group"      // a group without members
	ProblemDepth          = "too_deep"         // groups nested deeper than MaxDepth
	ProblemTooMany        = "too_many"         // more than MaxConditions conditions
	ProblemFactRequired   = "fact_required"    // a condition without a fact
	ProblemFactUnknown    = "fact_unavailable" // no registered fact: its module is not installed
	ProblemSubject        = "subject"          // the fact cannot be read for the subject kind
	ProblemOperator       = "operator"         // unknown operator
	ProblemOperatorType   = "operator_type"    // the operator does not apply to the fact's type
	ProblemValueRequired  = "value_required"   // eq … lte without a value
	ProblemValueType      = "value_type"       // a value that is not of the fact's type
	ProblemValuesRequired = "values_required"  // in without options
	ProblemValueUnused    = "value_unused"     // a value where the operator takes none
)

// Problem is one reason a rule is not valid. Path locates the condition or
// group ("when.groups[0].conditions[1]").
type Problem struct {
	Path string `json:"path"`
	Fact string `json:"fact,omitempty"`
	Code string `json:"code"`
}

func (p Problem) Error() string {
	if p.Fact != "" {
		return fmt.Sprintf("%s (%s): %s", p.Path, p.Fact, p.Code)
	}
	return p.Path + ": " + p.Code
}

// Problems is the result of Validate; empty when the rule is valid.
type Problems []Problem

func (p Problems) Error() string {
	parts := make([]string, len(p))
	for i, one := range p {
		parts[i] = one.Error()
	}
	return "invalid rule: " + strings.Join(parts, "; ")
}

// Err returns nil when there are no problems.
func (p Problems) Err() error {
	if len(p) == 0 {
		return nil
	}
	return p
}

// OnlyUnavailable reports whether every problem is a missing fact source,
// which setup screens flag ("source not installed") instead of refusing.
func (p Problems) OnlyUnavailable() bool {
	for _, one := range p {
		if one.Code != ProblemFactUnknown {
			return false
		}
	}
	return len(p) > 0
}

// Validate checks a rule against the registered facts for a subject kind
// ("" skips the subject check). It reports every problem it finds.
func Validate(r Rule, facts Lookup, subjectKind string) Problems {
	var out Problems
	if r.Version != Version {
		out = append(out, Problem{Path: "version", Code: ProblemVersion})
	}
	count := 0
	out = append(out, validateGroup(r.When, "when", 1, facts, subjectKind, &count)...)
	if count > MaxConditions {
		out = append(out, Problem{Path: "when", Code: ProblemTooMany})
	}
	return out
}

// ValidateGroup checks one group the way Validate checks a rule's.
func ValidateGroup(g Group, facts Lookup, subjectKind string) Problems {
	count := 0
	out := validateGroup(g, "when", 1, facts, subjectKind, &count)
	if count > MaxConditions {
		out = append(out, Problem{Path: "when", Code: ProblemTooMany})
	}
	return out
}

func validateGroup(g Group, path string, depth int, facts Lookup, kind string, count *int) Problems {
	var out Problems
	if depth > MaxDepth {
		return Problems{{Path: path, Code: ProblemDepth}}
	}
	if g.Join != And && g.Join != Or {
		out = append(out, Problem{Path: path, Code: ProblemJoin})
	}
	if g.Empty() {
		out = append(out, Problem{Path: path, Code: ProblemEmptyGroup})
	}
	for i, c := range g.Conditions {
		*count++
		out = append(out, validateCondition(c, fmt.Sprintf("%s.conditions[%d]", path, i), facts, kind)...)
	}
	for i, sub := range g.Groups {
		out = append(out, validateGroup(sub, fmt.Sprintf("%s.groups[%d]", path, i), depth+1, facts, kind, count)...)
	}
	return out
}

func validateCondition(c Condition, path string, facts Lookup, kind string) Problems {
	problem := func(code string) Problems { return Problems{{Path: path, Fact: c.Fact, Code: code}} }
	if strings.TrimSpace(c.Fact) == "" {
		return problem(ProblemFactRequired)
	}
	if !slices.Contains(Operators(), c.Op) {
		return problem(ProblemOperator)
	}
	var fact Fact
	var ok bool
	if facts != nil {
		fact, ok = facts.Lookup(c.Fact)
	}
	if !ok {
		return problem(ProblemFactUnknown)
	}
	if !fact.AppliesTo(kind) {
		return problem(ProblemSubject)
	}
	if !slices.Contains(OperatorsFor(fact.Type), c.Op) {
		return problem(ProblemOperatorType)
	}
	switch c.Op {
	case OpPresent, OpAbsent:
		if c.Value != "" || len(c.Values) > 0 {
			return problem(ProblemValueUnused)
		}
	case OpIn:
		if c.Value != "" {
			return problem(ProblemValueUnused)
		}
		if len(c.Values) == 0 || len(c.Values) > MaxValues {
			return problem(ProblemValuesRequired)
		}
		for _, v := range c.Values {
			if !validValue(fact, v) {
				return problem(ProblemValueType)
			}
		}
	default:
		if len(c.Values) > 0 {
			return problem(ProblemValueUnused)
		}
		if c.Value == "" {
			return problem(ProblemValueRequired)
		}
		if !validValue(fact, c.Value) {
			return problem(ProblemValueType)
		}
	}
	return nil
}

// validValue reports whether text is a value of the fact's type.
func validValue(f Fact, text string) bool {
	_, ok := parse(f.Type, f.Choices, text)
	return ok
}

// parsed is a comparable form of a value: a number, a date or text.
type parsed struct {
	number float64
	text   string
}

func parse(t Type, choices []string, text string) (parsed, bool) {
	switch t {
	case TypeNumber:
		n, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		return parsed{number: n}, err == nil
	case TypeDate:
		d, err := time.Parse(DateLayout, strings.TrimSpace(text))
		return parsed{number: float64(d.Unix())}, err == nil
	case TypeBool:
		return parsed{text: text}, text == "true" || text == "false"
	case TypeChoice:
		return parsed{text: text}, slices.Contains(choices, text)
	case TypeText:
		return parsed{text: text}, utf8.RuneCountInString(text) <= 500
	}
	return parsed{}, false
}
