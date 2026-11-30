// Package clioutput connects subprocess and progress writers to the active CLI.
// Library callers retain their existing writers unless the CLI configures them.
package clioutput

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

type Settings struct {
	Context                       context.Context
	Out, Err                      io.Writer
	Quiet, NoColor, NoInteraction bool
	Verbosity                     int
}

// The CLI configures output once before dispatching any command.
var current *Settings

func Configure(options *Settings) {
	if options != nil {
		if options.Out == nil {
			options.Out = os.Stdout
		}
		if options.Err == nil {
			options.Err = os.Stderr
		}
	}
	current = options
}

// Context is the active command's cancellation scope. Library callers may
// supply their own scope directly through CommandContext.
func Context() context.Context {
	if current != nil && current.Context != nil {
		return current.Context
	}
	return context.Background()
}

func Progress(label string) {
	if current == nil {
		fmt.Printf("  %s...\n", label)
		return
	}
	if !current.Quiet {
		fmt.Fprintln(current.Out, "…", label)
	}
}
func Verbose() bool { return current != nil && current.Verbosity > 0 && !current.Quiet }
func Writer() io.Writer {
	if current == nil {
		return os.Stdout
	}
	if current.Quiet {
		return io.Discard
	}
	return current.Out
}

// A non-file writer makes os/exec pipe output even when the destination is
// a terminal, preventing tools from probing or styling that terminal.
type pipedWriter struct{ io.Writer }

func Child(cmd *exec.Cmd) {
	if current == nil {
		return
	}
	if Verbose() {
		cmd.Stdout, cmd.Stderr = current.Out, current.Err
		if current.Verbosity >= 2 {
			fmt.Fprintln(current.Err, "$", strings.Join(cmd.Args, " "))
		}
		if current.Verbosity >= 3 {
			dir := cmd.Dir
			if dir == "" {
				dir, _ = os.Getwd()
			}
			fmt.Fprintf(current.Err, "  executable: %s\n  working directory: %s\n", cmd.Path, dir)
		}
	} else {
		cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	}
	if current.NoColor {
		if Verbose() {
			cmd.Stdout, cmd.Stderr = pipedWriter{cmd.Stdout}, pipedWriter{cmd.Stderr}
		}
		cmd.Env = append(cmd.Environ(), "NO_COLOR=1", "FORCE_COLOR=0")
	}
	if current.NoInteraction {
		cmd.Stdin = nil
		cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0")
	}
}
