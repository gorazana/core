package console

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/goravel/framework/contracts/console/command"

	"github.com/gorazana/core/console/supervise"
)

func TestDevProcessesRunServerViteAndASeparateWorker(t *testing.T) {
	procs := DevProcesses(DevOptions{Executable: "/tmp/app", Root: "/src", Port: "8080", Vite: true, Worker: true})
	names := []string{}
	for _, p := range procs {
		names = append(names, p.Name)
		if p.Dir != "/src" {
			t.Errorf("%s runs in %q", p.Name, p.Dir)
		}
	}
	if strings.Join(names, ",") != "server,vite,worker" {
		t.Fatalf("processes = %v", names)
	}
	server, vite, worker := procs[0], procs[1], procs[2]
	if !slices.Equal(server.Command, []string{"/tmp/app"}) || !slices.Contains(server.Env, "APP_PORT=8080") || !slices.Contains(server.Env, "JOBS_WORKER=false") {
		t.Errorf("server = %+v", server)
	}
	if !slices.Equal(vite.Command, []string{"npx", "vite"}) {
		t.Errorf("vite = %+v", vite)
	}
	if !slices.Equal(worker.Command, []string{"/tmp/app", "artisan", "jobs:work"}) {
		t.Errorf("worker = %+v", worker)
	}
}

func TestDevProcessesFlags(t *testing.T) {
	procs := DevProcesses(DevOptions{Executable: "/tmp/app", Vite: false, Worker: false})
	if len(procs) != 1 || procs[0].Name != "server" {
		t.Fatalf("processes = %+v", procs)
	}
	// Without a separate worker the server keeps its in-process worker and
	// its configured port.
	if len(procs[0].Env) != 0 {
		t.Fatalf("server env = %v", procs[0].Env)
	}
	if names := supervise.Prefixes([]string{"server", "vite", "worker"}, false); names[1] != "[vite]   " {
		t.Fatalf("prefixes are not fixed-width: %q", names)
	}
}

func TestDevPreflight(t *testing.T) {
	root := t.TempDir()
	key := "0123456789abcdef0123456789abcdef"
	cases := []struct {
		name, env, key, port string
		vite                 bool
		want                 string
	}{
		{"production refused", "production", key, "", false, "refuses APP_ENV=production"},
		{"production any case", " Production ", key, "", false, "refuses APP_ENV=production"},
		{"empty key", "local", " ", "", false, "key:generate"},
		{"no node_modules", "local", key, "", true, "npm ci"},
		{"bad port", "local", key, "http", false, "not a TCP port"},
		{"port out of range", "local", key, "70000", false, "not a TCP port"},
		{"no vite needs no node_modules", "local", key, "8080", false, ""},
	}
	for _, c := range cases {
		err := DevPreflight(c.env, c.key, root, c.port, c.vite)
		if c.want == "" {
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := DevPreflight("local", key, root, "", true); err != nil {
		t.Fatalf("with node_modules: %v", err)
	}
}

func TestDevIsADevelopmentCommand(t *testing.T) {
	dev := &Dev{}
	if dev.Signature() != "dev" {
		t.Fatal(dev.Signature())
	}
	for _, flag := range []string{"no-vite", "no-worker", "no-migrate", "port"} {
		found := false
		for _, f := range dev.Extend().Flags {
			found = found || flagName(f) == flag
		}
		if !found {
			t.Errorf("missing --%s", flag)
		}
	}
	if Allowed(CommandsFilter("production", []string{"jobs"}), "dev") {
		t.Fatal("artisan dev is in the production allowlist")
	}
	if err := GuardArtisan([]string{"app", "artisan", "dev"}, CommandsFilter("production", nil)); err == nil {
		t.Fatal("GuardArtisan lets artisan dev run in production")
	}
	// npm run dev:all and dev:server go through the launcher, which shows
	// the build (dev/main.go). scripts/dev-launch.mjs builds and runs it,
	// because `go run` exits 1 after any Ctrl+C (LEFT-03).
	data, err := os.ReadFile("../stubs/package.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct{ Scripts map[string]string }
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	for script, want := range map[string]string{
		"dev":        "npm run dev:all",
		"dev:all":    "node scripts/dev-launch.mjs",
		"dev:server": "node scripts/dev-launch.mjs --no-vite --no-worker",
		"dev:vite":   "vite",
		"dev:worker": "go run . artisan " + WorkerCommand,
	} {
		if got := manifest.Scripts[script]; got != want {
			t.Errorf("npm script %s = %q, want %q", script, got, want)
		}
	}
	// The supervisor starts Vite itself, never through an npm script: "dev"
	// runs artisan dev, so `npm run dev` there would start it again.
	for _, p := range DevProcesses(DevOptions{Executable: "app", Vite: true}) {
		if len(p.Command) > 0 && p.Command[0] == "npm" {
			t.Fatalf("%s runs through npm: %q", p.Name, p.Command)
		}
	}
}

func flagName(f command.Flag) string {
	switch f := f.(type) {
	case *command.BoolFlag:
		return f.Name
	case *command.StringFlag:
		return f.Name
	}
	return ""
}

func TestDevSignalsStopThenForce(t *testing.T) {
	signals := make(chan os.Signal, 3)
	stops, forces := 0, 0
	signals <- syscall.SIGHUP
	signals <- syscall.SIGINT
	signals <- syscall.SIGINT
	WatchDevSignals(signals, make(chan struct{}), func() { stops++ }, func() { forces++ })
	if stops != 1 || forces != 1 {
		t.Fatalf("stops = %d, forces = %d; want the first signal to stop and the second to force", stops, forces)
	}
	if len(signals) != 1 {
		t.Fatal("the watcher returns after forcing")
	}

	quit := make(chan struct{})
	close(quit)
	WatchDevSignals(make(chan os.Signal), quit, func() { t.Fatal("stopped without a signal") }, func() { t.Fatal("forced without a signal") })
}
