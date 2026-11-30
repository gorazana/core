//go:build windows

package testbench

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func junction(target, link string) error {
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return err
	}
	link, err = filepath.Abs(link)
	if err != nil {
		return err
	}
	if strings.ContainsAny(target+link, "\"\r\n") {
		return fmt.Errorf("invalid Windows directory name")
	}
	// Use only fixed command syntax. The one-pass variables supply complete
	// quoted path arguments even when a checkout contains %, &, ! or spaces.
	cmd := exec.Command(filepath.Join(sys, "cmd.exe"))
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /v:off /c mklink /J "%GORAZANA_LINK_PATH%" "%GORAZANA_LINK_TARGET%"`}
	cmd.Env = append(os.Environ(), "GORAZANA_LINK_PATH="+link, "GORAZANA_LINK_TARGET="+target)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("mklink /J: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
