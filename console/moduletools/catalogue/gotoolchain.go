package catalogue

import (
	"bytes"
	"context"
	"fmt"
	"go/version"
	"os"
	"regexp"
	"strings"
)

// The runtime/tooling boundary keeps this package from importing
// internal/goenv, so these helpers mirror its Toolchain and ExplainFailure for
// the catalogue's own Go children.

// catalogueToolchain returns the GOTOOLCHAIN entry for a catalogue child in
// dir. It pins the toolchain the user's own selection (PATH, GOTOOLCHAIN and
// the module's go/toolchain lines) runs there, so a go1.26.0 on PATH that
// switches to go1.26.11 is honoured while the child never switches again.
// The probe shares the child's process lifecycle. When the selection fails it
// returns GOTOOLCHAIN=local and the child reports Go's own failure.
func catalogueToolchain(ctx context.Context, dir string) string {
	cmd := newCatalogueChild(ctx, "env", "GOVERSION")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GIT_TERMINAL_PROMPT=0")
	stdout := goTail{limit: 4 << 10}
	cmd.Stdout, cmd.Stderr = &stdout, &goTail{limit: 4 << 10}
	if runCatalogueChild(cmd) != nil {
		return "GOTOOLCHAIN=local"
	}
	selected := strings.TrimSpace(stdout.String())
	// Experiment builds ("go1.26.11 X:...") are always the local toolchain.
	if !strings.HasPrefix(selected, "go1.") || !version.IsValid(selected) {
		return "GOTOOLCHAIN=local"
	}
	return "GOTOOLCHAIN=" + selected
}

var (
	goRequires       = regexp.MustCompile(`requires go >= ([0-9A-Za-z.]+) \(running go ([0-9A-Za-z.]+); GOTOOLCHAIN=([0-9A-Za-z.+]+)\)`)
	goToolchainFetch = regexp.MustCompile(`download (go[0-9A-Za-z.]+)(?: for [a-z0-9]+/[a-z0-9]+)?: `)
)

// explainGoFailure maps a known Go failure to a fixed explanation. Go's output
// can quote go.mod lines, GOFLAGS or proxy credentials, so only validated
// version numbers and toolchain modes are echoed; "" means unrecognised.
func explainGoFailure(stderr []byte) string {
	text := string(stderr)
	if m := goRequires.FindStringSubmatch(text); m != nil && version.IsValid("go"+m[1]) && version.IsValid("go"+m[2]) {
		return fmt.Sprintf("this application requires Go %s but the selected go command is Go %s and GOTOOLCHAIN=%s prevents switching; install Go %s or newer and place it first on PATH, or run go env -u GOTOOLCHAIN and unset GOTOOLCHAIN so Go downloads it automatically", m[1], m[2], m[3], m[1])
	}
	if m := goToolchainFetch.FindStringSubmatch(text); m != nil && version.IsValid(m[1]) {
		return fmt.Sprintf("Go could not download the %s toolchain this application requires; check network access to the Go module proxy (GOPROXY), or install Go %s and place it first on PATH", m[1], strings.TrimPrefix(m[1], "go"))
	}
	switch {
	case strings.Contains(text, "missing go.sum entry"):
		return "the application's go.sum lacks checksums for a selected module; run go mod download in the application directory, then retry"
	case strings.Contains(text, "not a known dependency"):
		return "the application's go.mod does not require the selected module"
	case strings.Contains(text, "unknown revision"):
		return "a version required by the application's go.mod does not exist at its source; check go.mod for an unpublished version"
	case strings.Contains(text, "terminal prompts disabled"), strings.Contains(text, "could not read Username"), strings.Contains(text, "Permission denied (publickey)"), strings.Contains(text, " 401 "), strings.Contains(text, " 403 "):
		return "Go could not authenticate to a private module source; configure GOPRIVATE and Git credentials, then retry"
	case strings.Contains(text, "no such host"), strings.Contains(text, "dial tcp"), strings.Contains(text, "i/o timeout"), strings.Contains(text, "connection refused"), strings.Contains(text, "TLS handshake timeout"), strings.Contains(text, "proxyconnect"):
		return "Go could not reach a module source; check the network connection, GOPROXY and any HTTPS proxy, then retry"
	}
	return ""
}

// goTail keeps at most limit trailing bytes of a child's output.
type goTail struct {
	bytes.Buffer
	limit int
}

func (b *goTail) Write(p []byte) (int, error) {
	n := len(p)
	if len(p) > b.limit {
		p = p[len(p)-b.limit:]
	}
	if over := b.Len() + len(p) - b.limit; over > 0 {
		b.Next(over)
	}
	b.Buffer.Write(p)
	return n, nil
}
