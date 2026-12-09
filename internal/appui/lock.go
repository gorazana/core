package appui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"

	"github.com/gorazana/core/internal/corepublication"
	"github.com/gorazana/core/ui"
)

type KitIdentity struct {
	ID                   string `json:"id"`
	KitID                string `json:"kitId"`
	BuildID              string `json:"buildId"`
	Version              string `json:"version"`
	ClientContractDigest string `json:"clientContractDigest"`
}
type NPMIdentity struct {
	Package    string `json:"package"`
	Repository string `json:"repository"`
	Commit     string `json:"commit"`
}
type GoIdentity struct {
	Module  string `json:"module"`
	Version string `json:"version"`
	Commit  string `json:"commit"`
}
type PluginIdentity struct {
	ID             string `json:"id"`
	Version        int    `json:"version"`
	ContractDigest string `json:"contractDigest"`
}

// Lock follows A2's published schema-1 application lock verbatim.
type Lock struct {
	Schema         int               `json:"schema"`
	Kit            KitIdentity       `json:"kit"`
	PackageManager string            `json:"packageManager"`
	NPM            NPMIdentity       `json:"npm"`
	Go             GoIdentity        `json:"go"`
	Plugins        []PluginIdentity  `json:"plugins"`
	ManagedFiles   map[string]string `json:"managedFiles"`
}

var managedDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
var generatedContractPaths = []string{"ui/generated/wire.ts", "ui/generated/registry.ts", "internal/uiassets/wire/wire_gen.go"}

func readLock(root string) (*Lock, error) {
	raw, _, err := readSource(root, LockName)
	if err != nil || raw == nil {
		return nil, err
	}
	return decodeLock(raw)
}

func decodeLock(raw []byte) (*Lock, error) {
	if err := ui.CheckJSON(raw); err != nil {
		return nil, fmt.Errorf("invalid %s: %w", LockName, err)
	}
	var lock Lock
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&lock); err != nil {
		return nil, fmt.Errorf("invalid %s: %w", LockName, err)
	}
	if lock.Schema != 1 || lock.Kit != (KitIdentity{"react", "gorazana.react", "0.3.0", "0.3.0", ReactClientDigest}) || lock.NPM != (NPMIdentity{ReactPackage, ReactRepository, lock.NPM.Commit}) || !slices.Contains(reactRecordedCommits, lock.NPM.Commit) || lock.Go.Module != ReactModule || lock.Go.Commit != lock.NPM.Commit || lock.Go.Version == "" || (lock.PackageManager != "npm" && lock.PackageManager != "pnpm") || len(lock.ManagedFiles) == 0 {
		return nil, fmt.Errorf("%s is not the supported React candidate %s; preserve it and select a CLI release matching its published kit contract", LockName, ReactCommit)
	}
	var manifest Manifest
	if err := json.Unmarshal(expectedBase, &manifest); err != nil {
		return nil, err
	}
	wantPlugins := make([]PluginIdentity, 0, len(manifest.Plugins))
	for _, plugin := range manifest.Plugins {
		wantPlugins = append(wantPlugins, PluginIdentity{plugin.ID, plugin.Version, ReactClientDigest})
	}
	if !slices.Equal(lock.Plugins, wantPlugins) {
		return nil, fmt.Errorf("%s plugin identities differ from the pinned React contract", LockName)
	}
	for _, name := range managedPaths(manifest) {
		if lock.ManagedFiles[name] == "" {
			return nil, fmt.Errorf("%s omits managed UI file %s", LockName, name)
		}
	}
	for name, digest := range lock.ManagedFiles {
		if !validPath(name) || !managedDigest.MatchString(digest) {
			return nil, fmt.Errorf("invalid managed UI file %q", name)
		}
	}
	return &lock, nil
}

// ReconcileOwnership proposes a UI lock update for an already computed source
// merge. The caller publishes these bytes in the same transaction as changes.
// An existing app edit remains unclaimed; its original UI hash is preserved so
// a future ui use cannot silently take ownership of the merged customization.
func ReconcileOwnership(root string, changes map[string][]byte) (raw []byte, unclaimed []string, err error) {
	data, _, err := readSource(root, LockName)
	if err != nil || data == nil {
		return nil, nil, err
	}
	if err = ui.CheckJSON(data); err != nil {
		return nil, nil, fmt.Errorf("invalid UI ownership lock: %w", err)
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(data, &fields); err != nil || fields == nil {
		return nil, nil, fmt.Errorf("UI ownership lock must be an object")
	}
	// Preserve additive top-level metadata while validating every supported
	// identity and ownership field. Unknown fields inside those objects remain
	// unsupported rather than being silently dropped or interpreted.
	known := map[string]json.RawMessage{}
	for _, key := range []string{"schema", "kit", "packageManager", "npm", "go", "plugins", "managedFiles"} {
		if value, ok := fields[key]; ok {
			known[key] = value
		}
	}
	selected, err := json.Marshal(known)
	if err != nil {
		return nil, nil, err
	}
	lock, err := decodeLock(selected)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot reconcile unsupported UI ownership metadata: %w", err)
	}
	changed := false
	for name, next := range changes {
		digest, owned := lock.ManagedFiles[name]
		if !owned {
			continue
		}
		if next == nil {
			//lint:ignore ST1005 Core is the product name; preserve the established diagnostic.
			return nil, nil, fmt.Errorf("Core upgrade would delete required managed UI file %s; preserve the kit file or select a compatible Core release", name)
		}
		current, _, err := readSource(root, name)
		if err != nil {
			return nil, nil, err
		}
		if current == nil || corepublication.Digest(current) != digest {
			unclaimed = append(unclaimed, name)
			continue
		}
		if nextDigest := corepublication.Digest(next); nextDigest != digest {
			lock.ManagedFiles[name] = nextDigest
			changed = true
		}
	}
	slices.Sort(unclaimed)
	if !changed {
		return nil, unclaimed, nil
	}
	fields["managedFiles"], err = json.Marshal(lock.ManagedFiles)
	if err != nil {
		return nil, nil, err
	}
	raw, err = encodeJSON(fields)
	return raw, unclaimed, err
}

func managedPaths(manifest Manifest) []string {
	paths := []string{manifest.ClientManifestDestination, "bootstrap/app.go", "vite.config.ts", "ui/generated/application.tsx", "ui/generated/host.ts", "tools/gorazana-ui/main.go", "scripts/gorazana-ui-modules.mjs", "scripts/gorazana-ui-modules.d.mts", "scripts/gorazana-ui-contracts.mjs"}
	paths = append(paths, generatedContractPaths...)
	for _, item := range manifest.Templates {
		paths = append(paths, item.Destination)
	}
	for _, item := range manifest.Assets {
		paths = append(paths, item.Destination)
	}
	return paths
}

func verifyManaged(root string, lock *Lock) error {
	if lock == nil {
		return nil
	}
	for name, digest := range lock.ManagedFiles {
		raw, _, err := readSource(root, name)
		if err != nil {
			return err
		}
		if raw == nil || corepublication.Digest(raw) != digest {
			return fmt.Errorf("managed UI file %s has local edits or is missing; preserve your changes and restore its recorded version before using the kit again", name)
		}
	}
	return nil
}
