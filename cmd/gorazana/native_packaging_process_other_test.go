//go:build !linux && !windows

package main

import "testing"

func nativePackagingTrackProcesses(t *testing.T, _, _, _ int) func() {
	t.Helper()
	t.Skip("process ownership is verified by the Linux and Windows packaging gates")
	return func() {}
}
