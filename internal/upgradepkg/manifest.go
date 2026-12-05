package upgradepkg

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/semver"
)

// ManifestProvider pairs installed schema-2 bytes with independently verified
// Go-module identity. Package versions never determine interface versions.
type ManifestProvider struct {
	Package string
	Source  Source
}

// ManifestOptions supplies all authority for one exact release stage. The
// caller resolves the target Core table and installed providers without writes
// to the package being upgraded; the planner performs no filesystem access.
type ManifestOptions struct {
	Release   string
	Package   string
	CoreTable Source
	Providers []ManifestProvider
	// TableBaseline selects the package's P-3.json and its existing contents.
	// An empty File uses testing/archtest/baseline beside the source manifest;
	// nil Data means the file does not exist. Only schema 1 conversion uses it.
	TableBaseline Source
}

// ManifestPlan contains either verified edits or blocking manual diagnostics.
// Notes describe removed derived metadata and do not block an upgrade.
type ManifestPlan struct {
	Edits       []Edit
	Diagnostics []Diagnostic
	Notes       []string
}

// PlanManifest validates and plans one release-stage manifest edit. An unknown
// schema or capability yields located diagnostics with no edits. Malformed
// input or authority returns an error with no edits; inputs are never modified.
func PlanManifest(source Source, opts ManifestOptions) (ManifestPlan, error) {
	var plan ManifestPlan
	if !stableZeroVersion(opts.Release) {
		return plan, fmt.Errorf("manifest stage requires an exact stable 0.x release")
	}
	if err := validatePackageIdentity(opts.Package); err != nil {
		return plan, err
	}
	root, err := parseManifestJSON(source.Data)
	if err != nil {
		return plan, err
	}
	schema, err := manifestSchema(root)
	if err != nil {
		return plan, err
	}
	if schema != "1" && schema != "2" {
		plan.Diagnostics = []Diagnostic{manifestDiagnostic(source, opts.Release, root.at("schema"), "manifest-schema",
			fmt.Sprintf("manifest schema %s is unsupported; migrate this schema manually", schema), "docs/guide/upgrade-v0.8.0.md#manifest")}
		return plan, nil
	}
	if schema == "2" || semver.Compare(opts.Release, "v0.8.0") < 0 {
		after, err := SetCoreRange(source.Data, opts.Package, "^"+strings.TrimPrefix(opts.Release, "v"))
		if err != nil {
			return plan, err
		}
		return manifestEdit(source, after, plan), nil
	}
	old, err := decodeHistorical(source.Data, root, opts.Package)
	if err != nil {
		return plan, err
	}
	authority, err := loadCapabilityAuthority(opts)
	if err != nil {
		return plan, err
	}
	provided, required, reports := convertManifestCapabilities(source, root, old, opts, authority)
	plan.Diagnostics = append(plan.Diagnostics, reports...)
	plan.Diagnostics = append(plan.Diagnostics, historicalManualMetadata(source, root, old, opts.Release)...)
	slices.SortFunc(plan.Diagnostics, func(a, b Diagnostic) int {
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		if a.Column != b.Column {
			return a.Column - b.Column
		}
		return strings.Compare(a.RuleID, b.RuleID)
	})
	for _, name := range historicalDerivedFields {
		if root.at(strings.Split(name, ".")...) != nil {
			plan.Notes = append(plan.Notes, "Removed derived metadata "+name+"; capabilities declare dependencies.")
		}
	}
	if root.at("defaultGroup") != nil {
		plan.Notes = append(plan.Notes, "Removed placement metadata defaultGroup. First installs are flat; choose a group explicitly with gorazana add --group. Move an already installed module with module:move --group.")
	}
	if len(plan.Diagnostics) != 0 {
		return plan, nil
	}
	after, err := convertHistoricalManifest(source.Data, root, old, opts, provided, required)
	if err != nil {
		return ManifestPlan{}, err
	}
	if _, err := decodeCurrentManifest(after, opts.Package); err != nil {
		return ManifestPlan{}, fmt.Errorf("converted manifest: %w", err)
	}
	baseline, err := planTableBaseline(source, opts.TableBaseline, old)
	if err != nil {
		return ManifestPlan{}, err
	}
	plan = manifestEdit(source, after, plan)
	if baseline != nil {
		plan.Edits = append(plan.Edits, *baseline)
	}
	return plan, nil
}

func manifestEdit(source Source, after []byte, plan ManifestPlan) ManifestPlan {
	if !bytes.Equal(source.Data, after) {
		plan.Edits = []Edit{{File: source.File, Before: bytes.Clone(source.Data), After: after}}
	}
	return plan
}

func historicalManualMetadata(source Source, root *jsonValue, old historicalManifest, release string) []Diagnostic {
	var reports []Diagnostic
	for _, node := range root.at("conflicts").items {
		reports = append(reports, manifestDiagnostic(source, release, node, "manifest-conflicts",
			"module-key conflicts require an explicit capability declaration; migrate this conflict manually", "docs/guide/upgrade-v0.8.0.md#manifest"))
	}
	if len(old.Target.Files) != 0 {
		reports = append(reports, manifestDiagnostic(source, release, root.at("target"), "manifest-target",
			"target files require explicit target modes; migrate target declarations using the target owner's contract", "docs/guide/upgrade-v0.8.0.md#manifest"))
	}
	if len(old.Sync.Entities) != 0 {
		reports = append(reports, manifestDiagnostic(source, release, root.at("sync"), "manifest-sync",
			"entity sync declarations belong to the target owner; move them to its own manifest before conversion", "docs/guide/upgrade-v0.8.0.md#manifest"))
	}
	return reports
}

func convertHistoricalManifest(raw []byte, root *jsonValue, old historicalManifest, opts ManifestOptions, provided []manifest.Capability, required []manifest.Requirement) ([]byte, error) {
	fields := map[string]json.RawMessage{}
	for _, name := range []string{"key", "version", "title", "summary", "kind", "licences"} {
		if node := root.at(name); node != nil {
			fields[name] = raw[node.start:node.end]
		}
	}
	fields["schema"] = json.RawMessage("2")
	fields["package"], _ = json.Marshal(opts.Package)
	fields["core"], _ = json.Marshal("^" + strings.TrimPrefix(opts.Release, "v"))
	if len(provided) != 0 {
		fields["provides"], _ = json.Marshal(provided)
	}
	if len(required) != 0 {
		fields["requires"], _ = json.Marshal(required)
	}
	storage := struct {
		Installation []string `json:"installation"`
		Scoped       []string `json:"scoped"`
	}{old.Tables.Installation, old.Tables.Scoped}
	fields["storage"], _ = json.Marshal(storage)
	if len(old.Env) != 0 {
		entries := make([]map[string]json.RawMessage, 0, len(old.Env))
		for _, item := range root.at("env").items {
			entry := map[string]json.RawMessage{}
			for _, name := range []string{"name", "default", "secret"} {
				if node := item.at(name); node != nil {
					entry[name] = raw[node.start:node.end]
				}
			}
			entries = append(entries, entry)
		}
		encoded, err := encodeManifestJSON(entries)
		if err != nil {
			return nil, err
		}
		fields["env"] = encoded
	}
	if node := root.at("ui"); node != nil {
		encoded, err := encodeManifestJSON(map[string]json.RawMessage{"special": raw[node.start:node.end]})
		if err != nil {
			return nil, err
		}
		fields["ui"] = encoded
	}
	return encodeManifestJSON(fields)
}

func encodeManifestJSON(value any) ([]byte, error) {
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}
