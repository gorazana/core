// people.go: ports implemented by People.
//
// Contract   Binding key       Implemented by  Used by
// Workforce  WorkforceBinding  People          Payroll (workers only through it), Payables (payroll payouts), other modules
//
// Event                       Version  Published by                          Consumed by
// people.worker.pay_declared  1        People (staff import, contract form)  Payroll (recurring base pay item or salary category, pending payment account)
//
// Only what the school MWS needs is here: a worker's facts, the
// signed-in worker ("my payslips") and the active workers of a pay group.
package hr

import (
	"context"
	"time"

	"github.com/gorazana/core/blocks/money"
)

const WorkforceBinding = "people.workforce"

// Worker statuses.
const (
	WorkerActive = "active"
	WorkerLeft   = "left"
)

// ContractFact is one employment contract of a worker. It never carries
// pay amounts or bank details; payroll keeps those itself.
type ContractFact struct {
	ID string
	// Kind is a code such as "employment" or "appointment".
	Kind string
	// EmployerID is the Directory organisation that employs the worker.
	EmployerID string
	// PayGroup is the code of the pay group the contract is paid in.
	PayGroup        string
	ManagerPersonID string
	PositionID      string
	// FTEPermille is the full-time equivalent in thousandths (1000 = full time).
	FTEPermille int
	// StartOn and EndOn are civil dates; a zero EndOn is open-ended.
	StartOn time.Time
	EndOn   time.Time
}

// ActiveOn reports whether the contract covers the civil date of at.
func (c ContractFact) ActiveOn(at time.Time) bool {
	day := civil(at)
	return !day.Before(civil(c.StartOn)) && (c.EndOn.IsZero() || !day.After(civil(c.EndOn)))
}

func civil(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// WorkerFacts is what another module may read about a worker: no names
// (read them from Directory by PersonID), no pay or bank values.
type WorkerFacts struct {
	PersonID string
	// Number is the worker number printed on payslips.
	Number string
	// WorkerType is a code from people's worker types list.
	WorkerType string
	// JobTitle is a code from people's job titles list; it may be empty.
	JobTitle string
	// Status is the status today. A worker who has left still appears in
	// ActiveWorkers for a date on which a contract was in force.
	Status    string
	Contracts []ContractFact
}

// WorkerFilter narrows ActiveWorkers; empty fields match everything.
type WorkerFilter struct {
	PayGroup    string
	EmployerID  string
	WorkerTypes []string
}

// Workforce reads the worker register in the tenant scope of ctx. Callers
// authorize their own operation (a payroll run); Self needs no permission
// beyond being signed in.
type Workforce interface {
	Worker(ctx context.Context, personID string) (WorkerFacts, bool, error)
	// Self is the worker linked to the signed-in account, if any.
	Self(ctx context.Context) (WorkerFacts, bool, error)
	// ActiveWorkers lists workers with a contract active on asOf that
	// matches the filter; each result carries only those contracts. It
	// goes by the contracts, not by today's status: a worker who has left
	// is listed for an earlier date on which a contract was in force.
	ActiveWorkers(ctx context.Context, filter WorkerFilter, asOf time.Time) ([]WorkerFacts, error)
}

// WorkerPayDeclaredEvent hands the pay and the payment account declared
// for a worker (the staff import) to Payroll, so one import is enough.
// People publishes it in the transaction that creates the worker; Payroll
// files the base pay as a recurring pay item and the account as a PENDING
// payment account. Nothing here verifies an account or approves anything:
// Payroll's second-person verification still applies, and ActorID (who
// imported) is the person who "entered" the account. People publishes only
// what the importer may enter in Payroll and what the shared account rule
// (core/blocks/payaccount) accepts; Payroll checks the importer's
// permissions, the own-record rule and the account again on receipt.
const (
	WorkerPayDeclaredEvent   = "people.worker.pay_declared"
	WorkerPayDeclaredVersion = 1
)

// DeclaredAccount is a declared payment account. The account number never
// travels in clear: NumberCipher is the number encrypted with the
// application key (the framework's Crypt, as People and Payroll store
// account numbers); it is empty for methods without an account (cash).
type DeclaredAccount struct {
	// Method is a payment method code (bank_transfer, mobile_money, cash,
	// cheque).
	Method string `json:"method"`
	// Provider is the bank or operator (at most 80 characters).
	Provider     string `json:"provider,omitempty"`
	NumberCipher string `json:"number_cipher,omitempty"`
}

// DeclaredScale is a salary category code and step code ("" for a
// category without steps), as Payroll's read source payroll.pay_scales
// lists them.
type DeclaredScale struct {
	Code string `json:"code"`
	Step string `json:"step,omitempty"`
}

// WorkerPayDeclared is the version 1 payload. The consumer is idempotent
// on SourceRef and refuses a different payload under the same reference.
// At least one of BasePay, PayScale and Account is set.
type WorkerPayDeclared struct {
	Version int `json:"version"`
	// SourceRef is stable for the declaration, at most 120 characters (for
	// example "people.contract:<contract id>").
	SourceRef string `json:"source_ref"`
	PersonID  string `json:"person_id"`
	// WorkerNumber is the worker number, for messages and audits.
	WorkerNumber string `json:"worker_number"`
	// ContractID is ContractFact.ID of the contract the pay belongs to.
	ContractID string `json:"contract_id"`
	// ValidFrom is the civil date (YYYY-MM-DD) the pay applies from: the
	// contract's start.
	ValidFrom string `json:"valid_from"`
	// BasePay is the base pay per month, when one was declared.
	BasePay *money.Money `json:"base_pay,omitempty"`
	// Account is the declared payment account, when one was declared.
	Account *DeclaredAccount `json:"account,omitempty"`
	// PayScale places the contract on one of Payroll's salary categories
	// (and a step) instead of a BasePay amount; never both. Added after
	// version 1 shipped: it is optional and omitted when empty, so a
	// payload without it reads as before.
	PayScale *DeclaredScale `json:"pay_scale,omitempty"`
	// ActorID is the account that imported the declaration.
	ActorID uint `json:"actor_id"`
}

// Valid reports whether the payload is complete enough to file.
func (e WorkerPayDeclared) Valid() bool {
	if e.Version != WorkerPayDeclaredVersion || e.SourceRef == "" || len(e.SourceRef) > 120 || e.PersonID == "" || e.ContractID == "" || e.ActorID == 0 {
		return false
	}
	if _, err := time.Parse(time.DateOnly, e.ValidFrom); err != nil {
		return false
	}
	if e.BasePay == nil && e.Account == nil && e.PayScale == nil {
		return false
	}
	if e.PayScale != nil && (e.BasePay != nil || e.PayScale.Code == "" || len(e.PayScale.Code) > 24 || len(e.PayScale.Step) > 16) {
		return false
	}
	if e.BasePay != nil && e.BasePay.Sign() <= 0 {
		return false
	}
	return e.Account == nil || e.Account.Method != ""
}
