package apppackages

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"

	"github.com/gorazana/core/internal/modulelayout"
	"github.com/gorazana/core/internal/packageownership"
	"github.com/gorazana/core/module/manifest"
	gomodule "golang.org/x/mod/module"
)

const maxTargetFile = 8 << 20

type targetFile struct {
	name string
	data []byte
	mode os.FileMode
}

// TargetPackage describes declarative application files owned by a target.
// Real applications and the development testbench use the same renderer and
// ownership checks. No package hook or template function executes commands.
type TargetPackage struct {
	Dir      string
	Manifest manifest.Manifest
}

var targetNameChars = regexp.MustCompile(`[^A-Za-z0-9_.-]`)

type targetBuffer struct{ bytes.Buffer }

func (b *targetBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > maxTargetFile {
		return 0, fmt.Errorf("rendered target file exceeds %d bytes", maxTargetFile)
	}
	return b.Buffer.Write(p)
}

func renderTarget(pkg TargetPackage, appModule string) ([]targetFile, error) {
	if err := manifest.Validate(pkg.Manifest); err != nil {
		return nil, err
	}
	if err := gomodule.CheckImportPath(appModule); err != nil {
		return nil, fmt.Errorf("target app module: %w", err)
	}
	if pkg.Manifest.Target == nil {
		return nil, nil
	}
	// A readable normalization alone is not an identity: foo/bar and foo.bar
	// would share native settings, keys and databases. Retain a digest of the
	// exact module path and bound the prefix for target app-data APIs.
	appIDPrefix := targetNameChars.ReplaceAllString(strings.ReplaceAll(appModule, "/", "."), "-")
	if len(appIDPrefix) > 96 {
		appIDPrefix = appIDPrefix[:96]
	}
	appIDHash := sha256.Sum256([]byte(appModule))
	context := struct{ AppModule, AppName, AppID string }{
		AppModule: appModule,
		AppName:   targetNameChars.ReplaceAllString(path.Base(appModule), "-"),
		AppID:     fmt.Sprintf("%s-%x", appIDPrefix, appIDHash[:10]),
	}
	files := make([]targetFile, 0, len(pkg.Manifest.Target.Files))
	for _, spec := range pkg.Manifest.Target.Files {
		f, err := filesOpenRegular(filepath.Join(pkg.Dir, filepath.FromSlash(spec.Source)))
		if err != nil {
			return nil, fmt.Errorf("target %s source: %w", pkg.Manifest.Key, err)
		}
		raw, readErr := io.ReadAll(io.LimitReader(f, maxTargetFile+1))
		if err := errors.Join(readErr, f.Close()); err != nil {
			return nil, err
		}
		if len(raw) > maxTargetFile {
			return nil, fmt.Errorf("target source %s exceeds %d bytes", spec.Source, maxTargetFile)
		}
		if spec.Template {
			t, err := template.New(spec.Source).Option("missingkey=error").Parse(string(raw))
			if err != nil {
				return nil, err
			}
			var output targetBuffer
			if err := t.Execute(&output, context); err != nil {
				return nil, err
			}
			raw = output.Bytes()
		}
		mode := os.FileMode(0644)
		if spec.Executable {
			mode = 0755
		}
		files = append(files, targetFile{name: spec.Destination, data: raw, mode: mode})
	}
	return files, nil
}

func targetHash(raw []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(raw)) }

func checkTargetFiles(root string, owned map[string]string) error {
	for _, name := range slices.Sorted(maps.Keys(owned)) {
		if err := modulelayout.ValidateTargetDestination(name); err != nil {
			return err
		}
		if !packageownership.ValidHash(owned[name]) {
			return fmt.Errorf("invalid target ownership hash for %s", name)
		}
		f, err := filesOpenRegular(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			return fmt.Errorf("target %s has local edits or is missing: %w", name, err)
		}
		raw, readErr := io.ReadAll(io.LimitReader(f, maxTargetFile+1))
		if err := errors.Join(readErr, f.Close()); err != nil {
			return err
		}
		if len(raw) > maxTargetFile || targetHash(raw) != owned[name] {
			return fmt.Errorf("target %s has local edits; preserve or restore it before add/remove", name)
		}
	}
	return nil
}

// prepareTargets checks the whole selection before the first target is written.
// Existing ownership cannot be transferred between packages by an upgrade.
func prepareTargets(root, appModule string, owned map[string]map[string]string, packages []TargetPackage) (map[string][]targetFile, error) {
	owners := map[string]string{}
	for _, key := range slices.Sorted(maps.Keys(owned)) {
		if err := checkTargetFiles(root, owned[key]); err != nil {
			return nil, err
		}
		for name := range owned[key] {
			for previous, owner := range owners {
				if modulelayout.TargetPathsOverlap(name, previous) {
					return nil, fmt.Errorf("target ownership overlaps between %s and %s", key, owner)
				}
			}
			owners[name] = key
		}
	}
	plans := map[string][]targetFile{}
	planned := map[string]string{}
	for _, pkg := range packages {
		if err := modulelayout.ValidateKey(pkg.Manifest.Key); err != nil {
			return nil, err
		}
		if _, duplicate := plans[pkg.Manifest.Key]; duplicate {
			return nil, fmt.Errorf("repeated target package %s", pkg.Manifest.Key)
		}
		files, err := renderTarget(pkg, appModule)
		if err != nil {
			return nil, fmt.Errorf("target %s: %w", pkg.Manifest.Key, err)
		}
		for _, file := range files {
			for name, owner := range owners {
				if modulelayout.TargetPathsOverlap(name, file.name) && (owner != pkg.Manifest.Key || name != file.name) {
					return nil, fmt.Errorf("target %s conflicts with %s owned by %s", file.name, name, owner)
				}
			}
			for name, owner := range planned {
				if modulelayout.TargetPathsOverlap(name, file.name) {
					return nil, fmt.Errorf("target %s conflicts with %s planned by %s", file.name, name, owner)
				}
			}
			planned[file.name] = pkg.Manifest.Key
			info, err := filesPathInfo(filepath.Join(root, filepath.FromSlash(file.name)))
			if err != nil {
				return nil, err
			}
			if _, ours := owned[pkg.Manifest.Key][file.name]; info != nil && !ours {
				return nil, fmt.Errorf("target %s already exists without package ownership; its file was preserved", file.name)
			}
		}
		plans[pkg.Manifest.Key] = files
	}
	if err := checkTargetReferences(root, appModule, owned, plans); err != nil {
		return nil, err
	}
	return plans, nil
}

func applyTargetFiles(root string, tx *transaction, old map[string]string, files []targetFile) (map[string]string, error) {
	if err := checkTargetFiles(root, old); err != nil {
		return nil, err
	}
	next := map[string]string{}
	for name := range old {
		if err := tx.Watch(name); err != nil {
			return nil, err
		}
	}
	for _, file := range files {
		if err := tx.Watch(file.name); err != nil {
			return nil, err
		}
		next[file.name] = targetHash(file.data)
	}
	bounded, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer bounded.Close()
	for _, name := range slices.Sorted(maps.Keys(old)) {
		if _, keep := next[name]; !keep {
			if err := bounded.Remove(filepath.FromSlash(name)); err != nil {
				return nil, err
			}
		}
	}
	for _, file := range files {
		name := filepath.FromSlash(file.name)
		// Refuse links even when they would remain inside the application.
		info, err := filesPathInfo(filepath.Join(root, name))
		if err != nil {
			return nil, err
		}
		if _, ours := old[file.name]; info != nil && !ours {
			return nil, fmt.Errorf("unowned target appeared at %s", file.name)
		}
		if err := bounded.MkdirAll(filepath.Dir(name), 0755); err != nil {
			return nil, err
		}
		temporary := filepath.Join(filepath.Dir(name), ".gorazana-target-"+rand.Text())
		output, err := bounded.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_EXCL, file.mode)
		if err != nil {
			return nil, err
		}
		_, writeErr := output.Write(file.data)
		err = errors.Join(writeErr, output.Close())
		if err == nil {
			err = bounded.Rename(temporary, name)
		}
		_ = bounded.Remove(temporary)
		if err != nil {
			return nil, err
		}
	}
	return next, nil
}

const benchTargetsPath = ".gorazana/testbench-targets.json"

// PublishBenchTargets publishes target files for linked development packages.
// The caller must invoke finish once: false restores target files on a failed
// bench setup, true records the successful publication. Other bench state keeps
// its existing semantics; this transaction owns only target files and metadata.
func PublishBenchTargets(root, appModule string, packages []TargetPackage) (finish func(bool) error, err error) {
	owned := map[string]map[string]string{}
	if info, infoErr := filesPathInfo(filepath.Join(root, benchTargetsPath)); infoErr != nil {
		return nil, infoErr
	} else if info != nil {
		f, err := filesOpenRegular(filepath.Join(root, benchTargetsPath))
		if err != nil {
			return nil, err
		}
		decoder := json.NewDecoder(f)
		err = decoder.Decode(&owned)
		var extra any
		if err == nil {
			if more := decoder.Decode(&extra); more != io.EOF {
				err = fmt.Errorf("invalid testbench target ownership document")
			}
		}
		err = errors.Join(err, f.Close())
		if err != nil || owned == nil {
			return nil, errors.Join(err, fmt.Errorf("invalid testbench target ownership"))
		}
	}
	for key := range owned {
		if err := modulelayout.ValidateKey(key); err != nil {
			return nil, err
		}
	}
	plans, err := prepareTargets(root, appModule, owned, packages)
	if err != nil {
		return nil, err
	}
	if len(owned) == 0 {
		anyFiles := false
		for _, files := range plans {
			anyFiles = anyFiles || len(files) > 0
		}
		if !anyFiles {
			return func(bool) error { return nil }, nil
		}
	}
	tx, err := newTransaction(root)
	if err != nil {
		return nil, err
	}
	closed := false
	finish = func(commit bool) error {
		if closed {
			return fmt.Errorf("testbench target transaction already finished")
		}
		closed = true
		var err error
		if !commit {
			err = tx.Rollback()
		}
		return errors.Join(err, tx.Close())
	}
	complete := finish
	defer func() {
		if err != nil {
			err = errors.Join(err, complete(false))
		}
	}()
	if err = tx.Watch(benchTargetsPath); err != nil {
		return nil, err
	}
	for _, pkg := range packages {
		owned[pkg.Manifest.Key], err = applyTargetFiles(root, tx, owned[pkg.Manifest.Key], plans[pkg.Manifest.Key])
		if err != nil {
			return nil, err
		}
		if len(owned[pkg.Manifest.Key]) == 0 {
			delete(owned, pkg.Manifest.Key)
		}
	}
	if err = writeJSON(root, benchTargetsPath, owned); err != nil {
		return nil, err
	}
	return finish, nil
}
