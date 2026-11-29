// payroll_rules.go: ports implemented by payroll rules packs.
//
// Contract      Binding key          Implemented by                                   Used by
// PayrollRules  none (registered)    payroll_<country> packs; Payroll's generic calculator ("")  Payroll
// PayrollPacks  none (core/module.PayrollPacks, read with PayrollPackReader)  core/module registry  Payroll
//
// Country is a per-organisation choice and several country packs
// can be installed in one product (MWS plan §10). Each pack registers with
// core/module.PayrollPacks under its ISO 3166-1 alpha-2 country; Payroll
// registers its generic calculator (tenant-configured fixed, percentage and
// banded components) under the country "". Payroll resolves the rules of the
// organisation's country (core/module.PayrollRulesFor reads the
// organisation profile): the country's pack, else the generic calculator.
package hr

import (
	"context"
	"time"

	"github.com/gorazana/core/blocks/money"
)

// Pay line kinds.
const (
	PayEarning      = "earning"
	PayDeduction    = "deduction"
	PayEmployerCost = "employer_cost"
)

// PayLine is one computed or entered line of a payslip.
type PayLine struct {
	// Component is the pay component code ("basic", "income_tax").
	Component string
	Kind      string
	// Amount is positive; Kind says how it counts.
	Amount money.Money
	// Taxable and Contributable tell a pack which bases the line joins.
	Taxable       bool
	Contributable bool
}

// PayInput is one worker's lines for the period before statutory rules.
type PayInput struct {
	PersonID   string
	ContractID string
	Lines      []PayLine
}

// PayInputSet is one run: the organisation's entity, country and currency,
// the period and every worker's input.
type PayInputSet struct {
	RunID    string
	EntityID string
	// Country is the ISO 3166-1 alpha-2 code the pack must match.
	Country  string
	Currency string
	From, To time.Time
	Workers  []PayInput
}

// PayOutput is one worker's result: the input lines plus the pack's lines.
type PayOutput struct {
	PersonID   string
	ContractID string
	Lines      []PayLine
	Gross      money.Money
	Net        money.Money
}

// PayResult is the result of a run, in the order of the input workers.
type PayResult struct {
	Workers []PayOutput
}

// PayrollPacks is the registry of rules packs by country.
type PayrollPacks interface {
	// Rules returns the pack of a country, else the generic calculator
	// registered under ""; false when neither is registered.
	Rules(country string) (PayrollRules, bool)
	// Countries lists the countries with a pack, ordered ("" excluded).
	Countries() []string
}

// PayrollRules applies one country's statutory rules. Calculate is pure
// for a given input and rules version: no writes, so a run can be
// recalculated until it is approved.
type PayrollRules interface {
	// Country is the ISO 3166-1 alpha-2 code the pack serves ("CM"), or ""
	// for the generic calculator.
	Country() string
	// Version names the rules in force (for example the tax year).
	Version(on time.Time) string
	Calculate(ctx context.Context, input PayInputSet) (PayResult, error)
}
