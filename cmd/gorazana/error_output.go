package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Errors may arrive before Cobra reaches the global flags. Honor an explicit
// plain-output request even when an earlier argument caused parsing to stop.
func (c *console) printError(err error, args []string, terminal bool) {
	output := *c
	output.out, output.terminal = c.err, terminal
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if arg == "--no-ansi" {
			output.noANSI = true
		} else if value, found := strings.CutPrefix(arg, "--no-ansi="); found {
			if plain, parseErr := strconv.ParseBool(value); parseErr == nil {
				output.noANSI = plain
			}
		}
	}
	message := "gorazana: " + ansi.Strip(err.Error())
	fmt.Fprintln(c.err, output.style(message, "1"))
}
