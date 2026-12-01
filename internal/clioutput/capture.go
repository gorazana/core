package clioutput

import (
	"fmt"
	"io"
	"sync"
)

// Capture retains a bounded diagnostic tail for an operation that supplies its
// own subprocess runner. A nil or discarded output stays silent on success;
// failures include the tail. Visible output is streamed and never repeated.
func Capture(out io.Writer, perform func(io.Writer) error) error {
	if out == nil {
		out = io.Discard
	}
	var tail outputTail
	dest := &captureStream{writer: Stream(io.MultiWriter(out, &tail))}
	if err := perform(dest); err != nil {
		if detail := tail.String(); detail != "" && out == io.Discard {
			return fmt.Errorf("%w\n%s", err, detail)
		}
		return err
	}
	return nil
}

// Some operations copy stdout and stderr concurrently into the supplied
// writer. Serialize them before the streaming ANSI parser and live writer.
type captureStream struct {
	mu     sync.Mutex
	writer io.Writer
}

func (s *captureStream) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writer.Write(p)
}
