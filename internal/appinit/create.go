// Package appinit creates bare Gorazana applications and their disposable testbench variant.
package appinit

import (
	"errors"
	"fmt"
	"github.com/gorazana/core/internal/clioutput"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gorazana/core/internal/packagemanager"
)

const (
	GoravelTag           = "v1.18.0"
	TestbenchMarker      = ".gorazana-testbench"
	TestbenchMarkerValue = "gorazana testbench v1\n"
)

type Options struct {
	Dir, Core, Version, Storage, PackageManager string
	SkipFrontend, Testbench                     bool
}

// Command runs application tools in the requested directory and defaults
// artisan to local mode without overriding the caller's explicit environment.
func Command(dir, name string, args ...string) *exec.Cmd {
	argv, err := packagemanager.Resolve(dir, name, args...)
	if err != nil {
		cmd := clioutput.CommandContext(clioutput.Context(), name, args...)
		cmd.Err = err
		return cmd
	}
	cmd := clioutput.CommandContext(clioutput.Context(), argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = cmd.Environ()
	if os.Getenv("APP_ENV") == "" {
		cmd.Env = append(cmd.Env, "APP_ENV=local")
	}
	clioutput.Child(cmd)
	return cmd
}

// Create reserves a new application root before invoking external tools. A
// failed testbench retains its marker so testbench reset can remove it.
func Create(o Options) error { return create(o, (*exec.Cmd).Run) }

func create(o Options, execute func(*exec.Cmd) error) (result error) {
	if o.PackageManager != "" {
		if err := packagemanager.ValidateDeclaration(o.PackageManager); err != nil {
			return err
		}
	}
	values, err := databaseValues(o.Storage)
	if err != nil {
		return err
	}
	if strings.TrimSpace(o.Dir) == "" {
		return fmt.Errorf("application directory is required")
	}
	app, err := filepath.Abs(o.Dir)
	if err != nil {
		return err
	}
	if o.Core != "" {
		o.Core, err = filepath.Abs(o.Core)
		if err != nil {
			return err
		}
		info, err := os.Stat(filepath.Join(o.Core, "cmd", "gorazana"))
		if err != nil {
			return fmt.Errorf("core checkout: %w", err)
		}
		if !info.IsDir() {
			return fmt.Errorf("%s has no cmd/gorazana directory", o.Core)
		}
	}
	if o.Version == "" {
		o.Version = "latest"
	}
	if o.Testbench {
		execute, err = TestbenchExecutor("", execute)
		if err != nil {
			return err
		}
	}
	if err = os.MkdirAll(filepath.Dir(app), 0755); err != nil {
		return err
	}
	if o.Testbench {
		unlock, err := lockBench(app)
		if err != nil {
			return err
		}
		defer unlock()
		if _, err := os.Lstat(app); err == nil {
			if err := verifyBench(app); err != nil {
				return err
			}
			if readyBench(app) {
				return nil
			}
			if err := resetBench(app); err != nil {
				return err
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if err = os.Mkdir(app, 0755); err != nil {
		return fmt.Errorf("create %s (expected a new directory): %w", app, err)
	}
	if !o.Testbench {
		owned, err := os.Lstat(app)
		if err != nil {
			return err
		}
		defer func() {
			if result != nil {
				current, err := os.Lstat(app)
				if err == nil && os.SameFile(current, owned) {
					result = errors.Join(result, removeOwned(app))
				}
			}
		}()
	}
	if o.Testbench {
		if err = os.WriteFile(filepath.Join(app, TestbenchMarker), []byte(TestbenchMarkerValue), 0644); err != nil {
			return err
		}
	}
	run := func(label, dir, name string, args ...string) error {
		return runSetup(execute, label, dir, name, args...)
	}
	// Clone in the new directory while preserving an interrupted bench's marker.
	clone := filepath.Join(app, ".goravel-skeleton")
	if err = run("Cloning Goravel "+GoravelTag, app, "git", "clone", "--quiet", "--depth", "1", "--branch", GoravelTag, "https://github.com/goravel/goravel.git", clone); err != nil {
		return err
	}
	entries, err := os.ReadDir(clone)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() == ".git" {
			continue
		}
		if err = os.Rename(filepath.Join(clone, e.Name()), filepath.Join(app, e.Name())); err != nil {
			return err
		}
	}
	if err = removeOwned(clone); err != nil {
		return err
	}
	if err = nameApplication(app); err != nil {
		return fmt.Errorf("name application: %w", err)
	}
	if o.Core != "" {
		err = run("Installing core", o.Core, "go", "run", "./cmd/gorazana", "install", "--dir", app, "--replace", o.Core)
	} else {
		err = run("Installing core", app, "go", "run", "github.com/gorazana/core/cmd/gorazana@"+o.Version, "install", "--version", o.Version)
	}
	if err != nil {
		return err
	}
	manager := "npm"
	if o.PackageManager != "" {
		if err := packagemanager.Record(app, o.PackageManager); err != nil {
			return err
		}
		manager, err = packagemanager.Name(app)
		if err != nil {
			return err
		}
		if manager == "pnpm" {
			if err = run("Generating pnpm lockfile", app, manager, "import"); err != nil {
				return err
			}
			if info, err := os.Stat(filepath.Join(app, "pnpm-lock.yaml")); err != nil || !info.Mode().IsRegular() {
				return fmt.Errorf("pnpm import did not create pnpm-lock.yaml; rerun gorazana new with a working pnpm installation")
			}
			if err := os.Remove(filepath.Join(app, "package-lock.json")); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	if err := writeReadme(app, manager); err != nil {
		return fmt.Errorf("write application README: %w", err)
	}
	if !o.Testbench {
		if err := writeFrontendCI(app, o.PackageManager); err != nil {
			return err
		}
	}
	if o.Testbench {
		if err := EnsureTestbenchAssets(app); err != nil {
			return err
		}
	}
	env, err := os.ReadFile(filepath.Join(app, ".env.example"))
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(app, ".env"), configureDatabase(env, values), 0600); err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Join(app, "storage"), 0755); err != nil {
		return err
	}
	if err = writeIgnores(app, o.Testbench); err != nil {
		return err
	}
	if o.Testbench {
		for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.name=testbench", "-c", "user.email=testbench@localhost", "commit", "-qm", "bare core"}} {
			if err = run("", app, "git", args...); err != nil {
				return err
			}
		}
	}
	clioutput.Progress("Generating application key")
	key := Command(app, "go", "run", ".", "artisan", "key:generate")
	key.Stdout, key.Stderr = io.Discard, io.Discard
	if err = execute(key); err != nil {
		return fmt.Errorf("generate application key in %s: %w", app, err)
	}
	if err = run("Running migrations", app, "go", "run", ".", "artisan", "migrate"); err != nil {
		return err
	}
	if err = run("Applying module lifecycle", app, "go", "run", ".", "artisan", "modules:apply"); err != nil {
		return err
	}
	if !o.SkipFrontend {
		labels := []string{"Installing frontend dependencies", "Generating frontend types", "Generating glyphs", "Building frontend"}
		for i, args := range [][]string{packagemanager.InstallArgs(manager), {"run", "types"}, {"run", "glyphs"}, {"run", "build"}} {
			if err = run(labels[i], app, manager, args...); err != nil {
				return err
			}
		}
	}
	if o.Testbench {
		return os.WriteFile(filepath.Join(app, benchReady), []byte(TestbenchMarkerValue), 0600)
	}
	return nil
}

// Keep the skeleton's own patterns and add only missing root paths.
func writeIgnores(app string, bench bool) error {
	name := filepath.Join(app, ".gitignore")
	data, err := os.ReadFile(name)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	known := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		known[strings.Trim(strings.TrimSpace(line), "/")] = true
	}
	patterns := []string{"node_modules/", ".env", "storage/", "public/build/"}
	if bench {
		patterns = append(patterns, TestbenchMarker, benchReady)
	}
	var missing []string
	for _, pattern := range patterns {
		if !known[strings.Trim(pattern, "/")] {
			missing = append(missing, pattern)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	data = append(data, strings.Join(missing, "\n")+"\n"...)
	return os.WriteFile(name, data, 0644)
}
