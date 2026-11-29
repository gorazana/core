package console

import (
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// DevBuiltEnv is set by the `go run ./dev` launcher (dev/main.go), which
// builds the application as step 1 of DevStepsTotal and then runs
// `artisan dev`; artisan dev then numbers its own steps from 2. Run directly
// (`go run . artisan dev`) it has no build step and counts one fewer.
const DevBuiltEnv = "STARTER_DEV_BUILT"

// DevStepsTotal is the number of steps when the launcher built the binary:
// build, checks, migrations, start, ready.
const DevStepsTotal = 5

// DevSteps prints numbered progress lines ("[3/5] Running migrations…") so
// a developer can see where artisan dev is. Each line is one Write, so it
// does not tear when the supervised children write to the same terminal.
type DevSteps struct {
	Out    io.Writer
	Colour bool
	n      int
	total  int
}

// NewDevSteps counts DevStepsTotal steps with the first already done when
// the launcher built the binary, and one fewer otherwise.
func NewDevSteps(out io.Writer, colour, launched bool) *DevSteps {
	if launched {
		return &DevSteps{Out: out, Colour: colour, n: 1, total: DevStepsTotal}
	}
	return &DevSteps{Out: out, Colour: colour, total: DevStepsTotal - 1}
}

// Next starts the next step and prints its line.
func (s *DevSteps) Next(message string) {
	s.n++
	s.Line(message)
}

// Line prints a line under the current step number (a step's outcome).
func (s *DevSteps) Line(message string) {
	label := fmt.Sprintf("[%d/%d]", s.n, s.total)
	if s.Colour {
		label = "\x1b[36m" + label + "\x1b[0m"
	}
	_, _ = io.WriteString(s.Out, label+" "+message+"\n")
}

// MigrationSummary reads `artisan migrate`'s output (Goravel prints
// "Nothing to migrate" or one "Running: <name>" line per migration).
func MigrationSummary(output string) string {
	applied := 0
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, "Running: ") {
			applied++
		}
	}
	switch applied {
	case 0:
		return "Migrations up to date."
	case 1:
		return "1 migration applied."
	default:
		return strconv.Itoa(applied) + " migrations applied."
	}
}

// DevAddresses returns the address to probe and the URL to show for the
// configured HTTP host and port. A wildcard host (all interfaces) is probed
// and shown as the loopback address.
func DevAddresses(host, port string) (probe, url string) {
	host = strings.TrimSpace(host)
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		host = "127.0.0.1"
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	probe = net.JoinHostPort(host, port)
	return probe, "http://" + probe
}

// DevReadyMessage is the line printed once everything answers.
func DevReadyMessage(serverURL, viteURL string, vite bool) string {
	assets := "Vite is off: pages use the built assets."
	if vite {
		assets = "Vite hot reload on " + viteURL + "."
	}
	return "Ready: " + serverURL + " — " + assets + " Ctrl+C stops everything (twice: at once); Go changes need a restart."
}

// DevReadiness waits until the HTTP server accepts connections and, when
// Vite runs, until Vite has written its URL to public/hot. It is driven by
// injected functions so it is tested without a server or a real clock.
type DevReadiness struct {
	Address   string                                          // host:port of the HTTP server
	Dial      func(ctx context.Context, address string) error // nil error: the server accepted a connection
	ViteURL   func() string                                   // nil when Vite is off; "" until Vite is ready
	Every     time.Duration                                   // poll interval
	SlowAfter time.Duration                                   // first "still waiting" note, then every SlowAfter
	Now       func() time.Time
	Sleep     func(ctx context.Context, d time.Duration) bool // false when ctx ended
	Waiting   func(message string)                            // "still waiting" notes
}

// Wait polls until ready and returns Vite's URL ("" when Vite is off) and
// true, or false when ctx ends first (a child exited or Ctrl+C).
func (r DevReadiness) Wait(ctx context.Context) (string, bool) {
	start := r.Now()
	nextNote := r.SlowAfter
	server, viteURL := false, ""
	for {
		if !server {
			server = r.Dial(ctx, r.Address) == nil
		}
		if r.ViteURL != nil && viteURL == "" {
			viteURL = strings.TrimSpace(r.ViteURL())
		}
		if server && (r.ViteURL == nil || viteURL != "") {
			return viteURL, true
		}
		if elapsed := r.Now().Sub(start); r.SlowAfter > 0 && elapsed >= nextNote {
			var missing []string
			if !server {
				missing = append(missing, "the server on "+r.Address)
			}
			if r.ViteURL != nil && viteURL == "" {
				missing = append(missing, "Vite")
			}
			r.Waiting(fmt.Sprintf("Still waiting for %s (%s)…", strings.Join(missing, " and "), elapsed.Round(time.Second)))
			nextNote += r.SlowAfter
		}
		if !r.Sleep(ctx, r.Every) {
			return "", false
		}
	}
}

// TCPDial reports whether address accepts a TCP connection within a second.
func TCPDial(ctx context.Context, address string) error {
	dialer := net.Dialer{Timeout: time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return err
	}
	return conn.Close()
}

// SleepContext waits d and reports false if ctx ended first.
func SleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
