package moduleops

import (
	"strconv"
	"unsafe"

	"golang.org/x/sys/windows"
)

func bootID() string {
	// SYSTEM_BOOT_ENVIRONMENT_INFORMATION starts with the boot identifier GUID.
	var info struct {
		BootIdentifier windows.GUID
		FirmwareType   uint32
		Padding        uint32
		BootFlags      uint64
	}
	var size uint32
	err := windows.NtQuerySystemInformation(windows.SystemBootEnvironmentInformation, unsafe.Pointer(&info), uint32(unsafe.Sizeof(info)), &size)
	if err != nil || size < uint32(unsafe.Sizeof(info.BootIdentifier)) || info.BootIdentifier == (windows.GUID{}) {
		return ""
	}
	return info.BootIdentifier.String()
}

func creationTime(process windows.Handle) string {
	var start, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(process, &start, &exit, &kernel, &user); err != nil {
		return ""
	}
	return strconv.FormatUint(uint64(start.HighDateTime)<<32|uint64(start.LowDateTime), 10)
}

func startTime(pid int) string {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(process)
	return creationTime(process)
}

func processGone(h holder) bool {
	if uint64(h.PID) > 1<<32-1 {
		return false
	}
	process, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(h.PID))
	// An invalid PID is absent. Access denial leaves ownership unknown.
	if err != nil {
		return err == windows.ERROR_INVALID_PARAMETER
	}
	defer windows.CloseHandle(process)
	state, err := windows.WaitForSingleObject(process, 0)
	if err != nil {
		return false
	}
	if state == windows.WAIT_OBJECT_0 {
		return true
	}
	if state != uint32(windows.WAIT_TIMEOUT) {
		return false
	}
	// Inspect the same open handle so PID reuse cannot race the liveness check.
	recorded, err := strconv.ParseUint(h.Start, 10, 64)
	if err != nil || recorded == 0 {
		return false
	}
	current, err := strconv.ParseUint(creationTime(process), 10, 64)
	return err == nil && current != 0 && current != recorded
}
