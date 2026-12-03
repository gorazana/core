package module

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"

	"github.com/gorazana/core/kernel/errs"
)

type registryError struct {
	err  error
	prev *registryError
}

type manifestError struct {
	index int
	err   error
}

func (e *manifestError) Error() string { return e.err.Error() }
func (e *manifestError) Unwrap() error { return e.err }

// Static checks keep the input index privately so runtime diagnostics can name
// the Module's Go type without repeating validation or exposing a wrapper API.
func (r *Registry) manifestContext(err error) error {
	if problem, ok := err.(*manifestError); ok && problem.index >= 0 && problem.index < len(r.boot.manifestSources) {
		return fmt.Errorf("%s: %w", r.boot.manifestSources[problem.index], err)
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		causes := joined.Unwrap()
		wrapped := make([]error, len(causes))
		for i, cause := range causes {
			wrapped[i] = r.manifestContext(cause)
		}
		return errors.Join(wrapped...)
	}
	return err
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

type selectionIssue struct {
	owner      string
	index      int
	capability string
	err        error
}

func capabilityIssue(owner string, index int, capability string, problem *errs.Error, params map[string]string, cause error) selectionIssue {
	code := problem.Code
	if cause != nil {
		problem = errs.Wrap(cause, errs.Invalid, code)
		problem.Message = code
	}
	problem.Params = make(map[string]string, len(params))
	var detail []string
	for _, name := range capabilityKeys(params) {
		problem.Params[name] = params[name]
		// Field paths are the ADR's named metadata. Values are safe translation
		// parameters; Field.Message remains a translation key, as errs requires.
		problem.Fields = append(problem.Fields, errs.Field{Path: name, Code: code, Message: code})
		detail = append(detail, fmt.Sprintf("%s=%q", name, params[name]))
	}
	if index >= 0 {
		detail = append(detail, fmt.Sprintf("provider[%d]", index))
	}
	return selectionIssue{owner: owner, index: index, capability: capability,
		err: fmt.Errorf("%s: %w", strings.Join(detail, ", "), problem)}
}

func providerIssue(provider providerDeclaration, detail string, cause error) selectionIssue {
	return selectionIssue{owner: provider.owner, index: provider.index,
		err: bootProblem("core.module.invalid_provider", fmt.Sprintf("module %q provider[%d] %T %s", provider.owner, provider.index, provider.provider, detail), cause)}
}

func orderedSelectionErrors(issues []selectionIssue) []error {
	slices.SortStableFunc(issues, func(a, b selectionIssue) int {
		if order := cmp.Compare(a.owner, b.owner); order != 0 {
			return order
		}
		if order := cmp.Compare(a.index, b.index); order != 0 {
			return order
		}
		if order := cmp.Compare(a.capability, b.capability); order != 0 {
			return order
		}
		return cmp.Compare(a.err.Error(), b.err.Error())
	})
	problems := make([]error, 0, len(issues))
	for _, issue := range issues {
		problems = append(problems, issue.err)
	}
	return problems
}

func capabilityKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
