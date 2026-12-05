package providers

import (
	"errors"
	"fmt"
	"slices"

	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

// mustRetainedData is called only by CoreProvider.Boot, before Finalize.
func mustRetainedData(app foundation.Application, retained []database.Retained) {
	registry, err := module.Of(app)
	if err != nil {
		panic(err)
	}
	if err := errors.Join(registry.Err(), retainedConflicts(registry.Modules(), retained)); err != nil {
		panic(err)
	}
}

func retainedConflicts(installed []module.Module, retained []database.Retained) error {
	owners := map[string][]string{}
	var problems []error
	for i, installedModule := range installed {
		metadata, err := retainedManifest(installedModule)
		if err != nil {
			problems = append(problems, fmt.Errorf("installed module[%d] %T cannot be read: %w", i, installedModule, err))
			continue
		}
		for _, tables := range [][]string{metadata.Storage.Installation, metadata.Storage.Scoped} {
			for _, table := range tables {
				if !slices.Contains(owners[table], metadata.Key) {
					owners[table] = append(owners[table], metadata.Key)
				}
			}
		}
	}
	for _, item := range retained {
		for _, tables := range [][]string{item.Installation, item.Scoped} {
			for _, table := range tables {
				for _, owner := range owners[table] {
					if owner == item.Module {
						continue
					}
					problem := errs.New(errs.Invalid, "core.storage.retained_conflict", "core.storage.retained_conflict")
					problem.Params = map[string]string{"retained": item.Module, "installed": owner, "table": table}
					problems = append(problems, fmt.Errorf("retained module %q table %q conflicts with installed module %q: %w", item.Module, table, owner, problem))
				}
			}
		}
	}
	return errors.Join(problems...)
}

func retainedManifest(installed module.Module) (metadata manifest.Manifest, err error) {
	defer func() {
		if value := recover(); value != nil {
			cause, ok := value.(error)
			if !ok {
				cause = errors.New("module manifest panicked")
			}
			err = errs.Wrap(cause, errs.Invalid, "core.module.invalid_module")
		}
	}()
	return installed.Manifest(), nil
}
