package fields

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gorazana/core/blocks/rules"
)

// Problem codes reported by Validate.
const (
	ProblemVersion      = "version"
	ProblemTooMany      = "too_many"
	ProblemKey          = "key"             // missing or malformed key
	ProblemDuplicate    = "duplicate"       // a key used twice
	ProblemLabel        = "label"           // missing or too long label or title
	ProblemHelp         = "help"            // help too long
	ProblemType         = "type"            // unknown field type
	ProblemChoices      = "choices"         // choice field without valid, distinct choices; or choices on another type
	ProblemLength       = "max_length"      // max length out of range or on a non-text field
	ProblemRange        = "range"           // min/max on a non-number field, or min above max
	ProblemSection      = "section"         // a section without fields, or naming an unknown field
	ProblemPlacement    = "placement"       // a field in no section, or in more than one
	ProblemShowWhen     = "show_when"       // a condition that is not valid over earlier, readable answers
	ProblemRequiredHide = "required_hidden" // reserved: a required field that respondents cannot see is allowed
)

// Problem is one reason a form is not valid.
type Problem struct {
	Path string `json:"path"`
	Code string `json:"code"`
	// Detail is the rule problem behind a show_when code.
	Detail string `json:"detail,omitempty"`
}

func (p Problem) Error() string {
	if p.Detail != "" {
		return fmt.Sprintf("%s: %s (%s)", p.Path, p.Code, p.Detail)
	}
	return p.Path + ": " + p.Code
}

// Problems is the result of Validate; empty when the form is valid.
type Problems []Problem

func (p Problems) Error() string {
	parts := make([]string, len(p))
	for i, one := range p {
		parts[i] = one.Error()
	}
	return "invalid form: " + strings.Join(parts, "; ")
}

// Err returns nil when there are no problems.
func (p Problems) Err() error {
	if len(p) == 0 {
		return nil
	}
	return p
}

// Validate checks the form's own rules and reports every problem.
func (f Form) Validate() Problems {
	var out Problems
	add := func(path, code string) { out = append(out, Problem{Path: path, Code: code}) }
	if f.Version != Version {
		add("version", ProblemVersion)
	}
	if len(f.Fields) > MaxFields || len(f.Sections) > MaxSections {
		add("form", ProblemTooMany)
	}
	keys := map[string]bool{}
	for i, field := range f.Fields {
		path := fmt.Sprintf("fields[%d]", i)
		if !keyPattern.MatchString(field.Key) {
			add(path, ProblemKey)
		} else if keys[field.Key] {
			add(path, ProblemDuplicate)
		}
		keys[field.Key] = true
		if strings.TrimSpace(field.Label) == "" || tooLong(field.Label, MaxLabel) {
			add(path, ProblemLabel)
		}
		if tooLong(field.Help, MaxHelp) {
			add(path, ProblemHelp)
		}
		if !slices.Contains(Types(), field.Type) {
			add(path, ProblemType)
		}
		if field.Type == TypeChoice {
			if !validChoices(field.Choices) {
				add(path, ProblemChoices)
			}
		} else if len(field.Choices) > 0 {
			add(path, ProblemChoices)
		}
		if field.MaxLength != 0 && (field.Type != TypeText || field.MaxLength < 1 || field.MaxLength > MaxTextLength) {
			add(path, ProblemLength)
		}
		if (field.Min != nil || field.Max != nil) && field.Type != TypeNumber {
			add(path, ProblemRange)
		} else if field.Min != nil && field.Max != nil && *field.Min > *field.Max {
			add(path, ProblemRange)
		}
	}
	placed := map[string]int{}
	sectionKeys := map[string]bool{}
	for i, s := range f.Sections {
		path := fmt.Sprintf("sections[%d]", i)
		if !keyPattern.MatchString(s.Key) {
			add(path, ProblemKey)
		} else if sectionKeys[s.Key] {
			add(path, ProblemDuplicate)
		}
		sectionKeys[s.Key] = true
		if strings.TrimSpace(s.Title) == "" || tooLong(s.Title, MaxLabel) {
			add(path, ProblemLabel)
		}
		if tooLong(s.Help, MaxHelp) {
			add(path, ProblemHelp)
		}
		if len(s.Fields) == 0 {
			add(path, ProblemSection)
		}
		for _, key := range s.Fields {
			if !keys[key] {
				add(path, ProblemSection)
				continue
			}
			placed[key]++
		}
	}
	for i, field := range f.Fields {
		if keys[field.Key] && placed[field.Key] != 1 {
			add(fmt.Sprintf("fields[%d]", i), ProblemPlacement)
		}
	}
	if len(out) == 0 {
		out = append(out, f.validateShowWhen()...)
	}
	return out
}

func validChoices(choices []Choice) bool {
	if len(choices) == 0 || len(choices) > MaxChoices {
		return false
	}
	seen := map[string]bool{}
	for _, c := range choices {
		if !choiceKey.MatchString(c.Value) || seen[c.Value] || strings.TrimSpace(c.Label) == "" || tooLong(c.Label, MaxLabel) {
			return false
		}
		seen[c.Value] = true
	}
	return true
}

// validateShowWhen checks each condition against the answers that come
// before it in layout order and that may be read as facts (encrypted
// answers never are). This also rules out cycles.
func (f Form) validateShowWhen() Problems {
	var out Problems
	earlier, _ := rules.NewRegistry()
	check := func(path string, g *rules.Group) {
		if g == nil {
			return
		}
		for _, p := range rules.ValidateGroup(*g, earlier, "") {
			out = append(out, Problem{Path: path + ".show_when", Code: ProblemShowWhen, Detail: p.Path + " " + p.Code})
		}
	}
	for i, s := range f.Sections {
		check(fmt.Sprintf("sections[%d]", i), s.ShowWhen)
		for _, key := range s.Fields {
			field, _ := f.Field(key)
			check(fmt.Sprintf("fields[%d]", f.index(key)), field.ShowWhen)
			if fact, ok := f.fact(field); ok {
				_ = earlier.Register(fact)
			}
		}
	}
	return out
}

func (f Form) index(key string) int {
	return slices.IndexFunc(f.Fields, func(x Field) bool { return x.Key == key })
}
