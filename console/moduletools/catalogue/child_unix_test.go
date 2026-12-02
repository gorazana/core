//go:build unix

package catalogue

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	corecontracts "github.com/gorazana/core/contracts"
)

// These local shell processes model go run waiting for its compiled child.
// The descendant retains stdout, so killing only the wrapper cannot finish
// Cmd.Run until the descendant also exits or the pipe wait is bounded.
func TestCatalogueChildrenStopDescendantsOnCancellation(t *testing.T) {
	for _, test := range []struct {
		name string
		run  func(context.Context, string) error
	}{
		{"describe", func(ctx context.Context, root string) error { _, err := DescribeLive(ctx, root); return err }},
		{"doctor", func(ctx context.Context, root string) error {
			_, err := inspectDoctorDatabase(ctx, root, corecontracts.RetainedTableRequest{Tenant: []string{"archive_items"}})
			return err
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			pidFile := syntheticCatalogueGo(t, "wait \"$child\"\n")
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			root := t.TempDir()
			done := make(chan error, 1)
			go func() { done <- test.run(ctx, root) }()
			_, descendant := awaitCatalogueChildPIDs(t, pidFile)
			cancel()
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Errorf("cancellation was lost: %v", err)
				}
			case <-time.After(4 * time.Second):
				t.Error("cancellation left the caller blocked by a descendant's output pipe")
				stopSyntheticCatalogueChild(pidFile)
				select {
				case <-done:
				case <-time.After(time.Second):
					t.Fatal("synthetic process did not stop after test cleanup")
				}
			}
			assertCatalogueDescendantStopped(t, descendant)
		})
	}
}

func TestCatalogueChildBoundsPipeWaitAfterWrapperExit(t *testing.T) {
	pidFile := syntheticCatalogueGo(t, "printf '%s\\n' '"+doctorWireFixture+"'\nexit 0\n")
	type outcome struct {
		results []corecontracts.RetainedTableResult
		err     error
	}
	done := make(chan outcome, 1)
	root := t.TempDir()
	go func() {
		results, err := inspectDoctorDatabase(t.Context(), root, corecontracts.RetainedTableRequest{Tenant: []string{"old_items"}})
		done <- outcome{results, err}
	}()
	_, descendant := awaitCatalogueChildPIDs(t, pidFile)
	select {
	case result := <-done:
		if result.err == nil || len(result.results) != 1 || len(result.results[0].Present) != 1 || result.results[0].Present[0] != "old_items" {
			t.Fatalf("incomplete child must fail while retaining valid partial output: %#v; %v", result.results, result.err)
		}
	case <-time.After(4 * time.Second):
		t.Error("exited wrapper left the caller waiting indefinitely for an inherited pipe")
		stopSyntheticCatalogueChild(pidFile)
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("synthetic process did not stop after test cleanup")
		}
	}
	assertCatalogueDescendantStopped(t, descendant)
}

func syntheticCatalogueGo(t *testing.T, ending string) string {
	t.Helper()
	bin := t.TempDir()
	pidFile := filepath.Join(bin, "pids")
	script := "#!/bin/sh\nsleep 60 &\nchild=$!\nprintf '%s %s\\n' \"$$\" \"$child\" > \"$CATALOGUE_TEST_CHILD_PIDS\"\n" + ending
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CATALOGUE_TEST_CHILD_PIDS", pidFile)
	t.Cleanup(func() { stopSyntheticCatalogueChild(pidFile) })
	return pidFile
}

func awaitCatalogueChildPIDs(t *testing.T, filename string) (int, int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if parent, child := catalogueChildPIDs(filename); parent > 1 && child > 1 {
			return parent, child
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("synthetic child did not report its process identifiers")
	return 0, 0
}

func catalogueChildPIDs(filename string) (int, int) {
	raw, _ := os.ReadFile(filename)
	var parent, child int
	_, _ = fmt.Sscanf(string(raw), "%d %d", &parent, &child)
	return parent, child
}

func stopSyntheticCatalogueChild(filename string) {
	parent, child := catalogueChildPIDs(filename)
	for _, pid := range []int{child, parent} {
		if pid > 1 {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
}

func assertCatalogueDescendantStopped(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for catalogueProcessRunning(pid) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if catalogueProcessRunning(pid) {
		t.Error("diagnostic returned while its descendant was still running")
	}
}

func TestCatalogueProcessRunningRechecksMissingStat(t *testing.T) {
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if child.ProcessState == nil {
			_ = child.Process.Kill()
			_ = child.Wait()
		}
	})
	missingStat := func(string) ([]byte, error) { return nil, os.ErrNotExist }
	if !catalogueProcessRunningWithStat(child.Process.Pid, missingStat) {
		t.Fatal("a live process must remain running when procfs is unavailable")
	}
	if catalogueProcessRunningWithStat(child.Process.Pid, func(path string) ([]byte, error) {
		// Reap the real process after the signal probe succeeds but before its
		// stat file can be read, as Linux can do during cancellation.
		if err := child.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		var exitErr *exec.ExitError
		if err := child.Wait(); !errors.As(err, &exitErr) {
			t.Fatalf("waiting for killed child: %v", err)
		}
		return missingStat(path)
	}) {
		t.Fatal("a process reaped before its stat read must not be reported as running")
	}
}

func catalogueProcessRunning(pid int) bool {
	return catalogueProcessRunningWithStat(pid, os.ReadFile)
}

func catalogueProcessRunningWithStat(pid int, readStat func(string) ([]byte, error)) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	// Linux containers may not immediately reap adopted children. Zombies (Z)
	// and dead processes being reaped (X) cannot retain the output pipe.
	stat, err := readStat(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		// The process may have been reaped since the first probe. Rechecking
		// also preserves live-process detection on Unix systems without procfs.
		return syscall.Kill(pid, 0) == nil
	}
	fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
	return len(fields) == 0 || (fields[0] != "Z" && fields[0] != "X")
}

func TestCatalogueProcessRunningRecognizesExitedProcStates(t *testing.T) {
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = child.Process.Kill()
		_ = child.Wait()
	})
	// A signal probe may succeed while Linux is reaping a dead process.
	for _, state := range []string{"R", "S", "D", "T", "t", "P", "I", "Z", "X"} {
		t.Run(state, func(t *testing.T) {
			running := catalogueProcessRunningWithStat(child.Process.Pid, func(string) ([]byte, error) {
				return []byte(fmt.Sprintf("%d (sleep) %s 1 2 3", child.Process.Pid, state)), nil
			})
			want := state != "Z" && state != "X"
			if running != want {
				t.Fatalf("state %s classified running=%t, want %t", state, running, want)
			}
		})
	}
}
