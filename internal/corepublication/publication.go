// Package corepublication renders the application files supplied by a core release.
package corepublication

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// Baseline identifies the exact rendered bytes a previous installer published.
type Baseline struct {
	Pending string            `json:"pending,omitempty"`
	Version string            `json:"version"`
	Files   map[string]string `json:"files"`
}

func Digest(data []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(data)) }

func Record(version string, files map[string][]byte) Baseline {
	b := Baseline{Version: version, Files: make(map[string]string, len(files))}
	for name, data := range files {
		b.Files[name] = Digest(data)
	}
	return b
}

// Render accepts either the installer's embedded trees or a downloaded module.
func Render(stubs, resources fs.FS, app string) (map[string][]byte, error) {
	files := map[string][]byte{}
	for _, part := range []struct {
		fsys fs.FS
		base string
	}{{stubs, "stubs"}, {resources, "resources"}} {
		err := fs.WalkDir(part.fsys, part.base, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			if !entry.Type().IsRegular() {
				return fmt.Errorf("unsupported publication file %s", name)
			}
			dest := strings.TrimPrefix(name, part.base+"/")
			if part.base == "resources" && strings.HasSuffix(dest, ".go") {
				return nil
			}
			data, err := fs.ReadFile(part.fsys, name)
			if err != nil {
				return err
			}
			if part.base == "resources" {
				dest = path.Join("core/resources", dest)
			} else if strings.HasSuffix(dest, ".stub") {
				dest = strings.TrimSuffix(dest, ".stub")
				data = bytes.ReplaceAll(data, []byte(`"starter/`), []byte(`"`+app+`/`))
			}
			if _, ok := files[dest]; ok {
				return fmt.Errorf("duplicate published path %s", dest)
			}
			files[dest] = data
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}
