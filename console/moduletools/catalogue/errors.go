package catalogue

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/gorazana/core/kernel/errs"
)

// catalogueFailure adds only caller-authored context. The complete original
// cause stays private, including any wrappers around an existing typed error.
// Returning error, with an explicit nil case, avoids a typed-nil success.
func catalogueFailure(failure *errs.Error, message string) error {
	if failure == nil {
		return nil
	}
	failure.Message = message
	cause := failure.Unwrap()
	var existing *errs.Error
	if errors.As(cause, &existing) && existing != nil {
		failure.Kind, failure.Code = existing.Kind, existing.Code
		failure.Params, failure.Fields = maps.Clone(existing.Params), slices.Clone(existing.Fields)
		failure.After = existing.After
		if existing.Message != "" {
			failure.Message += ": " + existing.Message
		}
	} else if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		failure.Kind = errs.Timeout
	}
	return failure
}
