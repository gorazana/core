package appinit

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gorazana/core/internal/clioutput"
)

// TestbenchExecutor checks source-selection flags before the caller changes an
// app. Its returned executor pins the checked flags for Go and npm children.
// An empty dir inspects configuration from the caller's working directory,
// which lets init run this check before reserving its new application root.
func TestbenchExecutor(dir string, execute func(*exec.Cmd) error) (func(*exec.Cmd) error, error) {
	check := func(flags string) error {
		for _, flag := range []string{"-modfile", "-overlay", "-mod=vendor"} {
			if strings.Contains(flags, flag) {
				return fmt.Errorf("GOFLAGS %s can bypass the selected package checkouts; remove that flag before running testbench", flag)
			}
		}
		return nil
	}
	if err := check(os.Getenv("GOFLAGS")); err != nil {
		return nil, err
	}
	if dir != "" {
		// Modern modules can select vendor automatically even without GOFLAGS.
		// Vendored dependencies omit their tests and bypass live replacements.
		vendor := filepath.Join(dir, "vendor")
		if _, err := os.Lstat(vendor); err == nil {
			return nil, fmt.Errorf("testbench cannot use %s: vendoring bypasses the selected package checkouts; remove that vendor tree first", vendor)
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	var output, diagnostics bytes.Buffer
	cmd := Command(dir, "go", "env", "GOFLAGS")
	cmd.Env = append(cmd.Env, "GOWORK=off", "GOTOOLCHAIN=local")
	cmd.Stdout, cmd.Stderr = &output, clioutput.Stream(&diagnostics)
	if err := execute(cmd); err != nil {
		return nil, fmt.Errorf("read effective Go flags: %w\n%s", err, strings.TrimSpace(diagnostics.String()))
	}
	flags := strings.TrimSpace(output.String())
	if err := check(flags); err != nil {
		return nil, err
	}
	if flags == "" {
		// Unlike an empty environment value, whitespace overrides saved go env flags.
		flags = " "
	}
	return func(cmd *exec.Cmd) error {
		cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOFLAGS="+flags, "GORAZANA_TESTBENCH=1")
		return execute(cmd)
	}, nil
}
