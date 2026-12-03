// Package catalogue describes the portable metadata carried by a module.
package catalogue

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"io"
	"io/fs"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/gorazana/core/internal/corecompat"
	"github.com/gorazana/core/module"
)

// SchemaVersion is the version of the module manifest wire format.
const SchemaVersion = 1

// Manifest records declarative module metadata. Environment entries describe
// static defaults only; they must never contain resolved deployment values.
type Manifest struct {
	Schema          int                 `json:"schema"`
	Key             string              `json:"key"`
	Area            string              `json:"area"`
	Version         string              `json:"version"`
	Title           string              `json:"title"`
	Summary         string              `json:"summary"`
	DefaultGroup    string              `json:"defaultGroup"`
	Facades         map[string]string   `json:"facades,omitempty"`
	Core            string              `json:"core,omitempty"`
	Starter         string              `json:"starter"`
	Requires        Dependencies        `json:"requires"`
	Enhances        Dependencies        `json:"enhances,omitzero"`
	Conflicts       []string            `json:"conflicts"`
	Provides        Provides            `json:"provides"`
	RuntimeRequires []string            `json:"runtimeRequires"`
	ConfigRoot      string              `json:"configRoot"`
	Env             []EnvVar            `json:"env"`
	Settings        []string            `json:"settings"`
	Permissions     []string            `json:"permissions"`
	Tables          ScopedNames         `json:"tables"`
	Migrations      ScopedNames         `json:"migrations"`
	Seeders         Seeders             `json:"seeders"`
	Routes          Routes              `json:"routes"`
	Launcher        []string            `json:"launcher"`
	Icons           []string            `json:"icons"`
	Catalogue       string              `json:"catalogue"`
	Registries      Registries          `json:"registries"`
	Licences        []string            `json:"licences"` // Slash-separated licence file paths relative to the module root.
	LegacyNames     []string            `json:"legacyNames"`
	Vocabulary      string              `json:"vocabulary"`
	Data            Data                `json:"data"`
	Kind            string              `json:"kind,omitempty"`
	AutoWith        []string            `json:"autoWith,omitempty"`
	UI              map[string][]string `json:"ui,omitzero"`
	Target          Target              `json:"target,omitzero"`
	Sync            Sync                `json:"sync,omitzero"`
}

// Dependencies distinguishes module keys from container binding names.
type Dependencies struct {
	Modules  []string `json:"modules"`
	Bindings []string `json:"bindings"`
}

// Provides describes bindings implemented by this module and shared core ports.
type Provides struct {
	Bindings  []string `json:"bindings"`
	CorePorts []string `json:"corePorts"`
}

// EnvVar describes an environment variable without reading the environment.
// A nil Default means no static default is documented. RawMessage preserves
// scalar false, zero, empty string and null without converting their values.
type EnvVar struct {
	Name     string          `json:"name"`
	Default  json.RawMessage `json:"default,omitempty"`
	Required bool            `json:"required"`
	Secret   bool            `json:"secret"`
}

// ScopedNames separates landlord and tenant tables or migration signatures.
type ScopedNames struct {
	Landlord []string `json:"landlord"`
	Tenant   []string `json:"tenant"`
}

// Seeders separates required seeders from opt-in synthetic demo data.
type Seeders struct {
	Required []string `json:"required"`
	Demo     []string `json:"demo"`
}

// Routes lists exact observed route patterns grouped by route class.
type Routes struct {
	Web   []string `json:"web"`
	API   []string `json:"api"`
	Admin []string `json:"admin"`
}

// Registries records the named contributions made to shared registries.
type Registries struct {
	JobTypes       []string `json:"jobTypes"`
	AuditTypes     []string `json:"auditTypes"`
	Features       []string `json:"features"`
	ScheduledTasks []string `json:"scheduledTasks"`
	Sequences      []string `json:"sequences"`
}

// Data records whether module-owned data can survive module removal.
type Data struct {
	Retainable bool `json:"retainable"`
}

// DecodeManifest reads one strict JSON manifest and validates its metadata.
// Unknown, repeated or incorrectly cased fields are rejected at every level.
func DecodeManifest(reader io.Reader) (Manifest, error) {
	decoder := json.NewDecoder(reader)
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return Manifest{}, fmt.Errorf("after manifest: %w", err)
		}
		return Manifest{}, fmt.Errorf("manifest must contain one JSON document")
	}
	if err := validateShape(raw); err != nil {
		return Manifest{}, err
	}
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	if err := manifest.validateValues(); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// Validate checks a manifest's structure and metadata without loading a module,
// inspecting deployment configuration or resolving cross-module ownership.
func (m Manifest) Validate() error {
	raw, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("encode manifest: %w", err)
	}
	if err := validateShape(raw); err != nil {
		return err
	}
	return m.validateValues()
}

var (
	versionPattern    = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-((0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)(\.(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*))?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)
	envNamePattern    = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	vocabularyPattern = regexp.MustCompile(`^(neutral|industry:[a-z][a-z0-9_-]*)$`)
)

func (m Manifest) validateValues() error {
	if m.Schema != SchemaVersion {
		return fmt.Errorf("manifest.schema must be %d", SchemaVersion)
	}
	if err := module.ValidateKey(m.Key); err != nil {
		return fmt.Errorf("manifest.key: %w", err)
	}
	if err := module.ValidateGroup(m.DefaultGroup); err != nil {
		return fmt.Errorf("manifest.defaultGroup: %w", err)
	}
	if m.DefaultGroup == m.Key {
		return fmt.Errorf("manifest.defaultGroup must differ from key %q", m.Key)
	}
	if m.ConfigRoot != m.Key {
		return fmt.Errorf("manifest.configRoot must equal key %q", m.Key)
	}
	if !versionPattern.MatchString(m.Version) {
		return fmt.Errorf("manifest.version must be a semantic version with major, minor and patch numbers")
	}
	if err := corecompat.Validate(m.Core); err != nil {
		return fmt.Errorf("manifest.core: %w", err)
	}
	for name, binding := range m.Facades {
		if !token.IsIdentifier(name) || !ast.IsExported(name) {
			return fmt.Errorf("manifest.facades accessor %q must be an exported Go identifier", name)
		}
		if !slices.Contains(m.Provides.Bindings, binding) {
			return fmt.Errorf("manifest.facades.%s refers to undeclared provided binding %q", name, binding)
		}
	}
	if !vocabularyPattern.MatchString(m.Vocabulary) {
		return fmt.Errorf("manifest.vocabulary must be neutral or industry:<name>")
	}
	if m.Kind != "" && m.Kind != "glue" && m.Kind != "target" {
		return fmt.Errorf("manifest.kind must be glue or target when present")
	}
	if m.Kind == "glue" && len(m.AutoWith) < 2 {
		return fmt.Errorf("manifest.autoWith must name at least two modules for glue")
	}
	if m.Kind != "glue" && len(m.AutoWith) != 0 {
		return fmt.Errorf("manifest.autoWith requires kind glue")
	}
	if err := ValidateTarget(m.Kind, m.Target); err != nil {
		return err
	}
	if err := validateSync(m.Sync); err != nil {
		return err
	}
	for _, list := range []namedList{
		{"requires.modules", m.Requires.Modules}, {"enhances.modules", m.Enhances.Modules},
		{"conflicts", m.Conflicts}, {"autoWith", m.AutoWith},
	} {
		for _, key := range list.values {
			if err := module.ValidateKey(key); err != nil {
				return fmt.Errorf("manifest.%s: %w", list.name, err)
			}
		}
	}
	for _, list := range []namedList{
		{"requires.modules", m.Requires.Modules}, {"requires.bindings", m.Requires.Bindings},
		{"enhances.modules", m.Enhances.Modules}, {"enhances.bindings", m.Enhances.Bindings},
		{"conflicts", m.Conflicts}, {"provides.bindings", m.Provides.Bindings}, {"provides.corePorts", m.Provides.CorePorts},
		{"runtimeRequires", m.RuntimeRequires}, {"settings", m.Settings}, {"permissions", m.Permissions},
		{"tables.landlord", m.Tables.Landlord}, {"tables.tenant", m.Tables.Tenant},
		{"migrations.landlord", m.Migrations.Landlord}, {"migrations.tenant", m.Migrations.Tenant},
		{"seeders.required", m.Seeders.Required}, {"seeders.demo", m.Seeders.Demo},
		{"routes.web", m.Routes.Web}, {"routes.api", m.Routes.API}, {"routes.admin", m.Routes.Admin},
		{"launcher", m.Launcher}, {"icons", m.Icons}, {"registries.jobTypes", m.Registries.JobTypes},
		{"registries.auditTypes", m.Registries.AuditTypes}, {"registries.features", m.Registries.Features},
		{"registries.scheduledTasks", m.Registries.ScheduledTasks}, {"registries.sequences", m.Registries.Sequences},
		{"licences", m.Licences}, {"legacyNames", m.LegacyNames}, {"autoWith", m.AutoWith},
	} {
		seen := make(map[string]bool, len(list.values))
		for _, value := range list.values {
			if seen[value] {
				return fmt.Errorf("manifest.%s repeats %q", list.name, value)
			}
			seen[value] = true
		}
	}
	seenEnv := make(map[string]bool, len(m.Env))
	for _, variable := range m.Env {
		if !envNamePattern.MatchString(variable.Name) {
			return fmt.Errorf("manifest.env name %q must use uppercase letters, digits and underscores, beginning with a letter", variable.Name)
		}
		if seenEnv[variable.Name] {
			return fmt.Errorf("manifest.env repeats %q", variable.Name)
		}
		seenEnv[variable.Name] = true
	}
	for _, name := range m.Licences {
		if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, `\:`) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			return fmt.Errorf("manifest.licences path %q must be a slash-separated file path relative to the module root", name)
		}
	}
	return validateUI(m.UI)
}

type namedList struct {
	name   string
	values []string
}

// JSON's ordinary struct decoder accepts duplicate and case-insensitive names,
// and converts null into zero values. Inspect the wire shape first so those
// ambiguities cannot silently change catalogue metadata. Struct tags supply the
// field names and optionality; there is no separate decoder field inventory.
func validateShape(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return validateJSONValue(decoder, reflect.TypeFor[Manifest](), "manifest", false)
}

func validateJSONValue(decoder *json.Decoder, typ reflect.Type, path string, allowEmptyString bool) error {
	token, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if typ == reflect.TypeFor[json.RawMessage]() {
		switch token.(type) {
		case nil, string, bool, json.Number:
			return nil
		default:
			return fmt.Errorf("%s must be a scalar JSON default", path)
		}
	}
	switch typ.Kind() {
	case reflect.Struct:
		if token != json.Delim('{') {
			return fmt.Errorf("%s must be an object", path)
		}
		fields := make(map[string]reflect.StructField, typ.NumField())
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			name, _ := jsonField(field)
			fields[name] = field
		}
		seen := make(map[string]bool, typ.NumField())
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			name, ok := key.(string)
			if !ok {
				return fmt.Errorf("%s object key must be a string", path)
			}
			field, known := fields[name]
			if !known {
				return fmt.Errorf("%s.%s is an unknown field", path, name)
			}
			if seen[name] {
				return fmt.Errorf("%s.%s is a repeated field", path, name)
			}
			seen[name] = true
			if err := validateJSONValue(decoder, field.Type, path+"."+name, field.Tag.Get("allowempty") == "true"); err != nil {
				return err
			}
		}
		if _, err := decoder.Token(); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		for i := 0; i < typ.NumField(); i++ {
			name, optional := jsonField(typ.Field(i))
			if !optional && !seen[name] {
				return fmt.Errorf("%s.%s is required", path, name)
			}
		}
	case reflect.Map:
		if token != json.Delim('{') || typ.Key().Kind() != reflect.String {
			return fmt.Errorf("%s must be an object with string keys", path)
		}
		seen := map[string]bool{}
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
			name, ok := key.(string)
			if !ok {
				return fmt.Errorf("%s object key must be a string", path)
			}
			if seen[name] {
				return fmt.Errorf("%s[%q] is a repeated key", path, name)
			}
			seen[name] = true
			if err := validateJSONValue(decoder, typ.Elem(), fmt.Sprintf("%s[%q]", path, name), false); err != nil {
				return err
			}
		}
		if _, err := decoder.Token(); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	case reflect.Slice:
		if token != json.Delim('[') {
			return fmt.Errorf("%s must be an array", path)
		}
		for index := 0; decoder.More(); index++ {
			if err := validateJSONValue(decoder, typ.Elem(), fmt.Sprintf("%s[%d]", path, index), false); err != nil {
				return err
			}
		}
		if _, err := decoder.Token(); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	case reflect.String:
		value, ok := token.(string)
		if !ok || (strings.TrimSpace(value) == "" && !(allowEmptyString && value == "")) {
			return fmt.Errorf("%s must be a non-empty string", path)
		}
	case reflect.Int, reflect.Uint, reflect.Uint64:
		if _, ok := token.(json.Number); !ok {
			return fmt.Errorf("%s must be an integer", path)
		}
	case reflect.Bool:
		if _, ok := token.(bool); !ok {
			return fmt.Errorf("%s must be a boolean", path)
		}
	default:
		return fmt.Errorf("%s has unsupported manifest type %s", path, typ)
	}
	return nil
}

func jsonField(field reflect.StructField) (name string, optional bool) {
	parts := strings.Split(field.Tag.Get("json"), ",")
	for _, option := range parts[1:] {
		optional = optional || option == "omitempty" || option == "omitzero"
	}
	return parts[0], optional
}
