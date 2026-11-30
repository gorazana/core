package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	nethttp "net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"
	frameworkhttp "github.com/goravel/framework/http"
)

// ServerTimeouts are the HTTP server's connection timeouts (PERF-F13,
// PA-22). Goravel's Gin driver builds its http.Server with none, so one slow
// client could hold a connection (and its goroutine) open indefinitely by
// sending headers byte by byte or by keeping an idle keep-alive open. Zero
// turns a timeout off.
type ServerTimeouts struct {
	ReadHeader time.Duration // headers of one request
	Read       time.Duration // the whole request, body included
	Write      time.Duration // from the end of the request headers to the end of the response
	Idle       time.Duration // a keep-alive connection between requests
}

// Default server timeouts. Read and write stay off: uploads and downloads
// (backups, exports) may take longer than any fixed bound, and the
// request's own limit (HTTP_REQUEST_TIMEOUT) already ends handlers.
const (
	DefaultReadHeaderTimeout = 10 * time.Second
	DefaultIdleTimeout       = 120 * time.Second
)

// ServerTimeoutsFrom reads http.server.{read_header,read,write,idle}_timeout
// in seconds. A value that does not parse or is negative gives the default.
func ServerTimeoutsFrom(cfg config.Config) ServerTimeouts {
	seconds := func(key string, fallback time.Duration) time.Duration {
		value := strings.TrimSpace(fmt.Sprint(cfg.Get("http.server."+key, int(fallback/time.Second))))
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			return fallback
		}
		return time.Duration(n) * time.Second
	}
	return ServerTimeouts{
		ReadHeader: seconds("read_header_timeout", DefaultReadHeaderTimeout),
		Read:       seconds("read_timeout", 0),
		Write:      seconds("write_timeout", 0),
		Idle:       seconds("idle_timeout", DefaultIdleTimeout),
	}
}

// ServiceProvider is Goravel's HTTP service provider with a runner that
// applies ServerTimeouts. Registration and boot are Goravel's; the runner
// keeps the "goravel:http" signature, so app.disabled_runners still selects
// it.
type ServiceProvider struct{ frameworkhttp.ServiceProvider }

// Relationship corrects Goravel v1.18.0's HTTP declaration: only the view
// provider registers goravel.view. Its remaining relationship metadata stays
// with the inherited provider, as do Register and Boot.
func (p *ServiceProvider) Relationship() binding.Relationship {
	relationship := p.ServiceProvider.Relationship()
	relationship.Bindings = []string{binding.Http, binding.RateLimiter}
	return relationship
}

func (p *ServiceProvider) Runners(app foundation.Application) []foundation.Runner {
	settings := serverSettings(app.MakeConfig())
	handler, err := Handler(app)
	if err != nil && !errors.Is(err, errRouterUnavailable) {
		panic(err)
	}
	return []foundation.Runner{&ServerRunner{settings: settings, handler: handler}}
}

var errRouterUnavailable = errors.New("application HTTP router is unavailable")

// Handler returns the same decorated router used by the web server, without
// creating a listener. The application must have completed Create first.
// Embedded callers retain normal routing, middleware, query parsing and Core's
// safe failure pages. Request cancellation remains the caller's responsibility.
func Handler(app foundation.Application) (nethttp.Handler, error) {
	if app == nil {
		return nil, errors.New("HTTP handler requires an application")
	}
	router := app.MakeRoute()
	if router == nil {
		return nil, errRouterUnavailable
	}
	cfg := app.MakeConfig()
	if cfg == nil {
		return nil, errors.New("HTTP handler requires application configuration")
	}
	var warning func(string, ...any)
	if logger := app.MakeLog(); logger != nil {
		warning = logger.Warningf
	}
	return nethttp.AllowQuerySemicolons(friendlyFailures(router, cfg.GetString("app.name", "Starter"), warning)), nil
}

// ServerSettings is what the runner needs from the configuration.
type ServerSettings struct {
	Enabled          bool // http.default is set
	Host, Port       string
	TLSHost, TLSPort string
	Cert, Key        string
	HeaderBytes      int
	Timeouts         ServerTimeouts
	URL              string // APP_URL, for the secure-context warning
	Product          string
}

func serverSettings(cfg config.Config) ServerSettings {
	driver := cfg.GetString("http.default")
	return ServerSettings{
		Enabled: driver != "", Host: cfg.GetString("http.host"), Port: cfg.GetString("http.port"),
		TLSHost: cfg.GetString("http.tls.host"), TLSPort: cfg.GetString("http.tls.port"),
		Cert: cfg.GetString("http.tls.ssl.cert"), Key: cfg.GetString("http.tls.ssl.key"),
		HeaderBytes: cfg.GetInt(fmt.Sprintf("http.drivers.%s.header_limit", driver), 4096) << 10,
		Timeouts:    ServerTimeoutsFrom(cfg),
		URL:         cfg.GetString("http.url"),
		Product:     cfg.GetString("app.name", "Starter"),
	}
}

// ServerRunner serves the router like Goravel's HTTP runner (TLS first when
// configured, then plain HTTP on another port) with ServerTimeouts.
type ServerRunner struct {
	settings ServerSettings
	handler  nethttp.Handler

	mu       sync.Mutex
	servers  []*nethttp.Server
	stopped  bool
	listened chan net.Addr // test hook: each listener's address
}

// NewServerRunner serves handler; a nil route (no HTTP driver) never runs.
func NewServerRunner(settings ServerSettings, handler nethttp.Handler) *ServerRunner {
	if handler != nil {
		handler = nethttp.AllowQuerySemicolons(handler)
	}
	return &ServerRunner{settings: settings, handler: handler}
}

func (r *ServerRunner) Signature() string { return "goravel:http" }

func (r *ServerRunner) ShouldRun() bool { return r.handler != nil && r.settings.Enabled }

func (r *ServerRunner) Run() error {
	s := r.settings
	tls := s.TLSHost != "" && s.TLSPort != "" && s.Cert != "" && s.Key != ""
	if tls {
		if err := r.serve(net.JoinHostPort(s.TLSHost, s.TLSPort), true); err != nil {
			return err
		}
	}
	if s.Host != "" && s.Port != "" && (!tls || s.Port != s.TLSPort) {
		return r.serve(net.JoinHostPort(s.Host, s.Port), false)
	}
	return nil
}

func (r *ServerRunner) server() *nethttp.Server {
	t := r.settings.Timeouts
	return &nethttp.Server{
		Handler:           r.handler,
		MaxHeaderBytes:    r.settings.HeaderBytes,
		ReadHeaderTimeout: t.ReadHeader,
		ReadTimeout:       t.Read,
		WriteTimeout:      t.Write,
		IdleTimeout:       t.Idle,
	}
}

func (r *ServerRunner) serve(address string, tls bool) error {
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return nil
	}
	server := r.server()
	r.servers = append(r.servers, server)
	r.mu.Unlock()
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	if r.listened != nil {
		r.listened <- listener.Addr()
	}
	scheme := "http"
	if tls {
		scheme = "https"
	}
	fmt.Printf("[%s] Listening on: %s://%s\n", strings.ToUpper(scheme), scheme, listener.Addr())
	if warning := InsecureContextWarning(r.settings.URL); warning != "" {
		fmt.Println(warning)
	}
	if tls {
		err = server.ServeTLS(listener, r.settings.Cert, r.settings.Key)
	} else {
		err = server.Serve(listener)
	}
	if errors.Is(err, nethttp.ErrServerClosed) {
		return nil
	}
	return err
}

func (r *ServerRunner) Shutdown() error {
	r.mu.Lock()
	r.stopped = true
	servers := append([]*nethttp.Server(nil), r.servers...)
	r.mu.Unlock()
	var errs []error
	for _, server := range servers {
		errs = append(errs, server.Shutdown(context.Background()))
	}
	return errors.Join(errs...)
}

// InsecureContextWarning explains, at start-up, why sign-in cannot work when
// the configured address is plain HTTP on a host other than localhost
// (PA-23): signed-in pages encrypt their browser history, which browsers
// allow only in a secure context (HTTPS, or localhost), so sign-in would stay
// on "Signing in…". The page itself says so with the core catalogue's
// secure_context_required text. Empty when the address is fine.
func InsecureContextWarning(appURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(appURL))
	if err != nil || parsed.Scheme != "http" {
		return ""
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return ""
	}
	return fmt.Sprintf("[HTTP] Warning: APP_URL %s is plain HTTP on a host other than localhost. Browsers allow the encrypted page history of signed-in pages only over HTTPS or on localhost, so sign-in will not complete there. Serve it over HTTPS (or a TLS proxy) and set APP_URL to https://.", parsed.Redacted())
}
