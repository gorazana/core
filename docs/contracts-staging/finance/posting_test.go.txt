package finance

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/gorazana/core/blocks/money"
)

func TestPostingEventValidates(t *testing.T) {
	xaf := func(minor int64) money.Money { return money.MustFromMinor(minor, "XAF") }
	event := PostingEvent{Version: PostingEventVersion, Source: SourceRef{Module: "receivables", Ref: "item-1"}, EventID: "evt-1", Date: "2026-09-01",
		Lines: []PostingLine{{Role: RoleReceivable, Amount: xaf(150000), PartyID: "person-1"}, {Role: RoleIncome, Amount: xaf(-150000), Dimensions: map[string]string{"segment": "year-1"}}}}
	if err := event.Validate(); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	var back PostingEvent
	if err := json.Unmarshal(data, &back); err != nil || back.Validate() != nil || back.Lines[0].Amount != xaf(150000) {
		t.Fatalf("round trip: %+v %v", back, err)
	}
	if PostingEventType("payroll") != "payroll.posting.recorded" {
		t.Error("event type")
	}
	broken := []func(e *PostingEvent){
		func(e *PostingEvent) { e.Version = 2 },
		func(e *PostingEvent) { e.EventID = "" },
		func(e *PostingEvent) { e.Date = "2026-9-1" },
		func(e *PostingEvent) { e.Lines = e.Lines[:1] },
		func(e *PostingEvent) { e.Lines[1].Amount = xaf(-1) },
		func(e *PostingEvent) { e.Lines[1].Amount = money.MustFromMinor(-150000, "EUR") },
		func(e *PostingEvent) { e.Lines[0].Role = "" },
	}
	for i, breakIt := range broken {
		copyEvent := event
		copyEvent.Lines = append([]PostingLine(nil), event.Lines...)
		breakIt(&copyEvent)
		if err := copyEvent.Validate(); !errors.Is(err, ErrInvalidPosting) {
			t.Errorf("case %d accepted: %v", i, err)
		}
	}
}

func TestChargeAndSourceValidation(t *testing.T) {
	if (SourceRef{Module: "fees", Ref: "run:1"}).Valid() == false || (SourceRef{Module: "fees.x", Ref: "1"}).Valid() || (SourceRef{Module: "fees"}).Valid() {
		t.Error("SourceRef.Valid")
	}
	if err := (Charge{}).Validate(); !errors.Is(err, ErrInvalidCharge) {
		t.Error("an empty charge is invalid")
	}
}
