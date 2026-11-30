package clioutput

import (
	"bytes"
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestChildOutputAndVerbosity(t *testing.T) {
	defer Configure(nil)
	for level := 0; level <= 3; level++ {
		var out, diagnostics bytes.Buffer
		Configure(&Settings{Out: &out, Err: &diagnostics, Verbosity: level, NoColor: true, NoInteraction: true})
		cmd := exec.Command("go", "version")
		cmd.Stdin = strings.NewReader("input")
		Child(cmd)
		if (cmd.Stdout == io.Discard) != (level == 0) || cmd.Stdin != nil || !slices.Contains(cmd.Env, "NO_COLOR=1") {
			t.Fatalf("level %d streams/environment", level)
		}
		if strings.Contains(diagnostics.String(), "$ go version") != (level >= 2) || strings.Contains(diagnostics.String(), "working directory:") != (level >= 3) {
			t.Fatalf("level %d: %s", level, &diagnostics)
		}
	}
}
