package fields

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gorazana/core/blocks/rules"
)

// Values are answers by field key, in their stored text form.
type Values map[string]string

// Errors are answer problems by field key. Codes: required, too_long,
// email, phone, number, date, choice, yesno, min, max.
type Errors map[string]string

// Answer error codes.
const (
	ErrRequired = "required"
	ErrTooLong  = "too_long"
	ErrEmail    = "email"
	ErrPhone    = "phone"
	ErrNumber   = "number"
	ErrDate     = "date"
	ErrChoice   = "choice"
	ErrYesNo    = "yesno"
	ErrMin      = "min"
	ErrMax      = "max"
)

// CleanValue normalises one answer for its field, or returns an error code.
// An empty answer is "" with no error (Clean decides whether it is
// required).
func (field Field) CleanValue(value string) (string, string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", ""
	}
	limit := maxAnswerLength
	if field.Type == TypeText {
		limit = DefaultMaxText
		if field.MaxLength > 0 {
			limit = field.MaxLength
		}
	}
	if utf8.RuneCountInString(value) > limit {
		return "", ErrTooLong
	}
	switch field.Type {
	case TypeEmail:
		at := strings.Index(value, "@")
		if at < 1 || at == len(value)-1 || strings.ContainsAny(value, " \t\r\n") || len(value) > 254 {
			return "", ErrEmail
		}
		return strings.ToLower(value), ""
	case TypePhone:
		digits := 0
		for _, r := range value {
			if r >= '0' && r <= '9' {
				digits++
			} else if !strings.ContainsRune("+ ()-.", r) {
				return "", ErrPhone
			}
		}
		if digits < 3 || digits > 20 {
			return "", ErrPhone
		}
	case TypeNumber:
		n, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return "", ErrNumber
		}
		if field.Min != nil && n < *field.Min {
			return "", ErrMin
		}
		if field.Max != nil && n > *field.Max {
			return "", ErrMax
		}
		return strconv.FormatFloat(n, 'f', -1, 64), ""
	case TypeDate:
		if _, err := time.Parse(rules.DateLayout, value); err != nil {
			return "", ErrDate
		}
	case TypeYesNo:
		if value != "yes" && value != "no" {
			return "", ErrYesNo
		}
	case TypeChoice:
		for _, c := range field.Choices {
			if c.Value == value {
				return value, ""
			}
		}
		return "", ErrChoice
	case TypeText:
		if strings.ContainsRune(value, 0) {
			return "", ErrTooLong
		}
	}
	return value, ""
}

// Clean validates submitted answers for an audience. It considers only the
// fields the audience may see, in layout order; input for other keys is
// ignored, so a respondent cannot write staff or unknown fields. A field
// hidden by its ShowWhen (or its section's) is not required and its answer
// is cleared. The result holds an entry, possibly "" (no answer), for every
// field the audience may see: the caller stores those and leaves every
// other stored answer as it is.
func (f Form) Clean(input map[string]string, a Audience) (Values, Errors) {
	out, errs := Values{}, Errors{}
	shown := Values{} // answers visible so far, for ShowWhen
	for _, s := range f.Sections {
		sectionShown := f.shows(s.ShowWhen, shown)
		for _, key := range s.Fields {
			field, ok := f.Field(key)
			if !ok || !f.CanSee(key, a) {
				continue
			}
			if !sectionShown || !f.shows(field.ShowWhen, shown) {
				out[key] = ""
				continue
			}
			value, code := field.CleanValue(input[key])
			if code == "" && value == "" && field.Required {
				code = ErrRequired
			}
			if code != "" {
				errs[key] = code
				continue
			}
			out[key] = value
			shown[key] = value
		}
	}
	if len(errs) == 0 {
		errs = nil
	}
	return out, errs
}

// Visible lists the keys an audience sees for the given answers, in layout
// order: what a renderer shows after the respondent's last change.
func (f Form) Visible(values Values, a Audience) []string {
	var out []string
	shown := Values{}
	for _, s := range f.Sections {
		if !f.shows(s.ShowWhen, shown) {
			continue
		}
		for _, key := range s.Fields {
			field, ok := f.Field(key)
			if !ok || !f.CanSee(key, a) || !f.shows(field.ShowWhen, shown) {
				continue
			}
			out = append(out, key)
			shown[key] = values[key]
		}
	}
	return out
}

func (f Form) shows(g *rules.Group, shown Values) bool {
	if g == nil {
		return true
	}
	lookup, _ := rules.NewRegistry(f.Facts()...)
	return rules.EvaluateGroup(*g, lookup, f.FactValues(shown)).Met()
}

// fact is the rule fact for one field's answers; encrypted answers are
// never facts.
func (f Form) fact(field Field) (rules.Fact, bool) {
	if f.IsEncrypted(field.Key) {
		return rules.Fact{}, false
	}
	fact := rules.Fact{Key: FactPrefix + field.Key, Description: field.Label}
	switch field.Type {
	case TypeNumber:
		fact.Type = rules.TypeNumber
	case TypeDate:
		fact.Type = rules.TypeDate
	case TypeYesNo:
		fact.Type = rules.TypeBool
	case TypeChoice:
		fact.Type = rules.TypeChoice
		for _, c := range field.Choices {
			fact.Choices = append(fact.Choices, c.Value)
		}
	default:
		fact.Type = rules.TypeText
	}
	return fact, true
}

// Facts are the rule facts "form.<key>" of the form's answers that are not
// encrypted. A consumer registers them for its own rules (pipelines'
// "form field value" condition type).
func (f Form) Facts() []rules.Fact {
	var out []rules.Fact
	for _, field := range f.Ordered() {
		if fact, ok := f.fact(field); ok {
			out = append(out, fact)
		}
	}
	return out
}

// FactValues turns stored answers into fact values for Facts: an
// unanswered field is a known absent value; yes/no answers become true or
// false.
func (f Form) FactValues(values Values) rules.Facts {
	out := rules.Facts{}
	for _, field := range f.Fields {
		if f.IsEncrypted(field.Key) {
			continue
		}
		value := values[field.Key]
		switch {
		case value == "":
			out[FactPrefix+field.Key] = rules.Absent()
		case field.Type == TypeYesNo:
			out[FactPrefix+field.Key] = rules.Bool(value == "yes")
		default:
			out[FactPrefix+field.Key] = rules.Text(value)
		}
	}
	return out
}
