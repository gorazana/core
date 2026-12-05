package http

import (
	"reflect"

	"github.com/gorazana/core/kernel/errs"
)

func nilRuntimeValue(value any) bool {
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

func registryUnavailable(cause error) *errs.Error {
	if cause != nil {
		return errs.Wrap(cause, errs.Unavailable, "core.modules.unavailable")
	}
	return errs.New(errs.Unavailable, "core.modules.unavailable", "core.errors.unavailable")
}
