package clioutput

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRunCaptureSerializesSharedOutput(t *testing.T) {
	defer Configure(nil)
	for _, tc := range []struct {
		name       string
		configured bool
		plain      bool
	}{
		{name: "library"},
		{name: "verbose", configured: true},
		{name: "verbose_plain", configured: true, plain: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var live, captured bytes.Buffer
			Configure(nil)
			if tc.configured {
				Configure(&Settings{Out: &live, Err: &live, Verbosity: 1, NoColor: tc.plain})
			}
			cmd := concurrentOutputCommand(t, "success")
			cmd.Stdout, cmd.Stderr = &live, &live
			if err := RunCapture(cmd, &captured); err != nil {
				t.Fatal(err)
			}

			outLine, errLine := "\x1b[36mstdout fixture\x1b[0m\n", "\x1b[31mstderr fixture\x1b[0m\n"
			if tc.plain {
				outLine, errLine = "stdout fixture\n", "stderr fixture\n"
			}
			if captured.String() != strings.Repeat(outLine, 8192) {
				t.Fatalf("stdout capture lost output or included stderr: got %d bytes", captured.Len())
			}
			output := live.String()
			// Pipe reads may split lines, and stdout/stderr have no shared order.
			// Every emitted byte must still arrive exactly once at the live writer.
			var got, want [256]int
			for i := range len(output) {
				got[output[i]]++
			}
			for _, b := range []byte(outLine + errLine) {
				want[b] += 8192
			}
			if got != want {
				t.Fatalf("shared output was corrupted, dropped, or repeated: got %d bytes, want %d", len(output), 8192*(len(outLine)+len(errLine)))
			}
		})
	}
}

func TestRunCaptureConcurrentFailureKeepsBoundedPlainTail(t *testing.T) {
	defer Configure(nil)
	var live, captured bytes.Buffer
	Configure(&Settings{Out: &live, Err: &live, NoColor: true})
	cmd := concurrentOutputCommand(t, "failure")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdin.Close() })
	// A child's completed writes can still be queued in the parent's pipes.
	// Acknowledge consumed stdout before the child writes its final stderr marker.
	capture := &stdoutAcknowledgement{dst: &captured, ack: stdin, remaining: 8192 * len("stdout fixture\n")}
	err = RunCapture(cmd, capture)
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 23 {
		t.Fatalf("child exit status changed: %v", err)
	}
	if live.Len() != 0 {
		t.Fatalf("quiet child leaked %d bytes", live.Len())
	}
	if captured.String() != strings.Repeat("stdout fixture\n", 8192) {
		t.Fatalf("quiet capture lost stdout or included stderr: got %d bytes", captured.Len())
	}
	if len(err.Error()) > (64<<10)+len(exitErr.Error())+1 || !strings.HasSuffix(err.Error(), "final diagnostic") || strings.ContainsAny(err.Error(), "\x1b\x07") {
		t.Fatalf("failure tail lost its bound, final diagnostic, or control filtering: got %d bytes", len(err.Error()))
	}
}

type stdoutAcknowledgement struct {
	dst, ack  io.Writer
	remaining int
}

func (w *stdoutAcknowledgement) Write(p []byte) (int, error) {
	n, err := w.dst.Write(p)
	if err == nil && w.remaining > 0 {
		w.remaining -= n
		if w.remaining <= 0 {
			_, err = w.ack.Write([]byte{1})
		}
	}
	return n, err
}

func concurrentOutputCommand(t *testing.T, mode string) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	cmd := CommandContext(ctx, os.Args[0], "-test.run=^TestRunCaptureConcurrentChild$")
	cmd.Env = append(os.Environ(), "GORAZANA_CONCURRENT_OUTPUT_HELPER="+mode)
	return cmd
}

func TestRunCaptureConcurrentChild(t *testing.T) {
	mode := os.Getenv("GORAZANA_CONCURRENT_OUTPUT_HELPER")
	if mode == "" {
		return
	}
	start := make(chan struct{})
	var done sync.WaitGroup
	for _, stream := range []struct {
		file *os.File
		line string
	}{
		{os.Stdout, "\x1b[36mstdout fixture\x1b[0m\n"},
		{os.Stderr, "\x1b[31mstderr fixture\x1b[0m\n"},
	} {
		done.Add(1)
		go func() {
			defer done.Done()
			<-start
			for range 128 {
				if _, err := io.WriteString(stream.file, strings.Repeat(stream.line, 64)); err != nil {
					os.Exit(21)
				}
			}
		}()
	}
	close(start)
	done.Wait()
	if mode == "failure" {
		var acknowledged [1]byte
		if _, err := io.ReadFull(os.Stdin, acknowledged[:]); err != nil || acknowledged[0] != 1 {
			os.Exit(22)
		}
		fmt.Fprintln(os.Stderr, "final diagnostic")
		os.Exit(23)
	}
	os.Exit(0)
}
