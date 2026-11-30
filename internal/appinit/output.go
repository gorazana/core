package appinit

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/gorazana/core/internal/clioutput"
)

func runSetup(execute func(*exec.Cmd) error, label, dir, name string, args ...string) error {
	if label != "" {
		clioutput.Progress(label)
	}
	cmd := Command(dir, name, args...)
	cmd.Stdin = nil
	if name == "git" {
		cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0")
	}
	if err := clioutput.RunSetupCommand(cmd, execute); err != nil {
		return fmt.Errorf("%s %s (in %s): %w", name, strings.Join(args, " "), dir, err)
	}
	return nil
}
