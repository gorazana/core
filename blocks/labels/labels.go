package labels

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	// ErrKey: not a "<module>.labels.<noun>" key.
	ErrKey = errors.New("labels: invalid label key")
	// ErrValue: a label setting that cannot be read.
	ErrValue = errors.New("labels: invalid label value")
)

// Section is the settings section every label key uses.
const Section = "labels"

// MaxForm bounds one word form, in characters.
const MaxForm = 80

var (
	keyPattern    = regexp.MustCompile(`^([a-z][a-z0-9_]*)\.labels\.([a-z][a-z0-9_]*)$`)
	localePattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z]{2})?$`)
)

// Key is the label key "<module>.labels.<noun>", which is both the tenant
// setting and the catalogue key prefix ("<key>.one", "<key>.other").
func Key(module, noun string) string { return module + "." + Section + "." + noun }

// ParseKey splits a label key into its module and noun.
func ParseKey(key string) (module, noun string, err error) {
	m := keyPattern.FindStringSubmatch(key)
	if m == nil {
		return "", "", fmt.Errorf("%w: %q", ErrKey, key)
	}
	return m[1], m[2], nil
}

// Forms are the word forms of a noun: One for a single thing, Other for
// any other count.
type Forms struct {
	One   string
	Other string
}

// Empty reports forms with no word.
func (f Forms) Empty() bool { return f.One == "" && f.Other == "" }

// Category is a plural category ("one" or "other"; the first version knows
// no others).
type Category string

const (
	One   Category = "one"
	Other Category = "other"
)

// PluralCategory chooses the form for count in a locale: French uses "one"
// for 0 and 1, English and the default for 1 only.
func PluralCategory(locale string, count int) Category {
	switch language(locale) {
	case "fr":
		if count == 0 || count == 1 || count == -1 {
			return One
		}
	default:
		if count == 1 || count == -1 {
			return One
		}
	}
	return Other
}

// For is the form for count in a locale.
func (f Forms) For(locale string, count int) string {
	if PluralCategory(locale, count) == One {
		return f.One
	}
	return f.Other
}

func language(locale string) string {
	lang, _, _ := strings.Cut(locale, "-")
	return strings.ToLower(lang)
}

// Placeholders filled by Apply.
const (
	PlaceholderOne   = "{noun}"
	PlaceholderOther = "{nouns}"
)

// Apply fills {noun} with the singular form and {nouns} with the plural.
// Other placeholders are left for the translator.
func Apply(text string, forms Forms) string {
	if !strings.Contains(text, "{noun") {
		return text
	}
	return strings.NewReplacer(PlaceholderOther, forms.Other, PlaceholderOne, forms.One).Replace(text)
}

// Value is a tenant's label setting: forms by locale. The locale "" holds
// forms for every language the setting does not name.
type Value map[string]Forms

// Forms returns the forms for a locale: the exact locale, its language,
// then the forms for every language.
func (v Value) Forms(locale string) (Forms, bool) {
	for _, candidate := range []string{locale, language(locale), ""} {
		if f, ok := v[candidate]; ok && !f.Empty() {
			return f, true
		}
	}
	return Forms{}, false
}

// Parse reads a label setting. The text lists forms by locale, separated by
// ";" or new lines: "en: Pupil | Pupils; fr: Élève | Élèves". A part
// without a locale ("Pupil | Pupils") applies to every language; a part
// with one form uses it for both. Empty text is an empty value. A word that
// itself holds ";", ":", "|" or a backslash escapes it with a backslash:
// `en: Gift Aid\: UK | Gift Aid\: UK`.
func Parse(text string) (Value, error) {
	value := Value{}
	text = strings.TrimSpace(text)
	if text == "" {
		return value, nil
	}
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > 2000 || strings.ContainsAny(text, escapedRunes) {
		return nil, ErrValue
	}
	text = escaper.Replace(text)
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return r == ';' || r == '\n' }) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		locale := ""
		if head, rest, ok := strings.Cut(part, ":"); ok {
			locale, part = strings.TrimSpace(head), rest
			if !localePattern.MatchString(locale) {
				return nil, fmt.Errorf("%w: locale %q", ErrValue, unescaper.Replace(locale))
			}
		}
		forms, err := parseForms(part)
		if err != nil {
			return nil, err
		}
		forms.One, forms.Other = unescaper.Replace(forms.One), unescaper.Replace(forms.Other)
		if _, dup := value[locale]; dup {
			return nil, fmt.Errorf("%w: locale %q twice", ErrValue, locale)
		}
		value[locale] = forms
	}
	return value, nil
}

// parseForms reads "One | Other" (or one form for both).
func parseForms(part string) (Forms, error) {
	one, other, _ := strings.Cut(part, "|")
	forms := Forms{One: clean(one), Other: clean(other)}
	if forms.Other == "" {
		forms.Other = forms.One
	}
	if forms.One == "" || strings.Contains(other, "|") {
		return Forms{}, fmt.Errorf("%w: %q", ErrValue, unescaper.Replace(part))
	}
	for _, form := range []string{forms.One, forms.Other} {
		if utf8.RuneCountInString(form) > MaxForm || strings.ContainsAny(form, "{}") {
			return Forms{}, fmt.Errorf("%w: %q", ErrValue, unescaper.Replace(form))
		}
	}
	return forms, nil
}

// Escapes: a backslash keeps the next ";", ":", "|" or backslash in the word.
// Parse swaps them for private-use runes while splitting.
const escapedRunes = "\ue000\ue001\ue002\ue003"

var (
	escaper   = strings.NewReplacer(`\\`, "\ue000", `\;`, "\ue001", `\:`, "\ue002", `\|`, "\ue003")
	unescaper = strings.NewReplacer("\ue000", `\`, "\ue001", ";", "\ue002", ":", "\ue003", "|")
	writer    = strings.NewReplacer(`\`, `\\`, ";", `\;`, ":", `\:`, "|", `\|`)
)

// clean trims a form and collapses inner spaces; control characters are
// dropped.
func clean(form string) string {
	form = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, form)
	return strings.Join(strings.Fields(form), " ")
}

// String is the canonical text of a value, every-language forms first, then
// locales in order.
func (v Value) String() string {
	locales := make([]string, 0, len(v))
	for locale := range v {
		locales = append(locales, locale)
	}
	sort.Strings(locales)
	parts := make([]string, 0, len(locales))
	for _, locale := range locales {
		f := v[locale]
		text := writer.Replace(f.One) + " | " + writer.Replace(f.Other)
		if locale != "" {
			text = locale + ": " + text
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, "; ")
}

// Normalise validates a label setting and returns its canonical text. It is
// the SettingDefinition.Normalise of every "<module>.labels.<noun>" setting.
func Normalise(text string) (string, error) {
	value, err := Parse(text)
	if err != nil {
		return "", err
	}
	return value.String(), nil
}

// Humanise is the last-resort forms of a noun key when neither the tenant
// nor any catalogue names it: "fee_payer" gives "Fee payer" / "Fee payers".
// Modules ship catalogue forms, so this shows only for a missing entry.
func Humanise(noun string) Forms {
	words := strings.ReplaceAll(noun, "_", " ")
	if words == "" {
		return Forms{}
	}
	r, size := utf8.DecodeRuneInString(words)
	one := string(unicode.ToUpper(r)) + words[size:]
	return Forms{One: one, Other: one + "s"}
}

// IsFormKey reports a catalogue key of a label's forms:
// "<module>.labels.<noun>.one" or "<module>.labels.<noun>.other".
func IsFormKey(key string) bool {
	for _, suffix := range []string{"." + string(One), "." + string(Other)} {
		if base, ok := strings.CutSuffix(key, suffix); ok {
			_, _, err := ParseKey(base)
			return err == nil
		}
	}
	return false
}
