// audit.go: the shared activity trail, implemented by Audit.
//
// Contract      Binding key          Implemented by  Used by
// AuditWriter   AuditWriterBinding   Audit           every module (through corehttp.Audit)
// AuditReader   AuditReaderBinding   Audit           Audit pages, exports
// Event types and their sensitive fields are declared with
// core/module.AuditTypes by the module that records them.
package contracts

import (
	"context"
	"errors"
	"time"
)

const (
	AuditWriterBinding = "audit.writer"
	AuditReaderBinding = "audit.reader"
)

// Outcomes of an audited action.
const (
	AuditSuccess  = "success"
	AuditDenied   = "denied"
	AuditFailed   = "failed"
	AuditNoChange = "no_change"
)

// Actor realms.
const (
	AuditLandlord  = "landlord"
	AuditTenant    = "tenant"
	AuditSystem    = "system"
	AuditAnonymous = "anonymous"
)

// AuditChange is one field's value before and after. Values of fields the
// event type declares sensitive are never stored.
type AuditChange struct {
	Field  string `json:"field"`
	Before any    `json:"before,omitempty"`
	After  any    `json:"after,omitempty"`
}

// AuditEvent is one recorded action. The writer fills the ID, tenant scope,
// actor (when not given), correlation and request references and times.
type AuditEvent struct {
	ID           string            `json:"id"`
	Type         string            `json:"type"` // declared, e.g. "access.user.updated"
	Version      int               `json:"version"`
	Module       string            `json:"module"`
	Action       string            `json:"action"`
	Outcome      string            `json:"outcome"`
	ActorID      uint              `json:"actor_id"`
	ActorRealm   string            `json:"actor_realm"`
	ActorLabel   string            `json:"actor_label"`
	SubjectKind  string            `json:"subject_kind"`
	SubjectID    string            `json:"subject_id"`
	SubjectLabel string            `json:"subject_label"`
	TenantID     uint              `json:"tenant_id"`
	Correlation  string            `json:"correlation"`
	Request      string            `json:"request"` // method and path, no query string
	Changes      []AuditChange     `json:"changes,omitempty"`
	Metadata     map[string]string `json:"metadata,omitempty"`
	// OnBehalfOf is set when the actor is an effective identity acting for
	// someone else (a support session's operator). The writer fills it from
	// the request; it is optional and absent for ordinary actors.
	OnBehalfOf *AuditOnBehalfOf `json:"on_behalf_of,omitempty"`
	OccurredAt time.Time        `json:"occurred_at"`
	RecordedAt time.Time        `json:"recorded_at"`
}

// AuditOnBehalfOf names the person behind an effective identity.
type AuditOnBehalfOf struct {
	ActorID        uint   `json:"actor_id"`
	ActorRealm     string `json:"actor_realm"`
	ActorLabel     string `json:"actor_label"`
	SupportSession string `json:"support_session,omitempty"`
}

// AuditEventType declares an event a module records. Sensitive fields are
// redacted in changes and metadata.
type AuditEventType struct {
	Type      string
	Version   int
	Sensitive []string
}

// ErrAuditUnknownType means the event type was not declared.
var ErrAuditUnknownType = errors.New("audit event type is not declared")

// AuditWriter appends events. There is no update or delete.
type AuditWriter interface {
	Record(ctx context.Context, event AuditEvent) error
}

// AuditQuery selects events; the reader bounds every query and scopes it to
// the caller's realm (one tenant, or the platform).
type AuditQuery struct {
	Actor       string // actor ID or label fragment
	Module      string
	Action      string
	Outcome     string
	SubjectKind string
	SubjectID   string
	Correlation string // every event of one request
	Types       []string
	From, Until time.Time
	Before      string // ID cursor for the next page
	Limit       int
}

// AuditReader reads the caller's own realm only.
type AuditReader interface {
	Find(ctx context.Context, query AuditQuery) ([]AuditEvent, error)
	Get(ctx context.Context, id string) (AuditEvent, error)
}
