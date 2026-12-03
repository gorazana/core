package settings

import (
	"strings"
	"testing"

	"github.com/gorazana/core/kernel/errs"
)

func TestLengthValidatesTrimmedUnicodeCodePoints(t *testing.T) {
	more := "core.settings.length"
	wrong := "core.settings.type_mismatch"
	for _, tc := range []struct {
		name                string
		value               any
		label, defaultBound string
	}{
		{"forty ASCII", strings.Repeat("a", 40), "", ""},
		{"forty-one ASCII", strings.Repeat("a", 41), more, ""},
		{"forty accents", strings.Repeat("é", 40), "", ""},
		{"forty-one accents", strings.Repeat("é", 41), more, ""},
		{"four-byte characters", strings.Repeat("😀", 40), "", ""},
		{"forty combining code points", strings.Repeat("e\u0301", 20), "", ""},
		{"forty-two combining code points", strings.Repeat("e\u0301", 21), more, ""},
		{"surrounding whitespace", "  " + strings.Repeat("a", 40) + "\t\n", "", ""},
		{"inner space", strings.Repeat("a", 20) + " " + strings.Repeat("b", 19), "", ""},
		{"inner space over limit", strings.Repeat("a", 20) + " " + strings.Repeat("b", 20), more, ""},
		{"empty", "", more, ""},
		{"spaces", "   ", more, ""},
		{"five hundred", strings.Repeat("a", 500), more, ""},
		{"five hundred and one", strings.Repeat("a", 501), more, more},
		{"non-string", 42, wrong, wrong},
		{"invalid UTF-8 bytes", strings.Repeat("\xff", 40), "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, check := range []struct {
				validate func(any) error
				code     string
			}{{Length(1, 40), tc.label}, {Length(0, 500), tc.defaultBound}} {
				err := check.validate(tc.value)
				if errs.CodeOf(err) != check.code || (err != nil && errs.KindOf(err) != errs.Invalid) {
					t.Fatalf("got %v, want %q", err, check.code)
				}
			}
		})
	}
}

func TestLengthRejectsInvalidBoundsForEveryValue(t *testing.T) {
	for _, bounds := range [][2]int{{-1, 40}, {0, 0}, {1, -1}, {6, 5}, {0, 2001}} {
		for _, value := range []any{"abc", 42} {
			err := Length(bounds[0], bounds[1])(value)
			if !errs.Is(err, "core.settings.invalid_bound") || errs.KindOf(err) != errs.Invalid {
				t.Fatalf("bounds %v: %v", bounds, err)
			}
		}
	}
	if err := Length(2000, 2000)(strings.Repeat("a", 2000)); err != nil {
		t.Fatal(err)
	}
}
