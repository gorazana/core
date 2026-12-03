package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/gorazana/core/module/manifest"
)

// IndexFile is the catalogue index (catalogue plan section 4): the modules
// catalogue/ offers, their versions and placement groups. It is generated
// from module manifests (go run ./tools/modules catalogue:index) and read by
// module:add before it fetches the explicitly requested module folders.
const IndexFile = "catalogue/catalogue.json"

// IndexSchemaVersion versions the index format.
const IndexSchemaVersion = 1

// Index is catalogue/catalogue.json.
type Index struct {
	Schema int `json:"schema"`
	// Version is the selected Core descriptor's package release. It is
	// independent of capability API versions and each package's own version.
	Version string       `json:"version"`
	Modules []IndexEntry `json:"modules"`
}

// IndexEntry is one catalogue module.
type IndexEntry struct {
	Key     string `json:"key"`
	Group   string `json:"group"`
	Path    string `json:"path"`
	Kind    string `json:"kind"`
	Version string `json:"version"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
}

// Entry returns the module with key.
func (index Index) Entry(key string) (IndexEntry, bool) {
	for _, entry := range index.Modules {
		if entry.Key == key {
			return entry, true
		}
	}
	return IndexEntry{}, false
}

// BuildIndex generates the index from the catalogue/ folder below root.
func BuildIndex(root string) (Index, error) {
	inventory, err := ReadInventory(root)
	if err != nil {
		return Index{}, err
	}
	for _, diagnostic := range inventory.Diagnostics {
		if strings.HasPrefix(diagnostic.Path, "catalogue/") {
			return Index{}, fmt.Errorf("%s %s: %s", diagnostic.Code, diagnostic.Path, diagnostic.Message)
		}
	}
	core, err := readSelectedCoreManifest(context.Background(), inventory.Root)
	if err != nil {
		return Index{}, err
	}
	index := Index{Schema: IndexSchemaVersion, Version: core.Version, Modules: []IndexEntry{}}
	for _, entry := range inventory.Available {
		if entry.Manifest == nil {
			return Index{}, fmt.Errorf("%s has no valid module.json", entry.Path)
		}
		m := entry.Manifest
		index.Modules = append(index.Modules, IndexEntry{
			Key: m.Key, Group: entry.Group, Path: entry.Path, Kind: m.Kind, Version: m.Version, Title: m.Title, Summary: m.Summary,
		})
	}
	return index, nil
}

// EncodeIndex is the committed form of the index.
func EncodeIndex(index Index) ([]byte, error) {
	encoded, err := json.MarshalIndent(index, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(encoded, '\n'), nil
}

// DecodeIndex reads an index strictly.
func DecodeIndex(r io.Reader) (Index, error) {
	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()
	var index Index
	if err := decoder.Decode(&index); err != nil {
		return Index{}, fmt.Errorf("catalogue index: %w", err)
	}
	if index.Schema != IndexSchemaVersion {
		return Index{}, fmt.Errorf("catalogue index schema must be %d", IndexSchemaVersion)
	}
	seen := map[string]bool{}
	for _, entry := range index.Modules {
		if err := manifest.CheckKey(entry.Key); err != nil {
			return Index{}, fmt.Errorf("catalogue index: %w", err)
		}
		if err := manifest.CheckGroup(entry.Group); err != nil {
			return Index{}, fmt.Errorf("catalogue index %s: %w", entry.Key, err)
		}
		if entry.Path != "catalogue/"+entry.Group+"/"+entry.Key {
			return Index{}, fmt.Errorf("catalogue index %s: path must be catalogue/%s/%s", entry.Key, entry.Group, entry.Key)
		}
		if seen[entry.Key] {
			return Index{}, fmt.Errorf("catalogue index lists %s twice", entry.Key)
		}
		seen[entry.Key] = true
	}
	return index, nil
}

// ReadIndex reads catalogue/catalogue.json below root.
func ReadIndex(root string) (Index, error) {
	raw, err := readInventoryFile(root, IndexFile)
	if err != nil {
		return Index{}, err
	}
	return DecodeIndex(bytes.NewReader(raw))
}

// CheckIndex compares the committed index with the manifests.
func CheckIndex(root string) error {
	want, err := BuildIndex(root)
	if err != nil {
		return err
	}
	encoded, err := EncodeIndex(want)
	if err != nil {
		return err
	}
	raw, err := readInventoryFile(root, IndexFile)
	if err != nil {
		return fmt.Errorf("%s: %w (generate it with go run ./tools/modules catalogue:index)", IndexFile, err)
	}
	if !bytes.Equal(raw, encoded) {
		return fmt.Errorf("%s differs from the catalogue manifests; regenerate it with go run ./tools/modules catalogue:index", IndexFile)
	}
	return nil
}
