package hrtest

import (
	"context"
	"testing"
	"time"

	"github.com/gorazana/core/blocks/money"
	"github.com/gorazana/core/contracts/hr"
)

func TestFakeWorkforcePassesTheContract(t *testing.T) {
	fake := NewWorkforce(SeedWorkers()...)
	WorkforceContract(t, context.Background(), fake)
	fake.SelfID = "w-active"
	if self, ok, _ := fake.Self(context.Background()); !ok || self.PersonID != "w-active" {
		t.Fatal("Self")
	}
}

func TestFlatRulesAddsTheStatutoryLine(t *testing.T) {
	xaf := func(m int64) money.Money { return money.MustFromMinor(m, "XAF") }
	rules := FlatRules{Code: "ZZ", RateBPS: 1000}
	result, err := rules.Calculate(context.Background(), hr.PayInputSet{Country: "ZZ", Currency: "XAF", From: time.Now(), To: time.Now(),
		Workers: []hr.PayInput{{PersonID: "w-active", Lines: []hr.PayLine{{Component: "basic", Kind: hr.PayEarning, Amount: xaf(300000), Taxable: true}, {Component: "transport", Kind: hr.PayEarning, Amount: xaf(20000)}}}}})
	if err != nil || len(result.Workers) != 1 {
		t.Fatal(err)
	}
	out := result.Workers[0]
	if out.Gross != xaf(320000) || out.Net != xaf(290000) || out.Lines[len(out.Lines)-1].Amount != xaf(30000) {
		t.Fatalf("result = %+v", out)
	}
}
