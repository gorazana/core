// Package testbench runs standalone Gorazana packages in a disposable Goravel application.
package testbench

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gorazana/core/internal/appinit"
	"github.com/gorazana/core/internal/clioutput"
)

const usage = `usage: gorazana testbench <command> [--dir <app>]
  init [--core <core checkout> | --version <core version>]
  add <package checkout> [<package checkout> ...]
  test <package checkout>
  serve
  reset`

const (
	markerName  = appinit.TestbenchMarker
	markerValue = appinit.TestbenchMarkerValue
)

type options struct {
	cmd, dir, core, version string
	packages                []string
}

func parseArgs(args []string) (options, error) {
	var o options
	if len(args) == 0 {
		return o, fmt.Errorf("%s", usage)
	}
	o.cmd = args[0]
	o.dir = filepath.Join(".testbench", "app")
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") {
			o.packages = append(o.packages, arg)
			continue
		}
		name, value, assigned := strings.Cut(arg, "=")
		var target *string
		switch name {
		case "--dir":
			target = &o.dir
		case "--version":
			if o.cmd == "init" {
				target = &o.version
			}
		case "--core":
			if o.cmd == "init" {
				target = &o.core
			}
		}
		if target == nil {
			return o, fmt.Errorf("unknown option %q for %s", name, o.cmd)
		}
		if !assigned && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			i++
			value = args[i]
		}
		if strings.TrimSpace(value) == "" {
			return o, fmt.Errorf("%s needs a value", name)
		}
		*target = value
	}
	if o.core != "" && o.version != "" {
		return o, fmt.Errorf("choose one of --core and --version")
	}
	if o.version == "" {
		o.version = "latest"
	}
	switch o.cmd {
	case "init", "serve", "reset":
		if len(o.packages) == 0 {
			return o, nil
		}
	case "add":
		if len(o.packages) > 0 {
			return o, nil
		}
	case "test":
		if len(o.packages) == 1 {
			return o, nil
		}
	}
	return o, fmt.Errorf("%s", usage)
}

// Run executes the subcommand after "gorazana testbench".
func Run(args []string) error {
	o, err := parseArgs(args)
	if err != nil {
		return err
	}
	app, err := filepath.Abs(o.dir)
	if err != nil {
		return err
	}
	switch o.cmd {
	case "init":
		if err := appinit.Create(appinit.Options{Dir: app, Core: o.core, Version: o.version, Testbench: true}); err != nil {
			return err
		}
		fmt.Println("Bare core ready in", app)
		fmt.Printf("To serve it: gorazana testbench serve --dir '%s'\n", strings.ReplaceAll(app, "'", "'\\''"))
		return nil
	case "reset":
		return reset(app)
	}
	if _, err = os.Stat(filepath.Join(app, "go.mod")); err != nil {
		return fmt.Errorf("testbench app %s: run testbench init first: %w", app, err)
	}
	switch o.cmd {
	case "add":
		return addPackages(app, o.packages, (*exec.Cmd).Run)
	case "test":
		return testPackage(app, o.packages[0], (*exec.Cmd).Run)
	default:
		return serve(app, (*exec.Cmd).Run)
	}
}

type executor func(*exec.Cmd) error

// The generated app's local replacements must remain authoritative, including
// for Go commands started by npm scripts or the application itself.
func command(dir, name string, args ...string) *exec.Cmd {
	cmd := appinit.Command(dir, name, args...)
	cmd.Env = append(cmd.Env, "GOWORK=off")
	return cmd
}

func run(execute executor, dir, name string, args ...string) error {
	return runCommand(execute, command(dir, name, args...))
}
func runCommand(execute executor, cmd *exec.Cmd) error {
	if err := clioutput.RunWithDiagnostics(cmd, execute); err != nil {
		return fmt.Errorf("%s (in %s): %w", strings.Join(cmd.Args, " "), cmd.Dir, err)
	}
	return nil
}

// Linked package sources are already live. Refresh generated types, routes and
// glyphs before every gate or server start, and repair assets omitted by older core releases.
func prepare(app string, execute executor) error {
	if err := appinit.EnsureTestbenchAssets(app); err != nil {
		return err
	}
	for _, script := range []string{"types", "glyphs"} {
		if err := run(execute, app, "npm", "run", script); err != nil {
			return err
		}
	}
	return nil
}

func serve(app string, execute executor) error {
	execute, err := appinit.TestbenchExecutor(app, execute)
	if err != nil {
		return err
	}
	if err := prepare(app, execute); err != nil {
		return err
	}
	if err := run(execute, app, "npm", "run", "build"); err != nil {
		return err
	}
	cmd := command(app, "go", "run", ".")
	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "3000"
	}
	cmd.Env = append(cmd.Env, "APP_HOST=127.0.0.1", "APP_PORT="+port)
	return runCommand(execute, cmd)
}

func reset(app string) error {
	if err := appinit.ResetTestbench(app); err != nil {
		return err
	}
	fmt.Println("Test bench reset:", app)
	return nil
}
