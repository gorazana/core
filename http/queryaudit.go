package http

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/facades"
)

// QueryAuditRequested reports whether the development-only query audit is
// configured (DB_QUERY_AUDIT=true) outside production. It turns statement
// recording on for the process as a side effect, so call it once at boot.
func QueryAuditRequested() bool {
	app := facades.App()
	if app == nil {
		return false
	}
	config := app.MakeConfig()
	if config == nil || !config.GetBool("database.query_audit", false) || config.GetString("app.env") == "production" {
		return false
	}
	database.EnableQueryAudit(true)
	return true
}

// QueryAudit counts each request's SQL statements (development only, see
// config database.query_audit) and appends one JSON line per request to the
// configured file: method, host, path, status, duration, statements,
// duplicates (same SQL and arguments), repeated shapes (loops) and the most
// frequent shapes.
func QueryAudit() contractshttp.Middleware { return &queryAudit{} }

type queryAudit struct{}

func (*queryAudit) Signature() string { return "core.query_audit" }

// QueryAuditEntry is one line of the query audit file.
type QueryAuditEntry struct {
	Method     string  `json:"method"`
	Host       string  `json:"host"`
	Path       string  `json:"path"`
	Status     int     `json:"status"`
	Inertia    bool    `json:"inertia,omitempty"`
	DurationMS float64 `json:"ms"`
	database.QueryReport
}

var queryAuditFile struct {
	sync.Mutex
	path string
}

func (*queryAudit) Handle(ctx contractshttp.Context) {
	if !database.QueryAuditEnabled() {
		ctx.Request().Next()
		return
	}
	counter := database.NewQueryCounter()
	ctx.WithValue(database.QueryCounterKey(), counter)
	started := time.Now()
	ctx.Request().Next()
	entry := QueryAuditEntry{
		Method:      ctx.Request().Method(),
		Host:        ctx.Request().Host(),
		Path:        ctx.Request().Path(),
		Status:      ctx.Response().Origin().Status(),
		Inertia:     ctx.Request().Header("X-Inertia") != "",
		DurationMS:  float64(time.Since(started).Microseconds()) / 1000,
		QueryReport: counter.Report(),
	}
	writeQueryAudit(entry)
}

func writeQueryAudit(entry QueryAuditEntry) {
	line, err := json.Marshal(entry)
	if err != nil {
		return
	}
	queryAuditFile.Lock()
	defer queryAuditFile.Unlock()
	if queryAuditFile.path == "" {
		path := "storage/logs/query-audit.jsonl"
		if app := facades.App(); app != nil {
			if config := app.MakeConfig(); config != nil {
				path = config.GetString("database.query_audit_file", path)
			}
		}
		queryAuditFile.path = path
	}
	_ = os.MkdirAll(filepath.Dir(queryAuditFile.path), 0o755)
	file, err := os.OpenFile(queryAuditFile.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = file.Write(append(line, '\n'))
}
