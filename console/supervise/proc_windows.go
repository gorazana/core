package supervise

import (
	"errors"
	"fmt"
	"os/exec"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A job remains owned after its leader exits; its handle cannot identify a
// different process tree when Windows reuses a process ID.
const groupSignals = true

type processTree struct {
	job    windows.Handle
	cmd    *exec.Cmd
	output *processOutput
}

var isProcessInJob = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")

func (tree *processTree) terminate() error { return tree.kill() }

func (tree *processTree) kill() (result error) {
	if tree.job == 0 {
		return nil
	}
	defer func() {
		if result != nil {
			// A failed drain is never reported as a clean shutdown. Keep the
			// job's emergency termination and kill-on-close protections too.
			if err := windows.TerminateJobObject(tree.job, 1); err != nil {
				result = errors.Join(result, fmt.Errorf("terminate Windows process job: %w", err))
			}
			// Trigger kill-on-close before waiting for leaders even if the
			// explicit job termination failed. Never retain the last handle
			// behind a wait for a child that cleanup failed to stop.
			result = errors.Join(result, tree.close())
		}
	}()
	deadline := time.Now().Add(30 * time.Second)
	for {
		pids, err := tree.members()
		if err != nil {
			return err
		}
		if len(pids) == 0 {
			alive, err := tree.alive()
			if err != nil || !alive {
				return err
			}
		}
		if time.Now().After(deadline) {
			return errors.New("Windows process job did not stop within 30s")
		}
		// Do not use TerminateJobObject on the successful shutdown path:
		// it removes members from accounting before their process handles
		// signal and their files are closed. Kill and wait on retained
		// member handles instead. Children created during this pass remain
		// owned by the job and are drained by the next pass.
		if err := tree.stopMembers(pids, deadline); err != nil {
			return err
		}
	}
}

func (tree *processTree) members() ([]uintptr, error) {
	// Two DWORD counters followed by an aligned, variable-size ULONG_PTR
	// array (JOBOBJECT_BASIC_PROCESS_ID_LIST), on both 32- and 64-bit Windows.
	for capacity := 32; ; capacity *= 2 {
		words := make([]uintptr, 8/int(unsafe.Sizeof(uintptr(0)))+capacity)
		base := unsafe.Pointer(&words[0])
		err := windows.QueryInformationJobObject(tree.job, windows.JobObjectBasicProcessIdList, uintptr(base), uint32(len(words))*uint32(unsafe.Sizeof(uintptr(0))), nil)
		counts := (*[2]uint32)(base)
		if errors.Is(err, windows.ERROR_MORE_DATA) || (err == nil && counts[0] > counts[1]) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("list Windows process job: %w", err)
		}
		return words[8/int(unsafe.Sizeof(uintptr(0))) : 8/int(unsafe.Sizeof(uintptr(0)))+int(counts[1])], nil
	}
}

func (tree *processTree) stopMembers(pids []uintptr, deadline time.Time) (result error) {
	handles := make([]windows.Handle, 0, len(pids))
	defer func() {
		for _, handle := range handles {
			if err := windows.CloseHandle(handle); err != nil {
				result = errors.Join(result, fmt.Errorf("close Windows job member: %w", err))
			}
		}
	}()
	for _, pid := range pids {
		handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			continue // The process already exited and its PID no longer exists.
		}
		if err != nil {
			return fmt.Errorf("open Windows job member %d: %w", pid, err)
		}
		handles = append(handles, handle)
		var owned int32
		ok, _, err := isProcessInJob.Call(uintptr(handle), uintptr(tree.job), uintptr(unsafe.Pointer(&owned)))
		if ok == 0 {
			return fmt.Errorf("check Windows job member %d: %w", pid, err)
		}
		if owned == 0 {
			// Its PID was reused before OpenProcess. Never signal another job.
			continue
		}
		terminateErr := windows.TerminateProcess(handle, 1)
		if terminateErr != nil && !errors.Is(terminateErr, windows.ERROR_ACCESS_DENIED) {
			return fmt.Errorf("terminate Windows job member %d: %w", pid, terminateErr)
		}
		// Windows also reports access denied when termination is already in
		// progress. The handle was opened with PROCESS_TERMINATE; only accept
		// that result after the retained process handle actually signals.
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return errors.New("Windows process job did not stop within 30s")
		}
		state, err := windows.WaitForSingleObject(handle, uint32(remaining.Milliseconds()+1))
		if err != nil {
			return errors.Join(fmt.Errorf("wait for Windows job member %d: %w", pid, err), terminateErr)
		}
		if state != windows.WAIT_OBJECT_0 {
			return errors.Join(fmt.Errorf("Windows job member %d did not stop within 30s", pid), terminateErr)
		}
	}
	return nil
}

func (tree *processTree) alive() (bool, error) {
	if tree.job == 0 {
		return false, nil
	}
	// JOBOBJECT_BASIC_ACCOUNTING_INFORMATION has the same fixed-width layout
	// on supported Windows architectures. ActiveProcesses includes descendants.
	var accounting struct {
		TotalUserTime, TotalKernelTime, ThisPeriodTotalUserTime, ThisPeriodTotalKernelTime int64
		TotalPageFaultCount, TotalProcesses, ActiveProcesses, TotalTerminatedProcesses     uint32
	}
	if err := windows.QueryInformationJobObject(tree.job, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&accounting)), uint32(unsafe.Sizeof(accounting)), nil); err != nil {
		return false, fmt.Errorf("query Windows process job: %w", err)
	}
	return accounting.ActiveProcesses != 0, nil
}

func (tree *processTree) close() error {
	if tree.job == 0 {
		return nil
	}
	err := windows.CloseHandle(tree.job)
	tree.job = 0
	if err != nil {
		return fmt.Errorf("close Windows process job: %w", err)
	}
	return nil
}
