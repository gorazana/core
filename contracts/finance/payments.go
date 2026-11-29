// payments.go: events Payables publishes about payments.
//
// Event                       Version  Published by  Consumed by
// payables.payment.released   1        Payables      Payroll (voucher number of a payout), other modules
// payables.payment.cancelled  1        Payables      Payroll (a payout request that will not be paid)
package finance

import "github.com/gorazana/core/blocks/money"

const (
	PaymentReleasedEvent  = "payables.payment.released"
	PaymentCancelledEvent = "payables.payment.cancelled"
	PaymentEventVersion   = 1
	PaymentSourcePayables = "payables"
	PaymentSourcePayroll  = "payroll"
)

// PaymentReleased is the version 1 payload of PaymentReleasedEvent.
type PaymentReleased struct {
	Version   int    `json:"version"`
	PaymentID string `json:"payment_id"`
	// Voucher is the gapless payment voucher number.
	Voucher  string      `json:"voucher"`
	RunID    string      `json:"run_id"`
	VendorID string      `json:"vendor_id,omitempty"`
	Amount   money.Money `json:"amount"`
	Method   string      `json:"method"`
	PaidFrom string      `json:"paid_from"`
	// PaidOn is a civil date (YYYY-MM-DD) in the organisation's time zone.
	PaidOn string `json:"paid_on"`
	// Source is PaymentSourcePayables or PaymentSourcePayroll; SourceRef is
	// the request's idempotency key for a payroll payout.
	Source    string   `json:"source"`
	SourceRef string   `json:"source_ref,omitempty"`
	Reference string   `json:"reference,omitempty"`
	BillIDs   []string `json:"bill_ids"`
}

// PaymentCancelled is the version 1 payload of PaymentCancelledEvent: a
// payout request that was cancelled before it was paid.
type PaymentCancelled struct {
	Version     int         `json:"version"`
	BillID      string      `json:"bill_id"`
	Source      string      `json:"source"`
	SourceRef   string      `json:"source_ref"`
	Reference   string      `json:"reference"`
	Amount      money.Money `json:"amount"`
	Reason      string      `json:"reason"`
	RequestedBy uint        `json:"requested_by"`
	CancelledBy uint        `json:"cancelled_by"`
}
