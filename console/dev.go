package console

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/support/path"

	"github.com/gorazana/core/console/supervise"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
)

// WorkerCommand is the Jobs module's worker. The worker loop also ticks the
// scheduler (every 30 seconds) and relays the outbox (every 5 seconds), so
// no separate scheduler process is needed.
const WorkerCommand = "jobs:work"

// Dev is `artisan dev`, the counterpart of Laravel's `composer run dev`: the
// HTTP server, the Vite dev server (hot reload; it writes public/hot, so the
// Inertia root loads assets from Vite and no build is needed) and the jobs
// worker, in one terminal with [server] [vite] [worker] prefixes. It prints
// numbered steps (DevSteps): checks, migrations, start, and "Ready" once the
// server answers on its port and Vite has written public/hot.
//
// The server and the worker run the binary that is running this command
// (os.Executable): under `go run ./dev` that is the launcher's
// storage/framework/dev/starter, under `go run . artisan dev` the binary go
// run just built; either stays in place until the command exits, so nothing is built
// twice and every child runs the same code. Go changes therefore need a
// restart (Ctrl+C, run again); React and CSS changes reload through Vite.
type Dev struct {
	App         foundation.Application
	drain       Drain
	interrupted atomic.Bool
}

// ErrDevInterrupted reports a stop requested while the preflight migrate
// ran, before any child started. It is an error so the exit status is not 0.
var ErrDevInterrupted = errors.New("interrupted while running migrations; nothing was started")

// devGrace is how long the children have to stop after the first signal.
const devGrace = 20 * time.Second

// WatchDevSignals turns signals into the supervisor's controls: the first
// (SIGINT, SIGTERM, SIGHUP when the terminal closes, SIGQUIT) calls stop,
// which starts the graceful stop; a further one calls force, which kills
// every child without waiting out the grace period. Goravel itself traps
// only SIGINT and SIGTERM and keeps swallowing them after the first, so
// without this a closed terminal would leave the children running and a
// second Ctrl+C would do nothing. It returns when signals or quit closes.
func WatchDevSignals(signals <-chan os.Signal, quit <-chan struct{}, stop, force func()) {
	stopped := false
	for {
		select {
		case <-quit:
			return
		case _, ok := <-signals:
			if !ok {
				return
			}
			if !stopped {
				stopped = true
				stop()
				continue
			}
			force()
			return
		}
	}
}

var _ console.Shutdownable = (*Dev)(nil)

func (*Dev) Signature() string { return "dev" }
func (*Dev) Description() string {
	return "Run the server, Vite (hot reload) and the jobs worker together for development"
}
func (*Dev) Extend() command.Extend {
	return command.Extend{Category: "starter", Flags: []command.Flag{
		&command.BoolFlag{Name: "no-vite", Usage: "Do not start the Vite dev server (serve the built assets instead)"},
		&command.BoolFlag{Name: "no-worker", Usage: "Do not start the jobs worker (the server then runs its in-process worker unless JOBS_WORKER=false)"},
		&command.BoolFlag{Name: "no-migrate", Usage: "Do not run pending migrations first"},
		&command.StringFlag{Name: "port", Usage: "HTTP port (default APP_PORT)"},
	}}
}

// DevOptions are what DevProcesses needs to plan the children.
type DevOptions struct {
	Executable string // the application binary
	Root       string // project directory, the children's working directory
	Port       string // APP_PORT override; empty keeps the configured one
	Vite       bool
	Worker     bool
}

// DevProcesses plans the children. With a separate worker the server's
// in-process worker is switched off (JOBS_WORKER=false), so jobs, schedules
// and the outbox run in exactly one place and log under [worker].
func DevProcesses(o DevOptions) []supervise.Process {
	server := supervise.Process{Name: "server", Command: []string{o.Executable}, Dir: o.Root}
	if o.Port != "" {
		server.Env = append(server.Env, "APP_PORT="+o.Port)
	}
	if o.Worker {
		server.Env = append(server.Env, "JOBS_WORKER=false")
	}
	procs := []supervise.Process{server}
	if o.Vite {
		procs = append(procs, supervise.Process{Name: "vite", Command: []string{"npx", "vite"}, Dir: o.Root})
	}
	if o.Worker {
		procs = append(procs, supervise.Process{Name: "worker", Command: []string{o.Executable, "artisan", WorkerCommand}, Dir: o.Root})
	}
	return procs
}

// DevPreflight refuses production and explains a missing APP_KEY,
// node_modules (only when Vite runs) or an invalid port.
func DevPreflight(env, appKey, root, port string, vite bool) error {
	if strings.EqualFold(strings.TrimSpace(env), "production") {
		return errors.New("artisan dev is a development tool and refuses APP_ENV=production; run the built binary and jobs:work instead")
	}
	if strings.TrimSpace(appKey) == "" {
		return errors.New("APP_KEY is empty: run `go run . artisan key:generate` first (after `cp .env.example .env`)")
	}
	if vite {
		if info, err := os.Stat(filepath.Join(root, "node_modules")); err != nil || !info.IsDir() {
			return errors.New("node_modules is missing: run `npm ci` first (or pass --no-vite to serve a built frontend)")
		}
	}
	if port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("--port %q is not a TCP port (1-65535)", port)
		}
	}
	return nil
}

func (d *Dev) Handle(ctx console.Context) error {
	workerAvailable, err := d.registeredWorker()
	if err != nil {
		return err
	}
	config := d.App.MakeConfig()
	root := path.Base()
	port := strings.TrimSpace(ctx.Option("port"))
	vite := !ctx.OptionBool("no-vite")
	out := supervise.Synchronized(os.Stdout)
	colour := supervise.ColourEnabled(os.Stdout, os.Getenv)
	steps := NewDevSteps(out, colour, os.Getenv(DevBuiltEnv) != "")
	steps.Next("Checking the environment…")
	if err := DevPreflight(config.GetString("app.env"), config.GetString("app.key"), root, port, vite); err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find the application binary: %w", err)
	}
	worker := !ctx.OptionBool("no-worker")
	if worker && !workerAvailable {
		ctx.Warning("The Jobs module is not installed (no " + WorkerCommand + "); running without a worker.")
		worker = false
	}

	hotFile := config.GetString("inertia.vite.hot_file", filepath.Join(root, "public", "hot"))
	if !vite {
		if data, err := os.ReadFile(hotFile); err == nil && strings.TrimSpace(string(data)) != "" {
			ctx.Warning(fmt.Sprintf("%s exists, so pages load their assets from %s instead of the build. If no Vite dev server is running there (a killed Vite leaves it behind), delete it.",
				hotFile, strings.TrimSpace(string(data))))
		}
	}
	if port == "" {
		port = config.GetString("http.port", "3000")
	}
	procs := DevProcesses(DevOptions{Executable: executable, Root: root, Port: strings.TrimSpace(ctx.Option("port")), Vite: vite, Worker: worker})
	names := make([]string, len(procs))
	for i, p := range procs {
		names[i] = p.Name
	}
	steps.Line("Checks passed (APP_ENV=" + config.GetString("app.env") + ", port " + port + ", runs " + strings.Join(names, ", ") + ").")

	// The drain starts before migrate, so an interrupt during it waits for
	// migrate to stop instead of exiting 0 while it still runs.
	stop, _, finish := d.drain.Start()
	defer finish()
	run, cancel := context.WithCancel(stop)
	defer cancel()
	force := make(chan struct{})
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer signal.Stop(signals)
	quit := make(chan struct{})
	defer close(quit)
	go WatchDevSignals(signals, quit, cancel, func() { close(force) })

	if ctx.OptionBool("no-migrate") {
		steps.Next("Skipping migrations (--no-migrate).")
	} else {
		steps.Next("Running migrations (skip with --no-migrate)…")
		var output bytes.Buffer
		migrate := exec.CommandContext(run, executable, "artisan", "migrate")
		migrate.Dir = root
		migrate.Stdout, migrate.Stderr = io.MultiWriter(os.Stdout, &output), io.MultiWriter(os.Stderr, &output)
		migrate.Cancel = func() error { return migrate.Process.Signal(os.Interrupt) }
		migrate.WaitDelay = devGrace
		err := migrate.Run()
		if run.Err() != nil {
			d.interrupted.Store(true)
			return ErrDevInterrupted
		}
		if err != nil {
			return fmt.Errorf("migrate failed (%w); fix it or pass --no-migrate", err)
		}
		steps.Line(MigrationSummary(output.String()))
	}

	if vite {
		// Vite writes public/hot once it listens; a stale one (a killed
		// Vite) would report it ready too early, and this run's Vite
		// replaces it anyway.
		_ = os.Remove(hotFile)
	}
	steps.Next("Starting " + strings.Join(names, ", ") + "…")
	address, url := DevAddresses(config.GetString("http.host", "127.0.0.1"), port)
	readiness := DevReadiness{
		Address: address, Dial: TCPDial, Every: 250 * time.Millisecond, SlowAfter: 60 * time.Second,
		Now: time.Now, Sleep: SleepContext,
		Waiting: func(message string) { steps.Line(message) },
	}
	if vite {
		readiness.ViteURL = func() string {
			data, _ := os.ReadFile(hotFile)
			return string(data)
		}
	}
	supervised, supervisedDone := context.WithCancel(run)
	ready := make(chan struct{})
	go func() {
		defer close(ready)
		if viteURL, ok := readiness.Wait(supervised); ok {
			steps.Next(DevReadyMessage(url, viteURL, vite))
		}
	}()

	supervisor := &supervise.Supervisor{Out: out, Colour: colour, Grace: devGrace, Force: force}
	err = supervisor.Run(supervised, procs)
	supervisedDone()
	<-ready
	if vite {
		// Vite removes public/hot when it stops; a killed Vite leaves it
		// behind, and pages would then load assets from a dead server.
		_ = os.Remove(hotFile)
	}
	return err
}

func (d *Dev) registeredWorker() (bool, error) {
	registry, err := module.Of(d.App)
	if err != nil {
		return false, err
	}
	if err := registry.Err(); err != nil {
		return false, err
	}
	// Core enablement is the existing finalized-runtime boundary. It does
	// not consult a tenant's optional Jobs entitlement or start a command.
	if !registry.Enabled(d.App.Context(), "core") {
		return false, errs.New(errs.Unavailable, "core.modules.unavailable", "core.modules.unavailable")
	}
	_, available := Commands.Get(registry, WorkerCommand)
	return available, nil
}

// Shutdown stops every child (Goravel calls it on SIGINT/SIGTERM and after
// Handle returns) and waits for them within Goravel's 30-second window. On
// a signal Goravel exits with Shutdown's result, not Handle's, so an
// interrupted migrate is reported here.
func (d *Dev) Shutdown(ctx console.Context) error {
	if err := d.drain.Shutdown(ctx); err != nil {
		return err
	}
	if d.interrupted.Load() {
		return ErrDevInterrupted
	}
	return nil
}
