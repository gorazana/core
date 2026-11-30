//go:build !windows

package main

import "os"

func removeSelf(path string) error { return os.Remove(path) }
