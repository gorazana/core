//go:build windows

package appui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// EvalSymlinks does not traverse Windows junctions with Go's current default
// file modes. A followed handle also normalizes junction and short-name ancestors.
func canonicalArtifactPath(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	buffer := make([]uint16, 260)
	for {
		n, err := windows.GetFinalPathNameByHandle(windows.Handle(file.Fd()), &buffer[0], uint32(len(buffer)), 0)
		if err != nil {
			return "", err
		}
		if n >= uint32(len(buffer)) {
			buffer = make([]uint16, n+1)
			continue
		}
		resolved := windows.UTF16ToString(buffer[:n])
		if strings.HasPrefix(resolved, `\\?\UNC\`) {
			resolved = `\\` + strings.TrimPrefix(resolved, `\\?\UNC\`)
		} else if len(resolved) >= 7 && strings.HasPrefix(resolved, `\\?\`) && resolved[5] == ':' {
			resolved = resolved[4:]
		}
		return filepath.Clean(resolved), nil
	}
}

func createPublicationLink(target, link string, directory bool) error {
	if !directory {
		return os.Symlink(target, link)
	}
	command := `cmd.exe /d /v:off /c mklink /J "%GORAZANA_UI_LINK_PATH%" "%GORAZANA_UI_LINK_TARGET%"`
	if !filepath.IsAbs(target) {
		// Existing relative directory symlinks need their relative text
		// rebased when a whole app moves to a different directory depth.
		command = `cmd.exe /d /v:off /c mklink /D "%GORAZANA_UI_LINK_PATH%" "%GORAZANA_UI_LINK_TARGET%"`
	}
	system, err := windows.GetSystemDirectory()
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
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(system, "cmd.exe"))
	// Fixed command syntax and one-pass, quoted environment expansion preserve
	// paths containing spaces, %, &, and !. Absolute directory targets use
	// junctions, which do not require Developer Mode.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: command}
	cmd.Env = append(os.Environ(), "GORAZANA_UI_LINK_PATH="+link, "GORAZANA_UI_LINK_TARGET="+target)
	cmd.WaitDelay = time.Second
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("create UI directory link: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}
