package pipelinestest

import (
	"context"
	"errors"
	"testing"

	"github.com/gorazana/core/contracts/pipelines"
)

func TestFakeTargetPassesTheContract(t *testing.T) {
	target := NewTarget("participants", "admit")
	ConversionTargetContract(t, context.Background(), target, pipelines.ConversionRequest{PipelineKey: "admissions", EntryID: "entry-1", SubjectID: "person-1"}, func() { target.LoseNext = true })
}

func TestRegistryValidatesAndOrdersTargets(t *testing.T) {
	registry := NewRegistry()
	for _, target := range []*Target{NewTarget("receivables", "customer"), NewTarget("participants", "admit")} {
		if err := registry.Register(target); err != nil {
			t.Fatal(err)
		}
	}
	if err := registry.Register(NewTarget("participants", "admit")); !errors.Is(err, pipelines.ErrDuplicateTarget) {
		t.Fatalf("duplicate: %v", err)
	}
	bad := NewTarget("people", "worker")
	bad.Def.Module = "directory"
	if err := registry.Register(bad); !errors.Is(err, pipelines.ErrInvalidTarget) {
		t.Fatalf("a key outside its module: %v", err)
	}
	bad = NewTarget("people", "worker")
	bad.Def.Inputs = []pipelines.ConversionInput{{Key: "start", Labels: map[string]string{"en": "Start"}, Type: "date"}, {Key: "start", Labels: map[string]string{"en": "Start"}, Type: "date"}}
	if err := registry.Register(bad); !errors.Is(err, pipelines.ErrInvalidTarget) {
		t.Fatalf("duplicate inputs: %v", err)
	}
	targets := registry.Targets()
	if len(targets) != 2 || targets[0].Definition().Key != "participants.admit" {
		t.Fatalf("Targets = %v", targets)
	}
	if _, ok := registry.Target("receivables.customer"); !ok {
		t.Fatal("Target")
	}
}
