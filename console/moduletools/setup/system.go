package setup

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// System is the real Host: it works on the checkout at Root.
type System struct {
	Root string
	// Artisan is the command prefix that runs an artisan command, e.g. the
	// running binary plus "artisan", or go run . artisan. Defaults to the
	// running executable.
	Artisan []string
	// Timeout bounds each connection test (default 5s).
	Timeout time.Duration
	// Sync regenerates the frontend module configuration (default
	// SyncModules: npm run modules:sync).
	Sync func(root string) error
	// Secrets are masked in the command log besides the secret .env values.
	Secrets []string
}

func (s System) sync() error {
	if s.Sync != nil {
		return s.Sync(s.Root)
	}
	return SyncModules(s.Root)
}

func (s System) env() EnvFile {
	return EnvFile{Path: filepath.Join(s.Root, ".env"), Example: filepath.Join(s.Root, ".env.example")}
}

func (s System) timeout() time.Duration {
	if s.Timeout > 0 {
		return s.Timeout
	}
	return 5 * time.Second
}

// toolPath is PATH plus $(go env GOPATH)/bin, where go install puts tygo.
func (s System) toolPath(ctx context.Context) string {
	path := os.Getenv("PATH")
	if gopath, err := s.output(ctx, "go", "env", "GOPATH"); err == nil && gopath != "" {
		for _, dir := range filepath.SplitList(gopath) {
			path += string(os.PathListSeparator) + filepath.Join(dir, "bin")
		}
	}
	return path
}

// tygo reports whether npm run types can find tygo.
func (s System) tygo(ctx context.Context) bool {
	for _, dir := range filepath.SplitList(s.toolPath(ctx)) {
		for _, name := range []string{"tygo", "tygo.exe"} {
			if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
				return true
			}
		}
	}
	return false
}

func (s System) output(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = s.Root
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

var goDirective = regexp.MustCompile(`(?m)^go\s+(\S+)\s*$`)
var originOwner = regexp.MustCompile(`github\.com[:/]([A-Za-z0-9-]+)/`)

// Probe gathers the preflight facts. It never writes.
func (s System) Probe(ctx context.Context) Facts {
	f := Facts{GoVersion: runtime.Version()}
	if v, err := s.output(ctx, "go", "env", "GOVERSION"); err == nil && v != "" {
		f.GoVersion = v
	}
	f.GoVersion = strings.TrimPrefix(f.GoVersion, "go")
	if mod, err := os.ReadFile(filepath.Join(s.Root, "go.mod")); err == nil {
		if m := goDirective.FindSubmatch(mod); m != nil {
			f.GoRequired = string(m[1])
		}
	}
	f.Module, _ = CurrentModule(s.Root)
	if v, err := s.output(ctx, "node", "--version"); err == nil {
		f.NodeVersion = strings.TrimPrefix(v, "v")
	}
	if v, err := s.output(ctx, "npm", "--version"); err == nil {
		f.NpmVersion = v
	}
	f.Tygo = s.tygo(ctx)
	if out, err := s.output(ctx, "git", "status", "--porcelain", "--untracked-files=all", "--ignore-submodules=none"); err == nil {
		f.Git, f.GitClean = true, out == ""
		if origin, err := s.output(ctx, "git", "remote", "get-url", "origin"); err == nil {
			if m := originOwner.FindStringSubmatch(origin); m != nil {
				f.Owner = strings.ToLower(m[1])
			}
		}
	}
	env := s.env()
	f.EnvExists = env.Exists()
	f.Values, _ = env.Read()
	f.KeySet = len(f.Values["APP_KEY"]) == 32
	if report, err := PlanCleanup(s.Root); err != nil || !report.Empty() {
		f.StarterFiles = true // an error is reported when the cleanup runs
	}
	return f
}

// EnsureEnv creates .env from .env.example and generates APP_KEY.
func (s System) EnsureEnv(context.Context) (bool, error) { return s.env().Ensure() }

// PlanEnv reports what WriteEnv would change.
func (s System) PlanEnv(values []EnvValue) ([]EnvChange, error) { return s.env().Plan(values) }

// WriteEnv sets values in .env, keeping comments and unrelated keys.
func (s System) WriteEnv(_ context.Context, values []EnvValue) error { return s.env().Set(values) }

// TestDatabase opens and closes one connection (PostgreSQL), or checks that
// the SQLite file's directory exists or can be created (no file is written).
func (s System) TestDatabase(ctx context.Context, db Database) error {
	if db.Driver != "postgres" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout())
	defer cancel()
	conn, err := pgx.Connect(ctx, pgURL(db, db.Name)) // the SSL mode the application uses
	if err != nil {
		return friendly(err)
	}
	defer conn.Close(context.Background())
	return conn.Ping(ctx)
}

// friendly drops the connection string pgx may echo.
func friendly(err error) error {
	msg := err.Error()
	if i := strings.Index(msg, "): "); i >= 0 && strings.Contains(msg[:i], "failed to connect to") {
		msg = msg[i+3:]
	}
	return errors.New(msg)
}

// TestRedis sends PING and reads the answer.
func (s System) TestRedis(ctx context.Context, host, port string) error {
	conn, err := s.dial(ctx, host, port)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("PING\r\n")); err != nil {
		return err
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return err
	}
	switch {
	case strings.HasPrefix(line, "+PONG"):
		return nil
	case strings.HasPrefix(line, "-NOAUTH"):
		return errors.New(text("env.redis.auth"))
	}
	return fmt.Errorf("unexpected answer %q", strings.TrimSpace(line))
}

// TestMail reads the SMTP greeting (implicit TLS on 465) and says QUIT; no
// mail is sent.
func (s System) TestMail(ctx context.Context, host, port string) error {
	conn, err := s.dial(ctx, host, port)
	if err != nil {
		return err
	}
	defer conn.Close()
	if port == "465" {
		secure := tls.Client(conn, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
		if err := secure.HandshakeContext(ctx); err != nil {
			return err
		}
		conn = secure
	}
	greeting, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(greeting, "220") {
		return fmt.Errorf("unexpected greeting %q", strings.TrimSpace(greeting))
	}
	_, _ = conn.Write([]byte("QUIT\r\n"))
	return nil
}

func (s System) dial(ctx context.Context, host, port string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout())
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(s.timeout()))
	return conn, nil
}

// PlanRename reports what the rename would change, without writing.
func (s System) PlanRename(o Options) (Report, error) { return Plan(s.Root, o) }

// Rename runs Init and regenerates the frontend module configuration.
func (s System) Rename(_ context.Context, o Options) (Report, error) {
	report, err := Init(s.Root, o)
	if err != nil {
		return report, err
	}
	return report, s.sync()
}

// PlanCleanup reports what Cleanup would remove, without writing.
func (s System) PlanCleanup() (CleanupReport, error) { return PlanCleanup(s.Root) }

// Cleanup removes the starter-only files (starter-only.txt), then
// regenerates the frontend module configuration: a removed directory may
// have been a discovered module (modules/fixtures/a06fixture), and the
// wizard's rename, which also syncs, runs before the cleanup or not at all.
func (s System) Cleanup(context.Context) (CleanupReport, error) {
	report, err := Cleanup(s.Root)
	if err != nil || len(report.Removed) == 0 {
		return report, err
	}
	return report, s.sync()
}

// Run executes a command in the project root. The error carries the
// command's output so a failure can be explained.
func (s System) Run(ctx context.Context, c Command) error {
	args := c.Args
	if c.Artisan {
		prefix := s.Artisan
		if len(prefix) == 0 && c.Rebuild {
			prefix = rebuildPrefix
		}
		if len(prefix) == 0 {
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			prefix = []string{exe, "artisan"}
		}
		args = append(append([]string{}, prefix...), args...)
	}
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = s.Root
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.Env = append(os.Environ(), "NO_COLOR=1", "PATH="+s.toolPath(ctx))
	started := time.Now()
	err := cmd.Run()
	s.log(c.String(), out.Bytes(), err, time.Since(started))
	if err != nil {
		detail := strings.TrimSpace(stripANSI(out.String()))
		if detail == "" {
			return err
		}
		return fmt.Errorf("%w\n%s", err, detail)
	}
	return nil
}

// LogPath is where the wizard's commands write their output, relative to
// the project root (storage/ is ignored by Git). The screen shows one line
// per step; the log keeps everything, for a failure.
const LogPath = "storage/logs/starter-init.log"

// LogFile is LogPath.
func (s System) LogFile() string { return LogPath }

// log appends one command's output to LogPath; a log that cannot be
// written never fails the command.
func (s System) log(command string, out []byte, err error, took time.Duration) {
	file := filepath.Join(s.Root, filepath.FromSlash(LogPath))
	if os.MkdirAll(filepath.Dir(file), 0o755) != nil {
		return
	}
	f, ferr := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if ferr != nil {
		return
	}
	defer f.Close()
	status := "ok"
	if err != nil {
		status = err.Error()
	}
	redact := s.redactor()
	fmt.Fprintf(f, "==> %s  $ %s\n%s\n<== %s after %s\n\n", time.Now().Format(time.DateTime), redact(command),
		redact(strings.TrimRight(stripANSI(string(out)), "\n")), redact(status), took.Round(time.Millisecond))
}

// secretKey matches the .env keys whose values never reach the log.
var secretKey = regexp.MustCompile(`(KEY|PASSWORD|SECRET|TOKEN)`)

// redactor masks, as the screen does, every secret the log could echo: the
// values of secret .env keys (APP_KEY, DB_PASSWORD, AUTH_SEED_PASSWORD,
// MAIL_PASSWORD, …) and the wizard's own Secrets.
func (s System) redactor() func(string) string {
	secrets := append([]string(nil), s.Secrets...)
	if values, err := s.env().Read(); err == nil {
		for key, value := range values {
			if secretKey.MatchString(key) {
				secrets = append(secrets, value)
			}
		}
	}
	return func(text string) string {
		for _, secret := range secrets {
			if len(secret) >= 4 {
				text = strings.ReplaceAll(text, secret, "••••")
			}
		}
		return text
	}
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

func stripANSI(s string) string { return ansi.ReplaceAllString(s, "") }

// FreshCheckout reports whether root has no .env and the process has no
// APP_ENV: a clone on which starter:init may run although Goravel's
// configuration defaults to production.
func FreshCheckout(root string) bool {
	if _, set := os.LookupEnv("APP_ENV"); set {
		return false
	}
	_, err := os.Stat(filepath.Join(root, ".env"))
	return errors.Is(err, os.ErrNotExist)
}
