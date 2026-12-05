package module

import (
	"context"
	"testing"

	"github.com/gorazana/core/contracts/hr/hrtest"
	"github.com/gorazana/core/contracts/pipelines"
	"github.com/gorazana/core/contracts/pipelines/pipelinestest"
)

func TestConversionTargetRegistry(t *testing.T) {
	r := New("core", "participants", "receivables")
	r.ConversionTargets("receivables", pipelinestest.NewTarget("receivables", "customer"))
	r.ConversionTargets("participants", pipelinestest.NewTarget("participants", "admit"))
	reader, err := r.ConversionTargetReader()
	if err != nil || len(reader.Targets()) != 2 || reader.Targets()[0].Definition().Key != "participants.admit" {
		t.Fatalf("reader = %v %v", reader, err)
	}
	if _, ok := reader.Target("receivables.customer"); !ok {
		t.Fatal("Target")
	}
	// Every registered target passes the shared contract, as Pipelines'
	// lane will check for real targets.
	for _, target := range reader.Targets() {
		fake := target.(*pipelinestest.Target)
		pipelinestest.ConversionTargetContract(t, context.Background(), target, pipelines.ConversionRequest{SubjectID: "person-1"}, func() { fake.LoseNext = true })
	}
	for name, register := range map[string]func(*Registry){
		"outside its owner": func(r *Registry) { r.ConversionTargets("people", pipelinestest.NewTarget("directory", "person")) },
		"twice": func(r *Registry) {
			r.ConversionTargets("people", pipelinestest.NewTarget("people", "worker"))
			r.ConversionTargets("people", pipelinestest.NewTarget("people", "worker"))
		},
		"unknown owner": func(r *Registry) { r.ConversionTargets("strangers", pipelinestest.NewTarget("strangers", "x")) },
		"nil":           func(r *Registry) { r.ConversionTargets("people", nil) },
	} {
		bad := New("core", "people")
		register(bad)
		if _, err := bad.ConversionTargetReader(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestPayrollPacksByCountryWithGenericFallback(t *testing.T) {
	r := New("core", "payroll", "payroll_cm")
	r.PayrollPacks("payroll", hrtest.FlatRules{Code: ""})
	r.PayrollPacks("payroll_cm", hrtest.FlatRules{Code: "CM", RateBPS: 1000})
	packs, err := r.PayrollPackReader()
	if err != nil {
		t.Fatal(err)
	}
	if rules, ok := packs.Rules("CM"); !ok || rules.Country() != "CM" {
		t.Fatalf("CM = %v %v", rules, ok)
	}
	if rules, ok := packs.Rules("NG"); !ok || rules.Country() != "" {
		t.Fatalf("a country without a pack uses the generic calculator: %v %v", rules, ok)
	}
	if rules, ok := packs.Rules(""); !ok || rules.Country() != "" {
		t.Fatalf("no country = %v %v", rules, ok)
	}
	if got := packs.Countries(); len(got) != 1 || got[0] != "CM" {
		t.Fatalf("Countries = %v", got)
	}
	for name, register := range map[string]func(*Registry){
		"duplicate": func(r *Registry) {
			r.PayrollPacks("payroll", hrtest.FlatRules{Code: "CM"})
			r.PayrollPacks("payroll", hrtest.FlatRules{Code: "CM"})
		},
		"lowercase": func(r *Registry) { r.PayrollPacks("payroll", hrtest.FlatRules{Code: "cm"}) },
	} {
		bad := New("core", "payroll")
		register(bad)
		if _, err := bad.PayrollPackReader(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	empty, _ := New("core").PayrollPackReader()
	if _, ok := empty.Rules("CM"); ok {
		t.Fatal("no packs")
	}
}
