package jobs

import (
	"context"
	"reflect"
	"time"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
)

// Definition declares a typed job handler and its execution options.
type Definition struct {
	Name        string
	Handle      any
	Queue       string
	MaxAttempts int
	Backoff     time.Duration // Wait before each retry; zero retries immediately.
	Timeout     time.Duration
	Unique      bool
}

// Per chooses whether a scheduled task runs once or for each tenant.
type Per uint8

const (
	Installation Per = iota
	EachTenant
)

// Task declares a schedule for an existing job.
type Task struct {
	Name string
	Cron string
	Per  Per
	Job  string
}

var (
	// Jobs declares handlers under their contributing module's namespace.
	Jobs = extension.Define("core.jobs", extension.Options[Definition]{
		Key: func(d Definition) string { return d.Name },
		Validate: func(_ string, d Definition) error {
			value := reflect.ValueOf(d.Handle)
			if !value.IsValid() || value.Kind() != reflect.Func || value.IsNil() {
				return errs.New(errs.Invalid, "core.jobs.invalid_handler", "")
			}
			typ := value.Type()
			if typ.IsVariadic() || typ.NumIn() != 2 || typ.In(0) != reflect.TypeFor[context.Context]() || typ.NumOut() != 1 || typ.Out(0) != reflect.TypeFor[error]() {
				return errs.New(errs.Invalid, "core.jobs.invalid_handler", "")
			}
			return nil
		},
	})
	// Schedule declares tasks under their contributing module's namespace.
	Schedule = extension.Define("core.schedule", extension.Options[Task]{
		Key: func(t Task) string { return t.Name },
	})
)

// Handler keeps a typed handler at the declaration boundary. Registration does
// not execute the handler or discard its payload type.
func Handler[P any](fn func(context.Context, P) error) any { return fn }
