package supervise

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestMain(m *testing.M) {
	if mode := os.Getenv("SUPERVISE_WINDOWS_HELPER"); mode != "" {
		if err := windowsHelper(mode); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func windowsHelper(mode string) error {
	switch mode {
	case "inspect-command":
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		input, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		value := struct {
			Args   []string
			Dir    string
			Value  string
			Prefix string
			Input  string
		}{os.Args, dir, os.Getenv("GORAZANA_TEST_VALUE"), os.Getenv("GORAZANA_TEST_VALUE1"), string(input)}
		if err := json.NewEncoder(os.Stdout).Encode(value); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "stderr proof")
	case "exit-seven":
		os.Exit(7)
	case "pipe-orphaner":
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), "SUPERVISE_WINDOWS_HELPER=holder")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Start(); err != nil {
			return err
		}
		fmt.Printf("descendant %d\n", cmd.Process.Pid)
		return cmd.Process.Release()
	case "holder":
		name := filepath.Join(os.Getenv("SUPERVISE_WINDOWS_DIR"), strconv.Itoa(os.Getpid())+".lock")
		path, err := windows.UTF16PtrFromString(name)
		if err != nil {
			return err
		}
		// Unlike os.OpenFile's normal Windows sharing flags, this handle
		// deliberately prevents deletion until the descendant has exited.
		handle, err := windows.CreateFile(path, windows.GENERIC_WRITE, 0, nil, windows.CREATE_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
		if err != nil {
			return err
		}
		defer windows.CloseHandle(handle)
		fmt.Printf("descendant %d\n", os.Getpid())
		time.Sleep(time.Hour)
	case "orphaner", "parent", "owned-parent":
		if mode == "owned-parent" {
			fmt.Printf("descendant %d\n", os.Getpid())
		}
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), "SUPERVISE_WINDOWS_HELPER=holder")
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return err
		}
		if err := cmd.Start(); err != nil {
			return err
		}
		scanner := bufio.NewScanner(stdout)
		if !scanner.Scan() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return fmt.Errorf("holder did not acquire its file: %v", scanner.Err())
		}
		fmt.Println(scanner.Text())
		_ = stdout.Close()
		_ = cmd.Process.Release()
		if mode != "orphaner" {
			time.Sleep(time.Hour)
		}
	case "spawning":
		// Cancellation is deliberately valid before any grandchild is ready.
		fmt.Println("spawning")
		for i := 0; i < 4; i++ {
			cmd := exec.Command(os.Args[0])
			cmd.Env = append(os.Environ(), "SUPERVISE_WINDOWS_HELPER=holder")
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			if err := cmd.Start(); err != nil {
				return err
			}
			_ = cmd.Process.Release()
		}
		time.Sleep(time.Hour)
	case "supervisor":
		return (&Supervisor{Out: os.Stdout}).Run(context.Background(), []Process{windowsFake("worker", "owned-parent", os.Getenv("SUPERVISE_WINDOWS_DIR"))})
	case "creation-window-supervisor":
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), "SUPERVISE_WINDOWS_HELPER=holder")
		cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
		_, err := startWindowsProcess(cmd, func(pid uint32) {
			// Stop precisely after kernel creation and before the caller
			// records the new process or completes its startup bookkeeping.
			fmt.Printf("descendant %d\n", pid)
			time.Sleep(time.Hour)
		}, nil)
		return err
	case "console-supervisor":
		// This helper is always started with CREATE_NEW_CONSOLE. Check the
		// console is ours alone before broadcasting any test Ctrl+C event.
		var pids [8]uint32
		count, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList").Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
		if count != 1 || pids[0] != uint32(os.Getpid()) {
			return fmt.Errorf("test console is not isolated: count=%d pids=%v error=%v", count, pids, err)
		}
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
		defer cancel()
		var signalErr error
		out := &windowsOutput{onLine: func(line string) {
			if strings.Contains(line, "descendant ") {
				signalErr = windows.GenerateConsoleCtrlEvent(windows.CTRL_C_EVENT, 0)
				if signalErr != nil {
					cancel()
				}
			}
		}}
		defer out.cleanup()
		err = (&Supervisor{Out: out}).Run(ctx, []Process{windowsFake("worker", "holder", os.Getenv("SUPERVISE_WINDOWS_DIR"))})
		if err != nil || signalErr != nil {
			return errors.Join(err, signalErr)
		}
		if ctx.Err() == nil {
			return errors.New("console Ctrl+C did not cancel the supervisor")
		}
		if err := os.RemoveAll(os.Getenv("SUPERVISE_WINDOWS_DIR")); err != nil {
			return fmt.Errorf("console shutdown left a locked file: %w", err)
		}
		fmt.Println("console shutdown succeeded")
	default:
		return fmt.Errorf("unknown Windows helper %q", mode)
	}
	return nil
}

func windowsFake(name, mode, dir string) Process {
	return Process{Name: name, Command: []string{os.Args[0]}, Env: []string{"SUPERVISE_WINDOWS_HELPER=" + mode, "SUPERVISE_WINDOWS_DIR=" + dir}}
}

// Capture live process handles while the leader is still forwarding its
// child's output. The handles identify only this test's processes and avoid
// PID reuse in both immediate assertions and failure cleanup.
type windowsOutput struct {
	mu      sync.Mutex
	text    bytes.Buffer
	handles []windows.Handle
	err     error
	onLine  func(string)
}

func (w *windowsOutput) Write(raw []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	_, _ = w.text.Write(raw)
	for _, line := range strings.Split(string(raw), "\n") {
		if index := strings.Index(line, "descendant "); index >= 0 {
			var pid uint32
			if _, err := fmt.Sscanf(line[index:], "descendant %d", &pid); err == nil {
				handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, pid)
				if err != nil {
					w.err = errors.Join(w.err, err)
				} else {
					w.handles = append(w.handles, handle)
				}
			}
		}
		if w.onLine != nil {
			w.onLine(line)
		}
	}
	return len(raw), nil
}

func (w *windowsOutput) cleanup() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, handle := range w.handles {
		if state, _ := windows.WaitForSingleObject(handle, 0); state == uint32(windows.WAIT_TIMEOUT) {
			_ = windows.TerminateProcess(handle, 1)
			_, _ = windows.WaitForSingleObject(handle, 5000)
		}
		_ = windows.CloseHandle(handle)
	}
}

func (w *windowsOutput) assertStopped(t *testing.T, requireDescendant bool) {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		t.Fatalf("capture descendant: %v\n%s", w.err, w.text.String())
	}
	if requireDescendant && len(w.handles) == 0 {
		t.Fatalf("no descendant was created:\n%s", w.text.String())
	}
	for _, handle := range w.handles {
		if state, err := windows.WaitForSingleObject(handle, 0); err != nil || state != windows.WAIT_OBJECT_0 {
			t.Errorf("Run returned with a live descendant: state=%d err=%v", state, err)
		}
	}
}

func TestWindowsExitedLeaderDoesNotLeaveLockedDescendant(t *testing.T) {
	dir := t.TempDir()
	out := &windowsOutput{}
	t.Cleanup(out.cleanup)
	err := (&Supervisor{Out: out, Grace: time.Second}).Run(context.Background(), []Process{windowsFake("vite", "orphaner", dir)})
	exited, ok := err.(*ExitError)
	if !ok || exited.Name != "vite" || exited.Err != nil {
		t.Fatalf("expected the wrapper's direct *ExitError, got %T: %v", err, err)
	}
	out.assertStopped(t, true)
	if err := os.RemoveAll(dir); err != nil {
		t.Errorf("Run returned before the descendant released its files: %v", err)
	}
}

func TestWindowsCancellationWaitsForDescendants(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := &windowsOutput{}
	out.onLine = func(line string) {
		if len(out.handles) == 3 {
			cancel()
		}
	}
	t.Cleanup(out.cleanup)
	procs := []Process{
		windowsFake("server", "parent", dir),
		windowsFake("vite", "parent", dir),
		windowsFake("worker", "parent", dir),
	}
	if err := (&Supervisor{Out: out, Grace: time.Second}).Run(ctx, procs); err != nil {
		t.Fatal(err)
	}
	out.assertStopped(t, true)
	if err := os.RemoveAll(dir); err != nil {
		t.Errorf("Run returned before the descendant released its files: %v", err)
	}
}

func TestWindowsCancellationWhileChildrenAreStarting(t *testing.T) {
	for iteration := 0; iteration < 4; iteration++ {
		t.Run(strconv.Itoa(iteration), func(t *testing.T) {
			dir := t.TempDir()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			out := &windowsOutput{onLine: func(line string) {
				if strings.Contains(line, "spawning") {
					cancel()
				}
			}}
			t.Cleanup(out.cleanup)
			if err := (&Supervisor{Out: out, Grace: time.Second}).Run(ctx, []Process{windowsFake("vite", "spawning", dir)}); err != nil {
				t.Fatal(err)
			}
			out.assertStopped(t, false)
			if err := os.RemoveAll(dir); err != nil {
				t.Errorf("startup cancellation left a locked file: %v", err)
			}
		})
	}
}

func TestWindowsSupervisorDeathTerminatesDescendants(t *testing.T) {
	dir := t.TempDir()
	out := &windowsOutput{}
	t.Cleanup(out.cleanup)
	ready := make(chan struct{})
	out.onLine = func(line string) {
		if len(out.handles) == 2 {
			select {
			case <-ready:
			default:
				close(ready)
			}
		}
	}
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "SUPERVISE_WINDOWS_HELPER=supervisor", "SUPERVISE_WINDOWS_DIR="+dir)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("supervisor did not start its descendants:\n%s", out.text.String())
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	// Owner death triggers the kernel kill-on-close protection asynchronously.
	// Wait on the captured handles, then require immediate file removal.
	for _, handle := range out.handles {
		if state, err := windows.WaitForSingleObject(handle, 5000); err != nil || state != windows.WAIT_OBJECT_0 {
			t.Errorf("supervisor death left a live descendant: state=%d err=%v", state, err)
		}
	}
	out.assertStopped(t, true)
	if err := os.RemoveAll(dir); err != nil {
		t.Errorf("supervisor death left a locked file: %v", err)
	}
}

func TestWindowsParentDeathDuringProcessCreation(t *testing.T) {
	dir := t.TempDir()
	ready := make(chan struct{})
	out := &windowsOutput{onLine: func(line string) {
		if strings.Contains(line, "descendant ") {
			close(ready)
		}
	}}
	t.Cleanup(out.cleanup)
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "SUPERVISE_WINDOWS_HELPER=creation-window-supervisor", "SUPERVISE_WINDOWS_DIR="+dir)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	select {
	case <-ready:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal("supervisor did not reach the process-creation boundary")
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	for _, handle := range out.handles {
		if state, err := windows.WaitForSingleObject(handle, 2000); err != nil || state != windows.WAIT_OBJECT_0 {
			t.Errorf("parent death between creation and bookkeeping left a live process: state=%d err=%v", state, err)
		}
	}
	out.assertStopped(t, true)
	if err := os.RemoveAll(dir); err != nil {
		t.Errorf("creation-boundary parent death left a locked file: %v", err)
	}
}

func TestWindowsConsoleInterruptStopsOwnedTree(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "SUPERVISE_WINDOWS_HELPER=console-supervisor", "SUPERVISE_WINDOWS_DIR="+t.TempDir())
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE, HideWindow: true}
	cmd.WaitDelay = 2 * time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("isolated console Ctrl+C: %v\n%s", err, out)
	}
	if !bytes.Contains(out, []byte("console shutdown succeeded")) {
		t.Fatalf("missing Ctrl+C completion proof:\n%s", out)
	}
}

func TestWindowsShutdownFailureClosesJobBeforeWaiting(t *testing.T) {
	// A handle to our own event makes the kernel reject job operations,
	// without invalidating or touching any real process's ownership.
	event, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	tree := &processTree{job: event}
	t.Cleanup(func() { _ = tree.close() })
	finished := make(chan error, 1)
	go func() {
		finished <- stop([]*child{{proc: Process{Name: "worker"}, tree: tree, exited: make(chan struct{})}}, 10*time.Millisecond, nil)
	}()
	select {
	case err := <-finished:
		if err == nil || !strings.Contains(err.Error(), "list Windows process job") || !strings.Contains(err.Error(), "leader did not exit") {
			t.Fatalf("shutdown failure was not retained: %v", err)
		}
		if tree.job != 0 {
			t.Fatal("failed shutdown retained the job handle behind the leader wait")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("failed shutdown blocked indefinitely waiting for the leader")
	}
}
