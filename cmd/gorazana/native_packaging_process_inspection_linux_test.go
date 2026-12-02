package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestNativePackagingStoppedProcessInspection(t *testing.T) {
	pathError := func(err error) error {
		return &os.PathError{Op: "read", Path: "/proc/42/stat", Err: err}
	}
	for _, test := range []struct {
		name, start, state string
		readErr            error
		want               string
	}{
		{name: "running", start: "100", state: "R", want: "still running"},
		{name: "sleeping", start: "100", state: "S", want: "still running"},
		{name: "uninterruptible", start: "100", state: "D", want: "still running"},
		{name: "stopped but alive", start: "100", state: "T", want: "still running"},
		{name: "zombie", start: "100", state: "Z"},
		{name: "dead", start: "100", state: "X"},
		{name: "reused pid", start: "200", state: "R"},
		{name: "missing proc entry", readErr: pathError(syscall.ENOENT)},
		{name: "wrapped missing proc entry", readErr: fmt.Errorf("read status: %w", pathError(syscall.ENOENT))},
		{name: "exited during read", readErr: pathError(syscall.ESRCH)},
		{name: "wrapped exited during read", readErr: fmt.Errorf("read status: %w", pathError(syscall.ESRCH))},
		{name: "permission denied", readErr: pathError(syscall.EACCES), want: "inspect stopped packaging process 42"},
		{name: "operation forbidden", readErr: pathError(syscall.EPERM), want: "inspect stopped packaging process 42"},
		{name: "io error", readErr: pathError(syscall.EIO), want: "inspect stopped packaging process 42"},
		{name: "interrupted read", readErr: pathError(syscall.EINTR), want: "inspect stopped packaging process 42"},
		{name: "malformed status", readErr: errors.New("invalid process stat for 42"), want: "inspect stopped packaging process 42"},
		{name: "same text is not ESRCH", readErr: errors.New("no such process"), want: "inspect stopped packaging process 42"},
		{name: "error with different start", start: "200", state: "R", readErr: pathError(syscall.EACCES), want: "inspect stopped packaging process 42"},
		{name: "error with zombie state", start: "100", state: "Z", readErr: pathError(syscall.EIO), want: "inspect stopped packaging process 42"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := nativePackagingStoppedProcessError(42, "100", test.start, test.state, test.readErr)
			if test.want == "" {
				if err != nil {
					t.Fatalf("exited process rejected: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("inspection error = %v, want %q", err, test.want)
			}
		})
	}
}
