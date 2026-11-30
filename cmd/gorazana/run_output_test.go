package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/clioutput"
)

func TestRunCommandsFilterForcedChildANSIInPlainModes(t *testing.T) {
	// Exercise each output policy independently, including on CI where
	// NO_COLOR is normally exported for the entire test suite.
	t.Setenv("NO_COLOR", "")
	if err := os.Unsetenv("NO_COLOR"); err != nil {
		t.Fatal(err)
	}
	dir := cliFixture(t)
	source := `package main
import("fmt";"os")
func main(){fmt.Print("\x1b[31mchild stdout\x1b[0m\n");fmt.Fprint(os.Stderr,"\x1b]8;;https://example.org\x1b\\child stderr\x1b]8;;\x07\n")}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	for _, mode := range []string{"flag", "environment", "pipe"} {
		t.Run(mode, func(t *testing.T) {
			if mode == "environment" {
				t.Setenv("NO_COLOR", "")
			}
			for _, command := range []string{"serve", "worker", "artisan"} {
				t.Run(command, func(t *testing.T) {
					defer clioutput.Configure(nil)
					var out, stderr bytes.Buffer
					c := console{out: &out, err: &stderr, terminal: mode != "pipe"}
					args := []string{command}
					if mode == "flag" {
						args = append([]string{"--no-ansi"}, args...)
					}
					if command == "artisan" {
						args = append(args, "fixture")
					}
					root := c.root()
					root.SetArgs(args)
					_ = root.Execute()
					output := out.String() + stderr.String()
					if !strings.Contains(output, "child stdout") || !strings.Contains(output, "child stderr") {
						t.Fatalf("child output was lost: %q", output)
					}
					if strings.ContainsAny(output, "\x1b\x07") {
						t.Fatalf("plain mode leaked child controls: %q", output)
					}
				})
			}
		})
	}
}

func TestArtisanRootFlagsDoNotReachApplication(t *testing.T) {
	dir := cliFixture(t)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(`package main
import("encoding/json";"os")
func main(){json.NewEncoder(os.Stdout).Encode(os.Args[1:])}
`), 0644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	defer clioutput.Configure(nil)
	var out, stderr bytes.Buffer
	c := console{out: &out, err: &stderr, terminal: true}
	root := c.root()
	root.SetArgs([]string{"--no-ansi", "-q", "-vv", "-n", "artisan", "migrate", "--force", "--database", "testing", "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	var args []string
	if err := json.Unmarshal(out.Bytes(), &args); err != nil {
		t.Fatalf("quiet Artisan output is not application JSON: %q (%v)", &out, err)
	}
	want := []string{"artisan", "migrate", "--force", "--database", "testing", "--help"}
	if !reflect.DeepEqual(args, want) || !c.noANSI || !c.quiet || c.verbose != 2 || !c.noInteraction {
		t.Fatalf("global flags or Artisan arguments changed: args=%q ansi=%t quiet=%t verbose=%d noInteraction=%t", args, c.noANSI, c.quiet, c.verbose, c.noInteraction)
	}
}
