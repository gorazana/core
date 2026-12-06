package catalogue

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"

	"github.com/gorazana/core/module"
)

type doctorInspectFunc func(context.Context, string, module.TableRequest) ([]module.TableObservation, error)

// InterruptedJournal is the file a module command keeps in its stage
// folder (modules/.module-stage-*) while it changes the source. A journal
// left behind means the command was interrupted before it finished or rolled
// back; the next module command, or module:recover, restores the tree.
const InterruptedJournal = "journal.json"

// PendingJournals lists the journals of interrupted module commands.
func PendingJournals(root string) ([]string, error) {
	matches, err := filepath.Glob(filepath.Join(root, "modules", ".module-stage-*", InterruptedJournal))
	slices.Sort(matches)
	return matches, err
}

// pendingJournalError refuses a generator while an interrupted module
// command is not rolled back: its rollback would undo the generator's work.
func pendingJournalError(root string) error {
	if journals, _ := PendingJournals(root); len(journals) > 0 {
		return errors.New("an interrupted module command is not rolled back yet: run go run ./tools/modules module:recover first")
	}
	return nil
}

// LockUnavailable explains a held generator lock.
func LockUnavailable(err error) error {
	return fmt.Errorf("generator lock unavailable (another generator or module command is running; if none is, run go run ./tools/modules module:recover --force): %w", err)
}

func runDoctor(ctx context.Context, inventory Inventory, options commandOptions, out io.Writer) error {
	if journals, _ := PendingJournals(inventory.Root); len(journals) > 0 {
		inventory.Diagnostics = append(slices.Clone(inventory.Diagnostics), Diagnostic{Code: "doctor.interrupted_change", Path: "modules",
			Message: fmt.Sprintf("%d module command(s) were interrupted before finishing; their changes are not verified. Run go run ./tools/modules module:recover (or any module:add, module:remove or module:move) to roll them back", len(journals))})
	}
	// The tenant store learns retired tables from the compiled registry. A
	// registry file that disagrees with the lock would make tenant:migrate,
	// snapshot, restore and transfer refuse (or accept) the wrong tables.
	if inventory.Lock != nil {
		if err := CheckRetiredSource(inventory.Root, *inventory.Lock); err != nil {
			inventory.Diagnostics = append(slices.Clone(inventory.Diagnostics), Diagnostic{Code: "doctor.retired_registry", Path: RetiredSourcePath, Message: err.Error()})
		}
	}
	return runDoctorWithInspector(ctx, inventory, options, out, inspectDoctorDatabase)
}

func runDoctorWithInspector(ctx context.Context, inventory Inventory, options commandOptions, out io.Writer, inspect doctorInspectFunc) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	result := doctorResult{
		Diagnostics: append([]Diagnostic{}, inventory.Diagnostics...), SourceChanges: doctorSourceChanges(inventory),
		Database: doctorDatabaseResult{
			State: "not_required", Diagnostics: []Diagnostic{}, Sources: []doctorTableSource{}, MigrationSources: []doctorMigrationSource{}, Observations: []databaseDoctorObservation{},
			Limitation: "These are point-in-time observations, not a globally stable snapshot of tenant moves. Data and schema are not changed; SQLite may use coordination sidecars.",
		},
	}
	var inspectionErr error
	if inventory.Lock == nil {
		result.Database.State = "unavailable"
		result.Database.Diagnostics = append(result.Database.Diagnostics, Diagnostic{Code: "doctor.database_unavailable", Path: "modules.lock.json", Message: "retained table requirements cannot be determined without a valid lock"})
	} else {
		request, sources, migrations := doctorRetiredRequest(inventory.Lock)
		result.Database.Sources, result.Database.MigrationSources = sources, migrations
		if len(request.Installation)+len(request.Scoped)+len(request.ScopedMigrations) != 0 {
			var observations []module.TableObservation
			if !module.ValidInspectionNames(request.Installation) || !module.ValidInspectionNames(request.Scoped) || !module.ValidInspectionNames(request.ScopedMigrations) {
				inspectionErr = errors.New("retired table records contain invalid table names")
			} else if inspect == nil {
				inspectionErr = errors.New("the dedicated database inspector is unavailable")
			} else {
				observations, inspectionErr = inspect(ctx, inventory.Root, request)
			}
			result.Database.observe(request, observations, inspectionErr)
		}
	}
	sortDiagnostics(result.Diagnostics)
	sortDiagnostics(result.Database.Diagnostics)
	result.OK = diagnosticError(result.Diagnostics) == nil && len(result.Database.Diagnostics) == 0 &&
		(result.Database.State == "passed" || result.Database.State == "not_required")
	if err := writeResult(out, options.json, result, func() error { return writeDoctorResult(out, result) }); err != nil {
		return err
	}
	if !result.OK {
		failure := errors.New("module doctor did not complete cleanly; see the reported evidence")
		if errors.Is(inspectionErr, context.Canceled) {
			return errors.Join(failure, context.Canceled)
		}
		if errors.Is(inspectionErr, context.DeadlineExceeded) {
			return errors.Join(failure, context.DeadlineExceeded)
		}
		return failure
	}
	return nil
}
