// numbering.go: human-readable references, implemented by Numbering.
//
// Contract   Binding key       Implemented by  Used by
// Numbering  NumberingBinding  Numbering       modules that issue references (invoices, cases, …)
// Sequences are declared with core/module.Sequences by the module that
// issues them; each tenant may change a sequence's prefix, format, reset
// period and (where the owner allows it) gap policy.
package contracts

import (
	"context"
	"errors"
	"time"
)

const NumberingBinding = "numbering.service"

// Reset periods: when a sequence starts again at 1.
const (
	SequenceResetNone    = "none"
	SequenceResetYearly  = "yearly"
	SequenceResetMonthly = "monthly"
)

// Sequence scopes: one counter per tenant, or one per unit (a caller-given
// unit code, printed by the {unit} token).
const (
	SequenceScopeTenant = "tenant"
	SequenceScopeUnit   = "unit"
)

// Gap policies.
const (
	// SequenceGapsAllowed: a number taken by a failed or abandoned operation
	// is not reused.
	SequenceGapsAllowed = "gaps_allowed"
	// SequenceGapless: the counter moves inside the caller's own tenant
	// transaction, so a rolled-back operation gives its number back.
	SequenceGapless = "gapless"
)

// SequenceDefinition is a sequence's default, declared by its owner.
//
// Format tokens: {prefix}, {yyyy}, {yy}, {mm}, {unit} and {seq:N} (the
// counter, zero-padded to N digits, 1–12); other characters are literal
// (letters, digits, space and - _ / . #). A yearly reset needs a year token,
// a monthly reset a year and {mm}, a unit scope {unit}, so references never
// repeat.
type SequenceDefinition struct {
	Key    string // "<owner>.<name>"
	Label  string // translation key, e.g. "billing.sequence_invoices"
	Prefix string
	Format string
	Reset  string
	Scope  string
	// Gapless declares that the owner always allocates with Allocate inside
	// its own business transaction, so tenants may choose the gapless
	// policy. Sequences that do not declare it are always gaps_allowed.
	Gapless bool
}

// NumberRequest asks for the next value of a sequence.
type NumberRequest struct {
	Sequence string
	// At selects the reset period (its year and month in At's location).
	At time.Time
	// Unit is required by unit-scoped sequences and refused otherwise:
	// 1–24 letters, digits, - or _.
	Unit string
}

// IssuedNumber is one allocated value. Value is the formatted reference;
// it never changes after issue, even when the tenant edits the format.
type IssuedNumber struct {
	ID       string // reservation handle for Confirm/Release
	Sequence string
	Period   string // "" (none), "2026" (yearly) or "2026-11" (monthly)
	Unit     string
	Number   int64
	Value    string
}

// Numbering issues references in the tenant in ctx. It performs no
// permission check: the caller has already authorised its own operation.
type Numbering interface {
	// Next allocates the next tenant-scoped value in its own short
	// transaction. Gapless sequences refuse it (ErrGaplessNeedsTransaction).
	Next(ctx context.Context, sequence string, at time.Time) (string, error)
	// Allocate allocates a value. With tx (the caller's TenantTransaction,
	// the core database.TenantDB given by TenantDB.Transaction) the counter
	// moves in the caller's commit: a rollback gives the number back, which
	// is how gapless numbering works. Without tx it behaves like Next.
	Allocate(ctx context.Context, tx TenantTransaction, request NumberRequest) (IssuedNumber, error)
	// Reserve takes a value for a draft (gaps_allowed sequences only). The
	// draft then confirms it when finalised or releases it when abandoned;
	// a released value is never reissued.
	Reserve(ctx context.Context, request NumberRequest) (IssuedNumber, error)
	Confirm(ctx context.Context, id string) error
	Release(ctx context.Context, id string) error
}

var (
	ErrSequenceUnknown         = errors.New("unknown sequence")
	ErrGaplessNeedsTransaction = errors.New("a gapless sequence allocates only inside the caller's transaction")
	ErrSequenceRequest         = errors.New("invalid number request")
	ErrReservationState        = errors.New("the reservation is not pending")
)
