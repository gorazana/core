package appinit

import (
	"fmt"
	"os"
	"strings"

	"github.com/subosito/gotenv"
)

// Configure the generated private .env before key generation and migrations.
// Keep the public template unchanged and never include credentials in errors.
func postgresEnvironment(template []byte) ([]byte, error) {
	values := map[string]string{"DB_CONNECTION": "postgres", "DB_PORT": "5432", "DB_SSLMODE": "disable"}
	for _, key := range []string{"DB_HOST", "DB_DATABASE", "DB_USERNAME", "DB_PASSWORD", "DB_PORT", "DB_SSLMODE"} {
		if value, ok := os.LookupEnv(key); ok {
			values[key] = value
		}
	}
	for _, key := range []string{"DB_HOST", "DB_DATABASE", "DB_USERNAME"} {
		if strings.TrimSpace(values[key]) == "" {
			return nil, fmt.Errorf("PostgreSQL setup requires %s", key)
		}
	}
	// Dotenv single quotes suppress variable expansion. Reject values which
	// cannot be represented losslessly rather than writing a broken secret.
	keys := []string{"DB_CONNECTION", "DB_HOST", "DB_PORT", "DB_DATABASE", "DB_USERNAME", "DB_PASSWORD", "DB_SSLMODE"}
	replacements := make(map[string]string)
	for _, key := range keys {
		value := values[key]
		if strings.ContainsAny(value, "\r\n") {
			return nil, fmt.Errorf("%s must not contain a newline", key)
		}
		candidate := key + "='" + value + "'"
		parsed, err := gotenv.Unmarshal(candidate)
		if err != nil || parsed[key] != value {
			candidate = key + "=" + fmt.Sprintf("%q", value)
			parsed, err = gotenv.Unmarshal(candidate)
			if err != nil || parsed[key] != value {
				return nil, fmt.Errorf("%s cannot be encoded safely in .env", key)
			}
		}
		replacements[key] = candidate
	}
	lines := strings.Split(string(template), "\n")
	for i, line := range lines {
		key, _, ok := strings.Cut(line, "=")
		if replacement, found := replacements[key]; ok && found {
			lines[i] = replacement
			delete(replacements, key)
		}
	}
	for _, key := range keys {
		if replacement, ok := replacements[key]; ok {
			lines = append(lines, replacement)
		}
	}
	return []byte(strings.Join(lines, "\n") + "\n"), nil
}
