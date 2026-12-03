// posting.go: the posting event payload, published by every module that posts.
//
// Contract      Binding key                    Implemented by                                    Used by
// PostingEvent  none (outbox payload, Version)  Receivables, Payables, Payroll, other posting modules  Ledger (later), Data posting exports
//
// A posting module publishes one PostingEvent per business event
// through contracts.Outbox, as type PostingEventType(module), with
// OutboxEvent.Version = PostingEventVersion. Consumers accept the versions
// they know and ignore the rest.
package finance

import (
	"errors"
	"fmt"
	"time"

	"github.com/gorazana/core/blocks/money"
)

// PostingEventVersion is the payload version this package describes.
const PostingEventVersion = 1

// PostingEventType is the outbox event type a module publishes its postings
// under: "<module>.posting.recorded".
func PostingEventType(module string) string { return module + ".posting.recorded" }

// Posting line roles: what a line means to the business, mapped to ledger
// accounts by the consumer (or named directly in Account).
const (
	RoleReceivable = "receivable"
	RolePayable    = "payable"
	// RolePayrollPayable is net pay or a statutory amount owed from a pay run.
	RolePayrollPayable = "payroll_payable"
	RoleIncome         = "income"
	RoleExpense        = "expense"
	RoleCash           = "cash"
	RoleTax            = "tax"
	RoleDeduction      = "deduction"
	RoleClearing       = "clearing"
)

var ErrInvalidPosting = errors.New("finance: invalid posting event")

// PostingLine is one side of a posting. Amount is signed: debit positive,
// credit negative. Lines of one event balance to zero.
type PostingLine struct {
	Role   string      `json:"role"`
	Amount money.Money `json:"amount"`
	// Account is an optional account code chosen by the producer.
	Account string `json:"account,omitempty"`
	// PartyID is the Directory person or organisation the line concerns.
	PartyID string `json:"party_id,omitempty"`
	// Dimensions are analysis codes (unit, site, fund, segment).
	Dimensions map[string]string `json:"dimensions,omitempty"`
}

// PostingEvent is a balanced set of lines for one business event. It
// carries identifiers and amounts, never names or contact details.
type PostingEvent struct {
	Version int       `json:"version"`
	Source  SourceRef `json:"source"`
	// EventID is unique per posting; consumers deduplicate on it.
	EventID string `json:"event_id"`
	// EntityID is the Directory organisation that books it ("" for the
	// organisation's single entity).
	EntityID string `json:"entity_id,omitempty"`
	// Date is the civil booking date, YYYY-MM-DD.
	Date        string        `json:"date"`
	Description string        `json:"description,omitempty"`
	Lines       []PostingLine `json:"lines"`
	// Reverses is the EventID this event reverses, if any.
	Reverses string `json:"reverses,omitempty"`
}

// Validate checks the version, identifiers, date and that the lines are in
// one currency and balance to zero.
func (e PostingEvent) Validate() error {
	if e.Version != PostingEventVersion {
		return fmt.Errorf("%w: version %d", ErrInvalidPosting, e.Version)
	}
	if !e.Source.Valid() || e.EventID == "" {
		return fmt.Errorf("%w: source and event ID are required", ErrInvalidPosting)
	}
	if day, err := time.Parse("2006-01-02", e.Date); err != nil || day.Format("2006-01-02") != e.Date {
		return fmt.Errorf("%w: date %q", ErrInvalidPosting, e.Date)
	}
	if len(e.Lines) < 2 {
		return fmt.Errorf("%w: at least two lines", ErrInvalidPosting)
	}
	total, err := money.Zero(e.Lines[0].Amount.Currency)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidPosting, err)
	}
	for _, line := range e.Lines {
		if line.Role == "" {
			return fmt.Errorf("%w: a line has no role", ErrInvalidPosting)
		}
		if total, err = total.Add(line.Amount); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidPosting, err)
		}
	}
	if !total.IsZero() {
		return fmt.Errorf("%w: lines do not balance (%s)", ErrInvalidPosting, total)
	}
	return nil
}
