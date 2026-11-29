package fieldstore

import (
	"context"
	"encoding/base64"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	contractsdatabase "github.com/goravel/framework/contracts/database"
	contractsorm "github.com/goravel/framework/contracts/database/orm"
	goravelgorm "github.com/goravel/framework/database/gorm"
	"github.com/goravel/sqlite"
	_ "github.com/ncruces/go-sqlite3/embed"
	gormio "gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/gorazana/core/blocks/fields"
	"github.com/gorazana/core/blocks/rules"
	corecontracts "github.com/gorazana/core/contracts"
	coredatabase "github.com/gorazana/core/database"
)

type grammar struct{ *sqlite.Grammar }

func (grammar) CompileJsonColumnsUpdate(values map[string]any) (map[string]any, error) {
	return values, nil
}

// fakeCipher marks ciphertext so tests can see what is stored.
type fakeCipher struct{}

func (fakeCipher) EncryptString(v string) (string, error) {
	return "enc:" + base64.StdEncoding.EncodeToString([]byte(v)), nil
}
func (fakeCipher) DecryptString(v string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(v, "enc:"))
	return string(raw), err
}

// widget is a fake record type of a fake "alpha" module: the consumer seam.
var widget = fields.Target{Key: "alpha.widget", Label: "alpha.labels.widget"}

type fixture struct {
	raw *gormio.DB
	db  func(tenant uint) coredatabase.TenantDB
}

func open(t *testing.T) fixture {
	t.Helper()
	raw, err := gormio.Open(sqlite.Open(filepath.Join(t.TempDir(), "fields.sqlite")), &gormio.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := raw.DB()
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	// The columns and keys of TenantMigration("alpha", …).
	migration := TenantMigration("alpha", "20261201000000_create_alpha_field_tables")
	if len(migration.Tables) != 2 || migration.Tables[0].Name != "alpha_field_forms" || migration.Tables[1].Name != "alpha_field_values" {
		t.Fatalf("tables %+v", migration.Tables)
	}
	for _, stmt := range []string{
		"CREATE TABLE alpha_field_forms (tenant_id INTEGER, target TEXT, form TEXT DEFAULT '', revision INTEGER, definition TEXT, created_at INTEGER, created_by INTEGER, PRIMARY KEY (" + strings.Join(migration.Tables[0].PrimaryKey, ", ") + "))",
		"CREATE TABLE alpha_field_values (tenant_id INTEGER, target TEXT, form TEXT DEFAULT '', record_id TEXT, field_key TEXT, value TEXT, encrypted BOOLEAN DEFAULT false, revision INTEGER, updated_at INTEGER, updated_by INTEGER, PRIMARY KEY (" + strings.Join(migration.Tables[1].PrimaryKey, ", ") + "))",
	} {
		if err := raw.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	return fixture{raw: raw, db: func(tenant uint) coredatabase.TenantDB {
		ctx := corecontracts.WithTenantScope(context.Background(), corecontracts.TenantScope{TenantID: tenant, Connection: "fixture"})
		query := func(db *gormio.DB) contractsorm.Query {
			return goravelgorm.NewQuery(ctx, nil, contractsdatabase.Config{Driver: "sqlite"}, db.WithContext(ctx), grammar{sqlite.NewGrammar(nil, "")}, nil, nil, nil, nil)
		}
		return coredatabase.NewTenantDB(tenant, "", query(raw), func(fn func(contractsorm.Query) error) error {
			return raw.Transaction(func(tx *gormio.DB) error { return fn(query(tx)) })
		})
	}}
}

func form() fields.Form {
	return fields.Form{Version: fields.Version,
		Fields: []fields.Field{
			{Key: "serial", Type: fields.TypeText, Label: "Serial", Required: true, Public: true},
			{Key: "colour", Type: fields.TypeChoice, Label: "Colour", Public: true, Choices: []fields.Choice{{Value: "red", Label: "Red"}, {Value: "blue", Label: "Blue"}}},
			{Key: "made_on", Type: fields.TypeDate, Label: "Made on", Public: true, Sensitive: true},
			{Key: "note", Type: fields.TypeText, Label: "Note"},
			{Key: "incident", Type: fields.TypeText, Label: "Incident", Public: true, Restricted: true},
		},
		Sections: []fields.Section{{Key: "main", Title: "Main", Fields: []string{"serial", "colour", "made_on", "note", "incident"}}},
	}
}

func TestStoreKeepsRevisionsAndEncryptsSensitiveAnswers(t *testing.T) {
	fx := open(t)
	var events []Event
	clock := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	store := Store{Target: widget, Cipher: fakeCipher{}, Now: func() time.Time { return clock }, Audit: func(_ coredatabase.TenantDB, e Event) { events = append(events, e) }}
	db := fx.db(1)

	if _, ok, err := store.Form(db); ok || err != nil {
		t.Fatal("no form yet", err)
	}
	if _, _, err := store.Save(db, "w1", map[string]string{"serial": "S1"}, fields.Staff, 7); !errors.Is(err, ErrNoForm) {
		t.Fatal(err)
	}
	bad := form()
	bad.Fields[0].Key = "Bad"
	if _, err := store.SaveForm(db, bad, 7); err == nil {
		t.Fatal("invalid form stored")
	}
	if rev, err := store.SaveForm(db, form(), 7); err != nil || rev != 1 {
		t.Fatal(rev, err)
	}
	second := form()
	second.Fields[3].Label = "Staff note"
	if rev, err := store.SaveForm(db, second, 8); err != nil || rev != 2 {
		t.Fatal(rev, err)
	}
	retyped := form()
	retyped.Fields[3].Type = fields.TypeNumber
	if _, err := store.SaveForm(db, retyped, 8); !errors.Is(err, ErrTypeChanged) {
		t.Fatal("type change accepted", err)
	}
	if first, ok, err := store.FormAt(db, 1); !ok || err != nil || first.Form.Fields[3].Label != "Note" || first.CreatedBy != 7 || !first.CreatedAt.Equal(clock) {
		t.Fatal("revision 1 kept", first, err)
	}

	// A respondent cannot write the staff note; a hidden key is ignored.
	values, errs, err := store.Save(db, "w1", map[string]string{"serial": "S1", "colour": "red", "made_on": "2026-01-02", "note": "x", "incident": "dropped"}, fields.Respondent, 0)
	if err != nil || errs != nil || values["serial"] != "S1" || len(values) != 4 {
		t.Fatal(values, errs, err)
	}
	if _, errs, _ := store.Save(db, "w1", map[string]string{"colour": "green"}, fields.Staff, 7); errs["serial"] != fields.ErrRequired || errs["colour"] != fields.ErrChoice {
		t.Fatal("answer errors", errs)
	}
	// A submission is the whole form for its audience: made_on is resent.
	if _, _, err := store.Save(db, "w1", map[string]string{"serial": "S1", "colour": "blue", "made_on": "2026-01-02", "note": "checked"}, fields.Staff, 7); err != nil {
		t.Fatal(err)
	}

	// Sensitive and restricted answers are encrypted at rest.
	type row struct {
		FieldKey  string
		Value     string
		Encrypted bool
		Revision  int
	}
	var rows []row
	fx.raw.Raw("SELECT field_key, value, encrypted, revision FROM alpha_field_values ORDER BY field_key").Scan(&rows)
	stored := map[string]row{}
	for _, r := range rows {
		stored[r.FieldKey] = r
	}
	if !stored["made_on"].Encrypted || !strings.HasPrefix(stored["made_on"].Value, "enc:") || !stored["incident"].Encrypted ||
		stored["serial"].Encrypted || stored["colour"].Value != "blue" || stored["note"].Revision != 2 {
		t.Fatalf("stored %+v", stored)
	}

	staff, err := store.Values(db, "w1", fields.Staff, 7)
	if err != nil || staff["made_on"] != "2026-01-02" || staff["note"] != "checked" {
		t.Fatal(staff, err)
	}
	if _, ok := staff["incident"]; ok {
		t.Fatal("staff read a restricted answer")
	}
	events = nil
	restricted, err := store.Values(db, "w1", fields.RestrictedReader, 9)
	if err != nil || restricted["incident"] != "dropped" {
		t.Fatal(restricted, err)
	}
	if len(events) != 1 || events[0].Kind != EventRestrictedRead || events[0].Actor != 9 || !slices.Equal(events[0].Keys, []string{"incident"}) || events[0].Target != "alpha.widget" {
		t.Fatalf("restricted read audited: %+v", events)
	}
	respondent, _ := store.Values(db, "w1", fields.Respondent, 0)
	if _, ok := respondent["note"]; ok {
		t.Fatal("respondent read a staff answer")
	}

	// Another organisation sees nothing and cannot overwrite.
	other := fx.db(2)
	if _, ok, _ := store.Form(other); ok {
		t.Fatal("form leaked across tenants")
	}
	if _, err := store.SaveForm(other, form(), 3); err != nil {
		t.Fatal(err)
	}
	if v, _ := store.Values(other, "w1", fields.RestrictedReader, 3); len(v) != 0 {
		t.Fatal("values leaked across tenants", v)
	}

	// Clearing an answer deletes it; Erase removes the record's answers.
	if _, _, err := store.Save(db, "w1", map[string]string{"serial": "S1", "colour": "", "made_on": "2026-01-02", "note": ""}, fields.Staff, 7); err != nil {
		t.Fatal(err)
	}
	if v, _ := store.Values(db, "w1", fields.Staff, 7); v["colour"] != "" || len(v) != 2 {
		t.Fatal("cleared", v)
	}
	if err := store.Erase(db, "w1", 7); err != nil {
		t.Fatal(err)
	}
	if v, _ := store.Values(db, "w1", fields.RestrictedReader, 7); len(v) != 0 {
		t.Fatal("erased", v)
	}
	if _, err := store.Values(db, "", fields.Staff, 7); !errors.Is(err, ErrRecordID) {
		t.Fatal("empty record ID")
	}
	kinds := []string{}
	for _, e := range events {
		kinds = append(kinds, e.Kind)
		if e.Kind == EventValuesSaved && slices.Contains(e.Keys, "S1") {
			t.Fatal("audit carries an answer")
		}
	}
	if !slices.Contains(kinds, EventValuesSaved) || !slices.Contains(kinds, EventValuesErased) || !slices.Contains(kinds, EventFormSaved) {
		t.Fatalf("events %v", kinds)
	}
}

func TestStoreFormFactsFeedRules(t *testing.T) {
	fx := open(t)
	store := Store{Target: widget, Cipher: fakeCipher{}}
	db := fx.db(1)
	if _, err := store.SaveForm(db, form(), 1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Save(db, "w2", map[string]string{"serial": "S2", "colour": "red", "made_on": "2026-01-02"}, fields.Staff, 1); err != nil {
		t.Fatal(err)
	}
	current, _, _ := store.Form(db)
	values, _ := store.Values(db, "w2", fields.Staff, 1)
	lookup, _ := rules.NewRegistry(current.Form.Facts()...)
	rule := rules.All(rules.Condition{Fact: "form.colour", Op: rules.OpIn, Values: []string{"red"}}, rules.Condition{Fact: "form.note", Op: rules.OpAbsent})
	if out := rules.Evaluate(rule, lookup, current.Form.FactValues(values)); !out.Met() {
		t.Fatalf("%+v", out)
	}
	if p := rules.Validate(rules.All(rules.Condition{Fact: "form.made_on", Op: rules.OpPresent}), lookup, ""); len(p) != 1 {
		t.Fatal("a sensitive answer is usable as a fact", p)
	}
}

// One owner keeps several forms on one record type, apart.
func TestStoreKeepsSeveralFormsApart(t *testing.T) {
	fx := open(t)
	db := fx.db(1)
	custom := Store{Target: widget, Cipher: fakeCipher{}}
	apply := Store{Target: widget, FormKey: "admissions", Cipher: fakeCipher{}}
	if _, err := custom.SaveForm(db, form(), 1); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := apply.Form(db); ok {
		t.Fatal("the named form shares the default form")
	}
	other := form()
	other.Fields[3].Type = fields.TypeNumber // no conflict with the other form's "note"
	if rev, err := apply.SaveForm(db, other, 1); err != nil || rev != 1 {
		t.Fatal(rev, err)
	}
	if _, _, err := custom.Save(db, "w3", map[string]string{"serial": "A"}, fields.Staff, 1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := apply.Save(db, "w3", map[string]string{"serial": "B", "note": "4"}, fields.Staff, 1); err != nil {
		t.Fatal(err)
	}
	a, _ := custom.Values(db, "w3", fields.Staff, 1)
	b, _ := apply.Values(db, "w3", fields.Staff, 1)
	if a["serial"] != "A" || b["serial"] != "B" || b["note"] != "4" {
		t.Fatal(a, b)
	}
	if _, err := (Store{Target: widget, FormKey: "Bad Key"}).SaveForm(db, form(), 1); err == nil {
		t.Fatal("bad form key accepted")
	}
}

func TestTenantMigrationRefusesABadOwner(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("accepted")
		}
	}()
	TenantMigration("Alpha-1", "x")
}
