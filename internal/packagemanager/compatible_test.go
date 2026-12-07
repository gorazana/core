package packagemanager

import (
	"strings"
	"testing"
)

func TestCompatibleAcceptsLockfileCompatibleManagers(t *testing.T) {
	for _, test := range []struct {
		declaration, manager, actual string
		ok                           bool
		fix                          string
	}{
		{"npm@11.12.1", "npm", "10.9.9", true, ""},
		{"npm@11.12.1", "npm", "11.12.1", true, ""},
		{"npm@10.9.9", "npm", "11.6.2", true, ""},
		{"npm@11.12.1+sha512.abc", "npm", "10.9.9", true, ""},
		{"npm@11.12.1", "npm", "9.8.1", false, "npm install -g npm@11.12.1"},
		{"pnpm@10.11.0", "pnpm", "10.20.0", true, ""},
		{"pnpm@10.11.0", "pnpm", "10.0.0", true, ""},
		{"pnpm@10.11.0", "pnpm", "9.15.0", false, "corepack prepare pnpm@10.11.0 --activate"},
		{"pnpm@10.11.0", "pnpm", "11.0.0", false, "corepack enable"},
		{"npm@11.12.1", "pnpm", "10.11.0", false, "use npm"},
		{"npm@11.12.1", "npm", "not-a-version", false, "cannot compare"},
	} {
		err := Compatible(test.declaration, test.manager, test.actual)
		if (err == nil) != test.ok || err != nil && !strings.Contains(err.Error(), test.fix) {
			t.Errorf("Compatible(%q, %q, %q) = %v", test.declaration, test.manager, test.actual, err)
		}
	}
}
