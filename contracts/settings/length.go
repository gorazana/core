package settings

import (
	"strings"
	"unicode/utf8"

	"github.com/gorazana/core/kernel/errs"
)

// Length validates the number of Unicode code points after trimming surrounding
// whitespace. It does not change the supplied value or its stored spelling.
// Bounds require 1 <= max <= 2000 and 0 <= min <= max.
func Length(min, max int) func(value any) error {
	return func(value any) error {
		if max < 1 || max > 2000 || min < 0 || min > max {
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
