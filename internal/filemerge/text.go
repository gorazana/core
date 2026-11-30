// Package filemerge provides the shared diff3 text merge for published files.
package filemerge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Text returns merged content and whether git found overlapping edits.
func Text(ctx context.Context, base, local, upstream []byte, labels [3]string) ([]byte, bool, error) {
	dir, err := os.MkdirTemp("", "module-merge-")
	if err != nil {
		return nil, false, err
	}
	defer os.RemoveAll(dir)
	names := [3]string{"local", "base", "upstream"}
	for index, data := range [][]byte{local, base, upstream} {
		if err := os.WriteFile(filepath.Join(dir, names[index]), data, 0o600); err != nil {
			return nil, false, err
		}
	}
	cmd := exec.CommandContext(ctx, "git", "merge-file", "-p", "--diff3",
		"-L", labels[0], "-L", labels[1], "-L", labels[2], names[0], names[1], names[2])
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return stdout.Bytes(), false, nil
	case errors.As(err, &exit) && exit.ExitCode() > 0 && exit.ExitCode() < 128:
		// The exit status counts the conflicts.
		return stdout.Bytes(), true, nil
	default:
		return nil, false, fmt.Errorf("git merge-file: %w\n%s", err, strings.TrimSpace(stderr.String()))
	}
}
