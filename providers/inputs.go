package providers

import (
	"maps"
	"slices"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/extension"
)

// Inputs supplies bootstrap-owned resource and retained-storage declarations.
type Inputs struct {
	Sources      map[string]string // Read authority from bootstrap.PackageSources.
	Publications map[string]string // Write authority from bootstrap.PublicationDirectories.
	Retained     []database.Retained
}

func cloneInputs(in Inputs) Inputs {
	return Inputs{Sources: maps.Clone(in.Sources), Publications: maps.Clone(in.Publications), Retained: cloneRetained(in.Retained)}
}

func cloneRetained(retained []database.Retained) []database.Retained {
	cloned := slices.Clone(retained)
	for i := range cloned {
		cloned[i].Installation = slices.Clone(cloned[i].Installation)
		cloned[i].Scoped = slices.Clone(cloned[i].Scoped)
		cloned[i].ScopedMigrations = slices.Clone(cloned[i].ScopedMigrations)
	}
	return cloned
}

func contributeRetained(registrar extension.Registrar, retained []database.Retained) {
	database.RetainedData.Add(registrar, cloneRetained(retained)...)
}
