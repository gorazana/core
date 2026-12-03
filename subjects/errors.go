package subjects

import (
	"reflect"

	"github.com/gorazana/core/kernel/errs"
)

func unavailable(cause error) *errs.Error {
	if cause != nil {
		return errs.Wrap(cause, errs.Unavailable, "core.subjects.unavailable")
	}
	return errs.New(errs.Unavailable, "core.subjects.unavailable", "")
}

func nilValue(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

// guarded contains source and owner callback failures at the runtime boundary.
// Error causes remain available for diagnostics, without entering public text.
func guarded[T any](fn func() (T, error)) (value T, err error) {
	completed := false
	defer func() {
		if !completed {
			cause, _ := recover().(error)
			var zero T
			value = zero
			if cause != nil {
				err = errs.Wrap(cause, errs.Internal, "")
			} else {
				err = errs.New(errs.Internal, "", "")
			}
		}
	}()
	value, err = fn()
	if err != nil {
		if typed := errs.From(err); typed != nil {
			err = typed
		} else {
			err = errs.New(errs.Internal, "", "")
		}
	}
	completed = true
	return value, err
}
