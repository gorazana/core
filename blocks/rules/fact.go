package rules

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Type is the kind of value a fact holds. It decides which operators a
// condition may use and how values compare.
type Type string

const (
	// TypeText compares as exact text: eq, ne, in, present, absent.
	TypeText Type = "text"
	// TypeNumber compares numerically: every operator.
	TypeNumber Type = "number"
	// TypeDate is a calendar date (YYYY-MM-DD) compared in order: every operator.
	TypeDate Type = "date"
	// TypeBool is "true" or "false": eq, ne, present, absent.
	TypeBool Type = "bool"
	// TypeChoice is one of the fact's Choices: eq, ne, in, present, absent.
	TypeChoice Type = "choice"
)

// Types lists the fact types in a stable order.
func Types() []Type { return []Type{TypeText, TypeNumber, TypeDate, TypeBool, TypeChoice} }

// Fact describes one registered fact. Key is "<module>.<noun>[.<attribute>…]"
// in lower snake case, owned by the module named first
// ("receivables.item.paid"). Description is a catalogue key or short text
// shown to administrators who build conditions. Subjects lists the subject
// kinds the fact can be read for ("pipelines.entry"); empty means any.
type Fact struct {
	Key         string   `json:"key"`
	Type        Type     `json:"type"`
	Description string   `json:"description"`
	Subjects    []string `json:"subjects,omitempty"`
	Choices     []string `json:"choices,omitempty"`
}

var (
	factKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z0-9_]+){1,4}$`)
	kindPattern    = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
)

// ValidFactKey reports whether key is a well-formed fact key.
func ValidFactKey(key string) bool { return len(key) <= 120 && factKeyPattern.MatchString(key) }

// Owner is the module named by a fact key (its first segment).
func Owner(key string) string {
	owner, _, _ := strings.Cut(key, ".")
	return owner
}

// Validate checks a fact definition.
func (f Fact) Validate() error {
	if !ValidFactKey(f.Key) {
		return fmt.Errorf("fact key %q must be <module>.<noun>[.<attribute>] in lower snake case", f.Key)
	}
	if !slices.Contains(Types(), f.Type) {
		return fmt.Errorf("fact %s: unknown type %q", f.Key, f.Type)
	}
	if strings.TrimSpace(f.Description) == "" {
		return fmt.Errorf("fact %s needs a description", f.Key)
	}
	for _, kind := range f.Subjects {
		if !kindPattern.MatchString(kind) {
			return fmt.Errorf("fact %s: subject kind %q must be <module>.<record>", f.Key, kind)
		}
	}
	if f.Type == TypeChoice {
		if len(f.Choices) == 0 {
			return fmt.Errorf("fact %s: a choice fact needs choices", f.Key)
		}
		seen := map[string]bool{}
		for _, c := range f.Choices {
			if c == "" || seen[c] {
				return fmt.Errorf("fact %s: choices must be distinct and not empty", f.Key)
			}
			seen[c] = true
		}
	} else if len(f.Choices) > 0 {
		return fmt.Errorf("fact %s: only choice facts have choices", f.Key)
	}
	return nil
}

// AppliesTo reports whether the fact can be read for a subject kind.
func (f Fact) AppliesTo(kind string) bool {
	return len(f.Subjects) == 0 || kind == "" || slices.Contains(f.Subjects, kind)
}

// Lookup finds fact definitions by key. A Registry is one; a consumer may
// compose it with facts it defines at run time (for example a form's
// fields) using Lookups.
type Lookup interface {
	Lookup(key string) (Fact, bool)
}

// Lookups searches each lookup in order.
type Lookups []Lookup

// Lookup returns the first definition found.
func (l Lookups) Lookup(key string) (Fact, bool) {
	for _, one := range l {
		if one == nil {
			continue
		}
		if f, ok := one.Lookup(key); ok {
			return f, true
		}
	}
	return Fact{}, false
}

// Registry is a catalogue of fact definitions with unique keys. Build it at
// boot; it is not safe for concurrent registration, and safe for
// concurrent reads once built.
type Registry struct {
	facts map[string]Fact
}

// NewRegistry builds a registry, refusing invalid or duplicate facts.
func NewRegistry(facts ...Fact) (*Registry, error) {
	r := &Registry{facts: map[string]Fact{}}
	for _, f := range facts {
		if err := r.Register(f); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// Register adds one fact.
func (r *Registry) Register(f Fact) error {
	if err := f.Validate(); err != nil {
		return err
	}
	if r.facts == nil {
		r.facts = map[string]Fact{}
	}
	if _, ok := r.facts[f.Key]; ok {
		return fmt.Errorf("fact %s is registered twice", f.Key)
	}
	f.Subjects = slices.Clone(f.Subjects)
	f.Choices = slices.Clone(f.Choices)
	r.facts[f.Key] = f
	return nil
}

// Lookup returns the definition of key.
func (r *Registry) Lookup(key string) (Fact, bool) {
	if r == nil {
		return Fact{}, false
	}
	f, ok := r.facts[key]
	return f, ok
}

// Facts lists every fact, sorted by key.
func (r *Registry) Facts() []Fact { return r.ForSubject("") }

// ForSubject lists the facts that can be read for a subject kind ("" for
// all), sorted by key: what a condition builder offers.
func (r *Registry) ForSubject(kind string) []Fact {
	if r == nil {
		return nil
	}
	out := make([]Fact, 0, len(r.facts))
	for _, f := range r.facts {
		if f.AppliesTo(kind) {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// Subject is what facts are read about: a record kind
// ("<module>.<record>", for example "pipelines.entry") and its ID.
type Subject struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// Valid reports whether the subject names a kind and an ID.
func (s Subject) Valid() bool {
	return kindPattern.MatchString(s.Kind) && s.ID != "" && len(s.ID) <= 128
}

// Value is one fact's value for a subject. Absent says the fact is known to
// have no value (no payment yet, an unanswered question); a fact the
// provider could not read is left out of Facts instead, which makes it
// unknown.
type Value struct {
	Text   string `json:"text,omitempty"`
	Absent bool   `json:"absent,omitempty"`
}

// Facts are the values read for one subject, by fact key.
type Facts map[string]Value

// Text is a text or choice value.
func Text(s string) Value { return Value{Text: s} }

// Number is a numeric value.
func Number(n float64) Value { return Value{Text: strconv.FormatFloat(n, 'f', -1, 64)} }

// Bool is a yes/no value.
func Bool(b bool) Value { return Value{Text: strconv.FormatBool(b)} }

// Date is a calendar date; the time of day and zone are dropped.
func Date(t time.Time) Value { return Value{Text: t.Format(DateLayout)} }

// Absent is a known empty value.
func Absent() Value { return Value{Absent: true} }

// DateLayout is the text form of date facts and date condition values.
const DateLayout = "2006-01-02"
