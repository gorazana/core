package module

import (
	"context"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"

	corecontracts "github.com/gorazana/core/contracts"
)

func TestFeaturesRegistry(t *testing.T) {
	r := New("core", "files")
	r.Features("files", corecontracts.Feature{Key: "files.storage_mb", Label: "files.feature_storage", Kind: corecontracts.FeatureQuantity, Unit: "mb", Quantity: -1},
		corecontracts.Feature{Key: "files.share_links", Label: "files.feature_links", Kind: corecontracts.FeatureBoolean, Default: true})
	list, err := r.FeatureList()
	if err != nil || len(list) != 2 {
		t.Fatalf("features = %v %v", list, err)
	}
	if f, ok := r.Feature("files.share_links"); !ok || !f.Default {
		t.Fatal("feature lookup")
	}
	for _, bad := range []corecontracts.Feature{
		{Key: "other.thing", Label: "x", Kind: corecontracts.FeatureBoolean},             // another owner's key
		{Key: "files.Bad", Label: "x", Kind: corecontracts.FeatureBoolean},               // pattern
		{Key: "files.size", Label: "x", Kind: corecontracts.FeatureQuantity},             // no unit
		{Key: "files.flag", Label: "x", Kind: "maybe"},                                   // kind
		{Key: "files.storage_mb", Label: "x", Kind: corecontracts.FeatureBoolean},        // duplicate
		{Key: "files.gauge", Label: "x", Kind: corecontracts.FeatureBoolean, Unit: "mb"}, // unit on a boolean
	} {
		r := New("core", "files")
		r.Features("files", corecontracts.Feature{Key: "files.storage_mb", Label: "x", Kind: corecontracts.FeatureQuantity, Unit: "mb"})
		r.Features("files", bad)
		if r.Validate() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

type described struct {
	name      string
	providers []foundation.ServiceProvider
}

func (d described) Name() string                            { return d.name }
func (d described) Providers() []foundation.ServiceProvider { return d.providers }

func TestDescribeModulesFollowsBindings(t *testing.T) {
	infos := DescribeModules([]Module{
		described{name: "jobs", providers: []foundation.ServiceProvider{provider{relations: binding.Relationship{Bindings: []string{"jobs.dispatcher"}}}}},
		described{name: "reports", providers: []foundation.ServiceProvider{provider{relations: binding.Relationship{Dependencies: []string{"jobs.dispatcher", "unknown"}}}}},
	})
	if len(infos) != 2 || len(infos[0].Requires) != 0 || len(infos[1].Requires) != 1 || infos[1].Requires[0] != "jobs" {
		t.Fatalf("infos = %+v", infos)
	}
}

// Without Licensing every module is enabled and a job runs; the guard wraps
// every declared handler.
func TestJobGuardDegradesToEnabled(t *testing.T) {
	r := New("core", "sample")
	ran := false
	r.JobTypes("sample", corecontracts.JobDefinition{Type: "sample.work", Version: 1, MaxAttempts: 1, Timeout: 1, Concurrency: corecontracts.JobConcurrencyNone,
		Handle: func(context.Context, corecontracts.JobRun) error { ran = true; return nil }})
	list, err := r.JobTypeList()
	if err != nil {
		t.Fatal(err)
	}
	if err := list[0].Handle(context.Background(), nil); err != nil || !ran {
		t.Fatalf("guarded handler: %v %v", err, ran)
	}
	if !Enabled(context.Background(), "sample") {
		t.Fatal("modules must be enabled without Licensing")
	}
}
