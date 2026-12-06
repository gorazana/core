package catalogue

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/gorazana/core/module"
)

type doctorResult struct {
	OK            bool                 `json:"ok"`
	Diagnostics   []Diagnostic         `json:"diagnostics"`
	SourceChanges []doctorSourceChange `json:"sourceChanges"`
	Database      doctorDatabaseResult `json:"database"`
}

type doctorSourceChange struct {
	Module string `json:"module"`
	Path   string `json:"path"`
	State  string `json:"state"`
}

type doctorTableSource struct {
	Scope   string   `json:"scope"`
	Table   string   `json:"table"`
	Modules []string `json:"modules"`
}

// doctorMigrationSource names the retired modules a tenant migration
// signature belongs to: a store recording it once held their tables.
type doctorMigrationSource struct {
	Signature string   `json:"signature"`
	Modules   []string `json:"modules"`
}

type doctorDatabaseResult struct {
	State            string                      `json:"state"`
	Diagnostics      []Diagnostic                `json:"diagnostics"`
	Sources          []doctorTableSource         `json:"sources"`
	MigrationSources []doctorMigrationSource     `json:"migrationSources"`
	Observations     []databaseDoctorObservation `json:"observations"`
	Limitation       string                      `json:"limitation"`
}

func doctorSourceChanges(inventory Inventory) []doctorSourceChange {
	changes := []doctorSourceChange{}
	for _, entry := range inventory.Installed {
		for _, file := range entry.ChangedFiles {
			changes = append(changes, doctorSourceChange{Module: entry.Key, Path: path.Join(entry.Path, file), State: "modified"})
		}
		for _, file := range entry.MissingFiles {
			changes = append(changes, doctorSourceChange{Module: entry.Key, Path: path.Join(entry.Path, file), State: "missing"})
		}
	}
	slices.SortFunc(changes, func(a, b doctorSourceChange) int {
		if order := cmp.Compare(a.Module, b.Module); order != 0 {
			return order
		}
		if order := cmp.Compare(a.Path, b.Path); order != 0 {
			return order
		}
		return cmp.Compare(a.State, b.State)
	})
	return slices.Compact(changes)
}

func doctorRetiredRequest(lock *Lock) (module.TableRequest, []doctorTableSource, []doctorMigrationSource) {
	owners := map[string]map[string][]string{"installation": {}, "scoped": {}}
	signatures := map[string][]string{}
	for _, key := range slices.Sorted(maps.Keys(lock.Retired)) {
		retired := lock.Retired[key]
		for _, signature := range retired.Migrations.Tenant {
			signatures[signature] = append(signatures[signature], key)
		}
		for _, scoped := range []struct {
			scope string
			names []string
		}{{"installation", retired.Tables.Installation}, {"scoped", retired.Tables.Tenant}} {
			for _, table := range scoped.names {
				owners[scoped.scope][table] = append(owners[scoped.scope][table], key)
			}
		}
	}
	request := module.TableRequest{Installation: []string{}, Scoped: []string{}, ScopedMigrations: []string{}}
	sources := []doctorTableSource{}
	migrations := []doctorMigrationSource{}
	for _, signature := range slices.Sorted(maps.Keys(signatures)) {
		request.ScopedMigrations = append(request.ScopedMigrations, signature)
		migrations = append(migrations, doctorMigrationSource{Signature: signature, Modules: slices.Compact(signatures[signature])})
	}
	for _, scope := range []string{"installation", "scoped"} {
		for _, table := range slices.Sorted(maps.Keys(owners[scope])) {
			sources = append(sources, doctorTableSource{Scope: scope, Table: table, Modules: slices.Compact(owners[scope][table])})
			if scope == "installation" {
				request.Installation = append(request.Installation, table)
			} else {
				request.Scoped = append(request.Scoped, table)
			}
		}
	}
	return request, sources, migrations
}

func (database *doctorDatabaseResult) observe(request module.TableRequest, results []module.TableObservation, inspectionErr error) {
	observations, err := doctorObservations(results)
	if err != nil {
		inspectionErr = errors.Join(inspectionErr, err)
		observations = []databaseDoctorObservation{}
	}
	unavailable, missing, inspected := false, false, 0
	seenInstallation, seenShared := false, false
	// A tenant store created after a module was removed never held its tables,
	// and module:purge drops a store's tables together with their
	// tenant_migrations rows. A store has lost retained data when it holds
	// some but not all of a module's tenant tables, or when it still records
	// one of the module's migrations but lacks any of its tables (P5).
	tenantTables, retained := map[string][]string{}, map[string]bool{}
	migrationsOf := map[string][]string{}
	for _, source := range database.MigrationSources {
		for _, owner := range source.Modules {
			retained[owner] = false
			migrationsOf[owner] = append(migrationsOf[owner], source.Signature)
		}
	}
	for _, source := range database.Sources {
		for _, owner := range source.Modules {
			retained[owner] = retained[owner] || false
			if source.Scope == "scoped" {
				tenantTables[owner] = append(tenantTables[owner], source.Table)
			}
		}
	}
	for index := range observations {
		observation := &observations[index]
		seenInstallation = seenInstallation || observation.Scope == "installation"
		seenShared = seenShared || observation.Scope == "scoped" && observation.Placement == "shared"
		if !doctorObservationCovers(*observation, request) || slices.ContainsFunc(observation.Recorded, func(signature string) bool {
			return observation.Scope != "scoped" || !slices.Contains(request.ScopedMigrations, signature)
		}) {
			observation.Error = "inspection result does not account for the requested tables"
			observation.Present, observation.Missing, observation.Recorded = []string{}, []string{}, []string{}
		}
		if observation.Error != "" {
			unavailable = true
			database.Diagnostics = append(database.Diagnostics, Diagnostic{Code: "doctor.database_unavailable", Message: doctorPlacement(*observation) + ": " + observation.Error})
			continue
		}
		inspected++
		slices.Sort(observation.Present)
		slices.Sort(observation.Missing)
		slices.Sort(observation.Recorded)
		recorded := func(owner string) bool {
			return slices.ContainsFunc(migrationsOf[owner], func(signature string) bool { return slices.Contains(observation.Recorded, signature) })
		}
		for _, source := range database.Sources {
			if source.Scope == observation.Scope && slices.Contains(observation.Present, source.Table) {
				for _, owner := range source.Modules {
					retained[owner] = true
				}
			}
		}
		for owner := range migrationsOf {
			if observation.Scope == "scoped" && recorded(owner) {
				retained[owner] = true
			}
		}
		for _, table := range observation.Missing {
			for _, source := range database.Sources {
				if source.Scope != observation.Scope || source.Table != table {
					continue
				}
				for _, owner := range source.Modules {
					if observation.Scope == "scoped" && !recorded(owner) &&
						!slices.ContainsFunc(tenantTables[owner], func(name string) bool { return slices.Contains(observation.Present, name) }) {
						continue
					}
					missing = true
					database.Diagnostics = append(database.Diagnostics, Diagnostic{
						Code: "doctor.table_missing", Module: owner, Path: "modules.lock.json",
						Message: fmt.Sprintf("retained table %q is absent from %s; restore the retained data, or finish module:purge %s --apply after confirming intentional removal", table, doctorPlacement(*observation), owner),
					})
				}
			}
		}
	}
	if inspectionErr == nil && (len(request.Installation) != 0 && !seenInstallation || len(request.Scoped)+len(request.ScopedMigrations) != 0 && !seenShared) {
		inspectionErr = errors.New("inspection did not report every required installation or shared placement")
	}
	if inspectionErr == nil && !unavailable {
		for _, owner := range slices.Sorted(maps.Keys(retained)) {
			if !retained[owner] {
				missing = true
				database.Diagnostics = append(database.Diagnostics, Diagnostic{
					Code: "doctor.retired_empty", Module: owner, Path: "modules.lock.json",
					Message: fmt.Sprintf("no retained table or migration signature of %s remains in any inspected store; run module:purge %s --apply to remove its retired record", owner, owner),
				})
			}
		}
	}
	if inspectionErr != nil {
		unavailable = true
		database.Diagnostics = append(database.Diagnostics, Diagnostic{Code: "doctor.database_incomplete", Message: doctorErrorMessage(inspectionErr)})
	}
	slices.SortFunc(observations, compareDoctorObservations)
	database.Observations = observations
	switch {
	case unavailable && inspected != 0:
		database.State = "partial"
	case unavailable:
		database.State = "unavailable"
	case missing:
		database.State = "failed"
	default:
		database.State = "passed"
	}
}

func doctorObservationCovers(observation databaseDoctorObservation, request module.TableRequest) bool {
	requested, migrations := request.Scoped, request.ScopedMigrations
	if observation.Scope == "installation" {
		requested, migrations = request.Installation, nil
	}
	if len(requested)+len(migrations) == 0 {
		return false
	}
	if observation.Error != "" {
		return true // Availability errors make no table-presence claims.
	}
	if len(observation.Present)+len(observation.Missing) != len(requested) {
		return false
	}
	wanted := map[string]bool{}
	for _, table := range requested {
		wanted[table] = true
	}
	for _, table := range append(append([]string{}, observation.Present...), observation.Missing...) {
		if !wanted[table] {
			return false
		}
	}
	return true
}

func compareDoctorObservations(a, b databaseDoctorObservation) int {
	if order := cmp.Compare(a.Scope, b.Scope); order != 0 {
		return order
	}
	if order := cmp.Compare(a.TenantID, b.TenantID); order != 0 {
		return order
	}
	roles := map[string]int{"installation": 0, "shared": 0, "current": 1, "pending": 2, "cleanup": 3}
	if order := cmp.Compare(roles[a.Placement], roles[b.Placement]); order != 0 {
		return order
	}
	return cmp.Compare(a.Connection, b.Connection)
}

func doctorPlacement(observation databaseDoctorObservation) string {
	if observation.TenantID == 0 {
		return fmt.Sprintf("%s placement %q on connection %q", observation.Scope, observation.Placement, observation.Connection)
	}
	return fmt.Sprintf("tenant %d (%s), %s placement on connection %q", observation.TenantID, observation.TenantStatus, observation.Placement, observation.Connection)
}

func writeDoctorResult(out io.Writer, result doctorResult) error {
	if _, err := fmt.Fprintf(out, "Source consistency: %d problem(s)\nRecorded source changes: %d\nRetired database inspection: %s\n", len(result.Diagnostics), len(result.SourceChanges), result.Database.State); err != nil {
		return err
	}
	if err := writeDiagnostics(out, result.Diagnostics); err != nil {
		return err
	}
	for _, change := range result.SourceChanges {
		if _, err := fmt.Fprintf(out, "%s: %s (%s)\n", change.Module, change.Path, change.State); err != nil {
			return err
		}
	}
	for _, observation := range result.Database.Observations {
		state := "observed"
		if observation.Error != "" {
			state = "unavailable"
		}
		if _, err := fmt.Fprintf(out, "%s: %s; present [%s]; missing [%s]; recorded migrations [%s]\n", doctorPlacement(observation), state, strings.Join(observation.Present, ", "), strings.Join(observation.Missing, ", "), strings.Join(observation.Recorded, ", ")); err != nil {
			return err
		}
	}
	if err := writeDiagnostics(out, result.Database.Diagnostics); err != nil {
		return err
	}
	_, err := fmt.Fprintln(out, result.Database.Limitation)
	return err
}
