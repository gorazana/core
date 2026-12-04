package upgradepkg

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// This is the existing archtest finding wire format, not manifest metadata.
// Historical table authority comes only from the schema-1 tables being converted.
type tableBaselineRecord struct {
	Rule    string `json:"rule"`
	Path    string `json:"path"`
	Symbol  string `json:"symbol,omitempty"`
	Detail  string `json:"detail"`
	Line    int    `json:"line,omitempty"`
	Warning bool   `json:"warning,omitempty"`
}

func (r tableBaselineRecord) identity() string {
	return fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%t", r.Rule, r.Path, r.Symbol, r.Detail, r.Warning)
}

func planTableBaseline(source, baseline Source, old historicalManifest) (*Edit, error) {
	if baseline.File == "" {
		baseline.File = filepath.Join(filepath.Dir(source.File), "testing", "archtest", "baseline", "P-3.json")
	}
	if filepath.Base(baseline.File) != "P-3.json" {
		return nil, fmt.Errorf("table baseline must select a P-3.json file")
	}
	entries, rawEntries, err := readTableBaseline(baseline)
	if err != nil {
		return nil, err
	}
	declared := map[string]tableBaselineRecord{}
	for _, storage := range []struct {
		symbol string
		tables []string
	}{{"storage.installation", old.Tables.Installation}, {"storage.scoped", old.Tables.Scoped}} {
		for _, name := range storage.tables {
			prefix := old.Key + "_"
			if strings.HasPrefix(name, prefix) && len(name) > len(prefix) {
				continue
			}
			entry := tableBaselineRecord{Rule: "P-3", Path: "module.json", Symbol: storage.symbol, Detail: "registered name must start with " + prefix + ": " + name}
			declared[entry.identity()] = entry
		}
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		if path.Base(strings.ReplaceAll(entry.Path, `\`, "/")) != "module.json" || !strings.HasPrefix(entry.Symbol, "storage.") {
			continue
		}
		key := entry.identity()
		if _, ok := declared[key]; !ok {
			return nil, fmt.Errorf("%s: stale or conflicting P-3 table baseline: %s [%s] %s", baseline.File, entry.Path, entry.Symbol, entry.Detail)
		}
		if seen[key] {
			return nil, fmt.Errorf("%s: duplicate P-3 table baseline: %s", baseline.File, entry.Detail)
		}
		seen[key] = true
	}
	var additions []tableBaselineRecord
	for key, entry := range declared {
		if !seen[key] {
			additions = append(additions, entry)
		}
	}
	if len(additions) == 0 {
		return nil, nil
	}
	slices.SortFunc(additions, func(a, b tableBaselineRecord) int { return strings.Compare(a.identity(), b.identity()) })
	for _, entry := range additions {
		raw, err := json.Marshal(entry)
		if err != nil {
			return nil, err
		}
		rawEntries = append(rawEntries, raw)
	}
	after, err := json.MarshalIndent(rawEntries, "", "  ")
	if err != nil {
		return nil, err
	}
	return &Edit{File: baseline.File, Before: bytes.Clone(baseline.Data), After: append(after, '\n')}, nil
}

func readTableBaseline(source Source) ([]tableBaselineRecord, []json.RawMessage, error) {
	if source.Data == nil {
		return nil, nil, nil
	}
	bad := func(err error) ([]tableBaselineRecord, []json.RawMessage, error) {
		return nil, nil, fmt.Errorf("table baseline %s: %w", source.File, err)
	}
	if !utf8.Valid(source.Data) {
		return bad(fmt.Errorf("must be valid UTF-8"))
	}
	decoder := json.NewDecoder(bytes.NewReader(source.Data))
	decoder.UseNumber()
	root, err := readManifestJSON(decoder, source.Data, 0)
	if err != nil {
		return bad(err)
	}
	if root.items == nil {
		return bad(fmt.Errorf("must be an array of finding records"))
	}
	if _, err := decoder.Token(); err != io.EOF {
		return bad(fmt.Errorf("must contain one JSON document"))
	}
	var entries []tableBaselineRecord
	var rawEntries []json.RawMessage
	for index, node := range root.items {
		if node.fields == nil {
			return bad(fmt.Errorf("entry %d must be a finding object", index))
		}
		for name, field := range node.fields {
			switch name {
			case "rule", "path", "symbol", "detail", "line", "warning":
				if field.value == nil {
					return bad(fmt.Errorf("entry %d field %s must not be null", index, name))
				}
			default:
				return bad(fmt.Errorf("entry %d has unknown field %q", index, name))
			}
		}
		raw := source.Data[node.start:node.end]
		var entry tableBaselineRecord
		if err := json.Unmarshal(raw, &entry); err != nil {
			return bad(err)
		}
		if entry.Rule != "P-3" || entry.Path == "" || entry.Detail == "" || entry.Line < 0 {
			return bad(fmt.Errorf("entry %d is not a valid P-3 finding", index))
		}
		entries = append(entries, entry)
		rawEntries = append(rawEntries, bytes.Clone(raw))
	}
	return entries, rawEntries, nil
}
