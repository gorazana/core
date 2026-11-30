package appinit

import (
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/gorazana/core/internal/clioutput"
)

// setupOutput keeps useful failure diagnostics without retaining an unbounded
// dependency-install or build log. Successful setup never prints this output.
type setupOutput struct{ data []byte }

func (w *setupOutput) Write(data []byte) (int, error) {
	const limit = 64 << 10
	n := len(data)
	if n >= limit {
		w.data = append(w.data[:0], data[n-limit:]...)
	} else {
		if drop := len(w.data) + n - limit; drop > 0 {
			w.data = append(w.data[:0], w.data[drop:]...)
		}
		w.data = append(w.data, data...)
	}
	return n, nil
}

func runSetup(execute func(*exec.Cmd) error, label, dir, name string, args ...string) error {
	if label != "" {
		clioutput.Progress(label)
	}
	cmd := Command(dir, name, args...)
	var output setupOutput
	stream := io.Writer(&output)
	if clioutput.Verbose() {
		stream = io.MultiWriter(clioutput.Writer(), &output)
	}
	stream = clioutput.Stream(stream)
	cmd.Stdout, cmd.Stderr, cmd.Stdin = stream, stream, nil
	if name == "git" {
		cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0")
	}
	if err := execute(cmd); err != nil {
		detail := strings.TrimSpace(string(output.data))
		if detail != "" {
			detail = "\n" + detail
		}
		return fmt.Errorf("%s %s (in %s): %w%s", name, strings.Join(args, " "), dir, err, detail)
	}
	return nil
}
