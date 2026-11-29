package module

import (
	"context"
	"fmt"
	"strings"
)

// DemoSeeder extends the existing opt-in DemoSeeds phase with an explicitly
// resolved tenant scope and a bounded synthetic data size.
type DemoSeeder interface {
	SeedDemo(context.Context, int) error
}

type DemoTask struct {
	Owner     string
	Signature string
	Seeder    DemoSeeder
}

// DemoTasks selects only registered demo contributions from installed modules.
// Validate every requested module before invoking any seeder.
func (r *Registry) DemoTasks(selection string) ([]DemoTask, error) {
	selected := map[string]bool{}
	if strings.TrimSpace(selection) != "" {
		for _, key := range strings.Split(selection, ",") {
			key = strings.TrimSpace(key)
			if _, ok := r.owners[key]; !ok || key == "" {
				return nil, fmt.Errorf("unknown or uninstalled demo module %q", key)
			}
			selected[key] = true
		}
	}
	tasks := []DemoTask{}
	for _, item := range orderedEntries(r, r.seeds) {
		if item.phase != int(DemoSeeds) || len(selected) > 0 && !selected[item.owner] {
			continue
		}
		demo, ok := item.value.(DemoSeeder)
		if !ok {
			return nil, fmt.Errorf("demo seeder %s does not support scoped demo seeding", item.value.Signature())
		}
		tasks = append(tasks, DemoTask{Owner: item.owner, Signature: item.value.Signature(), Seeder: demo})
	}
	return tasks, nil
}
