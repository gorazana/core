package main

import (
	"os"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func nativePackagingTrackProcesses(t *testing.T, compiler, helper, goRunner int) func() {
	t.Helper()
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	parents := map[uint32]uint32{}
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		parents[entry.ProcessID] = entry.ParentProcessID
	}
	if err != windows.ERROR_NO_MORE_FILES {
		t.Fatal(err)
	}
	type process struct {
		pid    uint32
		handle windows.Handle
	}
	var tracked []process
	seen := map[uint32]bool{}
	t.Cleanup(func() {
		for _, p := range tracked {
			state, _ := windows.WaitForSingleObject(p.handle, 0)
			if state != windows.WAIT_OBJECT_0 {
				_ = windows.TerminateProcess(p.handle, 25)
				_, _ = windows.WaitForSingleObject(p.handle, 5000)
			}
			_ = windows.CloseHandle(p.handle)
		}
	})
	for pid := uint32(compiler); pid != uint32(os.Getpid()); pid = parents[pid] {
		if pid == 0 || seen[pid] {
			t.Fatalf("compiler ancestry did not reach test process: %v", tracked)
		}
		handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE, false, pid)
		if err != nil {
			t.Fatalf("retain packaging process %d: %v", pid, err)
		}
		tracked, seen[pid] = append(tracked, process{pid, handle}), true
	}
	if len(tracked) < 4 || !seen[uint32(helper)] || !seen[uint32(goRunner)] {
		t.Fatalf("expected Wails, go run, Native helper and compiler: %v", tracked)
	}
	return func() {
		t.Helper()
		for _, p := range tracked {
			state, err := windows.WaitForSingleObject(p.handle, 0)
			if err != nil || state != windows.WAIT_OBJECT_0 {
				t.Errorf("packaging process %d has not exited before command cleanup: wait=%d err=%v", p.pid, state, err)
			}
		}
	}
}
