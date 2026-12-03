package settings

import (
	"strings"
	"unicode/utf8"

	"github.com/gorazana/core/kernel/errs"
)

// Length validates a string setting by counting Unicode code points after
// trimming surrounding whitespace. Bounds are inclusive; max is 1–2000.
func Length(min, max int) func(value any) error {
	return func(value any) error {
		if min < 0 || min > max || max < 1 || max > 2000 {
			return errs.New(errs.Invalid, "core.settings.invalid_bound", "")
		}
		text, ok := value.(string)
		if !ok {
			return errs.New(errs.Invalid, "core.settings.type_mismatch", "")
		}
		n := utf8.RuneCountInString(strings.TrimSpace(text))
		if n < min || n > max {
			return errs.New(errs.Invalid, "core.settings.length", "")
		}
		return nil
	}
}
