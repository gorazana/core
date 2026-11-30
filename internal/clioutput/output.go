// Package clioutput connects subprocess and progress writers to the active CLI.
// Library callers retain their existing writers unless the CLI configures them.
package clioutput

import (
	"fmt"
	"io"
	"os"
	"os/exec"
)

type Settings struct {
	Out, Err                               io.Writer
	Quiet, Verbose, NoColor, NoInteraction bool
}

// The CLI configures output once before dispatching any command.
var current *Settings

func Configure(options *Settings) { current = options }

func Progress(label string) {
	if current == nil {
		fmt.Printf("  %s...\n", label)
		return
	}
	if !current.Quiet {
		fmt.Fprintln(current.Out, "…", label)
	}
}
func Verbose() bool { return current != nil && current.Verbose && !current.Quiet }
func Writer() io.Writer {
	if current == nil {
		return os.Stdout
	}
	if current.Quiet {
		return io.Discard
	}
	return current.Out
}
func Child(cmd *exec.Cmd) {
	if current == nil {
		return
	}
	if Verbose() {
		cmd.Stdout, cmd.Stderr = current.Out, current.Err
	} else {
		cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	}
	if current.NoColor {
		cmd.Env = append(cmd.Environ(), "NO_COLOR=1", "FORCE_COLOR=0")
	}
	if current.NoInteraction {
		cmd.Stdin = nil
		cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0")
	}
}
