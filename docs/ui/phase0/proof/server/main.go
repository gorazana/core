// Phase-0 mechanism proof only: no application data, auth or Core production code.
package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	uidraft "example.invalid/gorazana/ui-phase0-contract"

	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
)

const count = 1000000
const csp = "default-src 'none'; script-src 'self'; style-src 'self'; style-src-attr 'none'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"

type server struct {
	db        *sql.DB
	html      []byte
	schema    json.RawMessage
	etag      string
	schemaRef uidraft.SchemaRef
	runID     string
}

type benchQuery struct {
	Cursor  int      `json:"cursor"`
	Columns []string `json:"columns"`
	Status  string   `json:"status"`
}
type benchRow struct {
	ID     int     `json:"id"`
	Name   *string `json:"name,omitempty"`
	Status *string `json:"status,omitempty"`
	Email  *string `json:"email,omitempty"`
}
type benchData struct {
	uidraft.ListData[benchRow]
	Query benchQuery `json:"query"`
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	addr := flag.String("addr", "127.0.0.1:4389", "loopback proof address")
	dbPath := flag.String("db", "data.sqlite", "synthetic SQLite fixture")
	dist := flag.String("dist", "../browser/dist", "Vite production directory")
	flag.Parse()
	db, err := sql.Open("sqlite3", "file:"+*dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	must(err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	must(seed(db))
	index, err := os.ReadFile(filepath.Join(*dist, "index.html"))
	must(err)
	// Presentation metadata is serialized exactly once, before accepting requests.
	schemaBytes, err := os.ReadFile("../contract/benchmark-schema.json")
	must(err)
	var schema json.RawMessage = schemaBytes
	var schemaObject uidraft.PageSchema
	must(json.Unmarshal(schema, &schemaObject))
	sum := sha256.Sum256(schema)
	s := &server{db: db, html: index, schema: schema, schemaRef: schemaObject.Ref, etag: `"` + hex.EncodeToString(sum[:]) + `"`, runID: os.Getenv("PHASE0_RUN_ID")}
	mux := http.NewServeMux()
	assets, err := os.ReadDir(filepath.Join(*dist, "assets"))
	must(err)
	for _, file := range assets {
		if file.IsDir() {
			continue
		}
		name := file.Name()
		raw, err := os.ReadFile(filepath.Join(*dist, "assets", name))
		must(err)
		var buf bytes.Buffer
		z := gzip.NewWriter(&buf)
		_, _ = z.Write(raw)
		must(z.Close())
		compressed := buf.Bytes()
		mux.HandleFunc("/assets/"+name, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", mime.TypeByExtension(filepath.Ext(name)))
			w.Header().Set("Vary", "Accept-Encoding")
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			body := raw
			if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				body = compressed
				w.Header().Set("Content-Encoding", "gzip")
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			_, _ = w.Write(body)
		})
	}
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("/definitions/records", s.definition)
	mux.HandleFunc("/fixture", s.fixture)
	mux.HandleFunc("/export", s.export)
	mux.HandleFunc("/", s.page)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, no-store")
		mux.ServeHTTP(w, r)
	})
	log.Printf("READY %s rows=%d go=%s GOMAXPROCS=%d schema=%s", *addr, count, runtime.Version(), runtime.GOMAXPROCS(0), s.etag)
	log.Fatal((&http.Server{Addr: *addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}).ListenAndServe())
}

func seed(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS records(tenant_id INTEGER NOT NULL,id INTEGER NOT NULL,name TEXT NOT NULL,status TEXT NOT NULL,email TEXT NOT NULL,hidden_notes TEXT NOT NULL,PRIMARY KEY(tenant_id,id)); CREATE INDEX IF NOT EXISTS records_status_keyset ON records(tenant_id,status,id)`)
	if err != nil {
		return err
	}
	var n int
	if err = db.QueryRow("SELECT count(*) FROM records WHERE tenant_id=1").Scan(&n); err != nil {
		return err
	}
	if n == count {
		return nil
	}
	if n != 0 {
		return fmt.Errorf("fixture has %d rows; use a new database instead of altering it", n)
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare("INSERT INTO records VALUES(?,?,?,?,?,?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for id := 1; id <= count; id++ {
		status := "active"
		if id%5 == 0 {
			status = "paused"
		}
		_, err = stmt.Exec(1, id, fmt.Sprintf("Record %07d", id), status, fmt.Sprintf("record%07d@example.invalid", id), "Never project this private fixture field")
		if err != nil {
			return err
		}
	}
	_, err = stmt.Exec(2, 1, "Other organization", "active", "other@example.invalid", "Isolation fixture")
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *server) query(ctx context.Context, r *http.Request) (*benchData, error) {
	cursor, err := strconv.Atoi(r.URL.Query().Get("cursor"))
	if r.URL.Query().Get("cursor") == "" {
		cursor = 0
		err = nil
	}
	if err != nil || cursor < 0 {
		return nil, fmt.Errorf("invalid cursor")
	}
	status := r.URL.Query().Get("status")
	if status != "" && status != "active" && status != "paused" && status != "missing" {
		return nil, fmt.Errorf("invalid status")
	}
	cols := []string{"name", "status", "email"}
	if q := r.URL.Query().Get("columns"); q != "" {
		cols = strings.Split(q, ",")
	}
	seen := map[string]bool{}
	for _, c := range cols {
		if (c != "name" && c != "status" && c != "email") || seen[c] {
			return nil, fmt.Errorf("invalid column")
		}
		seen[c] = true
	}
	// A synthetic fixed organization is intentional; there is no authentication adapter in this proof.
	sqlText := "SELECT id," + strings.Join(cols, ",") + " FROM records WHERE tenant_id=? AND id>?"
	args := []any{1, cursor}
	if status != "" {
		sqlText += " AND status=?"
		args = append(args, status)
	}
	sqlText += " ORDER BY id LIMIT 51"
	rows, err := s.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]benchRow, 0, 51)
	last := cursor
	for rows.Next() {
		var id int
		values := make([]string, len(cols))
		ptr := []any{&id}
		for i := range values {
			ptr = append(ptr, &values[i])
		}
		if err = rows.Scan(ptr...); err != nil {
			return nil, err
		}
		item := benchRow{ID: id}
		for i, c := range cols {
			switch c {
			case "name":
				item.Name = &values[i]
			case "status":
				item.Status = &values[i]
			case "email":
				item.Email = &values[i]
			}
		}
		list = append(list, item)
		last = id
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	total := count
	if status == "active" {
		total = 800000
	}
	if status == "paused" {
		total = 200000
	}
	if status == "missing" {
		total = 0
	}
	var next *string
	if len(list) > 50 {
		list = list[:50]
		last = list[len(list)-1].ID
		value := strconv.Itoa(last)
		next = &value
	}
	quantity := uint64(total)
	return &benchData{ListData: uidraft.ListData[benchRow]{Rows: list, Pagination: uidraft.Pagination{Mode: uidraft.CursorPaging, Limit: 50, NextCursor: next, Total: &quantity}}, Query: benchQuery{Cursor: cursor, Columns: cols, Status: status}}, nil
}

func (s *server) page(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	component := ""
	switch r.URL.Path {
	case "/bench/described":
		component = "Described"
	case "/bench/handwritten":
		component = "Handwritten"
	case "/style/cssmodules", "/style/tailwind", "/style/radix":
		component = "Styling"
	default:
		http.NotFound(w, r)
		return
	}
	props := map[string]any{}
	if component == "Styling" {
		props["variant"] = strings.TrimPrefix(r.URL.Path, "/style/")
	} else {
		data, err := s.query(r.Context(), r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		props["data"] = uidraft.DataResponse[*benchData]{SchemaRef: s.schemaRef, Data: data, Controls: uidraft.Controls{Revision: "fixture-no-auth-no-actions", Page: []uidraft.ActionControl{}, Bulk: []uidraft.ActionControl{}, Fields: []uidraft.FieldAccess{}, Records: []uidraft.RecordControls{}}, FieldErrors: []uidraft.FieldError{}}
		partial := r.Header.Get("X-Inertia") == "true" && r.Header.Get("X-Inertia-Partial-Component") == component && r.Header.Get("X-Inertia-Partial-Data") == "data"
		if !partial {
			props["definitionETag"] = s.etag
			if component == "Described" && r.Header.Get("X-Gorazana-Schema-ETag") != s.etag {
				props["definition"] = s.schema
			}
		}
	}
	payload, err := json.Marshal(map[string]any{"component": component, "props": props, "url": r.URL.RequestURI(), "version": "phase0-v1", "clearHistory": false, "encryptHistory": false})
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Vary", "X-Inertia, X-Inertia-Partial-Component, X-Inertia-Partial-Data, X-Gorazana-Schema-ETag, Accept-Encoding")
	w.Header().Set("X-Gorazana-Schema-ETag", s.etag)
	if r.Header.Get("X-Inertia") == "true" {
		w.Header().Set("X-Inertia", "true")
		w.Header().Set("Content-Type", "application/json")
	} else {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// Inertia 3 reads a non-executable JSON script, not a data-page attribute.
		// Keep encoding/json's default HTML escaping so data cannot close the script.
		payload = bytes.Replace(s.html, []byte("__PAGE__"), payload, 1)
	}
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		var buf bytes.Buffer
		z := gzip.NewWriter(&buf)
		_, _ = z.Write(payload)
		_ = z.Close()
		payload = buf.Bytes()
		w.Header().Set("Content-Encoding", "gzip")
	}
	w.Header().Set("Server-Timing", fmt.Sprintf("app;dur=%.4f", float64(time.Since(start).Nanoseconds())/1e6))
	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	_, _ = w.Write(payload)
}

func (s *server) definition(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("ETag", s.etag)
	w.Header().Set("Cache-Control", "private, max-age=0, must-revalidate")
	if r.Header.Get("If-None-Match") == s.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(s.schema)
}

func (s *server) fixture(w http.ResponseWriter, r *http.Request) {
	plans := map[string][]string{}
	for key, q := range map[string]string{"deep": "SELECT id,name,status,email FROM records WHERE tenant_id=1 AND id>900000 ORDER BY id LIMIT 51", "filtered": "SELECT id,name,status,email FROM records WHERE tenant_id=1 AND status='paused' AND id>900000 ORDER BY id LIMIT 51"} {
		rows, err := s.db.Query("EXPLAIN QUERY PLAN " + q)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		for rows.Next() {
			var a, b, c int
			var detail string
			_ = rows.Scan(&a, &b, &c, &detail)
			plans[key] = append(plans[key], detail)
		}
		rows.Close()
	}
	var total, other int
	_ = s.db.QueryRow("SELECT count(*) FROM records WHERE tenant_id=1").Scan(&total)
	_ = s.db.QueryRow("SELECT count(*) FROM records WHERE tenant_id=2").Scan(&other)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"count": total, "isolationFixtureCount": other, "plans": plans, "go": runtime.Version(), "gomaxprocs": runtime.GOMAXPROCS(0), "schemaBuilds": 1, "schemaETag": s.etag, "runID": s.runID})
}

// Stream directly from the query; the proof never materializes an entire export.
func (s *server) export(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), "SELECT id,name,status FROM records WHERE tenant_id=1 ORDER BY id")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="records.csv"`)
	writer := csv.NewWriter(w)
	_ = writer.Write([]string{"id", "name", "status"})
	for rows.Next() {
		var id, name, status string
		if err = rows.Scan(&id, &name, &status); err != nil {
			return
		}
		if writer.Write([]string{id, name, status}) != nil {
			return
		}
		writer.Flush()
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		if r.Context().Err() != nil {
			return
		}
	}
	writer.Flush()
	if err = writer.Error(); err != nil && err != io.EOF {
		log.Print(err)
	}
}
