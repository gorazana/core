package fields

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gorazana/core/blocks/rules"
)

// Type is a field's kind of answer.
type Type string

const (
	TypeText   Type = "text"
	TypeEmail  Type = "email"
	TypePhone  Type = "phone"
	TypeNumber Type = "number"
	TypeDate   Type = "date"   // YYYY-MM-DD
	TypeChoice Type = "choice" // one of Choices
	TypeYesNo  Type = "yesno"  // "yes" or "no"
)

// Types lists the field types in a stable order (the editor's order).
func Types() []Type {
	return []Type{TypeText, TypeEmail, TypePhone, TypeNumber, TypeDate, TypeChoice, TypeYesNo}
}

// Choice is one option of a choice field. Value is stored; Label is shown.
type Choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Field is one question. Key is stored with each answer and never changes
// once answers exist.
//
// Who sees it: Public fields are asked on public and signed-link forms (the
// respondent answers them). Every field is shown to staff who may see the
// record, except Restricted ones, which only a reader with the consumer's
// restricted permission sees (each such read is audited by the consumer).
// Sensitive and Restricted answers are stored encrypted.
//
// ShowWhen shows the field only when a condition over earlier answers
// holds (facts "form.<key>"); a hidden field is not required and its
// answer is dropped.
type Field struct {
	Key        string       `json:"key"`
	Type       Type         `json:"type"`
	Label      string       `json:"label"`
	Help       string       `json:"help,omitempty"`
	Required   bool         `json:"required,omitempty"`
	Public     bool         `json:"public,omitempty"`
	Restricted bool         `json:"restricted,omitempty"`
	Sensitive  bool         `json:"sensitive,omitempty"`
	Choices    []Choice     `json:"choices,omitempty"`
	MaxLength  int          `json:"max_length,omitempty"`
	Min        *float64     `json:"min,omitempty"`
	Max        *float64     `json:"max,omitempty"`
	ShowWhen   *rules.Group `json:"show_when,omitempty"`
}

// Section groups fields under a title, in order. A Restricted section makes
// each of its fields restricted. ShowWhen works as on a field.
type Section struct {
	Key        string       `json:"key"`
	Title      string       `json:"title"`
	Help       string       `json:"help,omitempty"`
	Restricted bool         `json:"restricted,omitempty"`
	Fields     []string     `json:"fields"`
	ShowWhen   *rules.Group `json:"show_when,omitempty"`
}

// Version is the current version of the Form JSON shape.
const Version = 1

// Limits of one form.
const (
	MaxFields       = 200
	MaxSections     = 30
	MaxChoices      = 100
	MaxLabel        = 120
	MaxHelp         = 500
	MaxTextLength   = 5000
	DefaultMaxText  = 500
	MaxFormBytes    = 256 << 10
	FactPrefix      = "form."
	keyPatternText  = `^[a-z][a-z0-9_]{0,39}$`
	choicePattern   = `^[a-z0-9][a-z0-9_-]{0,59}$`
	targetPattern   = `^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`
	maxAnswerLength = MaxTextLength
)

var (
	keyPattern    = regexp.MustCompile(keyPatternText)
	choiceKey     = regexp.MustCompile(choicePattern)
	targetKeyText = regexp.MustCompile(targetPattern)
)

// Form is the stored, versioned shape of a set of custom fields and their
// layout:
//
//	{"version":1,"fields":[{"key":"previous_school","type":"text","label":"Previous school","public":true}],
//	 "sections":[{"key":"history","title":"History","fields":["previous_school"]}]}
//
// Version is the JSON shape's version; consumers keep the form's revision
// beside it (core/fieldstore does).
type Form struct {
	Version  int       `json:"version"`
	Fields   []Field   `json:"fields"`
	Sections []Section `json:"sections"`
}

// ErrInvalidJSON reports a form document that cannot be read.
var ErrInvalidJSON = errors.New("the form is not a valid form document")

// Parse reads a stored form strictly (unknown fields, trailing data, an
// unknown version and oversized documents are refused). Call Validate for
// the form's own rules.
func Parse(data []byte) (Form, error) {
	if len(data) > MaxFormBytes {
		return Form{}, fmt.Errorf("%w: larger than %d bytes", ErrInvalidJSON, MaxFormBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var f Form
	if err := dec.Decode(&f); err != nil {
		return Form{}, fmt.Errorf("%w: %v", ErrInvalidJSON, err)
	}
	if dec.More() {
		return Form{}, fmt.Errorf("%w: trailing data", ErrInvalidJSON)
	}
	if f.Version != Version {
		return Form{}, fmt.Errorf("%w: unknown version %d", ErrInvalidJSON, f.Version)
	}
	return f, nil
}

// Marshal writes the form in its stored form.
func (f Form) Marshal() ([]byte, error) {
	if f.Version == 0 {
		f.Version = Version
	}
	return json.Marshal(f)
}

// Field returns the field with key.
func (f Form) Field(key string) (Field, bool) {
	for _, one := range f.Fields {
		if one.Key == key {
			return one, true
		}
	}
	return Field{}, false
}

// section returns the section holding key.
func (f Form) section(key string) (Section, bool) {
	for _, s := range f.Sections {
		if slices.Contains(s.Fields, key) {
			return s, true
		}
	}
	return Section{}, false
}

// Ordered lists the fields in layout order (section by section).
func (f Form) Ordered() []Field {
	out := make([]Field, 0, len(f.Fields))
	for _, s := range f.Sections {
		for _, key := range s.Fields {
			if field, ok := f.Field(key); ok {
				out = append(out, field)
			}
		}
	}
	return out
}

// IsRestricted reports whether only restricted readers see key's answers.
func (f Form) IsRestricted(key string) bool {
	field, ok := f.Field(key)
	if !ok {
		return false
	}
	s, _ := f.section(key)
	return field.Restricted || s.Restricted
}

// IsEncrypted reports whether key's answers are stored encrypted: every
// sensitive or restricted field.
func (f Form) IsEncrypted(key string) bool {
	field, ok := f.Field(key)
	return ok && (field.Sensitive || f.IsRestricted(key))
}

// Audience is who reads or answers a form.
type Audience string

const (
	// Respondent: the person answering a public or signed-link form. Sees
	// and answers Public fields only.
	Respondent Audience = "respondent"
	// Staff: a signed-in person who may see the record. Sees every field
	// except restricted ones.
	Staff Audience = "staff"
	// RestrictedReader: staff who also hold the consumer's restricted
	// permission. Sees every field.
	RestrictedReader Audience = "restricted"
)

// ValidAudience reports whether a is an audience.
func ValidAudience(a Audience) bool { return a == Respondent || a == Staff || a == RestrictedReader }

// CanSee reports whether an audience may read and answer key.
func (f Form) CanSee(key string, a Audience) bool {
	field, ok := f.Field(key)
	if !ok {
		return false
	}
	switch a {
	case Respondent:
		return field.Public
	case Staff:
		return !f.IsRestricted(key)
	case RestrictedReader:
		return true
	}
	return false
}

// ForAudience is the form as one audience may see it: the fields it may
// see, and the sections that still hold any. It is what a renderer gets.
func (f Form) ForAudience(a Audience) Form {
	out := Form{Version: f.Version}
	for _, field := range f.Fields {
		if f.CanSee(field.Key, a) {
			out.Fields = append(out.Fields, field)
		}
	}
	for _, s := range f.Sections {
		kept := s
		kept.Fields = nil
		for _, key := range s.Fields {
			if f.CanSee(key, a) {
				kept.Fields = append(kept.Fields, key)
			}
		}
		if len(kept.Fields) > 0 {
			out.Sections = append(out.Sections, kept)
		}
	}
	return out
}

// Target is a record type that carries custom fields, declared by its
// owning module through core/module CustomFields. Key is
// "<module>.<record>" ("people.worker"); Label is a catalogue key of the
// owner naming the record type for administrators.
type Target struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Owner is the module that owns the record type.
func (t Target) Owner() string {
	owner, _, _ := strings.Cut(t.Key, ".")
	return owner
}

// Validate checks a target.
func (t Target) Validate() error {
	if !targetKeyText.MatchString(t.Key) || len(t.Key) > 80 {
		return fmt.Errorf("custom-field target %q must be <module>.<record>", t.Key)
	}
	if strings.TrimSpace(t.Label) == "" {
		return fmt.Errorf("custom-field target %s needs a label", t.Key)
	}
	return nil
}

func tooLong(s string, n int) bool { return utf8.RuneCountInString(s) > n }
