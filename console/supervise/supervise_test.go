//go:build unix

package supervise

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The test binary doubles as the fake commands: with SUPERVISE_HELPER set
// it behaves as one child and never runs the tests.
func TestMain(m *testing.M) {
	if mode := os.Getenv("SUPERVISE_HELPER"); mode != "" {
		helper(mode)
		return
	}
	os.Exit(m.Run())
}

func helper(mode string) {
	switch mode {
	case "serve": // runs until SIGTERM/SIGINT, then stops cleanly
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, syscall.SIGTERM, os.Interrupt)
		fmt.Println("ready")
		fmt.Printf("pid %d\n", os.Getpid())
		fmt.Fprintln(os.Stderr, "on stderr")
		<-signals
		fmt.Print("graceful stop")
		os.Exit(0)
	case "stubborn": // ignores SIGTERM
		signal.Ignore(syscall.SIGTERM, os.Interrupt)
		fmt.Println("ready")
		if os.Getenv("SUPERVISE_SPAWN") != "" {
			grandchild := exec.Command(os.Args[0])
			grandchild.Env = append(os.Environ(), "SUPERVISE_SPAWN=")
			grandchild.Stdout = os.Stdout
			_ = grandchild.Start()
			fmt.Printf("grandchild %d\n", grandchild.Process.Pid)
		}
		time.Sleep(time.Hour)
	case "orphaner": // starts a grandchild in its own group, then exits
		grandchild := exec.Command(os.Args[0])
		grandchild.Env = append(os.Environ(), "SUPERVISE_HELPER=serve")
		if err := grandchild.Start(); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Printf("grandchild %d\n", grandchild.Process.Pid)
		os.Exit(0)
	case "supervisor": // a supervisor of one child, killed by the test
		_ = (&Supervisor{Out: os.Stdout}).Run(context.Background(), []Process{fake("child", "serve")})
	case "crash":
		fmt.Println("starting")
		time.Sleep(100 * time.Millisecond)
		fmt.Fprintln(os.Stderr, "fatal: port in use")
		os.Exit(3)
	}
}

type safeBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *safeBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *safeBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func fake(name, mode string, env ...string) Process {
	return Process{Name: name, Command: []string{os.Args[0]}, Env: append([]string{"SUPERVISE_HELPER=" + mode}, env...)}
}

func waitFor(t *testing.T, out *safeBuffer, count int, text string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for strings.Count(out.String(), text) < count {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %d× %q in:\n%s", count, text, out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPrefixesAreFixedWidthAndColouredOnlyWhenAsked(t *testing.T) {
	plain := Prefixes([]string{"server", "vite", "worker"}, false)
	if want := []string{"[server] ", "[vite]   ", "[worker] "}; strings.Join(plain, "|") != strings.Join(want, "|") {
		t.Fatalf("plain prefixes = %q", plain)
	}
	coloured := Prefixes([]string{"server", "vite"}, true)
	if !strings.HasPrefix(coloured[0], "\x1b[34m[server]\x1b[0m") || !strings.HasPrefix(coloured[1], "\x1b[35m[vite]\x1b[0m   ") {
		t.Fatalf("coloured prefixes = %q", coloured)
	}
}

func TestColourNeedsATerminalAndNoNO_COLOR(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	none := func(string) string { return "" }
	if ColourEnabled(file, none) {
		t.Fatal("a regular file is not a terminal")
	}
	if ColourEnabled(nil, none) {
		t.Fatal("no output, no colour")
	}
	if tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0); err == nil {
		defer tty.Close()
		if !ColourEnabled(tty, none) {
			t.Fatal("a terminal gets colour")
		}
		if ColourEnabled(tty, func(key string) string { return map[string]string{"NO_COLOR": "1"}[key] }) {
			t.Fatal("NO_COLOR disables colour")
		}
	}
}

func TestLineWriterPrefixesWholeLinesOnly(t *testing.T) {
	var out bytes.Buffer
	w := &lineWriter{out: &out, prefix: "[x] "}
	_, _ = w.Write([]byte("one\r\ntw"))
	if out.String() != "[x] one\n" {
		t.Fatalf("partial line was written early: %q", out.String())
	}
	_, _ = w.Write([]byte("o\nthree\nfour"))
	w.Flush()
	if out.String() != "[x] one\n[x] two\n[x] three\n[x] four\n" {
		t.Fatalf("output = %q", out.String())
	}
}

func TestInterruptStopsEveryChildGracefully(t *testing.T) {
	out := &safeBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- (&Supervisor{Out: out, Grace: 10 * time.Second}).Run(ctx, []Process{fake("server", "serve"), fake("vite", "serve")})
	}()
	waitFor(t, out, 2, "ready")
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("an interrupt is a clean stop, got %v", err)
	}
	text := out.String()
	for _, want := range []string{"[server] ready\n", "[vite]   ready\n", "[server] on stderr\n", "[server] graceful stop\n", "[vite]   graceful stop\n", "Stopping server, vite…\n", "Stopped.\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestAChildExitingStopsTheOthersWithAnError(t *testing.T) {
	out := &safeBuffer{}
	err := (&Supervisor{Out: out, Grace: 10 * time.Second}).Run(context.Background(), []Process{fake("server", "crash"), fake("worker", "serve")})
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Name != "server" {
		t.Fatalf("err = %v, want the server's exit", err)
	}
	var status *exec.ExitError
	if !errors.As(err, &status) || status.ExitCode() != 3 {
		t.Fatalf("err = %v, want exit status 3", err)
	}
	text := out.String()
	for _, want := range []string{"[server] fatal: port in use\n", "server exited (exit status 3); stopped the other processes\n", "[worker] graceful stop\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestAStubbornChildAndItsChildrenAreKilledAfterTheGracePeriod(t *testing.T) {
	out := &safeBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- (&Supervisor{Out: out, Grace: 300 * time.Millisecond}).Run(ctx, []Process{fake("stubborn", "stubborn", "SUPERVISE_SPAWN=1")})
	}()
	waitFor(t, out, 1, "grandchild ")
	waitFor(t, out, 2, "ready")
	var pid int
	for _, line := range strings.Split(out.String(), "\n") {
		if _, err := fmt.Sscanf(strings.TrimSpace(strings.TrimPrefix(line, "[stubborn]")), "grandchild %d", &pid); err == nil {
			break
		}
	}
	if pid == 0 {
		t.Fatalf("no grandchild pid in:\n%s", out.String())
	}
	started := time.Now()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the stubborn child was not killed")
	}
	if elapsed := time.Since(started); elapsed < 300*time.Millisecond {
		t.Fatalf("killed before the grace period: %v", elapsed)
	}
	deadline := time.Now().Add(5 * time.Second)
	for alive(pid) {
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatal("the grandchild survived: the process group was not killed")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// grandchildPID reads the "grandchild <pid>" line a helper printed.
func grandchildPID(t *testing.T, text string) int {
	t.Helper()
	for _, line := range strings.Split(text, "\n") {
		var pid int
		if i := strings.Index(line, "grandchild "); i >= 0 {
			if _, err := fmt.Sscanf(line[i:], "grandchild %d", &pid); err == nil {
				return pid
			}
		}
	}
	t.Fatalf("no grandchild pid in:\n%s", text)
	return 0
}

func waitGone(t *testing.T, pid int, what string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for alive(pid) {
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatal(what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestAnExitedLeadersGroupIsStillStopped(t *testing.T) {
	out := &safeBuffer{}
	err := (&Supervisor{Out: out, Grace: 10 * time.Second}).Run(context.Background(), []Process{fake("vite", "orphaner")})
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Name != "vite" || exit.Err != nil {
		t.Fatalf("err = %v, want vite's clean exit", err)
	}
	waitGone(t, grandchildPID(t, out.String()), "the grandchild of an exited leader was not stopped")
}

func TestForceEndsTheGracePeriod(t *testing.T) {
	out := &safeBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	force := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- (&Supervisor{Out: out, Grace: time.Hour, Force: force}).Run(ctx, []Process{fake("worker", "stubborn")})
	}()
	waitFor(t, out, 1, "ready")
	cancel()
	time.Sleep(100 * time.Millisecond)
	close(force)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("err = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("force did not kill the stubborn child")
	}
}

func TestAChildThatCannotStartStopsTheOnesAlreadyRunning(t *testing.T) {
	out := &safeBuffer{}
	err := (&Supervisor{Out: out, Grace: 10 * time.Second}).Run(context.Background(), []Process{
		fake("server", "serve"),
		{Name: "vite", Command: []string{"/nonexistent/supervise-test-command"}},
	})
	if err == nil || !strings.Contains(err.Error(), "vite did not start") {
		t.Fatalf("err = %v", err)
	}
	if err := (&Supervisor{Out: out}).Run(context.Background(), nil); err == nil {
		t.Fatal("nothing to run is an error")
	}
}

// alive treats zombies and dead processes being reaped as gone.
func alive(pid int) bool {
	return aliveWithStat(pid, os.ReadFile)
}

func aliveWithStat(pid int, readStat func(string) ([]byte, error)) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	stat, err := readStat(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return true
	}
	fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
	return len(fields) == 0 || (fields[0] != "Z" && fields[0] != "X")
}

func TestAliveRecognizesExitedProcStates(t *testing.T) {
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
			running := aliveWithStat(child.Process.Pid, func(string) ([]byte, error) {
				return []byte(fmt.Sprintf("%d (sleep) %s 1 2 3", child.Process.Pid, state)), nil
			})
			want := state != "Z" && state != "X"
			if running != want {
				t.Fatalf("state %s classified running=%t, want %t", state, running, want)
			}
		})
	}
}
