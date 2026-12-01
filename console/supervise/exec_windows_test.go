package supervise

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsCommandMatchesExecArgumentsEnvironmentAndDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app directory 雪")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(dir, "relative runner.exe")
	source, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	target, err := os.Create(fixture)
	if err != nil {
		t.Fatal(err)
	}
	_, copyErr := io.Copy(target, source)
	if err := errors.Join(copyErr, target.Close()); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{os.Args[0], `.\relative runner`} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			command := func() *exec.Cmd {
				cmd := exec.Command(path, "", "two words", "雪", `literal"quote`, `C:\path with spaces\`, `slashes\\"quote`, "--flag=value")
				cmd.Dir = dir
				cmd.Env = append(os.Environ(), "SUPERVISE_WINDOWS_HELPER=inspect-command", "GORAZANA_TEST_VALUE=first", "gorazana_test_value=last", "GORAZANA_TEST_VALUE1=prefix")
				cmd.WaitDelay = time.Second
				return cmd
			}
			var expectedOut, expectedErr bytes.Buffer
			reference := command()
			reference.Stdout, reference.Stderr = &expectedOut, &expectedErr
			if err := reference.Run(); err != nil {
				t.Fatalf("ordinary exec fixture: %v\n%s", err, &expectedErr)
			}
			var actualOut, actualErr bytes.Buffer
			cmd := command()
			cmd.Stdout, cmd.Stderr = &actualOut, &actualErr
			tree, err := startProcess(cmd)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = tree.kill(); _ = tree.close() })
			if err := tree.wait(); err != nil {
				t.Fatalf("owned command: %v\n%s", err, &actualErr)
			}
			if actualOut.String() != expectedOut.String() || actualErr.String() != expectedErr.String() {
				t.Fatalf("exec parity mismatch\nstdout got %q want %q\nstderr got %q want %q", &actualOut, &expectedOut, &actualErr, &expectedErr)
			}
			if cmd.Process == nil || cmd.ProcessState == nil || !cmd.ProcessState.Success() {
				t.Fatalf("missing successful command process state: %#v", cmd.ProcessState)
			}
		})
	}
}

func TestWindowsCommandPreservesExitError(t *testing.T) {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "SUPERVISE_WINDOWS_HELPER=exit-seven")
	tree, err := startProcess(cmd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tree.kill(); _ = tree.close() })
	err = tree.wait()
	exited, ok := err.(*exec.ExitError)
	if !ok || exited.ExitCode() != 7 || exited.ProcessState != cmd.ProcessState {
		t.Fatalf("command exit status changed: %T %v, state=%v", err, err, cmd.ProcessState)
	}
}

func TestWindowsCommandPreservesLookupErrors(t *testing.T) {
	cmd := exec.Command("gorazana-nonexistent-executable-6dd53c4c")
	if cmd.Err == nil {
		t.Fatal("missing-executable fixture unexpectedly exists")
	}
	if _, err := startProcess(cmd); err != cmd.Err || cmd.Process != nil {
		t.Fatalf("lookup error changed or command started: %v, process=%v", err, cmd.Process)
	}
	sentinel := errors.New("lookup was rejected")
	cmd = exec.Command(os.Args[0])
	cmd.Err = sentinel
	if _, err := startProcess(cmd); err != sentinel || cmd.Process != nil {
		t.Fatalf("explicit Cmd.Err was ignored: %v", err)
	}
}

func TestWindowsCommandDoesNotSubstituteAnExplicitExecutable(t *testing.T) {
	requested := filepath.Join(t.TempDir(), "missing.exe")
	source, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	target, err := os.Create(requested + ".exe")
	if err != nil {
		t.Fatal(err)
	}
	_, copyErr := io.Copy(target, source)
	if err := errors.Join(copyErr, target.Close()); err != nil {
		t.Fatal(err)
	}
	command := func() *exec.Cmd {
		cmd := exec.Command(requested)
		cmd.Env = append(os.Environ(), "SUPERVISE_WINDOWS_HELPER=exit-seven")
		return cmd
	}
	reference := command()
	if err := reference.Run(); err == nil || reference.Process != nil {
		t.Fatalf("ordinary exec unexpectedly substituted a different executable: %v", err)
	}
	cmd := command()
	tree, err := startProcess(cmd)
	if err == nil {
		_ = tree.wait()
		_ = tree.kill()
		_ = tree.close()
		t.Fatal("missing.exe silently executed missing.exe.exe")
	}
	if cmd.Process != nil {
		t.Fatal("missing explicit executable started a child")
	}
}

func TestWindowsCommandWaitDelayDrainsOwnedPipes(t *testing.T) {
	dir := t.TempDir()
	out := &windowsOutput{}
	t.Cleanup(out.cleanup)
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "SUPERVISE_WINDOWS_HELPER=pipe-orphaner", "SUPERVISE_WINDOWS_DIR="+dir)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 40 * time.Millisecond
	tree, err := startProcess(cmd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tree.kill(); _ = tree.close() })
	if err := tree.wait(); !errors.Is(err, exec.ErrWaitDelay) {
		t.Fatalf("inherited output pipe did not honor WaitDelay: %v", err)
	}
	if cmd.ProcessState == nil || !cmd.ProcessState.Success() {
		t.Fatalf("WaitDelay lost the leader's successful process state: %v", cmd.ProcessState)
	}
	if err := tree.kill(); err != nil {
		t.Fatal(err)
	}
	out.assertStopped(t, true)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("pipe timeout cleanup left a locked file: %v", err)
	}
}

type failingWindowsWriter struct{ err error }

func (w failingWindowsWriter) Write([]byte) (int, error) { return 0, w.err }

func TestWindowsCommandReturnsOutputFailure(t *testing.T) {
	sentinel := errors.New("output was rejected")
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "SUPERVISE_WINDOWS_HELPER=inspect-command")
	cmd.Stdout = failingWindowsWriter{sentinel}
	tree, err := startProcess(cmd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tree.kill(); _ = tree.close() })
	if err := tree.wait(); !errors.Is(err, sentinel) {
		t.Fatalf("output failure was lost: %v", err)
	}
}

func TestWindowsCommandFailureClosesHandles(t *testing.T) {
	dir := t.TempDir()
	badExecutable := filepath.Join(dir, "invalid.exe")
	if err := os.WriteFile(badExecutable, []byte("not an executable"), 0600); err != nil {
		t.Fatal(err)
	}
	getCount := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessHandleCount")
	countHandles := func() uint32 {
		var count uint32
		ok, _, err := getCount.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&count)))
		if ok == 0 {
			t.Fatal(err)
		}
		return count
	}
	failCreation := func() {
		cmd := exec.Command(badExecutable)
		cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
		if _, err := startProcess(cmd); err == nil || cmd.Process != nil {
			t.Fatalf("invalid executable started: %v", err)
		}
	}
	// Let the runtime initialize syscall/thread resources before measuring
	// process-wide handle counts; a second failed launch must release its own.
	failCreation()
	before := countHandles()
	failCreation()
	if after := countHandles(); after > before {
		t.Fatalf("failed process creation leaked handles: before=%d after=%d", before, after)
	}
	cmd := exec.Command(os.Args[0])
	cmd.Env = []string{"REJECT=contains\x00nul"}
	if _, err := startProcess(cmd); err == nil || !strings.Contains(err.Error(), "NUL") {
		t.Fatalf("invalid environment was silently filtered: %v", err)
	}
	cmd = exec.Command(os.Args[0])
	cmd.Stdin = strings.NewReader("unsupported custom input")
	if _, err := startProcess(cmd); err == nil || !strings.Contains(err.Error(), "plain command") {
		t.Fatalf("unsupported command configuration was silently ignored: %v", err)
	}
}
