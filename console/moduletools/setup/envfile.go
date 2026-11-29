package setup

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

// EnvValue is one .env key the wizard sets. Secret values are never printed.
type EnvValue struct {
	Key, Value string
	Secret     bool
}

// EnvChange describes what writing a value would do to an existing file.
type EnvChange struct {
	EnvValue
	Existed bool // the key was already present
	Changed bool // the stored value differs
}

// EnvFile is the project's .env: it keeps comments, blank lines, key order
// and unrelated keys, and it is always written with mode 0600.
type EnvFile struct{ Path, Example string }

var envKeyLine = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=(.*)$`)

// ValidEnvSecret refuses values that a .env file cannot hold unambiguously.
func ValidEnvSecret(s string) error {
	if strings.IndexFunc(s, unicode.IsControl) >= 0 || (strings.Contains(s, "'") && strings.ContainsAny(s, "\"$\\")) {
		return errors.New(text("v.secret"))
	}
	return nil
}

// QuoteEnv encodes a value for Goravel's .env parser (gotenv): plain values
// stay bare, others are single-quoted (literal, no $ expansion) or, when they
// hold a single quote, double-quoted (ValidEnvSecret excludes the rest).
func QuoteEnv(value string) string {
	if regexp.MustCompile(`^[A-Za-z0-9_./:@,+=-]*$`).MatchString(value) {
		return value
	}
	if !strings.Contains(value, "'") {
		return "'" + value + "'"
	}
	return `"` + value + `"`
}

// unquote reverses QuoteEnv for the comparison of planned changes.
func unquote(raw string) string {
	raw = strings.TrimSpace(raw)
	if n := len(raw); n >= 2 && (raw[0] == '\'' && raw[n-1] == '\'' || raw[0] == '"' && raw[n-1] == '"') {
		return raw[1 : n-1]
	}
	if i := strings.Index(raw, " #"); i >= 0 {
		raw = strings.TrimSpace(raw[:i])
	}
	return raw
}

// Exists reports whether the .env file exists.
func (e EnvFile) Exists() bool {
	_, err := os.Stat(e.Path)
	return err == nil
}

// Read returns the file's values (empty when the file is missing).
func (e EnvFile) Read() (map[string]string, error) {
	content, err := os.ReadFile(e.Path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	for _, line := range strings.Split(string(content), "\n") {
		if m := envKeyLine.FindStringSubmatch(line); m != nil {
			if _, seen := values[m[1]]; !seen {
				values[m[1]] = unquote(m[2])
			}
		}
	}
	return values, nil
}

// Plan reports, without writing, what Set(values) would change.
func (e EnvFile) Plan(values []EnvValue) ([]EnvChange, error) {
	current, err := e.Read()
	if err != nil {
		return nil, err
	}
	if !e.Exists() {
		if current, err = (EnvFile{Path: e.Example}).Read(); err != nil {
			return nil, err
		}
	}
	changes := make([]EnvChange, 0, len(values))
	for _, v := range values {
		old, ok := current[v.Key]
		changes = append(changes, EnvChange{EnvValue: v, Existed: ok, Changed: !ok || old != v.Value})
	}
	return changes, nil
}

// Ensure creates the file from the example when it is missing, generates
// APP_KEY when it is empty and enforces mode 0600. It reports whether it
// created the file.
func (e EnvFile) Ensure() (bool, error) {
	created := false
	if !e.Exists() {
		example, err := os.ReadFile(e.Example)
		if err != nil {
			return false, err
		}
		if err := writePrivate(e.Path, example); err != nil {
			return false, err
		}
		created = true
	}
	values, err := e.Read()
	if err != nil {
		return created, err
	}
	if len(values["APP_KEY"]) != 32 {
		key, err := NewAppKey()
		if err != nil {
			return created, err
		}
		if err := e.set([]EnvValue{{Key: "APP_KEY", Value: key, Secret: true}}); err != nil {
			return created, err
		}
	}
	return created, os.Chmod(e.Path, 0o600)
}

// Set ensures the file, then replaces each key's first assignment in place
// (appending new keys at the end), keeping every other line untouched.
func (e EnvFile) Set(values []EnvValue) error {
	if _, err := e.Ensure(); err != nil {
		return err
	}
	return e.set(values)
}

func (e EnvFile) set(values []EnvValue) error {
	content, err := os.ReadFile(e.Path)
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
	for _, v := range values {
		if err := ValidEnvSecret(v.Value); err != nil {
			return errors.New(v.Key + ": " + err.Error())
		}
		line := v.Key + "=" + QuoteEnv(v.Value)
		found := false
		for i, existing := range lines {
			if m := envKeyLine.FindStringSubmatch(existing); m != nil && m[1] == v.Key {
				lines[i], found = line, true
				break
			}
		}
		if !found {
			lines = append(lines, line)
		}
	}
	return writePrivate(e.Path, []byte(strings.Join(lines, "\n")+"\n"))
}

// writePrivate replaces path atomically with a 0600 file.
func writePrivate(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".env-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// NewAppKey returns a random 32-character alphanumeric key, the format
// Goravel's key:generate writes.
func NewAppKey() (string, error) {
	const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	for i, b := range buf {
		buf[i] = alphabet[int(b)%len(alphabet)]
	}
	return string(buf), nil
}
