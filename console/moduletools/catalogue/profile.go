package catalogue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/gorazana/core/module"
)

// ProfilesDirectory holds the machine-readable industry profiles
// (catalogue plan section 4; profiles/README.md in the plan folder). A
// profile installs nothing: it suggests modules, label values and content
// packs. Industry words live only in these files, never in core.
const ProfilesDirectory = "catalogue/profiles"

// ProfileSchemaVersion versions the profile file format.
const ProfileSchemaVersion = 1

// Profile marks. Required modules cannot be unticked while the profile is
// chosen; Recommended ones start ticked; Optional ones start unticked.
const (
	MarkRequired    = "required"
	MarkRecommended = "recommended"
	MarkOptional    = "optional"
)

// EveryVariant keys a label value that applies to every variant.
const EveryVariant = "*"

// Profile is one catalogue/profiles/<key>.json file.
type Profile struct {
	Schema         int                              `json:"schema"`
	Key            string                           `json:"key"`
	Title          string                           `json:"title"`
	Summary        string                           `json:"summary"`
	Document       string                           `json:"document,omitempty"`
	DefaultVariant string                           `json:"defaultVariant"`
	Variants       []ProfileVariant                 `json:"variants"`
	Modules        []ProfileModule                  `json:"modules"`
	Labels         map[string]map[string]LabelValue `json:"labels"`
	// Neutral, product-wide default titles for role starter presets.
	RolePresets map[string]LabelValue `json:"rolePresets,omitempty"`
	Packs       []ProfilePack         `json:"packs"`
}

// ProfileVariant narrows a profile and suggests the everyday name of the
// organisations the product serves.
type ProfileVariant struct {
	Key         string      `json:"key"`
	Title       string      `json:"title"`
	TenantLabel TenantLabel `json:"tenantLabel"`
}

// TenantLabel is a suggestion for APP_TENANT_LABEL and its plural.
type TenantLabel struct {
	One   string `json:"one"`
	Other string `json:"other"`
}

// ProfileModule is one suggested module. Area is set for modules whose
// spec area differs from what their manifest says, or that have no manifest
// in the catalogue yet. Variants overrides the mark for named variants.
type ProfileModule struct {
	Key      string            `json:"key"`
	Mark     string            `json:"mark"`
	Reason   string            `json:"reason"`
	Area     string            `json:"area,omitempty"`
	Variants map[string]string `json:"variants,omitempty"`
}

// LabelValue is one display label, English and optionally French.
type LabelValue struct {
	En string `json:"en"`
	Fr string `json:"fr,omitempty"`
}

// ProfilePack is a content pack: code lists, templates, roles. Demo packs
// hold synthetic data and install only with --demo.
type ProfilePack struct {
	Key    string   `json:"key"`
	UsedBy []string `json:"usedBy"`
	Demo   bool     `json:"demo,omitempty"`
}

// Suggestion is a profile module resolved for one variant.
type Suggestion struct {
	Key    string `json:"key"`
	Mark   string `json:"mark"`
	Reason string `json:"reason"`
	Area   string `json:"area,omitempty"`
}

// ReadProfile reads and validates catalogue/profiles/<key>.json below root.
func ReadProfile(root, key string) (Profile, error) {
	if err := module.ValidateKey(key); err != nil {
		return Profile{}, fmt.Errorf("profile: %w", err)
	}
	raw, err := readInventoryFile(root, ProfilesDirectory+"/"+key+".json")
	if errors.Is(err, fs.ErrNotExist) {
		names, _ := ProfileKeys(root)
		if len(names) == 0 {
			return Profile{}, fmt.Errorf("profile %q is not available: %s holds no profiles in this checkout", key, ProfilesDirectory)
		}
		return Profile{}, fmt.Errorf("profile %q is not available; choose one of: %s", key, strings.Join(names, ", "))
	}
	if err != nil {
		return Profile{}, err
	}
	profile, err := DecodeProfile(bytes.NewReader(raw))
	if err != nil {
		return Profile{}, fmt.Errorf("%s/%s.json: %w", ProfilesDirectory, key, err)
	}
	if profile.Key != key {
		return Profile{}, fmt.Errorf("%s/%s.json declares key %q", ProfilesDirectory, key, profile.Key)
	}
	return profile, nil
}

// ProfileKeys lists the profiles below root, sorted. A missing folder is an
// empty list: a product created by starter:init carries no profiles.
func ProfileKeys(root string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(ProfilesDirectory)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var keys []string
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), ".json")
		if ok && entry.Type().IsRegular() && module.ValidateKey(name) == nil {
			keys = append(keys, name)
		}
	}
	slices.Sort(keys)
	return keys, nil
}

// ReadProfiles reads every profile below root.
func ReadProfiles(root string) ([]Profile, error) {
	keys, err := ProfileKeys(root)
	if err != nil {
		return nil, err
	}
	profiles := make([]Profile, 0, len(keys))
	for _, key := range keys {
		profile, err := ReadProfile(root, key)
		if err != nil {
			return nil, err
		}
		profiles = append(profiles, profile)
	}
	return profiles, nil
}

// DecodeProfile reads one strict profile document.
func DecodeProfile(reader io.Reader) (Profile, error) {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	var profile Profile
	if err := decoder.Decode(&profile); err != nil {
		return Profile{}, fmt.Errorf("decode profile: %w", err)
	}
	if decoder.More() {
		return Profile{}, errors.New("profile must contain one JSON document")
	}
	return profile, profile.Validate()
}

func validMark(mark string) bool {
	return mark == MarkRequired || mark == MarkRecommended || mark == MarkOptional
}

func plainText(value string) bool {
	return strings.TrimSpace(value) == value && value != "" && strings.IndexFunc(value, unicode.IsControl) < 0
}

// Validate checks the profile's own consistency. Whether its modules exist
// is a fact of the catalogue, not of the profile: a profile may suggest
// modules whose specs are not built yet.
func (p Profile) Validate() error {
	if p.Schema != ProfileSchemaVersion {
		return fmt.Errorf("schema must be %d", ProfileSchemaVersion)
	}
	if err := module.ValidateKey(p.Key); err != nil {
		return fmt.Errorf("key: %w", err)
	}
	if !plainText(p.Title) || !plainText(p.Summary) {
		return errors.New("title and summary must be plain text")
	}
	variants := map[string]bool{}
	for _, variant := range p.Variants {
		if err := module.ValidateKey(variant.Key); err != nil {
			return fmt.Errorf("variant: %w", err)
		}
		if variants[variant.Key] {
			return fmt.Errorf("variant %q repeats", variant.Key)
		}
		variants[variant.Key] = true
		if !plainText(variant.Title) || !plainText(variant.TenantLabel.One) || !plainText(variant.TenantLabel.Other) {
			return fmt.Errorf("variant %q needs a title and both tenant labels", variant.Key)
		}
	}
	if !variants[p.DefaultVariant] {
		return fmt.Errorf("defaultVariant %q is not a variant", p.DefaultVariant)
	}
	seen := map[string]bool{}
	for _, item := range p.Modules {
		if err := module.ValidateKey(item.Key); err != nil {
			return fmt.Errorf("module: %w", err)
		}
		if seen[item.Key] {
			return fmt.Errorf("module %q repeats", item.Key)
		}
		seen[item.Key] = true
		if module.Base(item.Key) {
			return fmt.Errorf("module %q is a base module: base modules are always installed, not suggested", item.Key)
		}
		if !validMark(item.Mark) || !plainText(item.Reason) {
			return fmt.Errorf("module %q needs a mark (required, recommended or optional) and a reason", item.Key)
		}
		if item.Area != "" {
			if err := module.ValidateGroup(item.Area); err != nil {
				return fmt.Errorf("module %q area: %w", item.Key, err)
			}
		}
		for variant, mark := range item.Variants {
			if !variants[variant] || !validMark(mark) {
				return fmt.Errorf("module %q: variant %q mark %q is invalid", item.Key, variant, mark)
			}
		}
	}
	// Do not permit accidental new roles or blank/unsafe display labels.
	allowedRoles := map[string]bool{
		"cash_desk": true, "finance_officer": true, "records_officer": true,
		"people_officer": true, "payroll_officer": true, "approver": true,
		"self_service": true,
	}
	for key, value := range p.RolePresets {
		if !allowedRoles[key] || !plainText(value.En) || !plainText(value.Fr) {
			return fmt.Errorf("role preset %q needs a known key and plain English/French titles", key)
		}
	}
	for setting, values := range p.Labels {
		if !LabelSetting(setting) {
			return fmt.Errorf("label %q must be <module>.labels.<noun>", setting)
		}
		for variant, value := range values {
			if variant != EveryVariant && !variants[variant] {
				return fmt.Errorf("label %q names unknown variant %q", setting, variant)
			}
			if !plainText(value.En) || value.Fr != "" && !plainText(value.Fr) {
				return fmt.Errorf("label %q (%s) must be plain text", setting, variant)
			}
		}
	}
	packs := map[string]bool{}
	for _, pack := range p.Packs {
		prefix, name, ok := strings.Cut(pack.Key, ".")
		if !ok || prefix != p.Key || module.ValidateKey(name) != nil || packs[pack.Key] {
			return fmt.Errorf("pack %q must be %s.<name>, once", pack.Key, p.Key)
		}
		packs[pack.Key] = true
	}
	return nil
}

var labelSetting = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}\.labels\.[a-z][a-z0-9_]{0,31}$`)

// LabelSetting reports whether name is a per-tenant label setting
// <module>.labels.<noun>.
func LabelSetting(name string) bool { return labelSetting.MatchString(name) }

// ResolveVariant returns the named variant, or the default for "".
func (p Profile) ResolveVariant(key string) (ProfileVariant, error) {
	if key == "" {
		key = p.DefaultVariant
	}
	var names []string
	for _, variant := range p.Variants {
		if variant.Key == key {
			return variant, nil
		}
		names = append(names, variant.Key)
	}
	return ProfileVariant{}, fmt.Errorf("profile %s has no variant %q; choose one of: %s", p.Key, key, strings.Join(names, ", "))
}

// Suggestions lists the profile's modules with their marks for a variant,
// in the profile's order.
func (p Profile) Suggestions(variant string) []Suggestion {
	if variant == "" {
		variant = p.DefaultVariant
	}
	out := make([]Suggestion, 0, len(p.Modules))
	for _, item := range p.Modules {
		mark := item.Mark
		if override, ok := item.Variants[variant]; ok {
			mark = override
		}
		out = append(out, Suggestion{Key: item.Key, Mark: mark, Reason: item.Reason, Area: item.Area})
	}
	return out
}

// LabelsFor resolves every label value for a variant.
func (p Profile) LabelsFor(variant string) map[string]LabelValue {
	if variant == "" {
		variant = p.DefaultVariant
	}
	out := map[string]LabelValue{}
	for setting, values := range p.Labels {
		if value, ok := values[variant]; ok {
			out[setting] = value
		} else if value, ok := values[EveryVariant]; ok {
			out[setting] = value
		}
	}
	// Preserve the existing product labels pipeline. A preset title is an
	// Access label in the generated product, not an organisation override.
	for key, value := range p.RolePresets {
		out["access.labels.role_"+key] = LabelValue{En: value.En + " | " + value.En, Fr: value.Fr + " | " + value.Fr}
	}
	return out
}

// PackKeys lists the content packs to record; demo packs only with demo.
func (p Profile) PackKeys(demo bool) []string {
	out := []string{}
	for _, pack := range p.Packs {
		if !pack.Demo || demo {
			out = append(out, pack.Key)
		}
	}
	return out
}
