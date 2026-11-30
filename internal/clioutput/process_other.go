//go:build !unix && !windows

package clioutput

import "os/exec"

func prepareProcess(cmd *exec.Cmd) {}
