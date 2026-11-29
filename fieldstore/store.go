// Package fieldstore is core's custom-field store: one implementation of
// the storage of fields.Form definitions and their answers, over tables
// the consuming module owns (TenantMigration). Every query runs through
// the module's coredatabase.TenantDB handle and is constrained to its
// tenant; answers of sensitive and restricted fields are encrypted with the
// application key (docs/architecture/rules-and-fields.md).
package fieldstore

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"time"

	"github.com/gorazana/core/blocks/fields"
	coredatabase "github.com/gorazana/core/database"
	"github.com/gorazana/core/facades"
)

// Cipher encrypts sensitive answers. Goravel's crypt.Crypt (AES-GCM with
// the application key) satisfies it.
type Cipher interface {
	EncryptString(value string) (string, error)
	DecryptString(payload string) (string, error)
}

// Event kinds a Store reports to its Audit hook.
const (
	EventFormSaved      = "form_saved"      // a new form revision
	EventValuesSaved    = "values_saved"    // answers changed (Keys; never the values)
	EventRestrictedRead = "restricted_read" // restricted answers were read (Keys)
	EventValuesErased   = "values_erased"   // every answer of a record was erased
)

// Event is what a Store reports for the consumer's audit trail. It carries
// keys, never answers.
type Event struct {
	Kind     string
	Target   string
	Form     string
	RecordID string
	Revision int
	Keys     []string
	Actor    uint
}

// Errors returned by a Store.
var (
	ErrNoForm      = errors.New("no custom fields are defined for this record type")
	ErrTypeChanged = errors.New("a field's type cannot change once it exists")
	ErrRecordID    = errors.New("invalid record ID")
)

// Store keeps one record type's form and answers in its owner's tables.
// Construct it per use; it holds no connection. Methods take the caller's
// TenantDB, so answers can be written in the same transaction as the
// record they belong to.
type Store struct {
	Target fields.Target
	// FormKey names one of several forms an owner keeps on the same record
	// type ("admissions" for a pipeline's application form, "offer_terms");
	// "" is the record type's custom fields. Lower snake case, at most 60.
	FormKey string
	// Cipher encrypts sensitive answers; nil uses facades.Crypt().
	Cipher Cipher
	// Audit receives form changes, answer changes and restricted reads;
	// the consumer records them under its own audit types. Optional.
	Audit func(db coredatabase.TenantDB, e Event)
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// For returns a store for a record type with the application's cipher.
func For(target fields.Target) Store { return Store{Target: target} }

func (s Store) owner() string       { return s.Target.Owner() }
func (s Store) formsTable() string  { return FormsTable(s.owner()) }
func (s Store) valuesTable() string { return ValuesTable(s.owner()) }

func (s Store) cipher() Cipher {
	if s.Cipher != nil {
		return s.Cipher
	}
	return facades.Crypt()
}

func (s Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s Store) audit(db coredatabase.TenantDB, e Event) {
	if s.Audit != nil {
		e.Target, e.Form = s.Target.Key, s.FormKey
		s.Audit(db, e)
	}
}

func (s Store) check() error {
	if err := s.Target.Validate(); err != nil {
		return err
	}
	if !ownerPattern.MatchString(s.owner()) {
		return fmt.Errorf("fieldstore: invalid owner %q", s.owner())
	}
	if s.FormKey != "" && !formKeyPattern.MatchString(s.FormKey) {
		return fmt.Errorf("fieldstore: invalid form key %q", s.FormKey)
	}
	return nil
}

var formKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,59}$`)

// Revision is one stored version of a form.
type Revision struct {
	Number    int
	Form      fields.Form
	CreatedAt time.Time
	CreatedBy uint
}

type formRow struct {
	Revision   int
	Definition string
	CreatedAt  int64
	CreatedBy  uint
}

// Form returns the current revision; ok is false when none is defined.
func (s Store) Form(db coredatabase.TenantDB) (Revision, bool, error) {
	return s.formWhere(db, "")
}

// FormAt returns one revision.
func (s Store) FormAt(db coredatabase.TenantDB, revision int) (Revision, bool, error) {
	return s.formWhere(db, fmt.Sprintf(" AND revision = %d", revision))
}

func (s Store) formWhere(db coredatabase.TenantDB, extra string) (Revision, bool, error) {
	if err := s.check(); err != nil {
		return Revision{}, false, err
	}
	var rows []formRow
	query := "SELECT revision, definition, created_at, created_by FROM " + db.Name(s.formsTable()) +
		" WHERE tenant_id = ? AND target = ? AND form = ?" + extra + " ORDER BY revision DESC LIMIT 1"
	if err := db.Raw(query, db.TenantID, s.Target.Key, s.FormKey).Scan(&rows); err != nil {
		return Revision{}, false, err
	}
	if len(rows) == 0 {
		return Revision{}, false, nil
	}
	form, err := fields.Parse([]byte(rows[0].Definition))
	if err != nil {
		return Revision{}, false, err
	}
	return Revision{Number: rows[0].Revision, Form: form, CreatedAt: time.UnixMilli(rows[0].CreatedAt).UTC(), CreatedBy: rows[0].CreatedBy}, true, nil
}

// SaveForm validates a form and stores it as the next revision; earlier
// revisions are kept. A field keeps its type across revisions (answers
// are stored under its key); removing a field keeps its stored answers
// but no longer shows them.
func (s Store) SaveForm(db coredatabase.TenantDB, form fields.Form, actor uint) (int, error) {
	if err := s.check(); err != nil {
		return 0, err
	}
	if form.Version == 0 {
		form.Version = fields.Version
	}
	if err := form.Validate().Err(); err != nil {
		return 0, err
	}
	data, err := form.Marshal()
	if err != nil {
		return 0, err
	}
	var next int
	err = db.Transaction(func(tx coredatabase.TenantDB) error {
		current, ok, err := s.Form(tx)
		if err != nil {
			return err
		}
		if ok {
			for _, field := range form.Fields {
				if old, found := current.Form.Field(field.Key); found && old.Type != field.Type {
					return fmt.Errorf("%w: %s", ErrTypeChanged, field.Key)
				}
			}
		}
		next = current.Number + 1
		_, err = tx.Exec("INSERT INTO "+tx.Name(s.formsTable())+" (tenant_id, target, form, revision, definition, created_at, created_by) VALUES (?, ?, ?, ?, ?, ?, ?)",
			tx.TenantID, s.Target.Key, s.FormKey, next, string(data), s.now().UnixMilli(), actor)
		return err
	})
	if err != nil {
		return 0, err
	}
	s.audit(db, Event{Kind: EventFormSaved, Revision: next, Actor: actor})
	return next, nil
}

type valueRow struct {
	FieldKey  string
	Value     string
	Encrypted bool
}

func validRecordID(id string) bool { return id != "" && len(id) <= 64 }

// Values returns a record's answers that the audience may see in the
// current form, decrypted. Reading restricted answers is reported to
// Audit. Answers of fields no longer in the form are not returned.
func (s Store) Values(db coredatabase.TenantDB, recordID string, audience fields.Audience, actor uint) (fields.Values, error) {
	if !validRecordID(recordID) {
		return nil, ErrRecordID
	}
	current, ok, err := s.Form(db)
	if err != nil || !ok {
		return fields.Values{}, err
	}
	var rows []valueRow
	if err := db.Raw("SELECT field_key, value, encrypted FROM "+db.Name(s.valuesTable())+
		" WHERE tenant_id = ? AND target = ? AND form = ? AND record_id = ?", db.TenantID, s.Target.Key, s.FormKey, recordID).Scan(&rows); err != nil {
		return nil, err
	}
	out := fields.Values{}
	var restricted []string
	for _, row := range rows {
		if !current.Form.CanSee(row.FieldKey, audience) {
			continue
		}
		value := row.Value
		if row.Encrypted {
			if value, err = s.cipher().DecryptString(row.Value); err != nil {
				return nil, fmt.Errorf("fieldstore: decrypt %s: %w", row.FieldKey, err)
			}
		}
		out[row.FieldKey] = value
		if current.Form.IsRestricted(row.FieldKey) {
			restricted = append(restricted, row.FieldKey)
		}
	}
	if len(restricted) > 0 && audience != fields.Respondent {
		sort.Strings(restricted)
		s.audit(db, Event{Kind: EventRestrictedRead, RecordID: recordID, Revision: current.Number, Keys: restricted, Actor: actor})
	}
	return out, nil
}

// Save validates input against the current form for the audience
// (fields.Form.Clean) and stores the answers the audience may write,
// encrypting sensitive and restricted ones. input is the whole form as the
// audience sees it: a field it may see but left out, or hidden by its
// ShowWhen, is cleared. Answers the audience may not see are left as they
// are. It
// returns the cleaned answers, or the answer errors and nothing stored.
func (s Store) Save(db coredatabase.TenantDB, recordID string, input map[string]string, audience fields.Audience, actor uint) (fields.Values, fields.Errors, error) {
	if !validRecordID(recordID) {
		return nil, nil, ErrRecordID
	}
	if !fields.ValidAudience(audience) {
		return nil, nil, fmt.Errorf("fieldstore: invalid audience %q", audience)
	}
	current, ok, err := s.Form(db)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, ErrNoForm
	}
	values, errs := current.Form.Clean(input, audience)
	if errs != nil {
		return nil, errs, nil
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	table := db.Name(s.valuesTable())
	now := s.now().UnixMilli()
	err = db.Transaction(func(tx coredatabase.TenantDB) error {
		for _, key := range keys {
			value := values[key]
			if value == "" {
				if _, err := tx.Exec("DELETE FROM "+table+" WHERE tenant_id = ? AND target = ? AND form = ? AND record_id = ? AND field_key = ?",
					tx.TenantID, s.Target.Key, s.FormKey, recordID, key); err != nil {
					return err
				}
				continue
			}
			stored, encrypted := value, current.Form.IsEncrypted(key)
			if encrypted {
				if stored, err = s.cipher().EncryptString(value); err != nil {
					return fmt.Errorf("fieldstore: encrypt %s: %w", key, err)
				}
			}
			if _, err := tx.Exec("INSERT INTO "+table+" (tenant_id, target, form, record_id, field_key, value, encrypted, revision, updated_at, updated_by)"+
				" VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (tenant_id, target, form, record_id, field_key) DO UPDATE SET"+
				" value = excluded.value, encrypted = excluded.encrypted, revision = excluded.revision, updated_at = excluded.updated_at, updated_by = excluded.updated_by",
				tx.TenantID, s.Target.Key, s.FormKey, recordID, key, stored, encrypted, current.Number, now, actor); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	s.audit(db, Event{Kind: EventValuesSaved, RecordID: recordID, Revision: current.Number, Keys: keys, Actor: actor})
	return values, nil, nil
}

// Erase removes every answer of a record (the record was deleted, or its
// person erased).
func (s Store) Erase(db coredatabase.TenantDB, recordID string, actor uint) error {
	if !validRecordID(recordID) {
		return ErrRecordID
	}
	if err := s.check(); err != nil {
		return err
	}
	if _, err := db.Exec("DELETE FROM "+db.Name(s.valuesTable())+" WHERE tenant_id = ? AND target = ? AND form = ? AND record_id = ?",
		db.TenantID, s.Target.Key, s.FormKey, recordID); err != nil {
		return err
	}
	s.audit(db, Event{Kind: EventValuesErased, RecordID: recordID, Actor: actor})
	return nil
}
