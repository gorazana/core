package settings_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gorazana/core/contracts/settings"
	"github.com/gorazana/core/kernel/errs"
)

func TestLengthUsesTrimmedUnicodeCodePointsForBothPublishedBounds(t *testing.T) {
	t.Parallel()
	for _, bounds := range []struct{ min, max int }{{1, 40}, {0, 500}} {
		t.Run(fmt.Sprintf("%d_to_%d", bounds.min, bounds.max), func(t *testing.T) {
			validate := settings.Length(bounds.min, bounds.max)
			for _, test := range []struct {
				name   string
				value  any
				length int
			}{
				{"40 ASCII", strings.Repeat("a", 40), 40},
				{"41 ASCII", strings.Repeat("a", 41), 41},
				{"40 two-byte characters", strings.Repeat("é", 40), 40},
				{"41 two-byte characters", strings.Repeat("é", 41), 41},
				{"40 four-byte characters", strings.Repeat("🦄", 40), 40},
				{"20 combining pairs", strings.Repeat("e\u0301", 20), 40},
				{"21 combining pairs", strings.Repeat("e\u0301", 21), 42},
				{"surrounding whitespace", "  " + strings.Repeat("a", 40) + "\t\n", 40},
				{"39 letters and inner space", strings.Repeat("a", 19) + " " + strings.Repeat("a", 20), 40},
				{"40 letters and inner space", strings.Repeat("a", 20) + " " + strings.Repeat("a", 20), 41},
				{"empty", "", 0},
				{"spaces only", "   ", 0},
				{"500 ASCII", strings.Repeat("a", 500), 500},
				{"501 ASCII", strings.Repeat("a", 501), 501},
				{"40 invalid UTF-8 bytes", strings.Repeat("\xff", 40), 40},
				{"41 invalid UTF-8 bytes", strings.Repeat("\xff", 41), 41},
				{"non-string", 42, -1},
			} {
				t.Run(test.name, func(t *testing.T) {
					code := ""
					if test.length < 0 {
						code = "core.settings.type_mismatch"
					} else if test.length < bounds.min || test.length > bounds.max {
						code = "core.settings.length"
					}
					err := validate(test.value)
					if code == "" {
						if err != nil {
							t.Fatalf("valid value was rejected: %v", err)
						}
						return
					}
					var typed *errs.Error
					if !errors.As(err, &typed) || typed.Kind != errs.Invalid || typed.Code != code {
						t.Fatalf("error = %v, want Invalid %s", err, code)
					}
				})
			}
		})
	}
}

func TestLengthRejectsInvalidDeclarationForEveryValue(t *testing.T) {
	t.Parallel()
	for _, bounds := range []struct{ min, max int }{{-1, 40}, {0, 0}, {0, -1}, {0, 2001}, {41, 40}} {
		t.Run(fmt.Sprintf("%d_to_%d", bounds.min, bounds.max), func(t *testing.T) {
			for _, value := range []any{"", "private setting value", 42, nil} {
				err := settings.Length(bounds.min, bounds.max)(value)
				if !errs.Is(err, "core.settings.invalid_bound") || errs.KindOf(err) != errs.Invalid {
					t.Fatalf("invalid bounds accepted a value or returned the wrong code: %v", err)
				}
				if strings.Contains(err.Error(), "private") {
					t.Fatal("error exposed the value")
				}
			}
		})
	}
	for _, bounds := range []struct{ min, max int }{{0, 1}, {1, 1}, {0, 2000}, {2000, 2000}} {
		if err := settings.Length(bounds.min, bounds.max)(strings.Repeat("é", bounds.max)); err != nil {
			t.Fatalf("valid boundary %d..%d rejected: %v", bounds.min, bounds.max, err)
		}
	}
}
