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
	"strconv"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/goravel/framework/contracts/database/driver"
	"github.com/goravel/framework/contracts/foundation"
	goraveldriver "github.com/goravel/framework/database/driver"

	coreconsole "github.com/gorazana/core/console"
	"github.com/gorazana/core/contracts"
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
	for key, value := range map[string]string{"AUTH_SEED_EMAIL": "browser@example.test", "AUTH_SEED_PASSWORD": "Browser-fixture-only-731!", "AUTH_SEED_NAME": "Browser Operator",
		"TENANT_LOCK_DIRECTORY": filepath.Join(root, "locks"), "TENANT_DATABASE_DIRECTORY": filepath.Join(root, "tenants"),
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
	t.Setenv("TENANT_SHARED_CONNECTION", connection)
	for key, value := range map[string]any{
		"inertia.vite.hot_file": filepath.Join(root, "no-hot"), "inertia.vite.dev_url": "",
		"app.env": "testing", "app.debug": false, "app.key": "0123456789abcdef0123456789abcdef",
		"database.default": connection,
		"session.default":  "file", "session.files": filepath.Join(root, "sessions"), "session.gc_interval": -1,
		"session.secure": false, "session.domain": "", "hashing.bcrypt.rounds": 4,
		"TENANT_LANDLORD_DOMAINS":      "127.0.0.1,localhost",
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

// Browser tenant fixture (synthetic, example.test only). It is created with
// the application's own flows: the landlord tenant API (which installs every
// registered tenant permission catalogue), tenant:migrate and the onboarding
// form (which grants them to the owner).
const (
	BrowserTenantHost    = "acme.example.test"
	e2eTenantSlug        = "acme"
	BrowserOwnerEmail    = "owner@example.test"
	e2eOwnerName         = "Owner Example"
	BrowserPassword      = "Browser-fixture-only-731!"
	BrowserLandlordEmail = "browser@example.test"
)

// SeedBrowserTenant provisions the tenant and users through the real onboarding flow.
func SeedBrowserTenant(t *testing.T, app foundation.Application) {
	t.Helper()
	landlord := New(t, app.MakeRoute(), "127.0.0.1")
	landlord.Login(BrowserLandlordEmail, BrowserPassword)
	landlord.JSON("POST", "/api/admin/tenants", map[string]any{"name": "Acme Example", "slug": e2eTenantSlug}, 201)
	var tenant uint
	if err := app.MakeOrm().Query().Raw("SELECT id FROM tenants WHERE slug = ?", e2eTenantSlug).Scan(&tenant); err != nil || tenant == 0 {
		t.Fatalf("tenant id: %v", err)
	}
	landlord.JSON("POST", fmt.Sprintf("/api/admin/tenants/%d/domains", tenant), map[string]any{"host": BrowserTenantHost}, 204)
	if err := app.MakeArtisan().Call(fmt.Sprintf("tenant:migrate --tenant=%d", tenant)); err != nil {
		t.Fatal(err)
	}
	// PWD-01: the owner receives a generated temporary password and chooses
	// the seed password through the forced change, as at first sign-in.
	provisioned := landlord.JSON("POST", fmt.Sprintf("/admin/tenants/%d/owner", tenant), map[string]any{"owner_name": e2eOwnerName, "owner_email": BrowserOwnerEmail}, 200)
	temporary, _ := provisioned["temporary_password"].(string)
	if temporary == "" {
		t.Fatalf("owner provisioning returned no temporary password: %v", provisioned["message"])
	}
	ChooseOwnPassword(t, app.MakeRoute(), BrowserTenantHost, BrowserOwnerEmail, temporary, BrowserPassword)
	// Creating the tenant installed every registered tenant catalogue and
	// provisioning its owner granted all of them: no per-module commands.
	registered, err := tenantPermissions(app)
	if err != nil {
		t.Fatal(err)
	}
	var granted int64
	if err := app.MakeOrm().Query().Raw(`SELECT COUNT(*) FROM member_permission_role pr JOIN member_roles r ON r.tenant_id = pr.tenant_id AND r.id = pr.role_id
		WHERE pr.tenant_id = ? AND r.name = 'owner'`, tenant).Scan(&granted); err != nil || int(granted) != len(registered) {
		t.Fatalf("owner holds %d of %d registered permissions: %v", granted, len(registered), err)
	}
	for owner, name := range map[string]string{
		"documentation": "documentation.documents.view",
		"directory":     "directory.people.view",
		"messages":      "messages.conversations.use",
	} {
		if !ModuleInstalled(app, owner) {
			continue
		}
		var held int64
		if err := app.MakeOrm().Query().Raw(`SELECT COUNT(*) FROM member_permission_role pr JOIN member_permissions p ON p.tenant_id = pr.tenant_id AND p.id = pr.permission_id
			WHERE pr.tenant_id = ? AND p.name = ?`, tenant, name).Scan(&held); err != nil || held != 1 {
			t.Fatalf("owner lacks %s: %v", name, err)
		}
	}
	// Optional heavy-directory browser proof, never ordinary fixture data.
	// Run only when the test explicitly requests a synthetic large register.
	if raw := os.Getenv("STARTER_E2E_DIRECTORY_ROWS"); raw != "" && ModuleInstalled(app, "directory") {
		count, err := strconv.Atoi(raw)
		if err != nil || count < 1000 || count > 2000 {
			t.Fatalf("invalid synthetic Directory size: %q", raw)
		}
		ops, err := facades.Resolve[contracts.TenantOperations](contracts.TenantOperationsBinding)
		if err != nil {
			t.Fatal(err)
		}
		writes, err := facades.Resolve[contracts.DirectoryWrites](contracts.DirectoryWritesBinding)
		if err != nil {
			t.Fatal(err)
		}
		ctx, release, err := ops.EnterTenant(context.Background(), tenant)
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer release()
			for n := 1; n <= count; n++ {
				_, err := writes.WritePerson(ctx, contracts.DirectoryPersonWrite{Ref: contracts.DirectoryWriteRef{Module: "directory", Ref: fmt.Sprintf("browser:heavy:%04d", n)}, FirstName: "Synthetic", LastName: fmt.Sprintf("Browser %04d", n)})
				if err != nil {
					t.Fatal(err)
				}
			}
		}()
	}
	// A colleague who can receive messages, added by the owner through the
	// tenant's own user administration.
	if !ModuleInstalled(app, "messages") {
		return
	}
	var use uint64
	if err := app.MakeOrm().Query().Raw("SELECT id FROM member_permissions WHERE tenant_id = ? AND name = 'messages.conversations.use'", tenant).Scan(&use); err != nil || use == 0 {
		t.Fatalf("messages permission: %v", err)
	}
	member := New(t, app.MakeRoute(), BrowserTenantHost)
	member.Login(BrowserOwnerEmail, BrowserPassword)
	// PWD-01: the colleague, too, holds a generated temporary password until
	// it chooses the seed password at first sign-in.
	added := member.JSON("POST", "/admin/users", map[string]any{"name": e2eColleague, "email": e2eColleagueEmail,
		"permissions": []string{fmt.Sprint(use)}}, 201)
	colleagueTemporary, _ := added["temporary_password"].(string)
	if colleagueTemporary == "" {
		t.Fatalf("colleague creation returned no temporary password: %v", added["message"])
	}
	ChooseOwnPassword(t, app.MakeRoute(), BrowserTenantHost, e2eColleagueEmail, colleagueTemporary, BrowserPassword)
}

const (
	e2eColleague      = "Colleague Example"
	e2eColleagueEmail = "colleague@example.test"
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
