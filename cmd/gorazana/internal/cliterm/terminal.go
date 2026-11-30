// Package cliterm suppresses the terminal color query issued by the Goravel
// console's Bubble Tea dependency during package initialization. The actual
// CLI chooses its own styles after parsing the command line.
package cliterm

import "os"

var original string
var present bool

func init() {
	original, present = os.LookupEnv("TERM")
	_ = os.Setenv("TERM", "dumb")
}

// Restore exposes the caller's terminal settings to the CLI and all children.
func Restore() {
	if present {
		_ = os.Setenv("TERM", original)
	} else {
		_ = os.Unsetenv("TERM")
	}
}
