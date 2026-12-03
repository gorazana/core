package events

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
)

// Definition declares a named, versioned integration event in the catalogue.
type Definition struct {
	Name        string
	Version     int
	Payload     any // Zero value of the payload struct.
	Description string
	Sync        bool
}

// Event describes an integration event to publish in a business transaction.
type Event struct {
	Name    string
	Version int
	Subject subject.Ref
	Payload any
	Key     string // Optional idempotency key.
}

// Envelope is the wire and storage form of an integration event received by a listener.
type Envelope struct {
	ID         string
	Name       string
	Version    int
	Subject    subject.Ref
	Sequence   uint64
	OccurredAt time.Time
	Scope      scope.Scope
	Payload    json.RawMessage
}

// Mode declares how a listener receives integration events.
type Mode uint8

const (
	// Async selects queued, retried, ordered delivery.
	Async Mode = iota
	// AfterCommit selects same-process, best-effort delivery after commit.
	AfterCommit
)

// DeadPolicy declares how a listener treats later events after a dead delivery.
type DeadPolicy uint8

const (
	// BlockSubject makes later events of the same subject wait for this listener.
	BlockSubject DeadPolicy = iota
	// Skip allows later events to continue while the dead delivery stays listed.
	Skip
)

// Listener declares a module's integration event subscription and handler.
type Listener struct {
	Name        string
	Events      []string
	Mode        Mode
	MaxAttempts int
	Backoff     func(attempt int) time.Duration
	OnDead      DeadPolicy
	Handle      func(ctx context.Context, e Envelope) error
}
