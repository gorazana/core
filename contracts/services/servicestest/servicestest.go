package servicestest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorazana/core/blocks/money"
	"github.com/gorazana/core/contracts/finance"
	"github.com/gorazana/core/contracts/services"
)

// Participants is an in-memory services.Participants.
type Participants struct {
	mu     sync.Mutex
	people map[string]services.ParticipantFact
}

var _ services.Participants = (*Participants)(nil)

// NewParticipants returns a fake holding the given records.
func NewParticipants(records ...services.ParticipantFact) *Participants {
	p := &Participants{people: map[string]services.ParticipantFact{}}
	for _, r := range records {
		p.people[r.PersonID] = r
	}
	return p
}

// asOf returns the record as it stood on the civil date of at, as the real
// module does: within the spell (start to EndOn inclusive) a participant who
// has since left reads as active with no EndOn; after EndOn the record
// carries its final status and EndOn. ok is false before the start.
func asOf(r services.ParticipantFact, at time.Time) (services.ParticipantFact, bool) {
	day := at.UTC().Format("2006-01-02")
	if day < r.StartOn.Format("2006-01-02") {
		return services.ParticipantFact{}, false
	}
	if !r.EndOn.IsZero() && day <= r.EndOn.Format("2006-01-02") {
		r.Status = services.ParticipantActive
		r.EndOn = time.Time{}
	}
	return r, true
}

func (p *Participants) Participant(_ context.Context, personID string, at time.Time) (services.ParticipantFact, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	r, ok := p.people[personID]
	if !ok {
		return services.ParticipantFact{}, false, nil
	}
	r, ok = asOf(r, at)
	return r, ok, nil
}

func (p *Participants) Active(_ context.Context, f services.ParticipantFilter, at time.Time) ([]services.ParticipantFact, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []services.ParticipantFact
	for _, stored := range p.people {
		r, ok := asOf(stored, at)
		if ok && r.Status == services.ParticipantActive && (f.Segment == "" || r.Segment == f.Segment) && (f.Level == "" || r.Level == f.Level) && (f.GroupID == "" || r.GroupID == f.GroupID) && (f.SiteID == "" || r.SiteID == f.SiteID) &&
			(f.Programme == "" || r.Programme == f.Programme) && (f.Stage <= 0 || r.Stage == f.Stage) {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b services.ParticipantFact) int { return strings.Compare(a.Number, b.Number) })
	return out, nil
}

// SeedParticipants is the fixture ParticipantsContract expects: two active
// participants in segment "seg-1" and one in "seg-2", and one withdrawn.
func SeedParticipants() []services.ParticipantFact {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	return []services.ParticipantFact{
		{PersonID: "p-2", Number: "N-002", Status: services.ParticipantActive, Level: "lvl-1", Segment: "seg-1", GroupID: "team-a", StartOn: start},
		{PersonID: "p-1", Number: "N-001", Status: services.ParticipantActive, Level: "lvl-1", Segment: "seg-1", GroupID: "team-a", StartOn: start},
		{PersonID: "p-3", Number: "N-003", Status: services.ParticipantActive, Level: "lvl-2", Segment: "seg-2", GroupID: "team-b", StartOn: start},
		{PersonID: "p-4", Number: "N-004", Status: services.ParticipantWithdrawn, Level: "lvl-1", Segment: "seg-1", StartOn: start, EndOn: start.AddDate(0, 1, -1)},
	}
}

// ParticipantsContract checks a Participants port that holds exactly
// SeedParticipants.
func ParticipantsContract(t *testing.T, ctx context.Context, port services.Participants) {
	t.Helper()
	on := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	got, found, err := port.Participant(ctx, "p-1", on)
	if err != nil || !found || got.Segment != "seg-1" || got.Number != "N-001" {
		t.Fatalf("Participant = %+v %v %v", got, found, err)
	}
	if _, found, err := port.Participant(ctx, "nobody", on); err != nil || found {
		t.Fatalf("unknown person: %v %v", found, err)
	}
	active, err := port.Active(ctx, services.ParticipantFilter{Segment: "seg-1"}, on)
	if err != nil || len(active) != 2 || active[0].PersonID != "p-1" || active[1].PersonID != "p-2" {
		t.Fatalf("Active(seg-1) = %+v %v", active, err)
	}
	all, err := port.Active(ctx, services.ParticipantFilter{}, on)
	if err != nil || len(all) != 3 {
		t.Fatalf("Active() = %+v %v", all, err)
	}
	// "p-4" left on 2026-09-30 (the last day served). Within the spell the
	// port reads as of that day: active, no EndOn. After it: withdrawn, with
	// the EndOn. A caller learns the leaving date by asking on a later day.
	within := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	if spell, err := port.Active(ctx, services.ParticipantFilter{}, within); err != nil || len(spell) != 4 {
		t.Fatalf("a participant who left later is active within their spell: %+v %v", spell, err)
	}
	if got, found, err := port.Participant(ctx, "p-4", within); err != nil || !found || got.Status != services.ParticipantActive || !got.EndOn.IsZero() {
		t.Fatalf("Participant within the spell = %+v %v %v", got, found, err)
	}
	if got, found, err := port.Participant(ctx, "p-4", time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)); err != nil || !found || got.Status != services.ParticipantActive {
		t.Fatalf("the last day served is still active: %+v %v %v", got, found, err)
	}
	if got, found, err := port.Participant(ctx, "p-4", on); err != nil || !found || got.Status != services.ParticipantWithdrawn || got.EndOn.Format("2006-01-02") != "2026-09-30" {
		t.Fatalf("Participant after the spell = %+v %v %v", got, found, err)
	}
	before, err := port.Active(ctx, services.ParticipantFilter{}, time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC))
	if err != nil || len(before) != 0 {
		t.Fatalf("nobody is active before the start: %+v %v", before, err)
	}
}

// ErrUnknown is returned by the fake for unknown items, charges or deposits.
var ErrUnknown = errors.New("servicestest: unknown")

// Fees is an in-memory FeeCharges; Deposits gives its FeeDeposits. Prices maps item keys to
// their unit price; Payers maps a person to their fee payer.
type Fees struct {
	mu       sync.Mutex
	Prices   map[string]money.Money
	Payers   map[string]string
	charges  map[string]chargeRecord
	sources  map[string]string
	deposits map[string]services.DepositStatus
	next     int
}

type chargeRecord struct {
	request   services.ChargeRequest
	result    services.ChargeResult
	cancelled bool
}

var (
	_ services.FeeCharges  = (*Fees)(nil)
	_ services.FeeDeposits = deposits{}
)

// NewFees returns a fake with the given prices.
func NewFees(prices map[string]money.Money) *Fees {
	return &Fees{Prices: prices, Payers: map[string]string{}, charges: map[string]chargeRecord{}, sources: map[string]string{}, deposits: map[string]services.DepositStatus{}}
}

func (f *Fees) price(item string, quantity int64, amount *money.Money) (money.Money, error) {
	if amount != nil {
		if !amount.Valid() || amount.Sign() <= 0 {
			return money.Money{}, finance.ErrInvalidCharge
		}
		return *amount, nil
	}
	unit, ok := f.Prices[item]
	if !ok {
		return money.Money{}, fmt.Errorf("%w item %q", ErrUnknown, item)
	}
	if quantity <= 0 {
		quantity = 1
	}
	return unit.Mul(quantity)
}

func (f *Fees) Raise(_ context.Context, r services.ChargeRequest) (services.ChargeResult, error) {
	if !r.Source.Valid() || r.PersonID == "" {
		return services.ChargeResult{}, finance.ErrInvalidCharge
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if id, ok := f.sources[r.Source.Key()]; ok {
		prior := f.charges[id]
		if prior.request.PersonID != r.PersonID || prior.request.ItemKey != r.ItemKey {
			return services.ChargeResult{}, finance.ErrSourceConflict
		}
		result := prior.result
		result.Created = false
		return result, nil
	}
	amount, err := f.price(r.ItemKey, r.Quantity, r.Amount)
	if err != nil {
		return services.ChargeResult{}, err
	}
	f.next++
	result := services.ChargeResult{ChargeID: fmt.Sprintf("charge-%d", f.next), Created: true, Amount: amount}
	f.sources[r.Source.Key()] = result.ChargeID
	f.charges[result.ChargeID] = chargeRecord{request: r, result: result}
	return result, nil
}

func (f *Fees) Cancel(_ context.Context, chargeID, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	record, ok := f.charges[chargeID]
	if !ok {
		return ErrUnknown
	}
	record.cancelled = true
	f.charges[chargeID] = record
	return nil
}

func (f *Fees) Account(_ context.Context, personID string) (services.FeeAccountFact, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var balance money.Money
	found := false
	for _, record := range f.charges {
		if record.request.PersonID != personID || record.cancelled {
			continue
		}
		if !found {
			balance, found = record.result.Amount, true
			continue
		}
		next, err := balance.Add(record.result.Amount)
		if err != nil {
			return services.FeeAccountFact{}, false, err
		}
		balance = next
	}
	if !found {
		return services.FeeAccountFact{}, false, nil
	}
	return services.FeeAccountFact{PersonID: personID, PayerID: f.Payers[personID], Balance: balance, Overdue: money.Money{Currency: balance.Currency}}, true, nil
}

func (f *Fees) raiseDeposit(_ context.Context, r services.DepositRequest) (services.ChargeResult, error) {
	if !r.Source.Valid() || r.PersonID == "" {
		return services.ChargeResult{}, finance.ErrInvalidCharge
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := "deposit:" + r.Source.Key()
	if id, ok := f.sources[key]; ok {
		d := f.deposits[id]
		return services.ChargeResult{ChargeID: id, Amount: d.Amount}, nil
	}
	amount, err := f.price(r.ItemKey, 1, r.Amount)
	if err != nil {
		return services.ChargeResult{}, err
	}
	f.next++
	id := fmt.Sprintf("deposit-%d", f.next)
	f.sources[key] = id
	f.deposits[id] = services.DepositStatus{DepositID: id, Status: services.DepositOpen, Amount: amount, Paid: money.Money{Currency: amount.Currency}}
	return services.ChargeResult{ChargeID: id, Created: true, Amount: amount}, nil
}

func (f *Fees) Status(_ context.Context, depositID string) (services.DepositStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.deposits[depositID]
	if !ok {
		return services.DepositStatus{}, ErrUnknown
	}
	return d, nil
}

// Deposits is the fake's FeeDeposits. The two ports both name their write
// Raise, so a real adapter binds them as two values too.
func (f *Fees) Deposits() services.FeeDeposits { return deposits{f} }

type deposits struct{ f *Fees }

func (d deposits) Raise(ctx context.Context, r services.DepositRequest) (services.ChargeResult, error) {
	return d.f.raiseDeposit(ctx, r)
}
func (d deposits) Status(ctx context.Context, id string) (services.DepositStatus, error) {
	return d.f.Status(ctx, id)
}

// FeeChargesContract checks a FeeCharges port whose schedule prices item
// "item-1" at unitMinor of currency for person "p-1".
func FeeChargesContract(t *testing.T, ctx context.Context, port services.FeeCharges, unitMinor int64, currency string) {
	t.Helper()
	request := services.ChargeRequest{Source: finance.SourceRef{Module: "contracttest", Ref: "trip-1"}, PersonID: "p-1", ItemKey: "item-1", Quantity: 2, On: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)}
	first, err := port.Raise(ctx, request)
	want, _ := money.FromMinor(unitMinor*2, currency)
	if err != nil || !first.Created || first.Amount != want {
		t.Fatalf("Raise priced from the schedule = %+v %v, want %v", first, err, want)
	}
	again, err := port.Raise(ctx, request)
	if err != nil || again.Created || again.ChargeID != first.ChargeID {
		t.Fatalf("a repeated Raise must return the first charge: %+v %v", again, err)
	}
	explicit, _ := money.FromMinor(unitMinor*5, currency)
	other := request
	other.Source.Ref, other.Amount = "trip-2", &explicit
	second, err := port.Raise(ctx, other)
	if err != nil || second.Amount != explicit {
		t.Fatalf("an explicit amount wins: %+v %v", second, err)
	}
	account, found, err := port.Account(ctx, "p-1")
	if total, _ := want.Add(explicit); err != nil || !found || account.Balance != total {
		t.Fatalf("Account = %+v %v %v", account, found, err)
	}
	if err := port.Cancel(ctx, second.ChargeID, "synthetic"); err != nil {
		t.Fatal(err)
	}
	if account, _, _ = port.Account(ctx, "p-1"); account.Balance != want {
		t.Fatalf("a cancelled charge leaves the balance: %+v", account)
	}
	if _, err := port.Raise(ctx, services.ChargeRequest{PersonID: "p-1", ItemKey: "item-1"}); err == nil {
		t.Fatal("a request without a source must fail")
	}
}
