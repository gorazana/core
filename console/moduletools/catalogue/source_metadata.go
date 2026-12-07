package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

const sourceLookupTimeout = 30 * time.Second

type selectedSourceModule struct {
	Path, Version, Dir string
	Replace            *selectedSourceModule
	Error              *struct{ Err string }
}

// readSelectedCoreManifest locates the selected dependency without loading any
// application package. Go owns module selection; ReadCoreManifest owns strict
// source identity and declaration validation. Resource publications are not a
// fallback. The total bound also covers callers such as BuildIndex with no ctx.
func readSelectedCoreManifest(ctx context.Context, root string) (manifest.Manifest, error) {
	ctx, cancel := context.WithTimeout(ctx, sourceLookupTimeout)
	defer cancel()
	selected, err := lookupSourceModule(ctx, root, manifest.CorePackage)
	if err != nil {
		return manifest.Manifest{}, err
	}
	effective := selected.Dir
	if selected.Replace != nil {
		effective = selected.Replace.Dir
	}
	declaration, err := ReadCoreManifest(effective)
	if ctx.Err() != nil {
		return manifest.Manifest{}, ctx.Err()
	}
	return declaration, err
}

type boundedSourceOutput struct {
	data  bytes.Buffer
	limit int
}

func (b *boundedSourceOutput) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.data.Len() {
		return 0, errs.New(errs.Invalid, "core.module.source_output_limit", fmt.Sprintf("module source output exceeds %d bytes", b.limit))
	}
	return b.data.Write(p)
}

// lookupSourceModule obtains the actual build-list selection in the inspected
// application's module, without loading application packages or its workspace.
func lookupSourceModule(ctx context.Context, root, identity string) (selectedSourceModule, error) {
	if err := ctx.Err(); err != nil {
		return selectedSourceModule{}, err
	}
	if module.CheckPath(identity) != nil {
		return selectedSourceModule{}, fmt.Errorf("invalid selected module path")
	}
	ctx, cancel := context.WithTimeout(ctx, sourceLookupTimeout)
	defer cancel()
	absolute, err := inventoryRoot(root)
	if err != nil {
		return selectedSourceModule{}, err
	}
	// Do not let Go search a parent application when the requested root has
	// no own regular go.mod. The existing reader also rejects ancestor links.
	if _, err := readInventoryFile(absolute, "go.mod"); err != nil {
		return selectedSourceModule{}, fmt.Errorf("selected application go.mod: %w", err)
	}
	// Honour the user's toolchain selection, pinned for every child.
	toolchain := catalogueToolchain(ctx, absolute)
	query := func(maxBytes int, flags *string, args ...string) ([]byte, error) {
		cmd := newCatalogueChild(ctx, args...)
		cmd.Dir = absolute
		cmd.Env = append(os.Environ(), "GOWORK=off", toolchain, "GIT_TERMINAL_PROMPT=0")
		if flags != nil {
			cmd.Env = append(cmd.Env, "GOFLAGS="+*flags)
		}
		output := boundedSourceOutput{limit: maxBytes}
		diagnostics := goTail{limit: 64 << 10}
		cmd.Stdout, cmd.Stderr = &output, &diagnostics
		if err := runCatalogueChild(cmd); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// Only fixed explanations are reported: Go's output can quote
			// private go.mod lines, GOFLAGS or proxy credentials.
			if explained := explainGoFailure(diagnostics.Bytes()); explained != "" {
				return nil, fmt.Errorf("selected module source lookup failed: %w; %s", err, explained)
			}
			return nil, fmt.Errorf("selected module source lookup failed: %w; Go diagnostics are omitted because they can quote configuration values or credentials; run go list -m %s in the application directory to see them", err, identity)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return output.data.Bytes(), nil
	}
	output, err := query(16<<10, nil, "env", "GOFLAGS")
	if err != nil {
		return selectedSourceModule{}, err
	}
	flags := strings.TrimSpace(string(output))
	for _, flag := range []string{"-modfile", "-overlay"} {
		if strings.Contains(flags, flag) || strings.Contains(os.Getenv("GOFLAGS"), flag) {
			return selectedSourceModule{}, fmt.Errorf("GOFLAGS %s redirects source outside the inspected application; remove that flag before checking module metadata", flag)
		}
	}
	if flags == "" {
		flags = " " // An empty environment value reloads persisted go env -w.
	}
	output, err = query(1<<20, &flags, "list", "-m", "-json", "-mod=readonly", identity)
	if err != nil {
		return selectedSourceModule{}, err
	}
	var selected selectedSourceModule
	if err := json.Unmarshal(output, &selected); err != nil {
		return selectedSourceModule{}, fmt.Errorf("selected module source lookup returned invalid module metadata; Go output is omitted")
	}
	if selected.Path != identity || selected.Error != nil {
		return selectedSourceModule{}, fmt.Errorf("selected module source lookup did not return the requested module identity")
	}
	effective := &selected
	if selected.Replace != nil {
		effective = selected.Replace
		if effective.Path == "" || effective.Error != nil || effective.Replace != nil {
			return selectedSourceModule{}, fmt.Errorf("selected module replacement source is unavailable")
		}
	}
	// Go may spell an absolute Windows path with forward slashes.
	effective.Dir = filepath.FromSlash(effective.Dir)
	if effective.Dir == "" || !filepath.IsAbs(effective.Dir) || filepath.Clean(effective.Dir) != effective.Dir {
		return selectedSourceModule{}, fmt.Errorf("selected module has no available absolute source directory")
	}
	return selected, nil
}

// ReadCoreManifest reads the explicitly selected Core source directory. Its
// go.mod and providers/module.json must independently name the Core module;
// replacement sources obey the same identity check. No host go.mod, cached
// binding list or compiled version substitutes for the selected source.
func ReadCoreManifest(sourceDirectory string) (manifest.Manifest, error) {
	if sourceDirectory == "" {
		return manifest.Manifest{}, errs.New(errs.Invalid, "core.module.source_invalid", "selected Core source directory is missing")
	}
	goMod, err := readInventoryFile(sourceDirectory, "go.mod")
	if err != nil {
		return manifest.Manifest{}, catalogueFailure(errs.Wrap(err, errs.Unavailable, "core.module.source_unavailable"), "read selected Core go.mod")
	}
	moduleFile, err := modfile.Parse("go.mod", goMod, nil)
	if err != nil {
		return manifest.Manifest{}, catalogueFailure(errs.Wrap(err, errs.Invalid, "core.module.source_invalid"), "parse selected Core go.mod")
	}
	const identity = "github.com/gorazana/core"
	if moduleFile.Module == nil || moduleFile.Module.Mod.Path != identity {
		return manifest.Manifest{}, errs.New(errs.Invalid, "core.module.source_invalid", fmt.Sprintf("selected Core go.mod must declare %q", identity))
	}
	raw, err := readInventoryFile(sourceDirectory, "providers/module.json")
	if err != nil {
		return manifest.Manifest{}, catalogueFailure(errs.Wrap(err, errs.Unavailable, "core.module.source_unavailable"), "read selected Core providers/module.json")
	}
	declaration, err := manifest.Decode(bytes.NewReader(raw))
	if err != nil {
		return manifest.Manifest{}, catalogueFailure(errs.Wrap(err, errs.Invalid, "core.module.source_invalid"), "decode selected Core providers/module.json")
	}
	if declaration.Key != "core" || declaration.Package != identity {
		return manifest.Manifest{}, errs.New(errs.Invalid, "core.module.source_invalid", fmt.Sprintf("selected Core providers/module.json must declare key core and package %q", identity))
	}
	return declaration, nil
}
