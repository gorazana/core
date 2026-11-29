package console

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestDevStepsNumberFromTheLauncherBuild(t *testing.T) {
	var out bytes.Buffer
	steps := NewDevSteps(&out, false, true)
	steps.Next("Checking the environment…")
	steps.Line("Checks passed.")
	steps.Next("Running migrations…")
	if got := out.String(); got != "[2/5] Checking the environment…\n[2/5] Checks passed.\n[3/5] Running migrations…\n" {
		t.Fatalf("output = %q", got)
	}

	out.Reset()
	direct := NewDevSteps(&out, true, false)
	direct.Next("Checking the environment…")
	if got := out.String(); got != "\x1b[36m[1/4]\x1b[0m Checking the environment…\n" {
		t.Fatalf("direct, coloured output = %q", got)
	}
}

func TestMigrationSummary(t *testing.T) {
	cases := map[string]string{
		"Nothing to migrate\n": "Migrations up to date.",
		"":                     "Migrations up to date.",
		"Running migration\nRunning: 2024_users\n":                       "1 migration applied.",
		"Running migration\nRunning: a\nRunning: b\nRunning: c\nextra\n": "3 migrations applied.",
	}
	for output, want := range cases {
		if got := MigrationSummary(output); got != want {
			t.Errorf("MigrationSummary(%q) = %q, want %q", output, got, want)
		}
	}
}

func TestDevAddresses(t *testing.T) {
	cases := []struct{ host, probe, url string }{
		{"127.0.0.1", "127.0.0.1:3000", "http://127.0.0.1:3000"},
		{"0.0.0.0", "127.0.0.1:3000", "http://127.0.0.1:3000"},
		{"", "127.0.0.1:3000", "http://127.0.0.1:3000"},
		{"localhost", "localhost:3000", "http://localhost:3000"},
		{"::1", "[::1]:3000", "http://[::1]:3000"},
	}
	for _, c := range cases {
		probe, url := DevAddresses(c.host, "3000")
		if probe != c.probe || url != c.url {
			t.Errorf("DevAddresses(%q) = %q, %q", c.host, probe, url)
		}
	}
}

func TestDevReadyMessage(t *testing.T) {
	if got := DevReadyMessage("http://127.0.0.1:3000", "http://localhost:5173", true); !strings.HasPrefix(got, "Ready: http://127.0.0.1:3000 — Vite hot reload on http://localhost:5173.") {
		t.Errorf("with Vite: %q", got)
	}
	if got := DevReadyMessage("http://127.0.0.1:3000", "", false); !strings.Contains(got, "Vite is off") || !strings.Contains(got, "Ctrl+C") {
		t.Errorf("without Vite: %q", got)
	}
}

// fakeClock advances only when the readiness loop sleeps.
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }
func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) bool {
	if ctx.Err() != nil {
		return false
	}
	c.now = c.now.Add(d)
	return true
}

func readiness(clock *fakeClock, dial func() error, vite func() string, notes *[]string) DevReadiness {
	return DevReadiness{
		Address:   "127.0.0.1:3000",
		Dial:      func(context.Context, string) error { return dial() },
		ViteURL:   vite,
		Every:     250 * time.Millisecond,
		SlowAfter: 60 * time.Second,
		Now:       clock.Now,
		Sleep:     clock.Sleep,
		Waiting:   func(m string) { *notes = append(*notes, m) },
	}
}

func TestDevReadinessWaitsForTheServerAndVite(t *testing.T) {
	clock := &fakeClock{now: time.Unix(0, 0)}
	dials := 0
	viteReads := 0
	var notes []string
	r := readiness(clock, func() error {
		dials++
		if dials < 8 { // up after 2s
			return errors.New("connection refused")
		}
		return nil
	}, func() string {
		viteReads++
		if viteReads < 12 { // up after 3s
			return ""
		}
		return "http://localhost:5173\n"
	}, &notes)
	vite, ok := r.Wait(context.Background())
	if !ok || vite != "http://localhost:5173" {
		t.Fatalf("Wait = %q, %v", vite, ok)
	}
	if dials != 8 {
		t.Errorf("dialled %d times; the server is not dialled again once up", dials)
	}
	if elapsed := clock.now.Sub(time.Unix(0, 0)); elapsed != 2750*time.Millisecond {
		t.Errorf("ready after %s", elapsed)
	}
	if len(notes) != 0 {
		t.Errorf("notes before the slow threshold: %q", notes)
	}
}

func TestDevReadinessWithoutViteNeedsOnlyTheServer(t *testing.T) {
	clock := &fakeClock{now: time.Unix(0, 0)}
	var notes []string
	vite, ok := readiness(clock, func() error { return nil }, nil, &notes).Wait(context.Background())
	if !ok || vite != "" || !clock.now.Equal(time.Unix(0, 0)) {
		t.Fatalf("Wait = %q, %v after %s", vite, ok, clock.now.Sub(time.Unix(0, 0)))
	}
}

func TestDevReadinessSaysItIsStillWaitingAndKeepsPolling(t *testing.T) {
	clock := &fakeClock{now: time.Unix(0, 0)}
	start := clock.now
	var notes []string
	r := readiness(clock, func() error {
		if clock.now.Sub(start) < 150*time.Second {
			return errors.New("refused")
		}
		return nil
	}, func() string { return "http://localhost:5173" }, &notes)
	if _, ok := r.Wait(context.Background()); !ok {
		t.Fatal("not ready")
	}
	want := []string{
		"Still waiting for the server on 127.0.0.1:3000 (1m0s)…",
		"Still waiting for the server on 127.0.0.1:3000 (2m0s)…",
	}
	if strings.Join(notes, "|") != strings.Join(want, "|") {
		t.Fatalf("notes = %q", notes)
	}
}

func TestDevReadinessNamesVite(t *testing.T) {
	clock := &fakeClock{now: time.Unix(0, 0)}
	var notes []string
	r := readiness(clock, func() error { return errors.New("refused") }, func() string { return "" }, &notes)
	ctx, cancel := context.WithCancel(context.Background())
	r.Waiting = func(m string) { notes = append(notes, m); cancel() }
	if _, ok := r.Wait(ctx); ok {
		t.Fatal("ready although nothing answered")
	}
	if len(notes) != 1 || notes[0] != "Still waiting for the server on 127.0.0.1:3000 and Vite (1m0s)…" {
		t.Fatalf("notes = %q", notes)
	}
}

func TestDevReadinessStopsWhenTheContextEnds(t *testing.T) {
	clock := &fakeClock{now: time.Unix(0, 0)}
	var notes []string
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := readiness(clock, func() error { return errors.New("refused") }, nil, &notes).Wait(ctx); ok {
		t.Fatal("ready after the context ended")
	}
}

func TestSleepContext(t *testing.T) {
	if !SleepContext(context.Background(), time.Millisecond) {
		t.Fatal("a completed sleep reports false")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if SleepContext(ctx, time.Hour) {
		t.Fatal("a cancelled sleep reports true")
	}
}
