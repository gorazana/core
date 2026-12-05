package moduleops

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module/manifest"
)

// captureMissing reads the still-installed application, once, under the source
// transaction. It never treats a declaration or a missing key as an observation.
func captureMissing(ctx context.Context, tools Toolchain, root string, lock catalogue.Lock, keys []string) (catalogue.Lock, error) {
	var missing []string
	for _, key := range keys {
		if _, ok := lock.Modules[key]; !ok {
			return lock, fmt.Errorf("module %q has no locked installation", key)
		}
		if lock.Modules[key].Observed == nil {
			missing = append(missing, key)
		}
	}
	if len(missing) == 0 {
		return lock, nil
	}
	facts, err := tools.Observe(ctx, root)
	if err != nil {
		return lock, err
	}
	return lock.Capture(missing, facts)
}

// completeCapture runs before the transaction closes. Prior history is
// retained in memory or in the conflict-resolution record, separately from
// the table-only input compiled during verification.
func completeCapture(ctx context.Context, tools Toolchain, s *session, lock catalogue.Lock, declarations []manifest.Manifest, history map[string]catalogue.RetiredModule, newlyInstalled bool) ([][]string, error) {
	facts, err := tools.Observe(ctx, s.root)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(declarations))
	for _, m := range declarations {
		keys = append(keys, m.Key)
	}
	lock, err = lock.Capture(keys, facts)
	if err != nil {
		return nil, err
	}
	apply := []string{"modules:apply"}
	if newlyInstalled {
		apply = append(apply, "--installed="+strings.Join(keys, ","))
	}
	next := [][]string{{"migrate"}, apply, {"tenant:migrate", "--all"}}
	for _, m := range declarations {
		if old, ok := history[m.Key]; ok {
			lock.Retired[m.Key] = old
		}
		lock.UpdateLeftovers(m, lock.Modules[m.Key].Observed)
		for _, seeder := range facts[m.Key].Seeders {
			if newlyInstalled && strings.HasSuffix(seeder, "DatabaseSeeder") {
				next = append(next, []string{"db:seed", "--seeder=" + seeder})
			}
		}
	}
	if err := writeLifecycle(s, lock); err != nil {
		return nil, err
	}
	return next, s.writeDocs()
}

func writeLifecycle(s *session, lock catalogue.Lock) error {
	retained, err := catalogue.RenderRetired(lock)
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return err
	}
	if err = s.write("modules.lock.json", append(encoded, '\n')); err != nil {
		return err
	}
	return s.write(catalogue.RetiredSourcePath, retained)
}
