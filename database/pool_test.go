package database

import (
	"reflect"
	"testing"
	"time"
)

func TestPoolSetting(t *testing.T) {
	for _, tc := range []struct {
		name     string
		raw      any
		def, min int
		want     int
	}{
		{"default int", 5, 5, 0, 5},
		{"nil", nil, 5, 0, 5},
		{"valid string", "12", 5, 0, 12},
		{"spaces", " 12 ", 5, 0, 12},
		{"zero allowed", "0", 5, 0, 0},
		{"zero below min", "0", 20, 1, 20},
		{"negative", "-1", 5, 0, 5},
		{"not a number", "abc", 1, 0, 1},
		{"empty", "", 1, 0, 1},
		{"float", "2.5", 4, 1, 4},
	} {
		if got := PoolSetting(tc.raw, tc.def, tc.min); got != tc.want {
			t.Errorf("%s: PoolSetting(%#v, %d, %d) = %d, want %d", tc.name, tc.raw, tc.def, tc.min, got, tc.want)
		}
	}
}

func envFrom(values map[string]string) func(string, any) any {
	return func(key string, def any) any {
		if value, ok := values[key]; ok {
			return value
		}
		return def
	}
}

func TestLandlordPool(t *testing.T) {
	defaults := map[string]any{"max_idle_conns": 5, "max_open_conns": 20, "conn_max_idletime": 3600, "conn_max_lifetime": 1800}
	if got := LandlordPool(envFrom(nil)); !reflect.DeepEqual(got, defaults) {
		t.Fatalf("defaults = %v, want %v", got, defaults)
	}
	// Invalid input falls back; max open can never become unlimited.
	invalid := envFrom(map[string]string{"DB_MAX_OPEN_CONNS": "0", "DB_MAX_IDLE_CONNS": "abc", "DB_CONN_MAX_IDLE_TIME": "-5", "DB_CONN_MAX_LIFETIME": "soon"})
	if got := LandlordPool(invalid); !reflect.DeepEqual(got, defaults) {
		t.Fatalf("invalid input = %v, want defaults %v", got, defaults)
	}
	if got := LandlordPool(envFrom(map[string]string{"DB_MAX_OPEN_CONNS": "abc"}))["max_open_conns"]; got != 20 {
		t.Fatalf("non-numeric max open = %v, want 20", got)
	}
	// Explicit overrides, including the pre-PERF-F1 limits.
	old := envFrom(map[string]string{"DB_MAX_OPEN_CONNS": "100", "DB_MAX_IDLE_CONNS": "10", "DB_CONN_MAX_IDLE_TIME": "0", "DB_CONN_MAX_LIFETIME": "60"})
	want := map[string]any{"max_idle_conns": 10, "max_open_conns": 100, "conn_max_idletime": 0, "conn_max_lifetime": 60}
	if got := LandlordPool(old); !reflect.DeepEqual(got, want) {
		t.Fatalf("overrides = %v, want %v", got, want)
	}
}

func TestRuntimeFrom(t *testing.T) {
	if got, want := RuntimeFrom(envFrom(nil)), DefaultRuntime(); got != want {
		t.Fatalf("defaults = %+v, want %+v", got, want)
	}
	if DefaultRuntime().ConnectionWait != 4*time.Second || DefaultRuntime().IdleInTransactionMS != 10000 || DefaultRuntime().ConnectTimeoutS != 5 || DefaultRuntime().ClientCheckMS != 0 {
		t.Fatalf("default runtime = %+v", DefaultRuntime())
	}
	for _, raw := range []string{"0", "6", "x", "-1", ""} {
		if got := RuntimeFrom(envFrom(map[string]string{"DB_CONN_WAIT_TIMEOUT": raw})).ConnectionWait; got != 4*time.Second {
			t.Errorf("DB_CONN_WAIT_TIMEOUT=%q gives %v, want 4s", raw, got)
		}
	}
	for raw, want := range map[string]time.Duration{"1": time.Second, "3": 3 * time.Second, "5": 5 * time.Second} {
		if got := RuntimeFrom(envFrom(map[string]string{"DB_CONN_WAIT_TIMEOUT": raw})).ConnectionWait; got != want {
			t.Errorf("DB_CONN_WAIT_TIMEOUT=%q gives %v, want %v", raw, got, want)
		}
	}
	got := RuntimeFrom(envFrom(map[string]string{"DB_PG_CONNECT_TIMEOUT": "0", "DB_PG_IDLE_IN_TRANSACTION_TIMEOUT": "0", "DB_PG_CLIENT_CHECK_INTERVAL": "2000"}))
	if got.ConnectTimeoutS != 0 || got.IdleInTransactionMS != 0 || got.ClientCheckMS != 2000 {
		t.Fatalf("explicit = %+v", got)
	}
	if got := RuntimeFrom(envFrom(map[string]string{"DB_PG_IDLE_IN_TRANSACTION_TIMEOUT": "soon"})).IdleInTransactionMS; got != 10000 {
		t.Fatalf("invalid idle timeout = %d", got)
	}
}
