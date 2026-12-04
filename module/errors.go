package module

import (
	"errors"
	"fmt"
	"log/slog"
	"reflect"

	"github.com/gorazana/core/kernel/errs"
)

type registryError struct {
	err  error
	prev *registryError
}

func bootProblem(code, detail string, cause error) error {
	var typed *errs.Error
	if cause == nil {
		typed = errs.New(errs.Invalid, code, code)
	} else {
		typed = errs.Wrap(cause, errs.Invalid, code)
	}
	if detail == "" {
		return typed
	}
	return fmt.Errorf("%s: %w", detail, typed)
}

func unavailable() *errs.Error {
	return errs.New(errs.Unavailable, "core.modules.unavailable", "core.modules.unavailable")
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

func (r *Registry) reject(err error) {
	if r != nil {
		node := &registryError{err: err}
		for {
			node.prev = r.late.Load()
			if r.late.CompareAndSwap(node.prev, node) {
				break
			}
		}
	}
	slog.Error("module registration rejected", "error", err)
}

func (r *Registry) errorWithLate(base error) error {
	var late []error
	for node := r.late.Load(); node != nil; node = node.prev {
		late = append(late, node.err)
	}
	all := make([]error, 0, len(late)+1)
	all = append(all, base)
	for i := len(late) - 1; i >= 0; i-- {
		all = append(all, late[i])
	}
	return errors.Join(all...)
}
