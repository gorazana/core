package console

import (
	"maps"
	"slices"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/database"
)

// retainedFromLock converts the lock's retained and purged storage to runtime inputs in
// module-key order. Table and migration order is preserved, and returned slices
// are independent of the lock. Names remain in the lock for purge tooling.
func retainedFromLock(lock catalogue.Lock) []database.Retained {
	names := func(in []string) []string {
		if len(in) == 0 {
			return nil
		}
		return slices.Clone(in)
	}
	keys := map[string]bool{}
	for key := range lock.Retired {
		keys[key] = true
	}
	for key := range lock.Purged {
		keys[key] = true
	}
	var out []database.Retained
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		if item, ok := lock.Retired[key]; ok {
			out = append(out, database.Retained{
				Module: key, Installation: names(item.Tables.Installation), Scoped: names(item.Tables.Tenant),
				ScopedMigrations: names(item.Migrations.Tenant),
			})
		}
		if item, ok := lock.Purged[key]; ok {
			out = append(out, database.Retained{Module: key, Scoped: names(item.Tables), Purged: true})
		}
	}
	return out
}
