// fees.go: ports implemented by Fees.
//
// Contract     Binding key         Implemented by  Used by
// FeeCharges   FeeChargesBinding   Fees            modules that charge one-off fees (trips, transport, sales on account)
// FeeDeposits  FeeDepositsBinding  Fees            Pipelines and intake (place deposits; only if decision D6 says so)
//
// Every write is idempotent on its finance.SourceRef.
package services

import (
	"context"
	"time"

	"github.com/gorazana/core/blocks/money"
	"github.com/gorazana/core/contracts/finance"
)

const (
	FeeChargesBinding  = "fees.charges"
	FeeDepositsBinding = "fees.deposits"
)

// ChargeRequest asks Fees to charge a person for an item.
type ChargeRequest struct {
	// Source is the idempotency key: the same source returns the first
	// charge (Created false).
	Source finance.SourceRef
	// PersonID is the Directory person the charge is for.
	PersonID string
	// PayerID is the Directory person or organisation who pays; empty uses
	// the person's fee payer.
	PayerID string
	// ItemKey is a fee item code.
	ItemKey  string
	Quantity int64
	// Amount is the total; nil prices it from the fee schedule.
	Amount *money.Money
	On     time.Time
}

// ChargeResult is the charge a request created or found.
type ChargeResult struct {
	ChargeID string
	Created  bool
	Amount   money.Money
}

// FeeAccountFact is a person's fee position, without names.
type FeeAccountFact struct {
	PersonID string
	PayerID  string
	Balance  money.Money
	Overdue  money.Money
}

// FeeCharges raises one-off charges in the tenant scope of ctx.
type FeeCharges interface {
	Raise(ctx context.Context, request ChargeRequest) (ChargeResult, error)
	Cancel(ctx context.Context, chargeID, reason string) error
	Account(ctx context.Context, personID string) (FeeAccountFact, bool, error)
}

// Deposit statuses.
const (
	DepositOpen      = "open"
	DepositPaid      = "paid"
	DepositApplied   = "applied"
	DepositRefunded  = "refunded"
	DepositCancelled = "cancelled"
)

// DepositRequest asks Fees to raise a deposit for a person.
type DepositRequest struct {
	Source   finance.SourceRef
	PersonID string
	PayerID  string
	ItemKey  string
	// Amount nil prices it from the deposit item.
	Amount *money.Money
}

// DepositStatus is a deposit's state and amounts.
type DepositStatus struct {
	DepositID string
	Status    string
	Amount    money.Money
	Paid      money.Money
}

// FeeDeposits raises and reads deposits in the tenant scope of ctx.
type FeeDeposits interface {
	Raise(ctx context.Context, request DepositRequest) (ChargeResult, error)
	Status(ctx context.Context, depositID string) (DepositStatus, error)
}
