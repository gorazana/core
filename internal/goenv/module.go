package goenv

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"golang.org/x/mod/module"
)

// ModuleSource records Go's selected identity and effective source directory.
// Path and Version are the original module selection. ReplacementPath and
// ReplacementVersion are set only for a replacement; Dir always names the
// effective source. No source manifest or compatibility version is inferred.
type ModuleSource struct {
	Path, Version, Dir                  string
	ReplacementPath, ReplacementVersion string
}

type selectedModule struct {
	Path, Version, Dir string
	Replace            *selectedModule
	Error              *struct{ Err string }
}

const moduleMetadataLimit = 1 << 20
const moduleFlagsLimit = 16 << 10

type moduleOutput struct {
	data     bytes.Buffer
	limit    int
	overflow bool
}

func (w *moduleOutput) Write(p []byte) (int, error) {
	if len(p) > w.limit-w.data.Len() {
		w.overflow = true
		return 0, errors.New("selected module lookup output exceeds its limit")
	}
	return w.data.Write(p)
}

// LookupModule resolves one selected module without compiling application
// packages or writing its module files. A nil execute runs the Go command;
// callers with a process executor may pass it to retain their command seam.
// The complete lookup is bounded to thirty seconds, including go env.
func LookupModule(ctx context.Context, root, modulePath string, execute func(*exec.Cmd) error) (ModuleSource, error) {
	if err := ctx.Err(); err != nil {
		return ModuleSource{}, err
	}
	if err := module.CheckPath(modulePath); err != nil {
		return ModuleSource{}, fmt.Errorf("selected module path: %w", err)
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return ModuleSource{}, err
	}
	if err := lookupApplication(root); err != nil {
		return ModuleSource{}, err
	}
	if _, err := ManagedFlags("", "reading selected module metadata"); err != nil {
		return ModuleSource{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if execute == nil {
		execute = (*exec.Cmd).Run
	}
	// Honour the user's toolchain selection, pinned for every child.
	toolchain := Toolchain(ctx, root)
	query := func(limit int, flags *string, args ...string) ([]byte, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		cmd := exec.CommandContext(ctx, "go", args...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOWORK=off", toolchain, "GIT_TERMINAL_PROMPT=0")
		if flags != nil {
			cmd.Env = append(cmd.Env, "GOFLAGS="+*flags)
		}
		output := moduleOutput{limit: limit}
		diagnostics := Tail{Limit: 64 << 10}
		cmd.Stdout, cmd.Stderr = &output, &diagnostics
		runErr := execute(cmd)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if output.overflow {
			return nil, fmt.Errorf("selected module lookup output exceeds %d bytes; Go output is omitted", limit)
		}
		if runErr != nil {
			return nil, lookupFailure("selected module lookup", modulePath, runErr, diagnostics.Bytes())
		}
		return output.data.Bytes(), nil
	}
	output, err := query(moduleFlagsLimit, nil, "env", "GOFLAGS")
	if err != nil {
		return ModuleSource{}, err
	}
	flags, err := ManagedFlags(string(output), "reading selected module metadata")
	if err != nil {
		return ModuleSource{}, err
	}
	output, err = query(moduleMetadataLimit, &flags, "list", "-m", "-json", "-mod=readonly", modulePath)
	if err != nil {
		return ModuleSource{}, err
	}
	var selected selectedModule
	decoder := json.NewDecoder(bytes.NewReader(output))
	if err := decoder.Decode(&selected); err != nil {
		return ModuleSource{}, fmt.Errorf("selected module lookup returned invalid metadata; Go output is omitted")
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return ModuleSource{}, fmt.Errorf("selected module lookup returned trailing metadata; Go output is omitted")
	}
	if selected.Path != modulePath || selected.Error != nil {
		return ModuleSource{}, fmt.Errorf("selected module lookup did not return the requested module identity")
	}
	source := ModuleSource{Path: selected.Path, Version: selected.Version, Dir: selected.Dir}
	if replacement := selected.Replace; replacement != nil {
		if replacement.Path == "" || replacement.Error != nil || replacement.Replace != nil {
			return ModuleSource{}, fmt.Errorf("selected module replacement source is unavailable")
		}
		source.Dir = replacement.Dir
		source.ReplacementPath, source.ReplacementVersion = replacement.Path, replacement.Version
	}
	// Normalize Go filesystem separators before checking path cleanliness.
	source.Dir = filepath.FromSlash(source.Dir)
	if source.Dir == "" || !filepath.IsAbs(source.Dir) || filepath.Clean(source.Dir) != source.Dir {
		return ModuleSource{}, fmt.Errorf("selected module has no available absolute source directory")
	}
	return source, nil
}

// lookupFailure explains a known Go failure without repeating Go's output,
// which can quote private go.mod lines, GOFLAGS or proxy credentials.
func lookupFailure(operation, modulePath string, err error, stderr []byte) error {
	if explained := ExplainFailure(stderr); explained != "" {
		return fmt.Errorf("%s failed: %w; %s", operation, err, explained)
	}
	return fmt.Errorf("%s failed: %w; Go diagnostics are omitted because they can quote configuration values or credentials; run go list -m %s in the application directory to see them", operation, err, modulePath)
}

func lookupApplication(root string) error {
	for current := root; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			return fmt.Errorf("selected application root: %w", err)
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("selected application root must contain only real directories")
		}
		if parent := filepath.Dir(current); parent == current {
			break
		}
	}
	info, err := os.Lstat(filepath.Join(root, "go.mod"))
	if err != nil {
		return fmt.Errorf("selected application go.mod: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("selected application go.mod must be a regular file")
	}
	return nil
}
