// Package appui installs the published UI kit contract into an application.
package appui

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/gorazana/core/ui"
	"gopkg.in/yaml.v3"
)

const (
	ReactCommit       = "1458b0386555aa820ef76649cd2d4c35fc2ca018"
	ReactPackage      = "@gorazana/ui-react"
	ReactModule       = "github.com/gorazana/ui-react"
	ReactRepository   = "https://github.com/gorazana/ui-react.git"
	ReactClientDigest = "7158036c07242d04e5dd8c9da827e8166dbe2792e6b35d25d3ec99709ccdc741"
	LockName          = "gorazana.ui.lock.json"
)

// reactRecordedCommits are the immutable kit commits an application lock may
// record. ReactCommit is the one new selections install. The v0.8.1 selection
// aa7bc52 ships the same installer catalogue, templates, client contract and
// protocol build; its installer manifest differs only in the recorded Core
// token-source provenance (reactRecordedTokens), so a patch release keeps
// verifying applications that recorded it.
var reactRecordedCommits = []string{ReactCommit, "aa7bc52f5d3d0de323050cd37b2fba4c0257da8c"}

// reactRecordedTokens is the token-source provenance an earlier recorded kit
// commit's installer manifest names instead of the one in expectedBase.
var reactRecordedTokens = map[string]map[string]any{
	"aa7bc52f5d3d0de323050cd37b2fba4c0257da8c": {
		"repository": "gorazana/core",
		"commit":     "784c7511e1cb3638c576a001c7e727b19a134fb8",
		"path":       "resources/brand/styles/source/tokens.source.json",
		"sha256":     "4273913fc368ed00a84faffb83d235f5160418406a83556761d76b9a98b7c877",
	},
}

// Selection is an immutable, reviewed integration candidate, not a moving tag.
type Selection struct{ ID, Package, GoModule, Repository, Commit string }

func Select(kit string) (Selection, error) {
	if kit != "react" {
		return Selection{}, fmt.Errorf("unsupported UI kit %q; available kit: react (use gorazana ui use react or gorazana new <directory> --ui react)", kit)
	}
	return Selection{"react", ReactPackage, ReactModule, ReactRepository, ReactCommit}, nil
}

func (s Selection) npmReference() string { return "git+" + s.Repository + "#" + s.Commit }

type Asset struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
	PublicURL   string `json:"publicURL"`
}
type Template struct {
	Source      string `json:"source"`
	Destination string `json:"destination"`
}
type Plugin struct {
	ID             string       `json:"id"`
	Version        int          `json:"version"`
	TypeRefs       []ui.TypeRef `json:"typeRefs"`
	Entry          string       `json:"entry"`
	GoPackage      string       `json:"goPackage"`
	Dependencies   []string     `json:"dependencies"`
	ContractDigest string       `json:"contractDigest"`
}
type Manifest struct {
	Schema  int    `json:"schema"`
	ID      string `json:"id"`
	KitID   string `json:"kitId"`
	Version string `json:"version"`
	BuildID string `json:"buildId"`
	Package string `json:"package"`
	Source  struct {
		Repository string `json:"repository"`
	} `json:"source"`
	Core                      string            `json:"core"`
	Node                      string            `json:"node"`
	PeerDependencies          map[string]string `json:"peerDependencies"`
	SchemaVersions            []int             `json:"schemaVersions"`
	ClientManifest            string            `json:"clientManifest"`
	ClientManifestDestination string            `json:"clientManifestDestination"`
	ClientContractDigest      string            `json:"clientContractDigest"`
	Renderers                 string            `json:"renderers"`
	Vite                      string            `json:"vite"`
	InertiaComponent          string            `json:"inertiaComponent"`
	Stylesheet                string            `json:"stylesheet"`
	Go                        struct {
		Module  string `json:"module"`
		Package string `json:"package"`
	} `json:"go"`
	Tokens    json.RawMessage `json:"tokens"`
	Assets    []Asset         `json:"assets"`
	Discovery json.RawMessage `json:"discovery"`
	Plugins   []Plugin        `json:"plugins"`
	Templates []Template      `json:"templates"`
}

// This is the exact versioned catalogue at ReactCommit. The prepared package
// supplies the digest; this allowlist also bounds all installer write paths.
//
//go:embed contract/react-install.base.json
var expectedBase []byte

func decodeManifest(raw, clientRaw []byte) (Manifest, error) {
	return decodeRecordedManifest(raw, clientRaw, ReactCommit)
}

// decodeRecordedManifest verifies an installed manifest against the published
// contract of the recorded kit commit, which must be in reactRecordedCommits.
func decodeRecordedManifest(raw, clientRaw []byte, commit string) (Manifest, error) {
	var result Manifest
	if !slices.Contains(reactRecordedCommits, commit) {
		//lint:ignore ST1005 React is the kit name; preserve the established diagnostic.
		return result, fmt.Errorf("React kit commit %s is not a supported recorded selection", commit)
	}
	if err := ui.CheckJSON(raw); err != nil {
		return result, fmt.Errorf("invalid React install manifest: %w", err)
	}
	if err := ui.CheckJSON(clientRaw); err != nil {
		return result, fmt.Errorf("invalid React client manifest: %w", err)
	}
	var client ui.Manifest
	decoder := json.NewDecoder(bytes.NewReader(clientRaw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&client); err != nil {
		return result, fmt.Errorf("decode React client manifest: %w", err)
	}
	if client.KitID != "gorazana.react" || client.BuildID != "0.2.0" || client.ContractDigest != ReactClientDigest || !reflect.DeepEqual(client.SchemaVersions, []ui.SchemaMajor{1, 2}) {
		//lint:ignore ST1005 React is the kit name; preserve the established diagnostic.
		return result, fmt.Errorf("React client manifest does not match the published candidate %s", ReactCommit)
	}
	// Core hashes the typed manifest with the digest field empty. Verify the
	// actual type metadata instead of trusting a package's digest label.
	client.ContractDigest = ""
	canonical, err := json.Marshal(client)
	if err != nil {
		return result, err
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(canonical)); got != ReactClientDigest {
		//lint:ignore ST1005 React is the kit name; preserve the established diagnostic.
		return result, fmt.Errorf("React client type metadata does not match its pinned contract digest")
	}
	client.ContractDigest = ReactClientDigest
	var expected, actual map[string]any
	if err := json.Unmarshal(expectedBase, &expected); err != nil {
		return result, err
	}
	if tokens, ok := reactRecordedTokens[commit]; ok {
		expected["tokens"] = tokens
	}
	expected["clientContractDigest"] = client.ContractDigest
	for _, value := range expected["plugins"].([]any) {
		value.(map[string]any)["contractDigest"] = client.ContractDigest
	}
	if err := json.Unmarshal(raw, &actual); err != nil {
		return result, err
	}
	if !reflect.DeepEqual(actual, expected) {
		//lint:ignore ST1005 React is the kit name; preserve the established diagnostic.
		return result, fmt.Errorf("React install manifest differs from the published schema-1 contract at %s; install the pinned package with its normal preparation policy", commit)
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return result, err
	}
	return result, nil
}

func verifyNPMLock(root, manager, commit string) error {
	selection, _ := Select("react")
	selection.Commit = commit
	want := selection.npmReference()
	if manager == "npm" {
		raw, err := os.ReadFile(filepath.Join(root, "package-lock.json"))
		if err != nil {
			return fmt.Errorf("read npm dependency lock: %w", err)
		}
		if err := ui.CheckJSON(raw); err != nil {
			return fmt.Errorf("invalid npm dependency lock: %w", err)
		}
		var lock struct {
			Packages map[string]struct {
				Resolved     string            `json:"resolved"`
				Dependencies map[string]string `json:"dependencies"`
			} `json:"packages"`
		}
		if err := json.Unmarshal(raw, &lock); err != nil {
			return err
		}
		if lock.Packages[""].Dependencies[ReactPackage] != want || !sameGitRevision(lock.Packages["node_modules/"+ReactPackage].Resolved, commit) {
			return fmt.Errorf("package-lock.json must resolve %s to %s; synchronize the selected npm lock before its frozen install", ReactPackage, commit)
		}
		return nil
	}
	if manager != "pnpm" {
		return fmt.Errorf("unsupported UI package manager %q; use npm or pnpm", manager)
	}
	raw, err := os.ReadFile(filepath.Join(root, "pnpm-lock.yaml"))
	if err != nil {
		return fmt.Errorf("read pnpm dependency lock: %w", err)
	}
	var lock struct {
		Importers map[string]struct {
			Dependencies map[string]struct {
				Specifier string `yaml:"specifier"`
				Version   string `yaml:"version"`
			} `yaml:"dependencies"`
		} `yaml:"importers"`
	}
	if err := yaml.Unmarshal(raw, &lock); err != nil {
		return fmt.Errorf("invalid pnpm dependency lock: %w", err)
	}
	dependency := lock.Importers["."].Dependencies[ReactPackage]
	if dependency.Specifier != want || !sameGitRevision(dependency.Version, commit) {
		return fmt.Errorf("pnpm-lock.yaml must resolve %s to %s; synchronize the selected pnpm lock before its frozen install", ReactPackage, commit)
	}
	return nil
}

func sameGitRevision(value, commit string) bool {
	value, _, _ = strings.Cut(value, "(") // pnpm appends peer-dependency identities.
	for _, prefix := range []string{"git+https://github.com/gorazana/ui-react.git#", "https://github.com/gorazana/ui-react.git#", "git+ssh://git@github.com/gorazana/ui-react.git#", "https://codeload.github.com/gorazana/ui-react/tar.gz/"} {
		if value == prefix+commit {
			return true
		}
	}
	return false
}
