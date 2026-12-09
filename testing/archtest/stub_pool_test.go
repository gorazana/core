package archtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ADR-23 R61.6: the generated application's database config builds its pool
// inline from core's PoolSetting and default constants; no stub calls the
// LandlordPool that moved to tenancy (core's stubs cannot import tenancy).
func TestStubsBuildThePoolWithoutLandlordPool(t *testing.T) {
	root, err := moduleRoot("")
	if err != nil {
		t.Fatal(err)
	}
	stubs := filepath.Join(root, "stubs")
	err = filepath.WalkDir(stubs, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(raw), "LandlordPool(") {
			rel, _ := filepath.Rel(root, path)
			t.Errorf("%s calls LandlordPool; build the pool from database.PoolSetting (ADR-23 R61.6)", filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(stubs, "config", "database.go.stub"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"max_idle_conns":    coredatabase.PoolSetting(config.Env("DB_MAX_IDLE_CONNS", coredatabase.DefaultPoolMaxIdle), coredatabase.DefaultPoolMaxIdle, 0)`,
		`"max_open_conns":    coredatabase.PoolSetting(config.Env("DB_MAX_OPEN_CONNS", coredatabase.DefaultPoolMaxOpen), coredatabase.DefaultPoolMaxOpen, 1)`,
		`"conn_max_idletime": coredatabase.PoolSetting(config.Env("DB_CONN_MAX_IDLE_TIME", coredatabase.DefaultPoolIdleTime), coredatabase.DefaultPoolIdleTime, 0)`,
		`"conn_max_lifetime": coredatabase.PoolSetting(config.Env("DB_CONN_MAX_LIFETIME", coredatabase.DefaultPoolMaxLifetime), coredatabase.DefaultPoolMaxLifetime, 0)`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("database.go.stub lacks %s", want)
		}
	}
	for _, landlord := range []string{"landlord", "tenant connection", "Connection budget"} {
		if strings.Contains(string(raw), landlord) {
			t.Errorf("database.go.stub names %q (ADR-23 R61.6)", landlord)
		}
	}
}
