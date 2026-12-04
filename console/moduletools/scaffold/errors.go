package scaffold

import (
	"errors"
	"maps"
	"slices"

	"github.com/gorazana/core/kernel/errs"
)

// Scaffold diagnostics quote only explicit, safe editing instructions. Parser
// and template text stays in the cause rather than becoming public error text.
func scaffoldFailure(failure *errs.Error, message string) error {
	if failure == nil {
		return nil
	}
	failure.Message = message
	var existing *errs.Error
	if errors.As(failure.Unwrap(), &existing) && existing != nil {
		failure.Kind, failure.Code = existing.Kind, existing.Code
		failure.Params, failure.Fields = maps.Clone(existing.Params), slices.Clone(existing.Fields)
		failure.After = existing.After
		if existing.Message != "" {
			failure.Message += ": " + existing.Message
		}
	}
	return failure
}
