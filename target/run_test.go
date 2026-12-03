package target

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/log"
	framework "github.com/goravel/framework/foundation"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/http/server"
	"github.com/gorazana/core/module"
)

func TestRunRejectsCanceledContextBeforeStarting(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// No application methods may be called at all on this path.
	if err := Run(ctx, &portApplication{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("pre-canceled Run = %v", err)
	}
}

func TestRunRejectsUnconfiguredWebAndClientApplications(t *testing.T) {
	for _, mode := range []string{"", "client", "missing-http-suppression"} {
		cfg := testConfig(t)
		if mode != "" {
			cfg.Add("target.name", "fixture")
			cfg.Add("target.mode", mode)
		}
		if mode == "client" {
			cfg.Add("app.disabled_runners", []string{HTTPRunner})
		}
		if err := Run(context.Background(), &portApplication{cfg: cfg}); err == nil {
			t.Fatalf("Run accepted unsafe mode %q", mode)
		}
	}
}

func TestJobPortResolutionFailsClosed(t *testing.T) {
	want := errors.New("worker backend unavailable")
	var typedNil *fixtureWorker
	for name, fixture := range map[string]struct {
		value  any
		err    error
		absent bool
	}{
		"missing":                   {err: framework.NewBindingNotFoundError(contracts.JobRunnerBinding), absent: true},
		"nested missing dependency": {err: framework.NewBindingNotFoundError("jobs.store")},
		"failed factory":            {err: want},
		"wrong type":                {value: "worker"},
		"typed nil":                 {value: typedNil},
		"empty signature":           {value: newFixtureWorker("")},
		"HTTP signature":            {value: newFixtureWorker(HTTPRunner)},
	} {
		t.Run(name, func(t *testing.T) {
			app := configuredPortApplication(t, context.Background(), fixture.value, fixture.err)
			runners, err := JobRunners(app)
			if fixture.absent {
				if err != nil || len(runners) != 0 {
					t.Fatalf("absent port = %v, %v", runners, err)
				}
				return
			}
			if err == nil || len(runners) != 0 {
				t.Fatalf("bad port accepted: %v, %v", runners, err)
			}
			if fixture.err != nil && !errors.Is(err, fixture.err) {
				t.Fatalf("lost port error: %v", err)
			}
		})
	}
}

func TestJobPortDoesNotStartAfterCancellationOrShutdown(t *testing.T) {
	for _, stop := range []string{"cancel", "shutdown"} {
		t.Run(stop, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			worker := newFixtureWorker("fixture:jobs")
			runners, err := JobRunners(configuredPortApplication(t, ctx, worker, nil))
			if err != nil {
				t.Fatal(err)
			}
			if stop == "cancel" {
				cancel()
			} else if err := runners[0].Shutdown(); err != nil {
				t.Fatal(err)
			}
			if err := runners[0].Run(); err != nil {
				t.Fatal(err)
			}
			if worker.runs.Load() != 0 || worker.shutdowns.Load() != 0 {
				t.Fatal("late job worker invocation started or drained unused work")
			}
		})
	}
}

// Each subprocess owns Goravel's process-global Application and signal context.
// This exercises the pinned framework's provider selection, signature dedupe,
// Start panic/error behavior, cancellation, and real running worker drain.
func TestFrameworkLifecycle(t *testing.T) {
	if scenario := os.Getenv("GORAZANA_TARGET_FIXTURE"); scenario != "" {
		runFrameworkFixture(t, scenario)
		fmt.Println("target fixture completed")
		return
	}
	for _, scenario := range []string{"workers", "missing-jobs", "deduplicated-jobs", "start-error"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestFrameworkLifecycle$", "-test.v")
			command.Env = append(os.Environ(), "GORAZANA_TARGET_FIXTURE="+scenario)
			output, err := command.CombinedOutput()
			if err != nil || !strings.Contains(string(output), "target fixture completed") {
				t.Fatalf("Goravel fixture %s: %v\n%s", scenario, err, output)
			}
		})
	}
}

func runFrameworkFixture(t *testing.T, scenario string) {
	cfg := testConfig(t)
	cfg.Add("app.disabled_runners", []string{"fixture:disabled"})
	cfg.Add("http.default", "gin")
	app := framework.NewApplication()
	app.Instance(binding.Config, cfg)
	app.Instance(binding.Log, &quietLog{})
	worker := newFixtureWorker("fixture:background")
	disabled := newFixtureWorker("fixture:disabled")
	notSelected := newFixtureWorker("fixture:unneeded")
	notSelected.enabled = false
	jobs := &contextFixtureWorker{fixtureWorker: newFixtureWorker("fixture:jobs")}
	provider := &fixtureProvider{runners: []foundation.Runner{
		worker, disabled, notSelected,
		// The real Core HTTP runner would fail immediately if it were selected.
		// Its driver remains enabled; only its runner signature is suppressed.
		server.NewServerRunner(server.ServerSettings{Enabled: true, Host: "127.0.0.1", Port: "not-a-port"}, http.NotFoundHandler()),
	}}
	if scenario != "missing-jobs" {
		provider.jobs = jobs
	}
	if scenario == "deduplicated-jobs" {
		provider.runners = append(provider.runners, jobs)
	}
	wantStartError := errors.New("fixture worker failed to start")
	if scenario == "start-error" {
		provider.runners = nil
		jobs.runErr = wantStartError
	}
	options := Options{Name: "fixture", Mode: "local"}
	r := fixtureRegistry()
	if err := options.Validate(r); err != nil {
		t.Fatal(err)
	}
	app = framework.Setup().
		WithConfig(func() {
			if err := options.ApplyConfiguration(app); err != nil {
				panic(err)
			}
		}).
		WithProviders(func() []foundation.ServiceProvider {
			module.Bind(app, r)
			return append(r.Providers(cfg), provider)
		}).
		WithRunners(func() []foundation.Runner {
			runners, err := JobRunners(app)
			if err != nil {
				panic(err)
			}
			return runners
		}).WithCallback(func() {
			if err := r.Finalize(); err != nil {
				panic(err)
			}
		}).Create()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, app) }()
	if scenario == "start-error" {
		select {
		case err := <-done:
			if !errors.Is(err, wantStartError) || !strings.Contains(err.Error(), "fixture:jobs") {
				t.Fatalf("worker start error = %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("start error was not returned")
		}
		return
	}
	awaitStarted(t, worker)
	if provider.jobs != nil {
		awaitStarted(t, jobs.fixtureWorker)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("application did not drain its workers")
	}
	for _, active := range []*fixtureWorker{worker, jobs.fixtureWorker} {
		if active == jobs.fixtureWorker && provider.jobs == nil {
			continue
		}
		if active.runs.Load() != 1 || active.shutdowns.Load() != 1 {
			t.Fatalf("%s runs=%d shutdowns=%d", active.signature, active.runs.Load(), active.shutdowns.Load())
		}
		select {
		case <-active.done:
		default:
			t.Fatalf("%s returned before work drained", active.signature)
		}
	}
	if disabled.runs.Load() != 0 || notSelected.runs.Load() != 0 || cfg.GetString("http.default") != "gin" {
		t.Fatal("runner filtering or router configuration changed")
	}
	if scenario == "workers" && !jobs.receivedContext.Load() {
		t.Fatal("optional context-aware worker did not receive application context")
	}
}

func awaitStarted(t *testing.T, worker *fixtureWorker) {
	t.Helper()
	select {
	case <-worker.started:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not start", worker.signature)
	}
}

type fixtureProvider struct {
	runners []foundation.Runner
	jobs    contracts.JobRunner
}

func (p *fixtureProvider) Register(app foundation.Application) {
	if p.jobs != nil {
		app.Singleton(contracts.JobRunnerBinding, func(foundation.Application) (any, error) { return p.jobs, nil })
	}
}
func (*fixtureProvider) Boot(foundation.Application)                          {}
func (p *fixtureProvider) Runners(foundation.Application) []foundation.Runner { return p.runners }

type fixtureWorker struct {
	signature           string
	enabled             bool
	runErr              error
	started, stop, done chan struct{}
	stopOnce            sync.Once
	runs, shutdowns     atomic.Int32
}

func newFixtureWorker(signature string) *fixtureWorker {
	return &fixtureWorker{signature: signature, enabled: true, started: make(chan struct{}), stop: make(chan struct{}), done: make(chan struct{})}
}
func (w *fixtureWorker) Signature() string { return w.signature }
func (w *fixtureWorker) ShouldRun() bool   { return w.enabled }
func (w *fixtureWorker) Run() error        { return w.run(context.Background()) }
func (w *fixtureWorker) run(ctx context.Context) error {
	w.runs.Add(1)
	close(w.started)
	defer close(w.done)
	if w.runErr != nil {
		return w.runErr
	}
	select {
	case <-ctx.Done():
	case <-w.stop:
	}
	return nil
}
func (w *fixtureWorker) Shutdown() error {
	w.shutdowns.Add(1)
	w.stopOnce.Do(func() { close(w.stop) })
	<-w.done
	return nil
}

type contextFixtureWorker struct {
	*fixtureWorker
	receivedContext atomic.Bool
}

func (w *contextFixtureWorker) RunContext(ctx context.Context) error {
	w.receivedContext.Store(true)
	return w.run(ctx)
}

type portApplication struct {
	*targetApplication
	ctx            context.Context
	cfg            config.Config
	value          any
	err            error
	jobResolutions int
}

func (a *portApplication) Make(key any) (any, error) {
	if key == contracts.JobRunnerBinding {
		a.jobResolutions++
		return a.value, a.err
	}
	if a.targetApplication == nil {
		return nil, errors.New("application has no module or target state")
	}
	return a.targetApplication.Make(key)
}
func (a *portApplication) Context() context.Context  { return a.ctx }
func (a *portApplication) MakeConfig() config.Config { return a.cfg }

type quietLog struct{ log.Log }

func (*quietLog) Errorf(string, ...any) {}

func configuredPortApplication(t *testing.T, ctx context.Context, value any, failure error) *portApplication {
	t.Helper()
	cfg := testConfig(t)
	app := &portApplication{
		targetApplication: &targetApplication{cfg: cfg, instances: map[any]any{}, cached: map[any]any{}},
		ctx:               ctx, cfg: cfg, value: value, err: failure,
	}
	r := fixtureRegistry()
	module.Bind(app, r)
	if err := validatedOptions(t, r, Options{Name: "fixture", Mode: "local"}).ApplyConfiguration(app); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestJobRunnersRequireBackgroundCapability(t *testing.T) {
	app := configuredPortApplication(t, context.Background(), newFixtureWorker("fixture:jobs"), nil)
	r := module.NewRegistry(coreModule(), targetModule("fixture", `[{"name":"foreground","capabilities":["app.embedded"]}]`))
	module.Bind(app, r)
	if err := validatedOptions(t, r, Options{Name: "fixture", Mode: "foreground"}).ApplyConfiguration(app); err != nil {
		t.Fatal(err)
	}
	runners, err := JobRunners(app)
	if err != nil || len(runners) != 0 || app.jobResolutions != 0 {
		t.Fatalf("foreground target resolved background services: %v, %v, resolutions=%d", runners, err, app.jobResolutions)
	}
}

type runProbeApplication struct {
	*portApplication
	starts int
	cancel context.CancelFunc
}

func (a *runProbeApplication) Start()        { a.starts++; a.cancel() }
func (*runProbeApplication) Shutdown() error { return nil }

func TestRunRejectsUnboundTargetStateBeforeStarting(t *testing.T) {
	cfg := testConfig(t)
	cfg.Add("target.name", "fixture")
	cfg.Add("target.mode", "local")
	cfg.Add("app.disabled_runners", []string{HTTPRunner})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := &runProbeApplication{portApplication: &portApplication{cfg: cfg, ctx: context.Background()}, cancel: cancel}
	if err := Run(ctx, app); err == nil || app.starts != 0 {
		t.Fatalf("configuration without accepted target state started runtime: %v, starts=%d", err, app.starts)
	}
}
