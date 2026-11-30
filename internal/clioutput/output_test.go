package clioutput

import (
	"bytes"
	"fmt"
	"io"
	"os"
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

func TestPlainStreamHandlesEveryByteBoundary(t *testing.T) {
	defer Configure(nil)
	Configure(&Settings{NoColor: true})
	source := "\x1b[1;32m✓\x1b[0m routes\t\x1b]8;;https://example.org\x1b\\link\x1b]8;;\x07\n\x1b[2Kdone\r\n"
	want := "✓ routes\tlink\ndone\r\n"
	for size := 1; size <= len(source); size++ {
		var got bytes.Buffer
		stream := Stream(&got)
		for i := 0; i < len(source); i += size {
			block := source[i:min(i+size, len(source))]
			n, err := stream.Write([]byte(block))
			if n != len(block) || err != nil {
				t.Fatal(n, err)
			}
		}
		if got.String() != want {
			t.Fatalf("chunk %d: got %q", size, got.String())
		}
	}
}

func TestChildIgnoresForcedColorInPlainMode(t *testing.T) {
	if os.Getenv("GORAZANA_TEST_EMIT_COLOR") == "1" {
		fmt.Fprint(os.Stdout, "\x1b[36mroute\x1b[0m\n")
		fmt.Fprint(os.Stderr, "\x1b[31merror\x1b[0m\n")
		os.Exit(0)
	}
	defer Configure(nil)
	for _, plain := range []bool{true, false} {
		var out, diagnostics bytes.Buffer
		Configure(&Settings{Out: &out, Err: &diagnostics, Verbosity: 1, NoColor: plain})
		cmd := exec.Command(os.Args[0], "-test.run=^TestChildIgnoresForcedColorInPlainMode$")
		cmd.Env = append(os.Environ(), "GORAZANA_TEST_EMIT_COLOR=1")
		Child(cmd)
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		if plain && (out.String() != "route\n" || diagnostics.String() != "error\n") {
			t.Fatalf("plain: %q %q", out.String(), diagnostics.String())
		}
		if !plain && (!strings.Contains(out.String(), "\x1b[36m") || !strings.Contains(diagnostics.String(), "\x1b[31m")) {
			t.Fatal("color lost in terminal mode")
		}
	}
}
