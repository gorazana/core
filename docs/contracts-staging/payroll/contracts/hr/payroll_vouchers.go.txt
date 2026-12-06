// payroll_vouchers.go: the voucher request Payroll announces when a pay run
// is posted.
//
// Event                   Version  Published by  Consumed by
// payroll.voucher.issued  1        Payroll       Payables (Payroll Payouts)
//
// Payroll numbers no payment vouchers: Payables pays each request, gives the
// payment its gapless voucher number and answers with
// finance.PaymentReleasedEvent (or finance.PaymentCancelledEvent).
package hr

import "github.com/gorazana/core/blocks/money"

const (
	PayrollVoucherIssuedEvent   = "payroll.voucher.issued"
	PayrollVoucherIssuedVersion = 1
)

// Payee kinds of a voucher request.
const (
	PayeeWorkers   = "workers"
	PayeeStatutory = "statutory"
)

// PayrollPayee is who a request pays: the workers of one payment method
// (net pay), or one statutory payee from payroll's payees list.
type PayrollPayee struct {
	Kind string `json:"kind"`
	// Code is the lowercase payee code.
	Code string `json:"code"`
	// Name is printed on the voucher (at most 160 characters).
	Name string `json:"name"`
	// PartyID is the payee's Directory organisation, when it has one.
	PartyID string `json:"party_id,omitempty"`
}

// PayrollVoucherLine is a worker's net pay, or an amount for a statutory
// payee. Amount is positive.
type PayrollVoucherLine struct {
	PersonID   string      `json:"person_id,omitempty"`
	ContractID string      `json:"contract_id,omitempty"`
	Amount     money.Money `json:"amount"`
	Account    string      `json:"account,omitempty"`
}

// PayrollVoucherIssued is the version 1 payload. The consumer is
// idempotent on IdempotencyKey and refuses a different payload under the
// same key.
type PayrollVoucherIssued struct {
	Version int `json:"version"`
	// IdempotencyKey is stable for the request, at most 120 characters
	// (for example "payroll:<run>:<payee code>:<method>").
	IdempotencyKey string `json:"idempotency_key"`
	// Run is the pay run's number (at most 60 characters).
	Run string `json:"run"`
	// Reference is printed on the voucher (at most 64 characters).
	Reference string       `json:"reference"`
	Payee     PayrollPayee `json:"payee"`
	// Method is a payment method code (cash, bank_transfer, mobile_money,
	// cheque); a request is paid only in a payment run of the same method.
	Method string `json:"method"`
	// PayOn is the civil date to pay on (YYYY-MM-DD).
	PayOn string `json:"pay_on"`
	// Lines holds 1 to 5000 lines; Total is their sum, in the
	// organisation's currency.
	Lines []PayrollVoucherLine `json:"lines"`
	Total money.Money          `json:"total"`
}
