package servicestest

import (
	"context"
	"testing"
	"time"

	"github.com/gorazana/core/blocks/money"
	"github.com/gorazana/core/contracts/finance"
	"github.com/gorazana/core/contracts/services"
)

func TestFakesPassTheContracts(t *testing.T) {
	ctx := context.Background()
	ParticipantsContract(t, ctx, NewParticipants(SeedParticipants()...))
	FeeChargesContract(t, ctx, NewFees(map[string]money.Money{"item-1": money.MustFromMinor(2500, "XAF")}), 2500, "XAF")
}

func TestFakeDepositsAreIdempotent(t *testing.T) {
	ctx := context.Background()
	fees := NewFees(map[string]money.Money{"deposit": money.MustFromMinor(50000, "XAF")}).Deposits()
	request := services.DepositRequest{Source: finance.SourceRef{Module: "pipelines", Ref: "offer-1"}, PersonID: "p-1", ItemKey: "deposit"}
	first, err := fees.Raise(ctx, request)
	if err != nil || !first.Created {
		t.Fatal(err)
	}
	again, _ := fees.Raise(ctx, request)
	status, err := fees.Status(ctx, first.ChargeID)
	if again.Created || again.ChargeID != first.ChargeID || err != nil || status.Status != services.DepositOpen {
		t.Fatalf("deposit = %+v %+v %v", again, status, err)
	}
}

func TestFakeFiltersByProgrammeAndStage(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	fake := NewParticipants(
		services.ParticipantFact{PersonID: "a", Number: "1", Status: services.ParticipantActive, Level: "l1", Programme: "general", Stage: 1, StartOn: start},
		services.ParticipantFact{PersonID: "b", Number: "2", Status: services.ParticipantActive, Level: "f1", Programme: "technical", Stage: 1, StartOn: start},
		services.ParticipantFact{PersonID: "c", Number: "3", Status: services.ParticipantActive, Level: "l2", Programme: "general", Stage: 2, StartOn: start},
	)
	on := start.AddDate(0, 1, 0)
	if got, _ := fake.Active(ctx, services.ParticipantFilter{Programme: "general"}, on); len(got) != 2 {
		t.Fatalf("programme = %+v", got)
	}
	if got, _ := fake.Active(ctx, services.ParticipantFilter{Stage: 1}, on); len(got) != 2 || got[0].PersonID != "a" || got[1].PersonID != "b" {
		t.Fatalf("stage = %+v", got)
	}
	if got, _ := fake.Active(ctx, services.ParticipantFilter{Programme: "general", Stage: 1}, on); len(got) != 1 {
		t.Fatalf("both = %+v", got)
	}
}
