package financetest

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/gorazana/core/blocks/money"
	"github.com/gorazana/core/contracts/finance"
)

// Receivables is an in-memory ReceivablesPosting. It keeps items by source,
// so a repeated Raise returns the first item.
type Receivables struct {
	mu      sync.Mutex
	items   map[string]finance.ItemFact // by item ID
	sources map[string]string           // source key → item ID
	charges map[string]finance.Charge   // item ID → charge
	credits map[string]finance.Credit   // credit source key → credit
	closed  map[string]int              // batch key → invoices issued
	// onAccount is the credit on account per payer, in minor units.
	onAccount map[string]int64
	next      int
}

var _ finance.ReceivablesPosting = (*Receivables)(nil)

// NewReceivables returns an empty fake.
func NewReceivables() *Receivables {
	return &Receivables{items: map[string]finance.ItemFact{}, sources: map[string]string{}, charges: map[string]finance.Charge{}, credits: map[string]finance.Credit{}, closed: map[string]int{}, onAccount: map[string]int64{}}
}

func (r *Receivables) Raise(_ context.Context, c finance.Charge) (finance.Posted, error) {
	if err := c.Validate(); err != nil {
		return finance.Posted{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if id, ok := r.sources[c.Source.Key()]; ok {
		prior := r.charges[id]
		if prior.PayerID != c.PayerID || prior.Amount != c.Amount || prior.BeneficiaryID != c.BeneficiaryID {
			return finance.Posted{}, finance.ErrSourceConflict
		}
		return finance.Posted{ItemID: id}, nil
	}
	if c.BatchRef != "" {
		if _, closed := r.closed[c.Source.Module+":"+c.BatchRef]; closed {
			return finance.Posted{}, finance.ErrBatchClosed
		}
	}
	r.next++
	id := fmt.Sprintf("item-%d", r.next)
	r.sources[c.Source.Key()] = id
	r.charges[id] = c
	r.items[id] = finance.ItemFact{ItemID: id, Source: c.Source, PayerID: c.PayerID, BeneficiaryID: c.BeneficiaryID, Amount: c.Amount, Open: c.Amount, Paid: money.Money{Currency: c.Amount.Currency}, Credited: money.Money{Currency: c.Amount.Currency}, Status: finance.ItemOpen, DueOn: c.DueOn}
	return finance.Posted{ItemID: id, Created: true}, nil
}

func (r *Receivables) IssueBatch(_ context.Context, batch finance.SourceRef) (finance.BatchIssued, error) {
	if !batch.Valid() {
		return finance.BatchIssued{}, finance.ErrInvalidCharge
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if n, ok := r.closed[batch.Key()]; ok {
		return finance.BatchIssued{Invoices: n}, nil
	}
	payers := map[string]bool{}
	for _, c := range r.charges {
		if c.Source.Module == batch.Module && c.BatchRef == batch.Ref {
			payers[c.PayerID] = true
		}
	}
	r.closed[batch.Key()] = len(payers)
	return finance.BatchIssued{Invoices: len(payers), Created: true}, nil
}

func (r *Receivables) Credit(_ context.Context, c finance.Credit) (finance.Posted, error) {
	if !c.Source.Valid() || !c.Amount.Valid() || c.Amount.Sign() <= 0 {
		return finance.Posted{}, finance.ErrInvalidCharge
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if prior, ok := r.credits[c.Source.Key()]; ok {
		if prior.ItemID != c.ItemID || prior.Amount != c.Amount {
			return finance.Posted{}, finance.ErrSourceConflict
		}
		return finance.Posted{ItemID: "credit-" + c.Source.Key()}, nil
	}
	item, ok := r.items[c.ItemID]
	if !ok {
		return finance.Posted{}, fmt.Errorf("%w: unknown item", finance.ErrInvalidCharge)
	}
	applied := c.Amount
	if over, err := c.Amount.Sub(item.Open); err != nil {
		return finance.Posted{}, fmt.Errorf("%w: currency", finance.ErrInvalidCharge)
	} else if over.Sign() > 0 {
		// The excess becomes credit on the payer's account.
		applied = item.Open
		r.onAccount[item.PayerID] += over.Minor
	}
	item.Open, _ = item.Open.Sub(applied)
	item.Credited, _ = item.Credited.Add(applied)
	if item.Open.IsZero() {
		item.Status = finance.ItemCancelled
		if item.Paid.Sign() > 0 {
			item.Status = finance.ItemPaid
		}
	}
	r.items[c.ItemID] = item
	r.credits[c.Source.Key()] = c
	return finance.Posted{ItemID: "credit-" + c.Source.Key(), Created: true}, nil
}

// OnAccount is the credit on account of a payer, in minor units.
func (r *Receivables) OnAccount(payerID string) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.onAccount[payerID]
}

func (r *Receivables) Item(_ context.Context, source finance.SourceRef) (finance.ItemFact, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.sources[source.Key()]
	if !ok {
		return finance.ItemFact{}, false, nil
	}
	return r.items[id], true, nil
}

// Pay marks an item paid in full (a test stands in for a receipt).
func (r *Receivables) Pay(itemID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	item := r.items[itemID]
	item.Paid, _ = item.Paid.Add(item.Open)
	item.Open, item.Status = money.Money{Minor: 0, Currency: item.Amount.Currency}, finance.ItemPaid
	r.items[itemID] = item
}

// ReceivablesPostingContract checks the behaviour every ReceivablesPosting
// must have, on a port that holds no items yet. currency is the tenant's
// currency.
func ReceivablesPostingContract(t *testing.T, ctx context.Context, port finance.ReceivablesPosting, payerID, currency string) {
	t.Helper()
	amount, err := money.FromMinor(150000, currency)
	if err != nil {
		t.Fatal(err)
	}
	due := time.Date(2026, 9, 15, 0, 0, 0, 0, time.UTC)
	charge := finance.Charge{Source: finance.SourceRef{Module: "contracttest", Ref: "charge-1"}, PayerID: payerID, ItemCode: "tuition", Description: "Synthetic charge", Amount: amount, IssuedOn: due.AddDate(0, 0, -14), DueOn: due}
	first, err := port.Raise(ctx, charge)
	if err != nil || !first.Created || first.ItemID == "" {
		t.Fatalf("first Raise = %+v %v", first, err)
	}
	again, err := port.Raise(ctx, charge)
	if err != nil || again.Created || again.ItemID != first.ItemID {
		t.Fatalf("a repeated Raise must return the first item: %+v %v", again, err)
	}
	changed := charge
	changed.Amount, _ = money.FromMinor(1, currency)
	if _, err := port.Raise(ctx, changed); err == nil {
		t.Fatal("reusing a source for a different amount must fail")
	}
	item, found, err := port.Item(ctx, charge.Source)
	if err != nil || !found || item.ItemID != first.ItemID || item.Amount != amount || item.Open != amount || item.Status != finance.ItemOpen {
		t.Fatalf("Item = %+v %v %v", item, found, err)
	}
	if _, found, err := port.Item(ctx, finance.SourceRef{Module: "contracttest", Ref: "missing"}); err != nil || found {
		t.Fatalf("an unknown source is not found: %v %v", found, err)
	}
	part, _ := money.FromMinor(50000, currency)
	credit := finance.Credit{Source: finance.SourceRef{Module: "contracttest", Ref: "credit-1"}, ItemID: first.ItemID, Amount: part, Reason: "waiver"}
	posted, err := port.Credit(ctx, credit)
	if err != nil || !posted.Created {
		t.Fatalf("Credit = %+v %v", posted, err)
	}
	if posted, err := port.Credit(ctx, credit); err != nil || posted.Created {
		t.Fatalf("a repeated Credit must not apply twice: %+v %v", posted, err)
	}
	item, _, _ = port.Item(ctx, charge.Source)
	if want, _ := amount.Sub(part); item.Open != want {
		t.Fatalf("open after credit = %v, want %v", item.Open, want)
	}
	if _, err := port.Raise(ctx, finance.Charge{Source: finance.SourceRef{Module: "contracttest", Ref: "bad"}, PayerID: payerID, DueOn: due}); err == nil {
		t.Fatal("a charge without an amount must fail")
	}
	if item.Paid.Sign() != 0 || item.Credited != part {
		t.Fatalf("after a credit: paid %v credited %v, want 0 and %v", item.Paid, item.Credited, part)
	}
	// A credit above the open amount is accepted: the open part is
	// credited and the excess becomes credit on the payer's account.
	over := finance.Credit{Source: finance.SourceRef{Module: "contracttest", Ref: "credit-over"}, ItemID: first.ItemID, Amount: amount, Reason: "leaver"}
	if posted, err := port.Credit(ctx, over); err != nil || !posted.Created {
		t.Fatalf("a credit above the open amount must be accepted: %+v %v", posted, err)
	}
	item, _, _ = port.Item(ctx, charge.Source)
	if !item.Open.IsZero() || item.Credited != amount || item.Status != finance.ItemCancelled {
		t.Fatalf("after the over-credit: %+v", item)
	}
	batch := finance.SourceRef{Module: "contracttest", Ref: "run-1"}
	inBatch := charge
	inBatch.Source = finance.SourceRef{Module: "contracttest", Ref: "run-1:a"}
	inBatch.BatchRef = batch.Ref
	if posted, err := port.Raise(ctx, inBatch); err != nil || !posted.Created {
		t.Fatalf("Raise in a batch = %+v %v", posted, err)
	}
	second := inBatch
	second.Source = finance.SourceRef{Module: "contracttest", Ref: "run-1:b"}
	if posted, err := port.Raise(ctx, second); err != nil || !posted.Created {
		t.Fatalf("second Raise in a batch = %+v %v", posted, err)
	}
	issued, err := port.IssueBatch(ctx, batch)
	if err != nil || !issued.Created || issued.Invoices != 1 {
		t.Fatalf("IssueBatch must issue one invoice per payer: %+v %v", issued, err)
	}
	if issued, err := port.IssueBatch(ctx, batch); err != nil || issued.Created || issued.Invoices != 1 {
		t.Fatalf("a repeated IssueBatch must issue nothing more: %+v %v", issued, err)
	}
	if posted, err := port.Raise(ctx, inBatch); err != nil || posted.Created {
		t.Fatalf("repeating a posted source of a closed batch returns it: %+v %v", posted, err)
	}
	late := inBatch
	late.Source = finance.SourceRef{Module: "contracttest", Ref: "run-1:late"}
	if _, err := port.Raise(ctx, late); !errors.Is(err, finance.ErrBatchClosed) {
		t.Fatalf("a new charge for an issued batch must fail with ErrBatchClosed: %v", err)
	}
	if _, err := port.IssueBatch(ctx, finance.SourceRef{Module: "contracttest"}); err == nil {
		t.Fatal("IssueBatch without a batch reference must fail")
	}
}
