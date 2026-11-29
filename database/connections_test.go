package database

import (
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/database/orm"
)

// realConfig is Goravel's viper-backed configuration, so -race sees the
// framework's actual map writes and reads (PA-03).
func realConfig(t *testing.T) config.Config {
	t.Helper()
	t.Setenv("APP_KEY", "0123456789abcdef0123456789abcdef")
	cfg := frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env"))
	cfg.Add("database", map[string]any{"default": "main", "connections": map[string]any{
		"main": map[string]any{"driver": "sqlite", "prefix": "", "via": "main-driver"},
	}})
	return cfg
}

func TestAddConnectionRegistersOnceAndCopies(t *testing.T) {
	cfg := realConfig(t)
	values := map[string]any{"database": "first.sqlite", "prefix": ""}
	if !AddConnection(cfg, "tdb_one", values) {
		t.Fatal("first registration must add the profile")
	}
	values["database"] = "changed.sqlite"
	if AddConnection(cfg, "tdb_one", map[string]any{"database": "second.sqlite"}) {
		t.Fatal("a second registration must not repoint the profile")
	}
	if got := ConnectionString(cfg, "tdb_one", "database"); got != "first.sqlite" {
		t.Fatalf("database = %q, want first.sqlite", got)
	}
	if !HasConnection(cfg, "tdb_one") || HasConnection(cfg, "tdb_missing") {
		t.Fatal("HasConnection reports configured profiles only")
	}
	if got := ConnectionValue(cfg, "tdb_one", "sslmode", "disable"); got != "disable" {
		t.Fatalf("default value = %v", got)
	}
	profile, ok := ConnectionProfile(cfg, "tdb_one")
	if !ok || profile["database"] != "first.sqlite" {
		t.Fatalf("profile = %v, %v", profile, ok)
	}
	profile["database"] = "mutated.sqlite"
	if got := ConnectionString(cfg, "tdb_one", "database"); got != "first.sqlite" {
		t.Fatal("ConnectionProfile must return a copy")
	}
	if profile, ok := ConnectionProfile(cfg, "tdb_missing"); ok || profile != nil {
		t.Fatal("a missing profile reports false")
	}
	if got := ConnectionNames(cfg); !slices.Equal(got, []string{"main", "tdb_one"}) {
		t.Fatalf("names = %v", got)
	}
}

// profileReadingOrm reads the profile the way gorm.BuildQuery does on a
// connection cache miss.
type profileReadingOrm struct {
	orm.Orm
	config config.Config
}

func (o profileReadingOrm) Connection(name string) orm.Orm {
	_ = o.config.Get("database.connections." + name + ".via")
	return o
}

// Run with -race: registration on first use is serialised with the
// helpers' reads and with the framework's reads under SafeOrm.
func TestConnectionProfileWritesAreSerialisedWithReads(t *testing.T) {
	cfg := realConfig(t)
	safe := SafeOrm(profileReadingOrm{config: cfg})
	var wg sync.WaitGroup
	for i := range 32 {
		name := fmt.Sprintf("tdb_%02d", i)
		for range 2 {
			wg.Go(func() { AddConnection(cfg, name, map[string]any{"database": name}) })
		}
		wg.Go(func() { _ = ConnectionString(cfg, "main", "driver") })
		wg.Go(func() { _ = ConnectionNames(cfg) })
		wg.Go(func() { _ = safe.Connection("main") })
	}
	wg.Wait()
	if got := len(ConnectionNames(cfg)); got != 33 {
		t.Fatalf("%d profiles, want 33", got)
	}
}
