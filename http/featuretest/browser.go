package featuretest

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/goravel/framework/contracts/database/driver"
	"github.com/goravel/framework/contracts/foundation"
	goraveldriver "github.com/goravel/framework/database/driver"

	coreconsole "github.com/gorazana/core/console"
	coredatabase "github.com/gorazana/core/database"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/module"
)

var browserConnectionSequence atomic.Uint64

// Browser fixtures are synthetic, opt-in, and always use disposable resources.
// No production seeders or application bootstrap wiring are changed.
func BrowserFixture(t *testing.T, setup func() foundation.ApplicationBuilder, configure ...func(foundation.ApplicationBuilder) foundation.ApplicationBuilder) foundation.Application {
	t.Helper()
	root := t.TempDir()
	// Windows cannot remove SQLite databases while a pooled connection is open.
	t.Cleanup(goraveldriver.CloseConnections)
	// Backup needs an encryption key: a random one per run, never stored.
	backupKey := make([]byte, 32)
	if _, err := rand.Read(backupKey); err != nil {
		t.Fatal(err)
	}
	// Packages that need their own settings (tenancy's TENANT_*, ADR-23
	// R49) set them in their BrowserPackage.Configure.
	for key, value := range map[string]string{
		"BACKUP_ENCRYPTION_KEY": base64.StdEncoding.EncodeToString(backupKey), "SETTINGS_SECRET_NAMES": "BACKUP_ENCRYPTION_KEY"} {
		t.Setenv(key, value)
	}
	config := facades.Config()
	connection := fmt.Sprintf("browser_fixture_%d", browserConnectionSequence.Add(1))
	profile, ok := coredatabase.ConnectionProfile(config, "sqlite")
	if !ok {
		t.Fatal("browser fixture requires the configured SQLite connection")
	}
	profile["database"] = filepath.Join(root, "central.sqlite")
	profile["via"] = func() (driver.Driver, error) { return coredatabase.Sqlite(connection) }
	if !coredatabase.AddConnection(config, connection, profile) {
		t.Fatalf("browser fixture connection %q already exists", connection)
	}
	for key, value := range map[string]any{
		"inertia.vite.hot_file": filepath.Join(root, "no-hot"), "inertia.vite.dev_url": "",
		"app.env": "testing", "app.debug": false, "app.key": "0123456789abcdef0123456789abcdef",
		"database.default": connection,
		"session.default":  "file", "session.files": filepath.Join(root, "sessions"), "session.gc_interval": -1,
		"session.secure": false, "session.domain": "", "hashing.bcrypt.rounds": 4,
		"filesystems.disks.local.root": filepath.Join(root, "disk"),
	} {
		old := config.Get(key)
		config.Add(key, value)
		t.Cleanup(func() { config.Add(key, old) })
	}
	if err := os.MkdirAll(filepath.Join(root, "sessions"), 0700); err != nil {
		t.Fatal(err)
	}
	builder := setup()
	for _, change := range configure {
		builder = change(builder)
	}
	app := builder.Create()
	if err := app.MakeArtisan().Call("migrate"); err != nil {
		t.Fatal(err)
	}
	if err := app.MakeArtisan().Call("modules:apply"); err != nil {
		t.Fatal(err)
	}
	if err := app.MakeArtisan().Call("db:seed"); err != nil {
		t.Fatal(err)
	}
	return app
}

// BrowserPackage is one installed package's browser test support, as listed in
// the generated tests/browser/packages_test.go.
type BrowserPackage struct {
	Key       string
	Configure func(foundation.ApplicationBuilder) foundation.ApplicationBuilder
	Seed      func(*testing.T, foundation.Application)
}

// SeedBrowser runs each package's Seed in list order and fails the test on the
// first failure. The generated list puts the package that provides
// security.identity last, because it signs in accounts that other packages'
// seeds created (ADR-23 R59.6).
func SeedBrowser(t *testing.T, app foundation.Application, packages []BrowserPackage) {
	t.Helper()
	for _, pkg := range packages {
		if pkg.Seed == nil {
			continue
		}
		pkg.Seed(t, app)
		if t.Failed() {
			t.Fatalf("browser seed of %s failed", pkg.Key)
		}
	}
}

// BrowserTenantHost and BrowserOwnerEmail name the synthetic tenant that
// tenancy's browser seed creates and defender's seed accepts (example.test
// only; ADR-23 R59.6, R59.8.2, R60.11). Without a module that serves an
// installation realm (defender alone), defender's seed invites
// BrowserOwnerEmail as the owner of core's one default tenant, reached on
// every host (R63.1). They hold no credential.
const (
	BrowserTenantHost = "acme.example.test"
	BrowserOwnerEmail = "owner@example.test"
)

// ServeBrowserFixture serves the isolated router and runs its background job worker.
func ServeBrowserFixture(t *testing.T, app foundation.Application) {
	t.Helper()
	registry, err := module.Of(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Err(); err != nil {
		t.Fatal(err)
	}
	_, hasWorker := coreconsole.Commands.Get(registry, "jobs:work")
	// STARTER_E2E_PORT (set by playwright.config.ts) moves the server off 4173.
	port := os.Getenv("STARTER_E2E_PORT")
	if port == "" {
		port = "4173"
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: app.MakeRoute()}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	// The serving process starts no application runners, so run one Jobs
	// worker here: browser flows such as Backup wait for queued work.
	if hasWorker {
		go func() { _ = app.MakeArtisan().Call("jobs:work") }()
	}
	select {
	case <-ctx.Done():
		_ = server.Close()
		<-done
	case err := <-done:
		if err != http.ErrServerClosed {
			t.Fatal(err)
		}
	}
}
