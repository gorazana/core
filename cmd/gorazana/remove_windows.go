//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
)

// Windows locks a running image. Wait for the parent, then delete the same
// image only if its content still matches the image observed before exit.
func removeSelf(path string) error {
	script := `$ErrorActionPreference='Stop'; $p=$env:GORAZANA_REMOVE_PATH; $h=(Get-FileHash -LiteralPath $p).Hash; Write-Output 'ready'; Wait-Process -Id ([int]$env:GORAZANA_REMOVE_PID) -ErrorAction SilentlyContinue; if ((Get-FileHash -LiteralPath $p).Hash -eq $h) {Remove-Item -LiteralPath $p -Force}`
	child := exec.Command("powershell.exe", "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", script)
	child.Env = append(os.Environ(), "GORAZANA_REMOVE_PATH="+path, "GORAZANA_REMOVE_PID="+strconv.Itoa(os.Getpid()))
	pipe, err := child.StdoutPipe()
	if err != nil {
		return err
	}
	if err := child.Start(); err != nil {
		return err
	}
	var ack string
	if _, err := fmt.Fscanln(pipe, &ack); err != nil || ack != "ready" {
		_ = child.Process.Kill()
		_ = child.Wait()
		return fmt.Errorf("could not schedule removal of %s", path)
	}
	return child.Process.Release()
}
