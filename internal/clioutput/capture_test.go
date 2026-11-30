package clioutput

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestCapturePreservesFailureDetailsWithoutRepeatingVisibleOutput(t *testing.T) {
	defer Configure(nil)
	Configure(&Settings{NoColor: true})
	failure := errors.New("dependency failed")
	for _, visible := range []bool{false, true} {
		for _, fail := range []bool{false, true} {
			var live bytes.Buffer
			var out io.Writer = io.Discard
			if visible {
				out = &live
			}
			err := Capture(out, func(w io.Writer) error {
				// String controls and CSI sequences may be split at any byte.
				for _, b := range []byte("\x1b[31mfile.go:7: missing import\x1b[0m\n\x1b]8;;https://example.org\x1b\\fix\x1b]8;;\x07\n") {
					if _, err := w.Write([]byte{b}); err != nil {
						return err
					}
				}
				if fail {
					return failure
				}
				return nil
			})
			if errors.Is(err, failure) != fail {
				t.Fatalf("visible=%t fail=%t: error identity changed: %v", visible, fail, err)
			}
			combined := live.String()
			if err != nil {
				combined += err.Error()
			}
			if strings.ContainsAny(combined, "\x1b\x07") {
				t.Fatalf("plain capture leaked controls: %q", combined)
			}
			want := 0
			if visible || fail {
				want = 1
			}
			if strings.Count(combined, "file.go:7: missing import") != want || !visible && live.Len() != 0 {
				t.Fatalf("visible=%t fail=%t: diagnostics lost, leaked, or repeated: %q", visible, fail, combined)
			}
		}
	}
}

func TestCaptureBoundsHiddenFailureTail(t *testing.T) {
	defer Configure(nil)
	Configure(&Settings{NoColor: true})
	err := Capture(nil, func(w io.Writer) error {
		fmt.Fprint(w, "discarded start\n", strings.Repeat("x", 100<<10), "\nlast useful diagnostic\n")
		return errors.New("failed")
	})
	if err == nil || len(err.Error()) > (64<<10)+len("failed\n") || strings.Contains(err.Error(), "discarded start") || !strings.HasSuffix(err.Error(), "last useful diagnostic") {
		t.Fatalf("unbounded or incomplete diagnostic tail: %v", err)
	}
}
