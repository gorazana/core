//go:build !windows

package testbench

import "errors"

func junction(target, link string) error { return errors.New("directory junctions require Windows") }
