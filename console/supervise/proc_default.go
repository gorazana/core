//go:build !windows

package supervise

import "os/exec"

// Keep the existing process-group and Linux parent-death behavior unchanged.
type processTree struct{ cmd *exec.Cmd }

func startProcess(cmd *exec.Cmd) (*processTree, error) {
	isolate(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &processTree{cmd: cmd}, nil
}

func (tree *processTree) terminate() error {
	terminate(tree.cmd)
	return nil
}

func (tree *processTree) kill() error {
	kill(tree.cmd)
	return nil
}

func (tree *processTree) alive() (bool, error) { return groupAlive(tree.cmd), nil }
func (tree *processTree) wait() error          { return tree.cmd.Wait() }
func (tree *processTree) close() error         { return nil }
