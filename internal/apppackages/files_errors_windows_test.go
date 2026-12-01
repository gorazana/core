package apppackages

import (
	"os"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsRollbackRecognizesOnlyNonemptyDirectoryErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{syscall.ERROR_DIR_NOT_EMPTY, true},
		{syscall.ERROR_ACCESS_DENIED, false},
		{windows.ERROR_SHARING_VIOLATION, false},
	} {
		wrapped := &os.PathError{Op: "remove", Path: `C:\app\generated`, Err: tc.err}
		if got := filesDirectoryNotEmpty(wrapped); got != tc.want {
			t.Fatalf("nonempty(%v) = %t, want %t", wrapped, got, tc.want)
		}
	}
}
