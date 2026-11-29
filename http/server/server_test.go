package server

import (
	"bufio"
	"io"
	"net"
	nethttp "net/http"
	"strings"
	"testing"
	"time"

	mocksconfig "github.com/goravel/framework/mocks/config"
	"github.com/stretchr/testify/mock"
)

func TestServerTimeoutsFromConfiguration(t *testing.T) {
	for name, tc := range map[string]struct {
		values map[string]any
		want   ServerTimeouts
	}{
		"defaults": {map[string]any{}, ServerTimeouts{ReadHeader: 10 * time.Second, Idle: 120 * time.Second}},
		"explicit": {map[string]any{"read_header_timeout": "5", "read_timeout": 60, "write_timeout": "90", "idle_timeout": "0"},
			ServerTimeouts{ReadHeader: 5 * time.Second, Read: time.Minute, Write: 90 * time.Second}},
		"invalid": {map[string]any{"read_header_timeout": "soon", "idle_timeout": "-1", "write_timeout": ""},
			ServerTimeouts{ReadHeader: 10 * time.Second, Idle: 120 * time.Second}},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := mocksconfig.NewConfig(t)
			cfg.EXPECT().Get(mock.Anything, mock.Anything).RunAndReturn(func(key string, fallback ...any) any {
				if v, ok := tc.values[strings.TrimPrefix(key, "http.server.")]; ok {
					return v
				}
				return fallback[0]
			})
			if got := ServerTimeoutsFrom(cfg); got != tc.want {
				t.Fatalf("timeouts = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func startServer(t *testing.T, timeouts ServerTimeouts) (*ServerRunner, string, chan error) {
	t.Helper()
	handler := nethttp.HandlerFunc(func(w nethttp.ResponseWriter, _ *nethttp.Request) { _, _ = io.WriteString(w, "ok") })
	runner := NewServerRunner(ServerSettings{Enabled: true, Host: "127.0.0.1", Port: "0", HeaderBytes: 64 << 10, Timeouts: timeouts}, handler)
	runner.listened = make(chan net.Addr, 1)
	done := make(chan error, 1)
	go func() { done <- runner.Run() }()
	select {
	case addr := <-runner.listened:
		return runner, addr.String(), done
	case err := <-done:
		t.Fatalf("server did not start: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("server did not start")
	}
	return nil, "", nil
}

// PERF-F13 (PA-22): the server closes a connection whose headers do not
// arrive within the read-header timeout and an idle keep-alive connection,
// serves normal requests, and shuts down cleanly.
func TestServerRunnerAppliesTimeouts(t *testing.T) {
	runner, addr, done := startServer(t, ServerTimeouts{ReadHeader: 150 * time.Millisecond, Idle: 150 * time.Millisecond})
	if !runner.ShouldRun() || runner.Signature() != "goravel:http" {
		t.Fatal("runner identity")
	}
	res, err := nethttp.Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if string(body) != "ok" {
		t.Fatalf("body = %q", body)
	}
	for name, prefix := range map[string]string{
		"slow headers": "GET / HTTP/1.1\r\nHost: x\r\n", // never finishes its headers
		"idle":         "GET / HTTP/1.1\r\nHost: x\r\n\r\n",
	} {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(conn, prefix); err != nil {
			t.Fatal(err)
		}
		started := time.Now()
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		reader := bufio.NewReader(conn)
		if name == "idle" {
			response, err := nethttp.ReadResponse(reader, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			started = time.Now()
		}
		if _, err := reader.ReadByte(); err != io.EOF {
			t.Fatalf("%s: connection not closed by the server: %v", name, err)
		}
		if waited := time.Since(started); waited > 2*time.Second {
			t.Fatalf("%s: closed after %s", name, waited)
		}
		_ = conn.Close()
	}
	if err := runner.Shutdown(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run after shutdown = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after shutdown")
	}
}

func TestServerRunnerNeedsADriverAndARoute(t *testing.T) {
	if NewServerRunner(ServerSettings{Enabled: true}, nil).ShouldRun() {
		t.Fatal("runs without a route")
	}
	if NewServerRunner(ServerSettings{}, nethttp.NotFoundHandler()).ShouldRun() {
		t.Fatal("runs without an HTTP driver")
	}
}

// PA-23: plain HTTP on a host other than localhost cannot sign in (no secure
// context for encrypted history); the server says so at start-up.
func TestInsecureContextWarning(t *testing.T) {
	for address, warn := range map[string]bool{
		"https://app.example.test":       false,
		"http://localhost:3000":          false,
		"http://127.0.0.1:3000":          false,
		"http://[::1]:3000":              false,
		"http://tenant.localhost:3000":   false,
		"http://app.example.test":        true,
		"http://192.168.1.20:3000":       true,
		"http://user:secret@app.example": true,
		"":                               false,
	} {
		got := InsecureContextWarning(address)
		if (got != "") != warn {
			t.Errorf("%q: warning %q, want %v", address, got, warn)
		}
		if strings.Contains(got, "secret") {
			t.Errorf("%q: warning shows the password: %q", address, got)
		}
	}
}
