package goenv

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"go/version"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// selectionTimeout bounds one toolchain resolution. Go may download the
// toolchain a module requires the first time it is selected.
const selectionTimeout = 5 * time.Minute

var selections sync.Map // selectionKey -> resolved GOVERSION

// Selection resolves the Go toolchain the user's own Go selection runs in
// dir: the go command on PATH, GOTOOLCHAIN (environment or go env -w) and the
// module's go and toolchain lines, exactly as an interactive go command in
// that directory would. It fails, naming the found and required versions and
// the fix, when that toolchain cannot be selected or is older than MinimumGo.
// Run it before the first Go subprocess of an application operation.
func Selection(ctx context.Context, dir string) (string, error) {
	key := selectionKey(dir)
	if cached, ok := selections.Load(key); ok {
		return cached.(string), nil
	}
	ctx, cancel := context.WithTimeout(ctx, selectionTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "env", "GOVERSION")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GIT_TERMINAL_PROMPT=0")
	stdout := &Tail{Limit: 4 << 10}
	stderr := &Tail{Limit: 64 << 10}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	// A descendant that keeps the pipes open cannot outlive cancellation.
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("selecting the Go toolchain: %w", ctx.Err())
		}
		var missing *exec.Error
		if errors.As(err, &missing) {
			return "", fmt.Errorf("go was not found on PATH; install Go %s or newer from https://go.dev/dl/ and place its bin directory first on PATH", minimumNumber())
		}
		if explained := ExplainFailure(stderr.Bytes()); explained != "" {
			return "", errors.New(explained)
		}
		return "", fmt.Errorf("cannot select the Go toolchain for this application: %w; run go version in the application directory to see Go's diagnostic", err)
	}
	found := strings.TrimSpace(stdout.String())
	if !SupportedGo(found) {
		return "", fmt.Errorf("this application needs Go %s or newer, but the Go toolchain selected in it is %q; install Go %s or newer and place it first on PATH, or run go env -u GOTOOLCHAIN and unset GOTOOLCHAIN so Go selects it automatically", minimumNumber(), found, minimumNumber())
	}
	selections.Store(key, found)
	return found, nil
}

// Toolchain returns the GOTOOLCHAIN entry for a child Go command in dir. It
// pins the toolchain Selection resolves, so the user's selection is honoured
// (a go1.26.0 on PATH that switches to go1.26.11 runs go1.26.11) while a child
// still never switches again mid-operation: go get cannot raise the go line
// and silently change toolchains. When no supported toolchain is selected it
// returns GOTOOLCHAIN=local; callers report that through Selection first.
func Toolchain(ctx context.Context, dir string) string {
	selected, err := Selection(ctx, dir)
	name, _, _ := strings.Cut(selected, " ")
	if err != nil || name != selected {
		// Experiment builds are always the local toolchain.
		return "GOTOOLCHAIN=local"
	}
	return "GOTOOLCHAIN=" + name
}

func selectionKey(dir string) string {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		absolute = dir
	}
	digest := sha256.New()
	for _, name := range []string{"PATH", "GOTOOLCHAIN", "GOENV", "GOROOT", "GOFLAGS"} {
		fmt.Fprintf(digest, "%s=%s\x00", name, os.Getenv(name))
	}
	fmt.Fprintf(digest, "%s\x00", absolute)
	if data, err := os.ReadFile(filepath.Join(absolute, "go.mod")); err == nil {
		digest.Write(data)
	}
	return string(digest.Sum(nil))
}

func minimumNumber() string { return strings.TrimPrefix(MinimumGo, "go") }

var (
	requiresGo     = regexp.MustCompile(`requires go >= ([0-9A-Za-z.]+) \(running go ([0-9A-Za-z.]+); GOTOOLCHAIN=([0-9A-Za-z.+]+)\)`)
	toolchainFetch = regexp.MustCompile(`download (go[0-9A-Za-z.]+)(?: for [a-z0-9]+/[a-z0-9]+)?: `)
)

// ExplainFailure maps a known Go command failure to a fixed explanation
// without repeating Go's output. Go's diagnostics can quote go.mod lines,
// GOFLAGS, proxy URLs or credentials, so only validated version numbers and
// toolchain modes are echoed. It returns "" for an unrecognised failure.
func ExplainFailure(stderr []byte) string {
	text := string(stderr)
	if m := requiresGo.FindStringSubmatch(text); m != nil && version.IsValid("go"+m[1]) && version.IsValid("go"+m[2]) {
		return fmt.Sprintf("this application requires Go %s but the selected go command is Go %s and GOTOOLCHAIN=%s prevents switching; install Go %s or newer and place it first on PATH, or run go env -u GOTOOLCHAIN and unset GOTOOLCHAIN so Go downloads it automatically", m[1], m[2], m[3], m[1])
	}
	if m := toolchainFetch.FindStringSubmatch(text); m != nil && version.IsValid(m[1]) {
		return fmt.Sprintf("Go could not download the %s toolchain this application requires; check network access to the Go module proxy (GOPROXY), or install Go %s and place it first on PATH", m[1], strings.TrimPrefix(m[1], "go"))
	}
	switch {
	case strings.Contains(text, "missing go.sum entry"):
		return "the application's go.sum lacks checksums for a selected module; run go mod download in the application directory, then retry"
	case strings.Contains(text, "not a known dependency"):
		return "the application's go.mod does not require the selected module; run gorazana add for the package, then retry"
	case strings.Contains(text, "unknown revision"):
		return "a version required by the application's go.mod does not exist at its source; check go.mod for an unpublished version"
	case strings.Contains(text, "terminal prompts disabled"), strings.Contains(text, "could not read Username"), strings.Contains(text, "Permission denied (publickey)"), strings.Contains(text, " 401 "), strings.Contains(text, " 403 "):
		return "Go could not authenticate to a private module source; configure GOPRIVATE and Git credentials (gorazana doctor shows the fix), then retry"
	case strings.Contains(text, "no such host"), strings.Contains(text, "dial tcp"), strings.Contains(text, "i/o timeout"), strings.Contains(text, "connection refused"), strings.Contains(text, "TLS handshake timeout"), strings.Contains(text, "proxyconnect"):
		return "Go could not reach a module source; check the network connection, GOPROXY and any HTTPS proxy, then retry"
	}
	return ""
}

// Tail keeps at most Limit trailing bytes of a child's output, so a failure
// can be classified with ExplainFailure without unbounded memory.
type Tail struct {
	bytes.Buffer
	Limit int
}

func (b *Tail) Write(p []byte) (int, error) {
	n := len(p)
	if len(p) > b.Limit {
		p = p[len(p)-b.Limit:]
	}
	if over := b.Len() + len(p) - b.Limit; over > 0 {
		b.Next(over)
	}
	b.Buffer.Write(p)
	return n, nil
}
