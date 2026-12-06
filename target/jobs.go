package target

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"

	"github.com/goravel/framework/contracts/foundation"
	framework "github.com/goravel/framework/foundation"
	"github.com/gorazana/core/contracts"
)

// JobRunners is a WithRunners callback input, resolved after providers boot.
// The framework retains provider runners, deduplicates signatures and applies
// app.disabled_runners. Only an absent optional binding returns an empty list.
func JobRunners(app foundation.Application) ([]foundation.Runner, error) {
	if app == nil {
		return nil, errors.New("in-process jobs require an application")
	}
	if !Has(app, Background) {
		return nil, nil
	}
	value, err := app.Make(contracts.JobRunnerBinding)
	if err != nil {
		var missing *framework.BindingNotFoundError
		if errors.As(err, &missing) && missing.Key == contracts.JobRunnerBinding {
			return nil, nil
		}
		return nil, fmt.Errorf("resolve in-process jobs: %w", err)
	}
	runner, ok := value.(contracts.JobRunner)
	if !ok || runner == nil || reflect.ValueOf(runner).Kind() == reflect.Pointer && reflect.ValueOf(runner).IsNil() {
		return nil, fmt.Errorf("binding %s must implement contracts.JobRunner", contracts.JobRunnerBinding)
	}
	if runner.Signature() == "" || runner.Signature() == HTTPRunner {
		return nil, fmt.Errorf("binding %s has an invalid worker signature", contracts.JobRunnerBinding)
	}
	if app.Context() == nil {
		return nil, errors.New("in-process jobs require a created application context")
	}
	return []foundation.Runner{&jobRunner{JobRunner: runner, ctx: app.Context()}}, nil
}

// The optional port has a local stop latch as well as the application context.
// This makes late invocation after cancellation harmless, even if Goravel's
// shutdown loop ran before this runner's goroutine was scheduled. Providers
// exposing the same signature directly keep the framework's own lifecycle.
type jobRunner struct {
	contracts.JobRunner
	ctx     context.Context
	mu      sync.Mutex
	started bool
	stopped bool
}

func (r *jobRunner) Run() error {
	r.mu.Lock()
	if r.stopped || r.ctx.Err() != nil {
		r.mu.Unlock()
		return nil
	}
	r.started = true
	r.mu.Unlock()
	if worker, ok := r.JobRunner.(contracts.ContextJobRunner); ok {
		return worker.RunContext(r.ctx)
	}
	return r.JobRunner.Run()
}

func (r *jobRunner) Shutdown() error {
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return nil
	}
	r.stopped = true
	started := r.started
	r.mu.Unlock()
	if !started {
		return nil
	}
	return r.JobRunner.Shutdown()
}

func (r *jobRunner) ShutdownPriority() int {
	if worker, ok := r.JobRunner.(foundation.RunnerWithShutdownPriority); ok {
		return worker.ShutdownPriority()
	}
	return 0
}
