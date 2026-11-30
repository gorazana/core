package appinit

import (
	"fmt"
	"github.com/gorazana/core/console/moduletools/setup"
	"maps"
	"os"
	"slices"
	"strings"
)

// Validate before creating any directory. Values are persisted in the app's
// private .env so migrations and subsequent launches select the same database.
func databaseValues(storage string) (map[string]string, error) {
	if storage == "" {
		return nil, nil
	}
	if storage == "sqlite" {
		return map[string]string{"DB_CONNECTION": "sqlite"}, nil
	}
	if storage != "postgres" {
		return nil, fmt.Errorf("unsupported storage %q (sqlite or postgres)", storage)
	}
	values := map[string]string{"DB_CONNECTION": "postgres"}
	for _, key := range []string{"DB_HOST", "DB_DATABASE", "DB_USERNAME", "DB_PORT", "DB_PASSWORD", "DB_SSLMODE"} {
		val, ok := os.LookupEnv(key)
		if (key == "DB_HOST" || key == "DB_DATABASE" || key == "DB_USERNAME") && val == "" {
			return nil, fmt.Errorf("set %s before creating a PostgreSQL application", key)
		}
		if key == "DB_PORT" && val == "" {
			val, ok = "5432", true
		}
		if err := setup.ValidEnvSecret(val); err != nil {
			return nil, fmt.Errorf("%s cannot be encoded in .env: %w", key, err)
		}
		if ok {
			values[key] = val
		}
	}
	return values, nil
}

func configureDatabase(env []byte, values map[string]string) []byte {
	if len(values) == 0 {
		return env
	}
	lines := strings.Split(strings.TrimSuffix(string(env), "\n"), "\n")
	for _, key := range slices.Sorted(maps.Keys(values)) {
		line := key + "=" + setup.QuoteEnv(values[key])
		found := false
		for i, old := range lines {
			name, _, ok := strings.Cut(old, "=")
			if ok && strings.TrimSpace(name) == key {
				lines[i] = line
				found = true
			}
		}
		if !found {
			lines = append(lines, line)
		}
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}
