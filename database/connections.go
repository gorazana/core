package database

import (
	"maps"
	"slices"

	"github.com/goravel/framework/contracts/config"
)

// Connection profiles after boot (PA-03, PERF-F3).
//
// Tenancy registers isolated-tenant and backup-verification profiles under
// database.connections.<name> while requests run: a database created after
// boot, by this process or another one, can only be resolved by Goravel
// v1.18's shared ORM, schema and drivers from there (gorm.BuildQuery reads
// database.connections.<name>.via; the drivers read the rest of the profile).
// Goravel's Config.Add is viper's Set, which writes the nested connections
// map in place without a lock, so every write must be serialised with every
// read of that subtree. The framework reads profiles only while building an
// uncached connection, which SafeOrm(...).Connection and LockConnections
// callers already do under connectionMu; these helpers take the same lock.
//
// Rules:
//   - After boot, read or write database.connections.* only through these
//     helpers. tests/architecture checks bootstrap/, core/ and modules/
//     (outside this directory, module config/ and tests/) for the literal
//     key and for Get("database"); it cannot see keys built from separate
//     strings. Root config/ (boot) and tools/ (separate processes) are not
//     checked.
//   - A profile is added once and never repointed or removed.
//   - Never call them while holding LockConnections, nor from inside a
//     driver's via callback: the lock is not reentrant.
//   - Lock order: a caller's own lock (the tenancy manager's connectionMu)
//     first, then this one; these helpers never call back into callers.

const connectionsKey = "database.connections"

// AddConnection registers a connection profile once. It returns false and
// leaves the existing profile untouched when name is already configured.
// The values are copied, so later changes to the caller's map have no effect.
func AddConnection(cfg config.Config, name string, values map[string]any) bool {
	unlock := LockConnections()
	defer unlock()
	if cfg.Get(connectionsKey+"."+name) != nil {
		return false
	}
	cfg.Add(connectionsKey+"."+name, maps.Clone(values))
	return true
}

// HasConnection reports whether a connection profile is configured.
func HasConnection(cfg config.Config, name string) bool {
	unlock := LockConnections()
	defer unlock()
	return cfg.Get(connectionsKey+"."+name) != nil
}

// ConnectionValue reads one setting of a connection profile.
func ConnectionValue(cfg config.Config, name, key string, def ...any) any {
	unlock := LockConnections()
	defer unlock()
	return cfg.Get(connectionsKey+"."+name+"."+key, def...)
}

// ConnectionString reads one string setting of a connection profile.
func ConnectionString(cfg config.Config, name, key string, def ...string) string {
	unlock := LockConnections()
	defer unlock()
	return cfg.GetString(connectionsKey+"."+name+"."+key, def...)
}

// ConnectionProfile returns a copy of a connection profile, or false when it
// is missing or not a map.
func ConnectionProfile(cfg config.Config, name string) (map[string]any, bool) {
	unlock := LockConnections()
	defer unlock()
	profile, ok := cfg.Get(connectionsKey + "." + name).(map[string]any)
	if !ok {
		return nil, false
	}
	return maps.Clone(profile), true
}

// ConnectionNames returns the configured connection names, sorted.
func ConnectionNames(cfg config.Config) []string {
	unlock := LockConnections()
	defer unlock()
	connections, _ := cfg.Get(connectionsKey).(map[string]any)
	return slices.Sorted(maps.Keys(connections))
}
