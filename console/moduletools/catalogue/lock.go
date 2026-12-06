package catalogue

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/gorazana/core/internal/corepublication"
	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/semver"
)

// LockSchemaVersion versions provenance independently from module manifests.
const LockSchemaVersion = 1

// Lock records the source baseline of installed module code. It does not
// activate modules or forbid products from changing the copied source files.
type Lock struct {
	Publication LockPublication          `json:"publication,omitzero"`
	Schema      int                      `json:"schema"`
	Source      LockSource               `json:"source"`
	ModulePath  string                   `json:"modulePath"`
	Modules     map[string]LockedModule  `json:"modules"`
	Retired     map[string]RetiredModule `json:"retired"`
	// Purged remembers tenant tables module:purge removed. Backups taken
	// before the purge still list them; restore accepts such an archive and
	// skips those tables instead of refusing it. Absent in older locks.
	Purged map[string]PurgedModule `json:"purged,omitzero"`
	// Profile records the industry profile starter:init applied. Absent when
	// none was chosen.
	Profile LockProfile `json:"profile,omitzero"`
}

// LockPublication records the version and digests of installer-managed app files.
type LockPublication = corepublication.Baseline

// LockProfile records an applied industry profile: its key and variant, the
// label values it wrote (setting key to value, for the modules that own them
// whenever they are installed) and its content packs. Labels become each
// tenant's own; changing profile later never overwrites them silently.
type LockProfile struct {
	Key     string                `json:"key"`
	Variant string                `json:"variant"`
	Labels  map[string]LabelValue `json:"labels"`
	Packs   []string              `json:"packs"`
}

// ProductLabelsPath is the product's own words for generic nouns
// (core/blocks/labels.Product), committed with the product and compiled in
// by config/labels.go. starter:init writes it from the chosen profile;
// module:add adds the words of the modules it adds.
const ProductLabelsPath = "config/labels.json"

// Words are the recorded label values as product words by locale ("en",
// "fr"), for the label keys whose module is in only (every key when only
// is nil).
func (p LockProfile) Words(only map[string]bool) map[string]map[string]string {
	out := map[string]map[string]string{}
	for setting, value := range p.Labels {
		module, _, _ := strings.Cut(setting, ".")
		if only != nil && !only[module] {
			continue
		}
		words := map[string]string{"en": value.En}
		if value.Fr != "" {
			words["fr"] = value.Fr
		}
		out[setting] = words
	}
	return out
}

// PurgedModule records the tenant tables of a module whose data was purged.
type PurgedModule struct {
	PurgedAt string   `json:"purgedAt"`
	Tables   []string `json:"tables"`
}

// LockSource identifies the starter repository and the ref used as a baseline.
// A ref can be a release tag or an immutable commit. starter:init records the
// starter revision a product was created from; module:add reads its
// catalogue from there. Commit, when present, is the commit the ref resolved
// to when a module was fetched.
type LockSource struct {
	URL    string `json:"url"`
	Ref    string `json:"ref"`
	Commit string `json:"commit,omitempty"`
}

// LockedModule separates current placement (Group) from source provenance
// (From). Copied source paths end in the module key. A linked origin records
// the checkout path, absolute or relative to the application, without a copied
// source baseline or release version.
type LockedModule struct {
	Origin      string            `json:"origin"`
	Version     string            `json:"version,omitempty"`
	Group       string            `json:"group,omitempty" allowempty:"true"` // Empty means modules/<key>.
	From        string            `json:"from,omitempty"`
	InstalledAt string            `json:"installedAt,omitempty"`
	Files       map[string]string `json:"files,omitzero"` // Preserve a known empty baseline; nil means absent.
	// Source is where a fetched catalogue module came from: the release URL,
	// the ref asked for and the commit it resolved to. Absent for a module
	// copied from a local folder or this repository's catalogue/.
	Source LockSource `json:"source,omitzero"`
	// Observed records one successful boot under the application's selection.
	// Nil means no capture yet; an empty observation has explicit empty lists.
	Observed *ObservedModule `json:"observed,omitempty"`
}

// ObservedModule records contributed names and migration signatures. Tables
// remain owned by the installed manifest's storage declaration.
type ObservedModule struct {
	Names      []string    `json:"names"`
	Migrations ScopedNames `json:"migrations"`
}

// ScopedNames is the retained lock-file wire shape. It is not a package manifest
// declaration; observed retirement records remain separate from schema 2.
type ScopedNames struct {
	Installation []string `json:"landlord"`
	Tenant       []string `json:"tenant"`
}

type namedList struct {
	name   string
	values []string
}

var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-((0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)(\.(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*))?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)

// RetiredModule records retained data without installing or dropping anything.
// Tenant tables keep their registration order (parents before children):
// module:purge drops them in reverse. Migration signatures are recorded per
// realm because the landlord and tenant histories are separate tables.
type RetiredModule struct {
	RemovedAt  string      `json:"removedAt"`
	Tables     ScopedNames `json:"tables"`
	Migrations ScopedNames `json:"migrations"`
	// Names lists every registry name the module had registered at removal,
	// whatever its namespace, sorted. module:purge removes rows stored under
	// them. Absent in records written before names were recorded.
	Names []string `json:"names,omitempty"`
	// Leftover marks what an earlier version of the installed module with the
	// same key left behind (module:add of a version that no longer registers
	// it). It is the only retired record allowed beside an installed key.
	Leftover bool `json:"leftover,omitempty"`
}

// DecodeLock reads one strict JSON lock. Unknown, repeated, incorrectly cased
// and null fields are rejected, including keys inside provenance maps.
func DecodeLock(reader io.Reader) (Lock, error) {
	decoder := json.NewDecoder(reader)
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return Lock{}, fmt.Errorf("decode lock: %w", err)
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return Lock{}, fmt.Errorf("after lock: %w", err)
		}
		return Lock{}, fmt.Errorf("lock must contain one JSON document")
	}
	if err := validateLockShape(raw); err != nil {
		return Lock{}, err
	}
	var lock Lock
	if err := json.Unmarshal(raw, &lock); err != nil {
		return Lock{}, fmt.Errorf("decode lock: %w", err)
	}
	if err := lock.validateValues(); err != nil {
		return Lock{}, err
	}
	return lock, nil
}

// Validate checks the wire contract and provenance values without reading the
// filesystem, contacting the source repository or comparing locally edited code.
func (lock Lock) Validate() error {
	raw, err := json.Marshal(lock)
	if err != nil {
		return fmt.Errorf("encode lock: %w", err)
	}
	if err := validateLockShape(raw); err != nil {
		return err
	}
	return lock.validateValues()
}

func validateLockShape(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	return validateJSONValue(decoder, reflect.TypeFor[Lock](), "lock", false)
}

var (
	fileHashPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	commitPattern   = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	lockDatePattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
	// Retired tables are SQL identifiers used by storage tooling; they are
	// recorded facts, so the module owner-prefix rule does not apply to them.
	retiredTablePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

func (lock Lock) validateValues() error {
	if lock.Schema != LockSchemaVersion {
		return fmt.Errorf("lock.schema must be %d", LockSchemaVersion)
	}
	if pub := lock.Publication; pub.Files != nil {
		if !semver.IsValid(pub.Version) {
			return fmt.Errorf("lock.publication.version must be a Go semantic version")
		}
		for name, hash := range pub.Files {
			if !portableRelativePath(name) || !fileHashPattern.MatchString(hash) {
				return fmt.Errorf("lock.publication.files has invalid path or SHA-256 digest for %q", name)
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(lock.Modules)) {
		item := lock.Modules[key]
		location := fmt.Sprintf("lock.modules[%q]", key)
		if err := manifest.CheckKey(key); err != nil {
			return fmt.Errorf("%s: %w", location, err)
		}
		switch item.Origin {
		case "base", "catalogue":
			if item.Version == "" || item.From == "" {
				return fmt.Errorf("%s requires version and from for origin %q", location, item.Origin)
			}
		case "local":
		case "linked":
			if !linkedSourcePath(item.From) || item.Version != "" || item.Files != nil || item.Source != (LockSource{}) {
				return fmt.Errorf("%s requires a clean checkout from path and no version, files or source for origin linked", location)
			}
		default:
			return fmt.Errorf("%s.origin must be base, catalogue, local or linked", location)
		}
		if item.Version != "" && !versionPattern.MatchString(item.Version) {
			return fmt.Errorf("%s.version must be a semantic version with major, minor and patch numbers", location)
		}
		if item.Group != "" {
			if err := manifest.CheckGroup(item.Group); err != nil {
				return fmt.Errorf("%s.group: %w", location, err)
			}
			if _, occupied := lock.Modules[item.Group]; occupied {
				return fmt.Errorf("%s.group %q is an installed module key", location, item.Group)
			}
		}
		if item.Origin != "linked" && item.From != "" && (!portableRelativePath(item.From) || path.Base(item.From) != key) {
			return fmt.Errorf("%s.from must be a relative source path ending in %q", location, key)
		}
		if item.Source != (LockSource{}) && (item.Source.URL == "" || item.Source.Ref == "" || item.Source.Commit != "" && !commitPattern.MatchString(item.Source.Commit)) {
			return fmt.Errorf("%s.source needs url and ref, and commit (when present) must be a full hexadecimal object name", location)
		}
		if item.InstalledAt != "" && !validLockDate(item.InstalledAt) {
			return fmt.Errorf("%s.installedAt must be a calendar date in YYYY-MM-DD form", location)
		}
		for _, name := range slices.Sorted(maps.Keys(item.Files)) {
			hash := item.Files[name]
			if !portableRelativePath(name) || generatedTypeScript(name) {
				return fmt.Errorf("%s.files path %q must be a relative source file, excluding *.generated.ts", location, name)
			}
			if !fileHashPattern.MatchString(hash) {
				return fmt.Errorf("%s.files[%q] must be sha256: followed by 64 lowercase hexadecimal digits", location, name)
			}
		}
		if item.Observed != nil {
			if err := validateNamedLists(location+".observed", namedList{"names", item.Observed.Names}); err != nil {
				return err
			}
			if err := validateScopedNames(location+".observed.migrations", item.Observed.Migrations); err != nil {
				return err
			}
		}
	}
	retiredTables := map[string]string{}
	for _, key := range slices.Sorted(maps.Keys(lock.Retired)) {
		item := lock.Retired[key]
		location := fmt.Sprintf("lock.retired[%q]", key)
		if err := manifest.CheckKey(key); err != nil {
			return fmt.Errorf("%s: %w", location, err)
		}
		if _, installed := lock.Modules[key]; installed != item.Leftover {
			if installed {
				return fmt.Errorf("%s is also installed (only a leftover record may be)", location)
			}
			return fmt.Errorf("%s is a leftover record but %s is not installed", location, key)
		}
		if !validLockDate(item.RemovedAt) {
			return fmt.Errorf("%s.removedAt must be a calendar date in YYYY-MM-DD form", location)
		}
		if err := validateScopedNames(location+".tables", item.Tables); err != nil {
			return err
		}
		if err := validateScopedNames(location+".migrations", item.Migrations); err != nil {
			return err
		}
		if err := validateNamedLists(location, namedList{"names", item.Names}); err != nil {
			return err
		}
		// A table is retained in exactly one realm, by exactly one module.
		for _, table := range append(slices.Clone(item.Tables.Installation), item.Tables.Tenant...) {
			if !retiredTablePattern.MatchString(table) {
				return fmt.Errorf("%s.tables names invalid table %q", location, table)
			}
			if previous, exists := retiredTables[table]; exists {
				return fmt.Errorf("%s.tables repeats %q, already retained by %s", location, table, previous)
			}
			retiredTables[table] = location
		}
	}
	for _, key := range slices.Sorted(maps.Keys(lock.Purged)) {
		item := lock.Purged[key]
		location := fmt.Sprintf("lock.purged[%q]", key)
		if err := manifest.CheckKey(key); err != nil {
			return fmt.Errorf("%s: %w", location, err)
		}
		if !validLockDate(item.PurgedAt) {
			return fmt.Errorf("%s.purgedAt must be a calendar date in YYYY-MM-DD form", location)
		}
		for _, table := range item.Tables {
			if !retiredTablePattern.MatchString(table) {
				return fmt.Errorf("%s.tables names invalid table %q", location, table)
			}
			// A table is either still retained or purged, never both.
			if previous, exists := retiredTables[table]; exists {
				return fmt.Errorf("%s.tables repeats %q, already recorded by %s", location, table, previous)
			}
			retiredTables[table] = location
		}
	}
	if lock.Profile.Key != "" || lock.Profile.Variant != "" || lock.Profile.Labels != nil || lock.Profile.Packs != nil {
		if manifest.CheckKey(lock.Profile.Key) != nil || manifest.CheckKey(lock.Profile.Variant) != nil {
			return fmt.Errorf("lock.profile needs a valid key and variant")
		}
		for setting, value := range lock.Profile.Labels {
			if !LabelSetting(setting) || !plainText(value.En) || value.Fr != "" && !plainText(value.Fr) {
				return fmt.Errorf("lock.profile.labels[%q] must be a <module>.labels.<noun> setting with plain text", setting)
			}
		}
		for _, pack := range lock.Profile.Packs {
			if prefix, _, ok := strings.Cut(pack, "."); !ok || prefix != lock.Profile.Key {
				return fmt.Errorf("lock.profile.packs: %q is not a pack of %s", pack, lock.Profile.Key)
			}
		}
	}
	return nil
}

func validateScopedNames(location string, names ScopedNames) error {
	return validateNamedLists(location,
		namedList{"landlord", names.Installation}, namedList{"tenant", names.Tenant})
}

func validateNamedLists(location string, lists ...namedList) error {
	for _, list := range lists {
		seen := map[string]bool{}
		for _, name := range list.values {
			if seen[name] {
				return fmt.Errorf("%s.%s repeats %q", location, list.name, name)
			}
			if name == "" || strings.TrimSpace(name) != name || strings.IndexFunc(name, unicode.IsControl) >= 0 {
				return fmt.Errorf("%s.%s has an empty or padded name %q", location, list.name, name)
			}
			seen[name] = true
		}
	}
	return nil
}

func validLockDate(value string) bool {
	if !lockDatePattern.MatchString(value) {
		return false
	}
	date, err := time.Parse("2006-01-02", value)
	return err == nil && date.Year() > 0
}
