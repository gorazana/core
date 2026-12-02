// Package privateaccess checks Go's effective module access before an app is
// created or changed. Go itself handles configured proxies and cached versions.
package privateaccess

import (
	"context"
	"fmt"
	"golang.org/x/mod/module"
	"os"
	"os/exec"
	"strings"
	"time"
)

const Org = "github.com/gorazana/"

func Check(ctx context.Context, specs []string) error {
	if len(specs) == 0 {
		return nil
	}
	dir, err := os.MkdirTemp("", "gorazana-access-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	run := func(args ...string) (string, error) {
		probe, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		cmd := exec.CommandContext(probe, "go", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never")
		output, err := cmd.CombinedOutput()
		if probe.Err() != nil {
			return "", probe.Err()
		}
		return strings.TrimSpace(string(output)), err
	}
	return check(specs, run)
}

func check(specs []string, run func(...string) (string, error)) error {
	seen := map[string]bool{}
	for _, spec := range specs {
		if !strings.HasPrefix(spec, Org) || seen[spec] {
			continue
		}
		seen[spec] = true
		// This asks the same Go resolver the installer uses, without touching an
		// application's go.mod or requiring a GitHub CLI installation.
		output, err := run("list", "-m", "-mod=readonly", spec)
		if err == nil {
			continue
		}
		if strings.Contains(output, "unknown revision") {
			//lint:ignore ST1005 Go is the proper name of the toolchain in this diagnostic.
			return fmt.Errorf("Go cannot resolve %s: unknown revision; check the requested release", spec)
		}
		private, _ := run("env", "GOPRIVATE")
		//lint:ignore ST1005 Go is the proper name of the toolchain in this diagnostic.
		return fmt.Errorf("Go cannot resolve %s: %w\n%s", spec, err, Fix(private, spec))
	}
	return nil
}

func Fix(private, spec string) string {
	path, _, _ := strings.Cut(spec, "@")
	next := strings.Trim(private, ",")
	if !module.MatchPrefixPatterns(private, path) {
		if next != "" {
			next += ","
		}
		next += Org + "*"
	}
	return fmt.Sprintf("Configure private module access with go env -w GOPRIVATE=%q (or update your exported GOPRIVATE).\nAuthenticate with gh auth login --hostname github.com and gh auth setup-git --hostname github.com.\nWithout gh, configure a Git HTTPS credential helper with a read-capable GitHub token, or configure an authorized SSH key and run git config --global url.\"ssh://git@github.com/gorazana/\".insteadOf \"https://github.com/gorazana/\".\nVerify access with git ls-remote https://%s.git HEAD.", next, strings.Join(strings.Split(path, "/")[:3], "/"))
}
