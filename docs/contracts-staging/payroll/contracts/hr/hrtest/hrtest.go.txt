package hrtest

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/gorazana/core/blocks/money"
	"github.com/gorazana/core/contracts/hr"
)

// Workforce is an in-memory hr.Workforce. SelfID names the signed-in
// worker's person ID ("" for none).
type Workforce struct {
	mu      sync.Mutex
	workers map[string]hr.WorkerFacts
	SelfID  string
}

var _ hr.Workforce = (*Workforce)(nil)

// NewWorkforce returns a fake holding the given workers.
func NewWorkforce(workers ...hr.WorkerFacts) *Workforce {
	w := &Workforce{workers: map[string]hr.WorkerFacts{}}
	for _, worker := range workers {
		w.workers[worker.PersonID] = worker
	}
	return w
}

// Put adds or replaces a worker.
func (w *Workforce) Put(worker hr.WorkerFacts) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.workers[worker.PersonID] = worker
}

func (w *Workforce) Worker(_ context.Context, personID string) (hr.WorkerFacts, bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	worker, ok := w.workers[personID]
	return worker, ok, nil
}

func (w *Workforce) Self(ctx context.Context) (hr.WorkerFacts, bool, error) {
	if w.SelfID == "" {
		return hr.WorkerFacts{}, false, nil
	}
	return w.Worker(ctx, w.SelfID)
}

func (w *Workforce) ActiveWorkers(_ context.Context, filter hr.WorkerFilter, asOf time.Time) ([]hr.WorkerFacts, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []hr.WorkerFacts
	for _, worker := range w.workers {
		if len(filter.WorkerTypes) > 0 && !slices.Contains(filter.WorkerTypes, worker.WorkerType) {
			continue
		}
		var contracts []hr.ContractFact
		for _, c := range worker.Contracts {
			if c.ActiveOn(asOf) && (filter.PayGroup == "" || c.PayGroup == filter.PayGroup) && (filter.EmployerID == "" || c.EmployerID == filter.EmployerID) {
				contracts = append(contracts, c)
			}
		}
		if len(contracts) > 0 {
			worker.Contracts = contracts
			out = append(out, worker)
		}
	}
	slices.SortFunc(out, func(a, b hr.WorkerFacts) int { return compare(a.PersonID, b.PersonID) })
	return out, nil
}

func compare(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// WorkforceContract checks a Workforce that holds exactly the fixture of
// SeedWorkers (an active "monthly" worker "w-active" whose contract runs
// 2026-01-01 to 2026-12-31, and a worker "w-left" who has left).
func WorkforceContract(t *testing.T, ctx context.Context, port hr.Workforce) {
	t.Helper()
	worker, found, err := port.Worker(ctx, "w-active")
	if err != nil || !found || worker.Status != hr.WorkerActive || len(worker.Contracts) != 1 {
		t.Fatalf("Worker = %+v %v %v", worker, found, err)
	}
	if _, found, err := port.Worker(ctx, "nobody"); err != nil || found {
		t.Fatalf("an unknown person is not a worker: %v %v", found, err)
	}
	active, err := port.ActiveWorkers(ctx, hr.WorkerFilter{PayGroup: "monthly"}, time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC))
	if err != nil || len(active) != 1 || active[0].PersonID != "w-active" {
		t.Fatalf("ActiveWorkers = %+v %v", active, err)
	}
	after, err := port.ActiveWorkers(ctx, hr.WorkerFilter{}, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || len(after) != 0 {
		t.Fatalf("no contract is active after its end: %+v %v", after, err)
	}
	past, err := port.ActiveWorkers(ctx, hr.WorkerFilter{}, time.Date(2025, 6, 30, 0, 0, 0, 0, time.UTC))
	if err != nil || len(past) != 1 || past[0].PersonID != "w-left" {
		t.Fatalf("a worker who has left is listed for a date their contract was in force: %+v %v", past, err)
	}
	if worker.Number == "" {
		t.Fatalf("a worker carries a number: %+v", worker)
	}
	other, err := port.ActiveWorkers(ctx, hr.WorkerFilter{PayGroup: "weekly"}, time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC))
	if err != nil || len(other) != 0 {
		t.Fatalf("the pay group filter: %+v %v", other, err)
	}
}

// SeedWorkers is the fixture WorkforceContract expects.
func SeedWorkers() []hr.WorkerFacts {
	return []hr.WorkerFacts{
		{PersonID: "w-active", Number: "W-00001", WorkerType: "staff", Status: hr.WorkerActive, Contracts: []hr.ContractFact{{ID: "c-1", Kind: "employment", EmployerID: "org-1", PayGroup: "monthly", FTEPermille: 1000,
			StartOn: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), EndOn: time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)}}},
		{PersonID: "w-left", Number: "W-00002", WorkerType: "staff", Status: hr.WorkerLeft, Contracts: []hr.ContractFact{{ID: "c-2", Kind: "employment", PayGroup: "monthly", StartOn: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), EndOn: time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)}}},
	}
}

// FlatRules is a fake country pack: it deducts a flat rate (in basis
// points) of the taxable earnings as "income_tax".
type FlatRules struct {
	Code    string
	RateBPS int64
}

var _ hr.PayrollRules = FlatRules{}

func (r FlatRules) Country() string             { return r.Code }
func (r FlatRules) Version(on time.Time) string { return on.Format("2006") }

func (r FlatRules) Calculate(_ context.Context, input hr.PayInputSet) (hr.PayResult, error) {
	var result hr.PayResult
	for _, worker := range input.Workers {
		gross, _ := money.Zero(input.Currency)
		taxable, _ := money.Zero(input.Currency)
		deductions, _ := money.Zero(input.Currency)
		out := hr.PayOutput{PersonID: worker.PersonID, ContractID: worker.ContractID, Lines: append([]hr.PayLine(nil), worker.Lines...)}
		var err error
		for _, line := range worker.Lines {
			switch line.Kind {
			case hr.PayEarning:
				if gross, err = gross.Add(line.Amount); err != nil {
					return hr.PayResult{}, err
				}
				if line.Taxable {
					taxable, _ = taxable.Add(line.Amount)
				}
			case hr.PayDeduction:
				deductions, _ = deductions.Add(line.Amount)
			}
		}
		tax, err := taxable.MulRatio(r.RateBPS, 10000, money.HalfUp)
		if err != nil {
			return hr.PayResult{}, err
		}
		out.Lines = append(out.Lines, hr.PayLine{Component: "income_tax", Kind: hr.PayDeduction, Amount: tax})
		deductions, _ = deductions.Add(tax)
		out.Gross = gross
		out.Net, _ = gross.Sub(deductions)
		result.Workers = append(result.Workers, out)
	}
	return result, nil
}
