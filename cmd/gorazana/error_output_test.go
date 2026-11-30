package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestErrorOutputUsesStderrAndHonorsPlainFlagsBeforeParseFailure(t *testing.T) {
	old, existed := os.LookupEnv("NO_COLOR")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv("NO_COLOR", old)
		} else {
			_ = os.Unsetenv("NO_COLOR")
		}
	})
	t.Setenv("CLICOLOR_FORCE", "1")
	for _, tc := range []struct {
		name                 string
		stdoutTTY, stderrTTY bool
		args                 []string
		noColor, wantColor   bool
	}{
		{name: "redirected stderr", stdoutTTY: true},
		{name: "terminal stderr", stderrTTY: true, wantColor: true},
		{name: "plain after unknown flag", stdoutTTY: true, stderrTTY: true, args: []string{"--unknown", "--no-ansi"}},
		{name: "explicit plain boolean", stderrTTY: true, args: []string{"--unknown", "--no-ansi=true"}},
		{name: "last boolean wins", stderrTTY: true, args: []string{"--no-ansi", "--unknown", "--no-ansi=false"}, wantColor: true},
		{name: "delimiter is an argument", stderrTTY: true, args: []string{"--unknown", "--", "--no-ansi"}, wantColor: true},
		{name: "NO_COLOR presence", stderrTTY: true, noColor: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.noColor {
				t.Setenv("NO_COLOR", "")
			}
			var out, stderr bytes.Buffer
			c := &console{out: &out, err: &stderr, terminal: tc.stdoutTTY}
			c.printError(errors.New("\x1b[35mfailed\x1b[0m; run gorazana doctor"), tc.args, tc.stderrTTY)
			want := "gorazana: failed; run gorazana doctor\n"
			if ansi.Strip(stderr.String()) != want || out.Len() != 0 {
				t.Fatalf("error output changed: stdout=%q stderr=%q", &out, &stderr)
			}
			if got := strings.Contains(stderr.String(), "\x1b["); got != tc.wantColor {
				t.Fatalf("colored=%t, want %t: %q", got, tc.wantColor, &stderr)
			}
		})
	}
}
