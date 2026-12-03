package catalogue

import (
	"context"
	"slices"
	"time"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
)

// SingleStoreInspector constructs the default inspector for an application with
// no store owner. Construction only retains root; configuration and read-only
// database access happen when InspectTables is called, without application boot.
func SingleStoreInspector(root string) module.StoreInspector {
	return singleStoreInspector{root: root}
}

type singleStoreInspector struct{ root string }

func (s singleStoreInspector) InspectTables(ctx context.Context, request module.TableRequest) ([]module.TableObservation, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !validDoctorNames(request.Installation) || !validDoctorNames(request.Scoped) || !validDoctorNames(request.ScopedMigrations) {
		return nil, errs.New(errs.Invalid, "core.module.inspection_request", "")
	}
	if len(request.Installation)+len(request.Scoped)+len(request.ScopedMigrations) == 0 {
		return nil, nil
	}
	var observations []module.TableObservation
	if len(request.Installation) > 0 {
		observations = append(observations, module.TableObservation{Scope: module.InstallationStore, Placement: "installation"})
	}
	if len(request.Scoped)+len(request.ScopedMigrations) > 0 {
		observations = append(observations, module.TableObservation{Scope: module.ScopedStore, Placement: "shared"})
	}
	settings, configErr := singleStoreConfiguration(s.root)
	if configErr == nil && len(request.ScopedMigrations) > 0 {
		settings.history, configErr = singleStoreMigrationTable(settings.prefix)
	}
	for index := range observations {
		observations[index].Connection = "<invalid>"
		if doctorConnectionName.MatchString(settings.connection) {
			observations[index].Connection = settings.connection
		}
		observations[index].Err = configErr
	}
	if configErr != nil {
		return observations, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	physical := make([]string, 0, len(request.Installation)+len(request.Scoped)+1)
	for _, names := range [][]string{request.Installation, request.Scoped} {
		for _, name := range names {
			physical = append(physical, settings.prefix+name)
		}
	}
	if settings.history != "" {
		physical = append(physical, settings.history)
	}
	slices.Sort(physical)
	physical = slices.Compact(physical)
	signatures := slices.Clone(request.ScopedMigrations)
	slices.Sort(signatures)
	var evidence singleStoreEvidence
	var err error
	if settings.driver == "sqlite" {
		evidence, err = singleStoreSQLiteTables(ctx, settings, physical, signatures)
	} else {
		evidence, err = singleStorePostgresTables(ctx, settings, physical, signatures)
	}
	if err != nil {
		kind := errs.Unavailable
		if ctx.Err() != nil {
			kind = errs.Timeout
		}
		// Raw driver errors can contain connection credentials and SQL text.
		// Neither the public message nor a private wrapped cause retains them.
		for index := range observations {
			observations[index].Err = errs.New(kind, "core.module.inspection_unavailable", "")
		}
		return observations, ctx.Err()
	}
	slices.Sort(evidence.present)
	for index := range observations {
		observation := &observations[index]
		names := request.Installation
		if observation.Scope == module.ScopedStore {
			names = request.Scoped
			observation.Recorded = evidence.recorded
		}
		names = slices.Clone(names)
		slices.Sort(names)
		for _, name := range names {
			if _, found := slices.BinarySearch(evidence.present, settings.prefix+name); found {
				observation.Present = append(observation.Present, name)
			} else {
				observation.Missing = append(observation.Missing, name)
			}
		}
	}
	return observations, ctx.Err()
}
