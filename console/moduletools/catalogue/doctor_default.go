package catalogue

import (
	"context"
	"slices"
	"strings"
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
	if len(request.Scoped)+len(request.ScopedMigrations) != 0 {
		return nil, errs.New(errs.Unavailable, "core.module.inspection_scope", "")
	}
	if len(request.Installation) == 0 {
		return nil, nil
	}
	observation := module.TableObservation{Scope: module.InstallationStore, Connection: "<invalid>", Placement: "installation"}
	settings, configErr := singleStoreConfiguration(s.root)
	if doctorConnectionName.MatchString(settings.connection) {
		observation.Connection = settings.connection
	}
	if configErr != nil {
		observation.Err = configErr
		return []module.TableObservation{observation}, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	names := slices.Clone(request.Installation)
	slices.Sort(names)
	physical := make([]string, len(names))
	for index, name := range names {
		physical[index] = settings.prefix + name
	}
	var present []string
	var err error
	if settings.driver == "sqlite" {
		present, err = singleStoreSQLiteTables(ctx, settings.database, physical)
	} else {
		present, err = singleStorePostgresTables(ctx, settings, physical)
	}
	if err != nil {
		kind := errs.Unavailable
		if ctx.Err() != nil {
			kind = errs.Timeout
		}
		// Raw driver errors can contain connection credentials and SQL text.
		// Neither the public message nor a private wrapped cause retains them.
		observation.Err = errs.New(kind, "core.module.inspection_unavailable", "")
		return []module.TableObservation{observation}, ctx.Err()
	}
	for index, name := range present {
		present[index] = strings.TrimPrefix(name, settings.prefix)
	}
	slices.Sort(present)
	observation.Present = present
	for _, name := range names {
		if _, found := slices.BinarySearch(present, name); !found {
			observation.Missing = append(observation.Missing, name)
		}
	}
	return []module.TableObservation{observation}, ctx.Err()
}
