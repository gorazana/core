package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/gorazana/core/console/supervise"
	"github.com/gorazana/core/internal/clioutput"
	"github.com/gorazana/core/internal/goenv"
	"github.com/gorazana/core/internal/packagemanager"
	"github.com/spf13/cobra"
	"github.com/subosito/gotenv"
)

func (c *console) runCommands(root *cobra.Command) {
	dev := command(root, "run", "dev", "Run the development server, Vite and jobs worker", "", []string{"dev", "dev --only server", "dev --native"}, cobra.NoArgs, func(cmd *cobra.Command, _ []string) error {
		dir, err := applicationDir(cmd)
		if err != nil {
			return err
		}
		only, _ := cmd.Flags().GetString("only")
		native, _ := cmd.Flags().GetBool("native")
		if err := validateDev(only, native); err != nil {
			return err
		}
		if native {
			if err := c.nativePreflight(cmd.Context(), dir); err != nil {
				return err
			}
			return c.runNativeTask(cmd.Context(), dir, "dev")
		}
		return c.develop(cmd.Context(), dir, only)
	})
	dev.Flags().String("dir", ".", "Application directory")
	dev.Flags().String("only", "", "Run only server, vite or worker")
	dev.Flags().Bool("native", false, "Run the installed native target with Wails")
	for _, name := range []string{"serve", "worker"} {
		desc := "Run the application server without development tooling"
		if name == "worker" {
			desc = "Run the application jobs worker"
		}
		child := command(root, "run", name, desc, "", []string{name, name + " --dir ./store"}, cobra.NoArgs, func(cmd *cobra.Command, _ []string) error {
			dir, err := applicationDir(cmd)
			if err != nil {
				return err
			}
			if name == "serve" {
				// Inertia prioritizes public/hot even in production, where the
				// CSP blocks Vite assets. Leave the app's file or symlink intact.
				hot := filepath.Join(dir, "public", "hot")
				if _, err := os.Lstat(hot); err == nil {
					return fmt.Errorf("cannot serve production assets while %s exists; stop gorazana dev or Vite, remove the stale file if it remains after shutdown, then rerun gorazana serve", hot)
				} else if !os.IsNotExist(err) {
					return fmt.Errorf("inspect Vite hot file %s: %w", hot, err)
				}
			}
			if err = checkGo(cmd.Context(), dir); err != nil {
				return err
			}
			temp, err := os.MkdirTemp("", "gorazana-run-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(temp)
			binary := filepath.Join(temp, executableName("app"))
			if err = c.compile(cmd.Context(), dir, binary); err != nil {
				return err
			}
			argv := []string{binary}
			env := []string{"APP_ENV=production", "APP_DEBUG=false"}
			if name == "worker" {
				argv = append(argv, "artisan", "jobs:work")
			} else {
				env = append(env, "JOBS_WORKER=false")
			}
			return c.runProcesses(cmd.Context(), []supervise.Process{{Name: name, Dir: dir, Command: argv, Env: env}})
		})
		child.Flags().String("dir", ".", "Application directory")
	}
	artisan := command(root, "run", "artisan <args>...", "Run an application Artisan command", "args   Command and its arguments", []string{"artisan migrate", "artisan routes:generate", "artisan make:module --help"}, nil, func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 || len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
			return cmd.Help()
		}
		if len(args) == 1 && (args[0] == "-V" || args[0] == "--version") {
			fmt.Fprintln(c.out, c.title())
			return nil
		}
		dir, err := applicationDir(cmd)
		if err != nil {
			return err
		}
		if err = checkGo(cmd.Context(), dir); err != nil {
			return err
		}
		temp, err := os.MkdirTemp("", "gorazana-artisan-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(temp)
		binary := filepath.Join(temp, executableName("app"))
		if err = c.compile(cmd.Context(), dir, binary); err != nil {
			return err
		}
		child := clioutput.CommandContext(cmd.Context(), binary, append([]string{"artisan"}, args...)...)
		child.Dir = dir
		child.Stdin, child.Stdout, child.Stderr = c.in, clioutput.Stream(c.out), clioutput.Stream(c.err)
		child.Env = append(child.Environ(), c.childEnvironment()...)
		if c.noInteraction {
			child.Stdin = nil
		}
		if err = child.Run(); cmd.Context().Err() != nil {
			return nil
		}
		return err
	})
	// Artisan's flags belong to the underlying application, not Cobra.
	artisan.DisableFlagParsing = true
}

func validateDev(only string, native bool) error {
	if native && only != "" {
		return fmt.Errorf("--native cannot be combined with --only")
	}
	switch only {
	case "", "server", "vite", "worker":
		return nil
	}
	return fmt.Errorf("--only must be server, vite or worker")
}

func applicationDir(cmd *cobra.Command) (string, error) {
	dir := "."
	if cmd.Flags().Lookup("dir") != nil {
		dir, _ = cmd.Flags().GetString("dir")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("no Go application in %s; run gorazana new <directory> or use --dir", dir)
	}
	return dir, nil
}

func executableName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func checkGo(ctx context.Context, dir string) error {
	value, ok := systemProbeIn(ctx, dir)("go", "env", "GOVERSION")
	if !ok || !goenv.SupportedGo(value) {
		//lint:ignore ST1005 Go is the language and toolchain name; preserve the established diagnostic.
		return fmt.Errorf("Go 1.26.11 or newer is required; found %q. Install Go 1.26.11 or newer and place it first on PATH", value)
	}
	return nil
}

// Read the declared manager; pre-existing applications without a declaration
// retain npm. Unknown managers fail before an application is mutated.
func appManager(dir string) (string, error) {
	if _, err := os.Stat(filepath.Join(dir, "package.json")); err != nil {
		return "", fmt.Errorf("read package.json: %w", err)
	}
	return packagemanager.Name(dir)
}
func managerArgv(manager string, args ...string) []string {
	return packagemanager.Argv(manager, args...)
}

func (c *console) childEnvironment() []string {
	var env []string
	if _, set := os.LookupEnv("NO_COLOR"); set || c.noANSI || !c.terminal {
		env = append(env, "NO_COLOR=1", "FORCE_COLOR=0")
	}
	if c.noInteraction || !c.interactive {
		env = append(env, "GIT_TERMINAL_PROMPT=0")
	}
	return env
}

func (c *console) compile(ctx context.Context, dir, binary string) error {
	return c.step("Building application", func() error {
		child := clioutput.CommandContext(ctx, "go", "build", "-o", binary, ".")
		child.Dir = dir
		return clioutput.Run(child)
	})
}

func (c *console) runProcesses(ctx context.Context, procs []supervise.Process) error {
	for i := range procs {
		procs[i].Env = append(procs[i].Env, c.childEnvironment()...)
	}
	_, noColor := os.LookupEnv("NO_COLOR")
	out := c.out
	if c.quiet {
		out = io.Discard
	}
	s := supervise.Supervisor{Out: clioutput.Stream(out), Colour: c.terminal && !noColor && !c.noANSI, Grace: 20 * time.Second, Force: interruptForce(ctx)}
	// Supervisor already returns nil for a clean interrupt. A simultaneous
	// cancellation must not hide a start or process-tree cleanup failure.
	return s.Run(ctx, procs)
}

func devProcesses(dir, binary, manager, only string, jobs bool) []supervise.Process {
	var procs []supervise.Process
	if only == "" || only == "server" {
		server := supervise.Process{Name: "server", Dir: dir, Command: []string{binary}}
		if only == "server" || only == "" && jobs {
			server.Env = []string{"JOBS_WORKER=false"}
		}
		procs = append(procs, server)
	}
	if only == "" || only == "vite" {
		procs = append(procs, supervise.Process{Name: "vite", Dir: dir, Command: managerArgv(manager, "run", "dev:vite")})
	}
	if only == "worker" || only == "" && jobs {
		procs = append(procs, supervise.Process{Name: "worker", Dir: dir, Command: []string{binary, "artisan", "jobs:work"}})
	}
	return procs
}

func (c *console) develop(ctx context.Context, dir, only string) error {
	env := os.Getenv("APP_ENV")
	if env == "" {
		if values, err := gotenv.Read(filepath.Join(dir, ".env")); err == nil {
			env = values["APP_ENV"]
		}
	}
	if strings.EqualFold(strings.TrimSpace(env), "production") {
		return fmt.Errorf("dev refuses APP_ENV=production; use gorazana serve or set APP_ENV=local")
	}
	manager := ""
	if only == "" || only == "vite" {
		var err error
		manager, err = appManager(dir)
		if err != nil {
			return err
		}
		if _, err = exec.LookPath(manager); err != nil {
			return fmt.Errorf("install %s and run gorazana doctor", manager)
		}
		if _, err = os.Stat(filepath.Join(dir, "node_modules")); err != nil {
			return fmt.Errorf("frontend dependencies are missing; install them with %s install, then retry", manager)
		}
	}
	if only == "vite" {
		return c.runProcesses(ctx, devProcesses(dir, "", manager, only, false))
	}
	if err := checkGo(ctx, dir); err != nil {
		return err
	}
	temp, err := os.MkdirTemp("", "gorazana-dev-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	for generation := 0; ctx.Err() == nil; generation++ {
		before, err := goSourceFingerprint(dir)
		if err != nil {
			return err
		}
		binary := filepath.Join(temp, executableName(fmt.Sprintf("app-%d", generation)))
		if err = c.compile(ctx, dir, binary); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			fmt.Fprintf(c.err, "%v\nGo build failed. Watching for the next source change.\n", err)
			if err = waitSourceChange(ctx, dir, before); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			continue
		}
		jobs := only == "worker"
		if only == "" {
			list := clioutput.CommandContext(ctx, binary, "artisan", "list")
			list.Dir = dir
			list.Env = append(list.Environ(), c.childEnvironment()...)
			output, listErr := list.CombinedOutput()
			if listErr != nil {
				return fmt.Errorf("inspect Artisan commands: %w\n%s", listErr, output)
			}
			jobs = strings.Contains(string(output), "jobs:work")
			if !jobs && !c.quiet {
				fmt.Fprintln(c.out, "Jobs module is not installed; running server and Vite only (gorazana add jobs).")
			}
		}
		cycle, cancel := context.WithCancel(ctx)
		changed := make(chan error, 1)
		go func() {
			err := waitSourceChange(cycle, dir, before)
			changed <- err
			if !errors.Is(err, context.Canceled) {
				cancel()
			}
		}()
		runErr := c.runProcesses(cycle, devProcesses(dir, binary, manager, only, jobs))
		cancel()
		watchErr := <-changed
		_ = os.Remove(binary)
		if runErr != nil {
			if watchErr != nil && !errors.Is(watchErr, context.Canceled) {
				return errors.Join(runErr, watchErr)
			}
			return runErr
		}
		if ctx.Err() != nil {
			return nil
		}
		if watchErr == nil {
			if !c.quiet {
				fmt.Fprintln(c.out, "Go sources changed; rebuilding development processes.")
			}
			continue
		}
		if !errors.Is(watchErr, context.Canceled) {
			return watchErr
		}
		return runErr
	}
	return nil
}

// Watch only Go sources and module metadata, never dependency caches or
// generated assets. A content change is detected even on coarse timestamps.
func goSourceFingerprint(dir string) ([32]byte, error) {
	hash := sha256.New()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != dir {
				switch d.Name() {
				case ".git", "node_modules", "vendor", "storage", "public", "dist", "build":
					return filepath.SkipDir
				}
				if strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if d.Type().IsRegular() && (strings.HasSuffix(d.Name(), ".go") || d.Name() == "go.mod" || d.Name() == "go.sum") {
			f, err := os.Open(path)
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(dir, path)
			fmt.Fprintf(hash, "%s\x00", rel)
			_, err = io.Copy(hash, f)
			closeErr := f.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
			hash.Write([]byte{0})
		}
		return nil
	})
	var result [32]byte
	copy(result[:], hash.Sum(nil))
	return result, err
}

func waitSourceChange(ctx context.Context, dir string, previous [32]byte) error {
	ticker := time.NewTicker(750 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			next, err := goSourceFingerprint(dir)
			if err != nil {
				return err
			}
			if next != previous {
				return nil
			}
		}
	}
}
