package providers

import (
	"reflect"
	"testing"

	"github.com/gorazana/core/database"
)

func TestInputsCloneEveryMutableCollection(t *testing.T) {
	in := Inputs{
		Sources:      map[string]string{"alpha": "source-alpha"},
		Publications: map[string]string{"alpha": "publication-alpha"},
		Retained: []database.Retained{{
			Module: "removed", Installation: []string{"installation_parent", "installation_child"},
			Scoped: []string{"scoped_parent", "scoped_child"}, ScopedMigrations: []string{"migration_parent", "migration_child"}, Purged: true,
		}},
	}
	cloned := cloneInputs(in)
	want := Inputs{
		Sources:      map[string]string{"alpha": "source-alpha"},
		Publications: map[string]string{"alpha": "publication-alpha"},
		Retained: []database.Retained{{
			Module: "removed", Installation: []string{"installation_parent", "installation_child"},
			Scoped: []string{"scoped_parent", "scoped_child"}, ScopedMigrations: []string{"migration_parent", "migration_child"}, Purged: true,
		}},
	}
	in.Sources["alpha"] = "changed-source"
	in.Publications["alpha"] = "changed-publication"
	in.Retained[0].Module = "changed-module"
	in.Retained[0].Installation[0] = "changed-installation"
	in.Retained[0].Scoped[0] = "changed-scoped"
	in.Retained[0].ScopedMigrations[0] = "changed-signature"
	in.Retained[0].Purged = false
	if !reflect.DeepEqual(cloned, want) {
		t.Fatalf("caller changed cloned inputs: %#v", cloned)
	}
	other := cloneInputs(cloned)
	cloned.Sources["alpha"] = "different-source"
	cloned.Publications["alpha"] = "different-publication"
	cloned.Retained[0].Installation[1] = "different-installation"
	cloned.Retained[0].Scoped[1] = "different-scoped"
	cloned.Retained[0].ScopedMigrations[1] = "different-signature"
	if !reflect.DeepEqual(other, want) {
		t.Fatalf("independent composition retained shared storage: %#v", other)
	}
	if got := cloneInputs(Inputs{}); !reflect.DeepEqual(got, Inputs{}) {
		t.Fatalf("zero inputs acquired synthetic data: %#v", got)
	}
}
