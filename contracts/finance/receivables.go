// receivables.go: ports implemented by Receivables.
//
// Contract            Binding key                Implemented by  Used by
// ReceivablesPosting  ReceivablesPostingBinding  Receivables     Fees, Pipelines (deposit charges), other modules that raise charges
//
// Only what the school MWS needs is here: raise a charge, credit
// it, and read an item back by its source.
package finance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gorazana/core/blocks/money"
)

const ReceivablesPostingBinding = "receivables.posting"

var (
	// ErrSourceConflict: the source reference was already used for a
	// different charge (another payer, amount or currency).
	ErrSourceConflict = errors.New("finance: source reference already used for a different charge")
	// ErrInvalidCharge: a required value is missing or out of range.
	ErrInvalidCharge = errors.New("finance: invalid charge")
	// ErrBatchClosed: the charge names a batch whose invoices were already
	// issued. A supplementary run uses a new batch reference.
	ErrBatchClosed = errors.New("finance: batch already issued")
)

// SourceRef names the record that caused a posting: the owning module's key
// and its own reference ("fees", "run:42:person:7"). Module plus Ref is the
// idempotency key of every write that carries it.
type SourceRef struct {
	Module string `json:"module"`
	Ref    string `json:"ref"`
}

// Valid reports a module key and a reference of at most 200 characters.
func (s SourceRef) Valid() bool {
	return s.Module != "" && s.Ref != "" && len(s.Ref) <= 200 && !strings.ContainsAny(s.Module, " .:/")
}

// Key is "module:ref", for logs and unique columns.
func (s SourceRef) Key() string { return s.Module + ":" + s.Ref }

// Charge is an amount owed by a payer, raised by another module.
type Charge struct {
	// Source is the idempotency key: raising the same source again returns
	// the existing item (Created false) when the charge is the same, and
	// ErrSourceConflict when it differs.
	Source SourceRef
	// PayerID is the Directory person or organisation who pays. Receivables
	// finds or opens the payer's customer account.
	PayerID string
	// BeneficiaryID is the Directory person the charge is for (a learner),
	// required when receivables.beneficiary.required is on.
	BeneficiaryID string
	// EntityID is the Directory organisation that issues the charge; empty
	// means the organisation's single entity.
	EntityID string
	// ItemCode is a code from the charging module's list (a fee item).
	ItemCode    string
	Description string
	// Amount is positive, in the organisation's currency.
	Amount money.Money
	// IssuedOn and DueOn are civil dates (time of day ignored).
	IssuedOn time.Time
	DueOn    time.Time
	// BatchRef groups charges that are invoiced together (one invoice per
	// payer per batch, for example a charge run); empty invoices alone.
	// The charges of a batch wait until the caller ends it with IssueBatch.
	BatchRef string
}

// Validate checks the values a receivables adapter relies on.
func (c Charge) Validate() error {
	switch {
	case !c.Source.Valid(), c.PayerID == "", !c.Amount.Valid(), c.Amount.Sign() <= 0, c.DueOn.IsZero():
		return ErrInvalidCharge
	}
	return nil
}

// Credit reduces an open item (a reversal, waiver or discount).
type Credit struct {
	// Source is the idempotency key of the credit itself.
	Source SourceRef
	ItemID string
	// Amount is positive. It may exceed the item's open amount (the item
	// was paid in part or in full): the open amount is credited and the
	// excess becomes credit on the payer's account, which Receivables can
	// apply to other items or refund.
	Amount money.Money
	Reason string
}

// Posted is the item a write created or found.
type Posted struct {
	ItemID string
	// DocumentID is the credit note a Credit issued; empty for Raise.
	DocumentID string
	// Created is false when the source had been posted before.
	Created bool
}

// BatchIssued is the result of IssueBatch.
type BatchIssued struct {
	// Invoices is the number of invoices the batch has (one per payer).
	Invoices int
	// Created is false when the batch had been issued before.
	Created bool
}

// Item statuses.
const (
	ItemOpen = "open"
	// ItemPaid: nothing is open and at least part was paid.
	ItemPaid = "paid"
	// ItemCancelled: nothing is open and nothing was paid (credited or
	// written off in full).
	ItemCancelled = "cancelled"
)

// ItemFact is what another module may read about an item: no names.
type ItemFact struct {
	ItemID        string
	Source        SourceRef
	PayerID       string
	BeneficiaryID string
	Amount        money.Money
	Open          money.Money
	// Paid is what receipts and applied credit on account have settled;
	// Credited is what credit notes and write-offs have taken off.
	// Amount = Open + Paid + Credited.
	Paid     money.Money
	Credited money.Money
	Status   string
	DueOn    time.Time
}

// ReceivablesPosting raises and credits charges for other modules. Every
// method runs in the tenant scope of ctx; callers authorize their own
// operation (a charge run approved by a second user), receivables records
// the source and keeps the audit trail.
type ReceivablesPosting interface {
	// Raise posts a charge. A charge with a BatchRef waits for IssueBatch;
	// a new charge for a batch that was already issued is refused with
	// ErrBatchClosed (repeating an already posted source still returns it).
	Raise(ctx context.Context, charge Charge) (Posted, error)
	// IssueBatch ends a batch: batch.Module is the charging module and
	// batch.Ref the BatchRef of its charges. It issues one invoice per
	// payer for the batch's charges, in one transaction, and closes the
	// batch. It is idempotent: a repeated call issues nothing more and
	// returns Created false. The caller invokes it once, after it has
	// raised every charge of the batch.
	IssueBatch(ctx context.Context, batch SourceRef) (BatchIssued, error)
	Credit(ctx context.Context, credit Credit) (Posted, error)
	// Item reads the item raised for a source.
	Item(ctx context.Context, source SourceRef) (ItemFact, bool, error)
}
