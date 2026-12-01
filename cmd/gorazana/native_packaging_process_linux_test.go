package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

func nativePackagingTrackProcesses(t *testing.T, compiler, helper, goRunner int) func() {
	t.Helper()
	type process struct {
		pid   int
		start string
	}
	read := func(pid int) (parent int, start, state string, err error) {
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			return 0, "", "", err
		}
		end := strings.LastIndex(string(data), ")")
		fields := strings.Fields(string(data)[end+1:])
		if end < 0 || len(fields) < 20 {
			return 0, "", "", fmt.Errorf("invalid process stat for %d", pid)
		}
		parent, err = strconv.Atoi(fields[1])
		return parent, fields[19], fields[0], err
	}
	var tracked []process
	seen := map[int]bool{}
	for pid := compiler; pid != os.Getpid(); {
		if pid <= 1 || seen[pid] {
			t.Fatalf("compiler ancestry did not reach test process: %v", tracked)
		}
		parent, start, state, err := read(pid)
		if err != nil || state == "Z" || state == "X" {
			t.Fatalf("capture running process %d: %s %v", pid, state, err)
		}
		tracked, seen[pid] = append(tracked, process{pid, start}), true
		pid = parent
	}
	if len(tracked) < 4 || !seen[helper] || !seen[goRunner] {
		t.Fatalf("expected Wails, go run, Native helper and compiler: %v", tracked)
	}
	t.Cleanup(func() {
		for _, p := range tracked {
			_, start, state, err := read(p.pid)
			if err == nil && start == p.start && state != "Z" && state != "X" {
				_ = syscall.Kill(p.pid, syscall.SIGKILL)
			}
		}
	})
	return func() {
		t.Helper()
		for _, p := range tracked {
			_, start, state, err := read(p.pid)
			if err == nil && start == p.start && state != "Z" && state != "X" {
				t.Errorf("packaging process %d is still running after command cleanup (state %s)", p.pid, state)
			} else if err != nil && !os.IsNotExist(err) {
				t.Errorf("inspect stopped packaging process %d: %v", p.pid, err)
			}
		}
	}
}
