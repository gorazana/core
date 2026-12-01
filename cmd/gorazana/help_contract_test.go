package main

import (
	"bytes"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestCLIHelpCoverage(t *testing.T) {
	var out bytes.Buffer
	c := &console{in: strings.NewReader(""), out: &out, err: &out, version: "v0.6.0"}
	var check func(*cobra.Command)
	check = func(cmd *cobra.Command) {
		if cmd.Hidden {
			return
		}
		t.Run(strings.ReplaceAll(cmd.CommandPath(), " ", "/"), func(t *testing.T) {
			path := strings.Fields(cmd.CommandPath())[1:]
			got, err := executeCLI(t, "", false, append([]string{"help"}, path...)...)
			if err != nil {
				t.Fatal(err)
			}
			if cmd.Short == "" || !strings.HasPrefix(got, cmd.Short+"\n") {
				t.Fatalf("help does not begin with its description:\n%s", got)
			}
			if !strings.Contains(got, "\nUsage\n  "+cmd.CommandPath()) {
				t.Fatalf("help is missing command usage:\n%s", got)
			}
			if args := cmd.Annotations["arguments"]; args != "" {
				if !strings.Contains(got, "\nArguments\n  "+args+"\n") {
					t.Fatalf("help is missing argument descriptions:\n%s", got)
				}
			} else if len(strings.Fields(cmd.Use)) > 1 {
				t.Fatalf("command accepts arguments without describing them: %s", cmd.Use)
			}
			_, examples, ok := strings.Cut(got, "\nExamples\n")
			if !ok {
				t.Fatalf("help is missing examples:\n%s", got)
			}
			count := 0
			for _, line := range strings.Split(examples, "\n") {
				if strings.HasPrefix(line, "  gorazana ") {
					count++
				}
			}
			if count < 2 {
				t.Fatalf("help needs at least two examples; got %d:\n%s", count, got)
			}
		})
		for _, child := range cmd.Commands() {
			check(child)
		}
	}
	check(c.root())
}

func TestCLIHelpShowsLocalAndInheritedOptionDefaults(t *testing.T) {
	for _, tc := range []struct {
		command string
		flags   map[string]string
	}{
		{"new", map[string]string{"--pm string": "npm", "--profile string": "bare", "--storage string": "sqlite"}},
		{"install", map[string]string{"--dir string": ".", "--version string": "latest"}},
		{"build", map[string]string{"--dir string": "."}},
		{"build server", map[string]string{"--dir string": ".", "--os string": runtime.GOOS, "--arch string": runtime.GOARCH}},
		{"testbench init", map[string]string{"--dir string": ".testbench/app", "--version string": "latest"}},
	} {
		t.Run(strings.ReplaceAll(tc.command, " ", "/"), func(t *testing.T) {
			got, err := executeCLI(t, "", false, append([]string{"help"}, strings.Fields(tc.command)...)...)
			if err != nil {
				t.Fatal(err)
			}
			for flag, value := range tc.flags {
				found := false
				for _, line := range strings.Split(got, "\n") {
					if strings.Contains(line, flag) && strings.Contains(line, "(default "+strconv.Quote(value)+")") {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("help is missing %s with default %q:\n%s", flag, value, got)
				}
			}
		})
	}
}
