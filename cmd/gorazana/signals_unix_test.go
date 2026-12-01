//go:build unix

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// This subprocess runs the real CLI entry point so the test covers both
// signal registration in main and force-channel forwarding to the supervisor.
func TestCLISignalEntry(t *testing.T) {
	dir := os.Getenv("GORAZANA_SIGNAL_APP")
	if dir == "" {
		return
	}
	os.Args = []string{"gorazana", "serve", "--dir", dir, "--no-ansi", "-n"}
	main()
	os.Exit(0)
}

func TestCLIInterruptsStopSupervisedProcesses(t *testing.T) {
	for _, mode := range []string{"graceful", "force"} {
		t.Run(mode, func(t *testing.T) {
			dir := cliFixture(t)
			source := `package main
import ("fmt"; "os"; "os/exec"; "os/signal"; "syscall"; "time")
func write(name, value string) { if err := os.WriteFile(name, []byte(value), 0600); err != nil { panic(err) } }
func main() {
 role := "server"
 if len(os.Args) > 1 && os.Args[1] == "grandchild" { role = "grandchild" }
 signals := make(chan os.Signal, 1)
 signal.Notify(signals, syscall.SIGTERM, os.Interrupt)
 write(role+".pid", fmt.Sprint(os.Getpid()))
 if role == "server" && os.Getenv("GORAZANA_SIGNAL_MODE") == "force" {
  child := exec.Command(os.Args[0], "grandchild")
  child.Stdout, child.Stderr = os.Stdout, os.Stderr
  if err := child.Start(); err != nil { panic(err) }
 }
 write(role+".ready", "ready")
 <-signals
 write(role+".stopping", "stopping")
 if os.Getenv("GORAZANA_SIGNAL_MODE") == "graceful" { write("graceful.stop", "stopped"); return }
 time.Sleep(time.Minute)
}
`
			if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(source), 0644); err != nil {
				t.Fatal(err)
			}
			logPath := filepath.Join(dir, "cli.log")
			log, err := os.Create(logPath)
			if err != nil {
				t.Fatal(err)
			}
			defer log.Close()
			cmd := exec.Command(os.Args[0], "-test.run=^TestCLISignalEntry$")
			cmd.Env = append(os.Environ(), "GORAZANA_SIGNAL_APP="+dir, "GORAZANA_SIGNAL_MODE="+mode)
			cmd.Stdout, cmd.Stderr = log, log
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan struct{})
			var result error
			go func() { result = cmd.Wait(); close(done) }()
			defer func() {
				// A failed assertion must not leave the fixture or its descendant.
				for _, role := range []string{"server", "grandchild"} {
					if pid := signalFixturePID(dir, role); pid > 0 {
						_ = syscall.Kill(pid, syscall.SIGKILL)
					}
				}
				_ = cmd.Process.Kill()
				<-done
			}()
			waitFile := func(name string) {
				t.Helper()
				deadline := time.After(30 * time.Second)
				for {
					if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
						return
					}
					select {
					case <-done:
						output, _ := os.ReadFile(logPath)
						t.Fatalf("CLI exited before %s: %v\n%s", name, result, output)
					case <-deadline:
						t.Fatalf("timed out waiting for %s", name)
					case <-time.After(10 * time.Millisecond):
					}
				}
			}
			waitFile("server.ready")
			if mode == "force" {
				waitFile("grandchild.ready")
			}
			if err := cmd.Process.Signal(os.Interrupt); err != nil {
				t.Fatal(err)
			}
			if mode == "force" {
				waitFile("server.stopping")
				waitFile("grandchild.stopping")
				select {
				case <-done:
					t.Fatal("first interrupt skipped the graceful stop period")
				case <-time.After(100 * time.Millisecond):
				}
				if err := cmd.Process.Signal(os.Interrupt); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-done:
				if result != nil {
					output, _ := os.ReadFile(logPath)
					t.Fatalf("interrupted CLI failed: %v\n%s", result, output)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("interrupt did not stop the CLI within five seconds")
			}
			if mode == "graceful" {
				if _, err := os.Stat(filepath.Join(dir, "graceful.stop")); err != nil {
					t.Fatalf("first interrupt did not allow graceful cleanup: %v", err)
				}
			}
			for _, role := range []string{"server", "grandchild"} {
				pid := signalFixturePID(dir, role)
				deadline := time.Now().Add(5 * time.Second)
				for pid > 0 && signalFixtureAlive(pid) {
					if time.Now().After(deadline) {
						t.Fatalf("%s survived CLI shutdown", role)
					}
					time.Sleep(10 * time.Millisecond)
				}
			}
		})
	}
}

func signalFixturePID(dir, role string) int {
	raw, _ := os.ReadFile(filepath.Join(dir, role+".pid"))
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	return pid
}

func signalFixtureAlive(pid int) bool {
	if syscall.Kill(pid, 0) != nil {
		return false
	}
	// Linux containers may leave an orphaned zombie awaiting PID 1's reap.
	// It cannot execute or retain the child's output pipes.
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return true
	}
	fields := strings.Fields(string(stat[bytes.LastIndexByte(stat, ')')+1:]))
	return len(fields) == 0 || fields[0] != "Z"
}
