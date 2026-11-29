// jobs.go: durable background work, implemented by Jobs.
//
// Contract       Binding key            Implemented by  Used by
// JobDispatcher  JobDispatcherBinding   Jobs            modules that start background work
// Outbox         OutboxBinding          Jobs            tenant writers that announce events
// JobStatistics  JobStatisticsBinding   Jobs            Health (job failure alert rules)
// Job types are declared with core/module.JobTypes by the module that
// handles them; a module never runs another module's handler directly.
package contracts

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

const (
	JobDispatcherBinding = "jobs.dispatcher"
	OutboxBinding        = "jobs.outbox"
	JobStatisticsBinding = "jobs.statistics"
)

// JobStatistics answers platform-wide counts for monitoring. It carries no
// payloads, errors or tenant data.
type JobStatistics interface {
	// Failed counts executions (every tenant and the platform) that ended
	// failed at or after since.
	Failed(ctx context.Context, since time.Time) (int, error)
}

// Execution states.
const (
	JobQueued                = "queued"
	JobRunning               = "running"
	JobRetryWait             = "retry_wait"
	JobCancellationRequested = "cancellation_requested"
	JobCancelled             = "cancelled"
	JobSucceeded             = "succeeded"
	JobFailed                = "failed"
)

// Concurrency limits for a job type.
const (
	JobConcurrencyNone   = ""
	JobConcurrencyType   = "type"   // one running execution of the type
	JobConcurrencyTenant = "tenant" // one running execution of the type per tenant
)

// JobDefinition declares a handler. Every attempt runs with the definition's
// timeout; a failed attempt is retried after Backoff, doubled each time and
// capped at one hour, until MaxAttempts. Handlers must be idempotent: an
// attempt may be repeated after a lost worker.
type JobDefinition struct {
	Type        string // "<module>.<name>"
	Version     int
	Timeout     time.Duration
	MaxAttempts int
	Backoff     time.Duration
	Concurrency string
	// Tenant jobs run inside the requesting tenant, re-entered through
	// TenantOperations for each attempt.
	Tenant bool
	// Ability is rechecked for the requester before every attempt; a revoked
	// permission fails the execution without running the handler.
	Ability string
	Handle  func(ctx context.Context, run JobRun) error
}

// JobRun is what a handler sees of its execution.
type JobRun interface {
	ID() string
	Attempt() int
	RequestedBy() uint
	// Payload decodes the dispatched payload.
	Payload(into any) error
	// Stage records progress (a stage name and short facts) on the execution.
	Stage(ctx context.Context, name string, facts map[string]string) error
	// Cancelled reports a cancellation request. Handlers check it at safe
	// points, record what they completed with Stage, and return
	// ErrJobCancelled.
	Cancelled(ctx context.Context) bool
}

var (
	// ErrJobCancelled is returned by a handler that stopped on request.
	ErrJobCancelled = errors.New("the job was cancelled")
	// ErrJobUnknownType means the job type was not declared.
	ErrJobUnknownType = errors.New("job type is not declared")
)

// permanent marks an error that must not be retried.
type permanent struct{ err error }

func (p permanent) Error() string { return p.err.Error() }
func (p permanent) Unwrap() error { return p.err }

// JobPermanent wraps an error so the execution fails without further attempts.
func JobPermanent(err error) error {
	if err == nil {
		return nil
	}
	return permanent{err}
}

// IsJobPermanent reports whether err was wrapped with JobPermanent.
func IsJobPermanent(err error) bool {
	var p permanent
	return errors.As(err, &p)
}

// JobRequest starts an execution. The tenant comes from the context's
// trusted scope, never from the payload.
type JobRequest struct {
	Type    string
	Payload any // JSON-encodable; no secrets
	// IdempotencyKey makes Dispatch return the existing execution of the same
	// type, tenant and key instead of creating another.
	IdempotencyKey string
	RunAfter       time.Time
	// RequestedBy is the acting user. Zero is allowed only for System work
	// (schedules, relays); a type with an Ability then skips the recheck.
	RequestedBy uint
	System      bool
}

// JobDispatcher records durable executions for the worker.
type JobDispatcher interface {
	Dispatch(ctx context.Context, request JobRequest) (string, error)
}

// Schedule scopes.
const (
	SchedulePlatform = "platform" // one run for the platform
	ScheduleTenant   = "tenant"   // one run per tenant, inside it
)

// ScheduledTask is a task type a module offers on a schedule. People may
// change only whether it runs, its time (cron) and its time zone, per
// scope; never what it runs. The job type must be declared with
// module.JobTypes and match the scope (tenant tasks run tenant jobs).
type ScheduledTask struct {
	Key      string // "<module>.<name>"
	Job      string // job type dispatched for each due slot
	Cron     string // default, standard five fields
	TimeZone string // default IANA zone; "" is UTC
	Scope    string
	Enabled  bool // default
}

// OutboxEvent is announced by a tenant write. Payloads carry identifiers and
// facts, never secrets.
type OutboxEvent struct {
	Type    string // "<module>.<subject>.<happened>"
	Version int
	Payload any // JSON-encodable
}

// Outbox stores events in the same transaction as the business write, in
// the tenant's own store; a relay delivers them after commit. A rolled-back
// write announces nothing.
type Outbox interface {
	// Publish needs the tenant scope in ctx and the business transaction
	// on that tenant's database: the core database.TenantDB given by
	// TenantDB.Transaction.
	Publish(ctx context.Context, tx TenantTransaction, event OutboxEvent) error
}

// TenantTransaction is the tenant business transaction an outbox event
// joins; core database.TenantDB implements it (core/database imports this
// package, so the contract names only what it needs). Create refuses rows
// stamped for another tenant.
type TenantTransaction interface {
	Create(entity any) error
}

// DeliveredEvent is what a subscriber receives, inside the event's tenant.
type DeliveredEvent struct {
	ID        string
	Type      string
	Version   int
	TenantID  uint
	Payload   json.RawMessage
	CreatedAt time.Time
}

// EventSubscriber handles events of the given types. Delivery is at least
// once: handlers must be idempotent, for example by keying effects on the
// event ID. Each subscriber's delivery is recorded separately.
type EventSubscriber struct {
	Key string // "<module>.<name>"
	// Types the subscriber receives; "*" receives every event (for
	// dispatchers such as Notify's resolvers).
	Types  []string
	Handle func(ctx context.Context, event DeliveredEvent) error
}

// PendingOutbox is an optional owner-cutover read capability on Outbox. It reads
// unfinished events (including failed/leased) in the supplied business transaction.
// Owners must hold the same lock their producers use; this read is not a lock by
// itself. Exceeding the explicit bound returns an error, never a partial answer.
type PendingOutbox interface {
	Unresolved(context.Context, TenantTransaction, string, int) ([]DeliveredEvent, error)
}
