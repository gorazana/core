package privateaccess

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestAccessPreflightAndRecoveryCommands(t *testing.T) {
	var calls []string
	run := func(args ...string) (string, error) {
		calls = append(calls, strings.Join(args, " "))
		if args[0] == "env" {
			return "git.corp/*", nil
		}
		return "permission denied", errors.New("exit status 1")
	}
	spec := Org + "defender@v0.3.0"
	err := check([]string{"example.com/skip@latest", spec}, run)
	for _, want := range []string{spec, `GOPRIVATE="git.corp/*,github.com/gorazana/*"`, "gh auth setup-git", "Without gh", "git config --global", "git ls-remote https://github.com/gorazana/defender.git HEAD"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("missing %q in %v", want, err)
		}
	}
	if !slices.Equal(calls, []string{"list -m -mod=readonly " + spec, "env GOPRIVATE"}) {
		t.Fatal(calls)
	}
	calls = nil
	if err := check([]string{spec, spec}, func(args ...string) (string, error) { calls = append(calls, args[0]); return "cached", nil }); err != nil || !slices.Equal(calls, []string{"list"}) {
		t.Fatal(calls, err)
	}
}
