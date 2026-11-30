package contracts

import (
	"context"

	"github.com/goravel/framework/contracts/foundation"
)

// JobRunnerBinding is an optional in-process worker supplied by Jobs. Core
// never implements the job engine. A provider exposing this same worker through
// ServiceProviderWithRunners must use the same signature in both places so the
// framework runs it exactly once.
const JobRunnerBinding = "jobs.runner"

// JobRunner shares the application's runner lifecycle. Run starts/serves the
// worker; Shutdown must unblock Run and drain its work. ShouldRun and any
// ShutdownPriority retain the provider's normal semantics.
type JobRunner interface {
	foundation.Runner
}

// ContextJobRunner optionally accepts the application's cancellation context
// when it is selected through jobs.runner. RunContext must respect cancellation
// even when it arrives during startup. Run remains the ordinary web lifecycle
// entry point when the provider also exposes a framework runner.
type ContextJobRunner interface {
	JobRunner
	RunContext(context.Context) error
}
