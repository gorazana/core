package inspection

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	singleStoreSharedPostgresSchema    = "diagnostic_data"
	singleStoreSharedPostgresHistory   = "migration_log"
	singleStoreSharedPostgresSignature = "v1'; SELECT private_signature --"
	singleStoreSharedPostgresSecret    = "synthetic-shared-doctor-password"
)

// This protocol test runs the real pgx connection and public inspector against
// an isolated local wire peer. It checks the request, bindings, transaction and
// published observations; it does not claim real PostgreSQL engine acceptance.
func TestSingleStoreSharedPostgres(t *testing.T) {
	for _, tc := range []struct {
		name, failure string
		history       bool
	}{
		{name: "mixed request uses one default connection", history: true},
		{name: "missing configured history is empty", history: false},
		{name: "connection failure clears both observations", failure: "connection", history: true},
		{name: "metadata failure clears both observations", failure: "metadata", history: true},
		{name: "history failure clears both observations", failure: "history", history: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			singleStoreTestEnvironment(t)
			for _, key := range []string{"PGHOST", "PGPORT", "PGDATABASE", "PGUSER", "PGPASSWORD", "PGSSLMODE", "PGAPPNAME", "PGCONNECT_TIMEOUT"} {
				t.Setenv(key, "")
				if err := os.Unsetenv(key); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PGPASSFILE", filepath.Join(t.TempDir(), "absent.pgpass"))
			probe := newSingleStoreSharedPostgresProbe(t, tc.history, tc.failure)
			singleStoreSharedPostgresConfiguration(t, probe.listener.Addr().(*net.TCPAddr).Port)
			request := module.TableRequest{
				Installation:     []string{"missing_install", "install_rows", "common_rows"},
				Scoped:           []string{"scoped_rows", "common_rows", "missing_scoped"},
				ScopedMigrations: []string{singleStoreSharedPostgresSignature, "recorded_migration", "MixedCase", "absent_migration"},
			}
			observations, err := singleStoreAcceptanceInspect(t, newSingleStoreInspector(t.TempDir()), t.Context(), request)
			probe.stop()
			if err != nil {
				t.Fatalf("single physical PostgreSQL store rejected the mixed request: %v", err)
			}
			if len(observations) != 2 {
				t.Fatalf("mixed request = %#v; want installation and shared observations", observations)
			}
			byScope := make(map[module.StoreScope]module.TableObservation)
			for _, observation := range observations {
				if _, exists := byScope[observation.Scope]; exists {
					t.Fatalf("duplicate store scope: %#v", observations)
				}
				byScope[observation.Scope] = observation
				placement := "installation"
				if observation.Scope == module.ScopedStore {
					placement = "shared"
				}
				if observation.Connection != "configured_primary" || observation.Tenant != 0 || observation.TenantStatus != "" || observation.Placement != placement {
					t.Fatalf("mixed request lost default store identity: %#v", observation)
				}
			}
			installation, hasInstallation := byScope[module.InstallationStore]
			shared, hasShared := byScope[module.ScopedStore]
			if !hasInstallation || !hasShared {
				t.Fatalf("mixed request did not cover both requested scopes: %#v", observations)
			}
			if tc.failure != "" {
				for _, observation := range observations {
					if observation.Err == nil || observation.Err.Kind != errs.Unavailable || observation.Err.Code != "core.module.inspection_unavailable" || errors.Unwrap(observation.Err) != nil || len(observation.Present)+len(observation.Missing)+len(observation.Recorded) != 0 {
						t.Fatalf("unreadable store published evidence or an unsafe error: %#v", observation)
					}
					encoded, marshalErr := json.Marshal(observation)
					if marshalErr != nil {
						t.Fatal(marshalErr)
					}
					for _, private := range []string{singleStoreSharedPostgresSecret, "private-probe-database", "probe_private_user", singleStoreSharedPostgresSchema, "SELECT", "postgres://"} {
						if strings.Contains(string(encoded)+observation.Err.Error(), private) {
							t.Fatalf("store error exposed private driver data: %s", encoded)
						}
					}
				}
			} else {
				if installation.Err != nil || shared.Err != nil {
					t.Fatalf("readable single store is uninspectable: %#v", observations)
				}
				singleStoreAcceptanceNames(t, installation.Present, []string{"common_rows", "install_rows"})
				singleStoreAcceptanceNames(t, installation.Missing, []string{"missing_install"})
				singleStoreAcceptanceNames(t, shared.Present, []string{"common_rows", "scoped_rows"})
				singleStoreAcceptanceNames(t, shared.Missing, []string{"missing_scoped"})
				if len(installation.Recorded) != 0 {
					t.Fatalf("scoped history leaked into installation observation: %#v", installation.Recorded)
				}
				if tc.history {
					singleStoreAcceptanceNames(t, shared.Recorded, []string{"recorded_migration", singleStoreSharedPostgresSignature})
				} else if len(shared.Recorded) != 0 {
					t.Fatalf("absent migration history invented recorded signatures: %#v", shared.Recorded)
				}
			}
			probe.assertRequest(t, request)
		})
	}
}

func singleStoreSharedPostgresConfiguration(t *testing.T, port int) {
	t.Helper()
	cfg := facades.Config()
	previous := cfg.Get("database")
	t.Cleanup(func() { cfg.Add("database", previous) })
	cfg.Add("database", map[string]any{
		"default":    "configured_primary",
		"migrations": map[string]any{"table": singleStoreSharedPostgresHistory},
		"connections": map[string]any{
			"configured_primary": map[string]any{
				"diagnostic_driver": "postgres", "host": "127.0.0.1", "port": port,
				"database": "private-probe-database", "username": "probe_private_user", "password": singleStoreSharedPostgresSecret,
				"schema": singleStoreSharedPostgresSchema, "sslmode": "disable", "timezone": "UTC", "prefix": "app_",
			},
		},
	})
}

type singleStoreSharedPostgresQuery struct {
	sql      string
	values   [][]string
	readOnly bool
}

type singleStoreSharedPostgresSession struct {
	conn       net.Conn
	startup    map[string]string
	queries    []singleStoreSharedPostgresQuery
	begin, end int
	err        error
}

type singleStoreSharedPostgresProbe struct {
	listener net.Listener
	history  bool
	failure  string
	done     chan struct{}
	mu       sync.Mutex
	sessions []*singleStoreSharedPostgresSession
	workers  sync.WaitGroup
	once     sync.Once
}

func newSingleStoreSharedPostgresProbe(t *testing.T, history bool, failure string) *singleStoreSharedPostgresProbe {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	probe := &singleStoreSharedPostgresProbe{listener: listener, history: history, failure: failure, done: make(chan struct{})}
	t.Cleanup(probe.stop)
	go func() {
		defer close(probe.done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			session := &singleStoreSharedPostgresSession{conn: conn}
			probe.mu.Lock()
			probe.sessions = append(probe.sessions, session)
			probe.mu.Unlock()
			probe.workers.Add(1)
			go func() {
				defer probe.workers.Done()
				defer conn.Close()
				if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
					session.err = err
					return
				}
				if err := probe.serve(session); err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
					session.err = err
				}
			}()
		}
	}()
	return probe
}

func (p *singleStoreSharedPostgresProbe) stop() {
	p.once.Do(func() {
		p.listener.Close()
		<-p.done
		p.mu.Lock()
		for _, session := range p.sessions {
			session.conn.Close()
		}
		p.mu.Unlock()
		p.workers.Wait()
	})
}

func (p *singleStoreSharedPostgresProbe) serve(session *singleStoreSharedPostgresSession) error {
	backend := pgproto3.NewBackend(session.conn, session.conn)
	message, err := backend.ReceiveStartupMessage()
	if err != nil {
		return err
	}
	startup, ok := message.(*pgproto3.StartupMessage)
	if !ok {
		return fmt.Errorf("unexpected PostgreSQL startup: %T", message)
	}
	session.startup = maps.Clone(startup.Parameters)
	if p.failure == "connection" {
		backend.Send(p.privateError("FATAL", "28P01"))
		return backend.Flush()
	}
	backend.Send(&pgproto3.AuthenticationOk{})
	backend.Send(&pgproto3.ParameterStatus{Name: "server_version", Value: "17.0"})
	backend.Send(&pgproto3.ParameterStatus{Name: "client_encoding", Value: "UTF8"})
	backend.Send(&pgproto3.ParameterStatus{Name: "standard_conforming_strings", Value: "on"})
	backend.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
	if err := backend.Flush(); err != nil {
		return err
	}
	statements := make(map[string]string)
	portals := make(map[string]singleStoreSharedPostgresQuery)
	status, readOnly := byte('I'), false
	for {
		message, err := backend.Receive()
		if err != nil {
			return err
		}
		switch message := message.(type) {
		case *pgproto3.Query:
			query := strings.ToLower(strings.Join(strings.Fields(strings.TrimSuffix(strings.TrimSpace(message.String), ";")), " "))
			switch {
			case strings.HasPrefix(query, "begin"):
				session.begin++
				readOnly, status = strings.Contains(query, "read only"), 'T'
				backend.Send(&pgproto3.CommandComplete{CommandTag: []byte("BEGIN")})
			case query == "rollback" || query == "commit":
				session.end++
				readOnly, status = false, 'I'
				backend.Send(&pgproto3.CommandComplete{CommandTag: []byte(strings.ToUpper(query))})
			default:
				return fmt.Errorf("unexpected unbound PostgreSQL query: %s", message.String)
			}
			backend.Send(&pgproto3.ReadyForQuery{TxStatus: status})
		case *pgproto3.Parse:
			if _, err := singleStoreSharedPostgresParameterOIDs(message.Query); err != nil {
				return err
			}
			statements[message.Name] = message.Query
			backend.Send(&pgproto3.ParseComplete{})
		case *pgproto3.Describe:
			query := statements[message.Name]
			if message.ObjectType == 'P' {
				query = portals[message.Name].sql
			} else {
				oids, err := singleStoreSharedPostgresParameterOIDs(query)
				if err != nil {
					return err
				}
				backend.Send(&pgproto3.ParameterDescription{ParameterOIDs: oids})
			}
			name := "migration"
			if strings.Contains(query, "pg_catalog.pg_class") {
				name = "relname"
			}
			backend.Send(&pgproto3.RowDescription{Fields: []pgproto3.FieldDescription{{Name: []byte(name), DataTypeOID: pgtype.TextOID, DataTypeSize: -1, TypeModifier: -1}}})
		case *pgproto3.Bind:
			query := singleStoreSharedPostgresQuery{sql: statements[message.PreparedStatement]}
			oids, err := singleStoreSharedPostgresParameterOIDs(query.sql)
			if err != nil || len(message.Parameters) != len(oids) {
				return fmt.Errorf("unexpected PostgreSQL bound parameter shape: %v", err)
			}
			for index, oid := range oids {
				format := int16(pgtype.TextFormatCode)
				if len(message.ParameterFormatCodes) == 1 {
					format = message.ParameterFormatCodes[0]
				} else if len(message.ParameterFormatCodes) > 1 {
					format = message.ParameterFormatCodes[index]
				}
				var values []string
				if oid == pgtype.TextOID {
					var value string
					err = pgtype.NewMap().Scan(oid, format, message.Parameters[index], &value)
					values = []string{value}
				} else {
					err = pgtype.NewMap().Scan(oid, format, message.Parameters[index], &values)
				}
				if err != nil {
					return fmt.Errorf("decode PostgreSQL parameter: %w", err)
				}
				query.values = append(query.values, values)
			}
			portals[message.DestinationPortal] = query
			backend.Send(&pgproto3.BindComplete{})
		case *pgproto3.Execute:
			query := portals[message.Portal]
			query.readOnly = readOnly && status == 'T'
			session.queries = append(session.queries, query)
			rows, kind := p.rows(query)
			if p.failure == kind {
				// A partial row precedes the error, after earlier successful reads.
				// Both public observations must still discard all partial evidence.
				backend.Send(&pgproto3.DataRow{Values: [][]byte{[]byte("private_partial_result")}})
				backend.Send(p.privateError("ERROR", "42501"))
				status = 'E'
			} else {
				for _, value := range rows {
					backend.Send(&pgproto3.DataRow{Values: [][]byte{[]byte(value)}})
				}
				backend.Send(&pgproto3.CommandComplete{CommandTag: []byte(fmt.Sprintf("SELECT %d", len(rows)))})
			}
		case *pgproto3.Sync:
			backend.Send(&pgproto3.ReadyForQuery{TxStatus: status})
		case *pgproto3.Close:
			backend.Send(&pgproto3.CloseComplete{})
		case *pgproto3.Flush:
		case *pgproto3.Terminate:
			return nil
		default:
			return fmt.Errorf("unexpected PostgreSQL wire message: %T", message)
		}
		if err := backend.Flush(); err != nil {
			return err
		}
	}
}

func singleStoreSharedPostgresParameterOIDs(query string) ([]uint32, error) {
	if !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(query)), "SELECT ") {
		return nil, errors.New("wire probe received a non-SELECT inspection statement")
	}
	if strings.Contains(query, "pg_catalog.pg_class") {
		return []uint32{pgtype.TextOID, pgtype.TextArrayOID}, nil
	}
	qualified := pgx.Identifier{singleStoreSharedPostgresSchema, "app_" + singleStoreSharedPostgresHistory}.Sanitize()
	if strings.Contains(query, qualified) {
		return []uint32{pgtype.TextArrayOID}, nil
	}
	return nil, fmt.Errorf("inspection queried an unexpected relation: %s", query)
}

func (p *singleStoreSharedPostgresProbe) rows(query singleStoreSharedPostgresQuery) ([]string, string) {
	kind := "history"
	available := []string{"recorded_migration", singleStoreSharedPostgresSignature, "mixedcase", "unrequested_migration"}
	requested := query.values[0]
	if strings.Contains(query.sql, "pg_catalog.pg_class") {
		kind, requested = "metadata", query.values[1]
		available = []string{"app_install_rows", "app_common_rows", "app_scoped_rows"}
		if p.history {
			available = append(available, "app_"+singleStoreSharedPostgresHistory)
		}
		if !reflect.DeepEqual(query.values[0], []string{singleStoreSharedPostgresSchema}) {
			available = []string{"app_missing_install", "app_missing_scoped"}
		}
	}
	var rows []string
	for _, value := range available {
		if slices.Contains(requested, value) {
			rows = append(rows, value)
		}
	}
	slices.Sort(rows)
	return rows, kind
}

func (p *singleStoreSharedPostgresProbe) privateError(severity, code string) *pgproto3.ErrorResponse {
	return &pgproto3.ErrorResponse{Severity: severity, Code: code,
		Message: "postgres://probe_private_user:" + singleStoreSharedPostgresSecret + "@127.0.0.1/private-probe-database",
		Detail:  "SELECT migration FROM " + singleStoreSharedPostgresSchema + ".app_" + singleStoreSharedPostgresHistory,
	}
}

func (p *singleStoreSharedPostgresProbe) assertRequest(t *testing.T, request module.TableRequest) {
	t.Helper()
	if len(p.sessions) != 1 {
		t.Fatalf("mixed scopes opened %d PostgreSQL connections; want one default connection", len(p.sessions))
	}
	session := p.sessions[0]
	if session.err != nil {
		t.Fatalf("PostgreSQL wire probe: %v", session.err)
	}
	if session.startup["database"] != "private-probe-database" || session.startup["user"] != "probe_private_user" || session.startup["default_transaction_read_only"] != "on" || session.startup["statement_timeout"] != "5000" {
		t.Fatalf("inspection lost configured connection or read-only session settings: %#v", session.startup)
	}
	if p.failure == "connection" {
		if len(session.queries) != 0 {
			t.Fatal("failed PostgreSQL connection still ran inspection queries")
		}
		return
	}
	if session.begin != 1 || session.end != 1 {
		t.Fatalf("inspection used %d transactions and closed %d; want one read-only transaction", session.begin, session.end)
	}
	wantMetadata := append(slices.Clone(request.Installation), request.Scoped...)
	for index := range wantMetadata {
		wantMetadata[index] = "app_" + wantMetadata[index]
	}
	wantMetadata = append(wantMetadata, "app_"+singleStoreSharedPostgresHistory)
	slices.Sort(wantMetadata)
	wantMetadata = slices.Compact(wantMetadata)
	metadata, history := 0, 0
	for _, query := range session.queries {
		if !query.readOnly {
			t.Fatal("inspection query ran outside the read-only transaction")
		}
		if strings.Contains(query.sql, "pg_catalog.pg_class") {
			metadata++
			if !reflect.DeepEqual(query.values[0], []string{singleStoreSharedPostgresSchema}) {
				t.Fatalf("metadata schema was not bound exactly: %#v", query.values)
			}
			singleStoreAcceptanceNames(t, query.values[1], wantMetadata)
		} else {
			history++
			singleStoreAcceptanceNames(t, query.values[0], request.ScopedMigrations)
			for _, signature := range request.ScopedMigrations {
				if strings.Contains(query.sql, signature) {
					t.Fatal("migration signature was interpolated into SQL instead of bound")
				}
			}
		}
	}
	wantHistory := 0
	if p.history && p.failure != "metadata" {
		wantHistory = 1
	}
	if metadata != 1 || history != wantHistory {
		t.Fatalf("inspection performed %d metadata and %d history queries; want 1 and %d", metadata, history, wantHistory)
	}
}
