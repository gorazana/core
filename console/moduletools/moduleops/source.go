package moduleops

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Report is what a command plans or did. It is printed as text, or as one
// JSON document with --json.
type Report struct {
	Command  string   `json:"command"`
	Applied  bool     `json:"applied"`
	Modules  []string `json:"modules"`
	Steps    []string `json:"steps"`
	Warnings []string `json:"warnings"`
	Next     []string `json:"next"`
}

func newReport(command string) *Report {
	return &Report{Command: command, Modules: []string{}, Steps: []string{}, Warnings: []string{}, Next: []string{}}
}

func (r *Report) step(format string, args ...any) {
	r.Steps = append(r.Steps, fmt.Sprintf(format, args...))
}
func (r *Report) warn(format string, args ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, args...))
}
func (r *Report) next(format string, args ...any) {
	r.Next = append(r.Next, fmt.Sprintf(format, args...))
}

// Write prints the report.
func (r *Report) Write(out io.Writer, asJSON bool) error {
	if out == nil {
		return nil
	}
	if asJSON {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(r)
	}
	var b strings.Builder
	state := "Plan (nothing changed; add --apply to act)"
	if r.Applied {
		state = "Done"
	}
	fmt.Fprintf(&b, "%s: %s %s\n", state, r.Command, strings.Join(r.Modules, ", "))
	for _, line := range r.Steps {
		fmt.Fprintf(&b, "  - %s\n", line)
	}
	for _, line := range r.Warnings {
		fmt.Fprintf(&b, "  ! %s\n", line)
	}
	if len(r.Next) > 0 {
		b.WriteString("Next:\n")
		for _, line := range r.Next {
			fmt.Fprintf(&b, "  %s\n", line)
		}
	}
	_, err := io.WriteString(out, b.String())
	return err
}

// referenceExempt are product files the commands rewrite themselves, or
// that only describe or test synthetic fixtures. Prose (*.md, docs/) may
// mention a module without depending on it.
func referenceExempt(name string) bool {
	switch name {
	case "bootstrap/modules.go", "bootstrap/retired.go", "bootstrap/package_paths.generated.go", "modules.lock.json", "tsconfig.json", "tygo.yaml",
		".env.example", "package-lock.json", loadtestImports, glyphStyles:
		return true
	}
	return strings.HasPrefix(name, "modules/") || strings.HasPrefix(name, "docs/") || strings.HasPrefix(name, "catalogue/") ||
		strings.HasSuffix(name, ".md") || strings.HasSuffix(name, ".generated.ts") || strings.Contains("/"+name, "/testdata/")
}

// sourceFiles lists the product's tracked files, or walks the tree when it is
// not a Git checkout. Dependencies, build output and storage are skipped.
func sourceFiles(root string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Dir = root
	if output, err := cmd.Output(); err == nil {
		var names []string
		for _, name := range strings.Split(string(output), "\x00") {
			if name != "" {
				names = append(names, name)
			}
		}
		return names, nil
	}
	var names []string
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, _ := filepath.Rel(root, file)
		relative = filepath.ToSlash(relative)
		if entry.IsDir() {
			switch relative {
			case ".git", "node_modules", "storage", "public/build", "vendor":
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type().IsRegular() {
			names = append(names, relative)
		}
		return nil
	})
	return names, err
}

// moduleReferences finds files outside the modules that still name one of
// them by its folder path (modules/<group>/<key>, which includes its Go
// import path) or its frontend alias (@<key>/ or "@<key>"). Removing or
// moving the module would break them, so the commands refuse and list them.
func moduleReferences(root string, modules map[string]string) ([]string, error) {
	if len(modules) == 0 {
		return nil, nil
	}
	var patterns []string
	for key, folder := range modules {
		patterns = append(patterns, regexp.QuoteMeta(folder)+`(?:["'/\s]|$)`, `["'`+"`"+`]@`+regexp.QuoteMeta(key)+`(?:/|["'`+"`"+`])`)
	}
	slices.Sort(patterns)
	pattern := regexp.MustCompile(strings.Join(patterns, "|"))
	files, err := sourceFiles(root)
	if err != nil {
		return nil, err
	}
	var found []string
	for _, name := range files {
		if referenceExempt(name) {
			continue
		}
		file, err := os.Open(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
		line := 0
		for scanner.Scan() {
			line++
			if bytes.IndexByte(scanner.Bytes(), 0) >= 0 {
				break // binary
			}
			if match := pattern.Find(scanner.Bytes()); match != nil {
				found = append(found, fmt.Sprintf("%s:%d names %s", name, line, strings.TrimRight(string(match), "\"'/ \t`")))
			}
		}
		_ = file.Close()
	}
	return found, nil
}

var envAssignment = regexp.MustCompile(`^#?\s*([A-Z][A-Z0-9_]*)=`)

// removeEnvKeys deletes a module's input names from .env.example. A
// paragraph (lines between blank lines) that holds only those names and
// prose comments is removed whole, with one surrounding blank line; in a
// mixed paragraph only the name lines go.
func removeEnvKeys(content []byte, names []string) ([]byte, []string) {
	if len(names) == 0 || len(content) == 0 {
		return content, nil
	}
	lines := strings.Split(string(content), "\n")
	owned := func(line string) bool {
		match := envAssignment.FindStringSubmatch(line)
		return match != nil && slices.Contains(names, match[1])
	}
	var out []string
	var removed []string
	for start := 0; start < len(lines); {
		if strings.TrimSpace(lines[start]) == "" {
			out = append(out, lines[start])
			start++
			continue
		}
		end := start
		for end < len(lines) && strings.TrimSpace(lines[end]) != "" {
			end++
		}
		paragraph := lines[start:end]
		mine, foreign := 0, 0
		for _, line := range paragraph {
			switch {
			case owned(line):
				mine++
				removed = append(removed, envAssignment.FindStringSubmatch(line)[1])
			case envAssignment.MatchString(line) || !strings.HasPrefix(strings.TrimSpace(line), "#"):
				foreign++
			}
		}
		switch {
		case mine == 0:
			out = append(out, paragraph...)
		case foreign == 0:
			// Drop the paragraph and the blank line that followed it.
			if end < len(lines) && strings.TrimSpace(lines[end]) == "" && end+1 < len(lines) {
				end++
			}
		default:
			for _, line := range paragraph {
				if !owned(line) {
					out = append(out, line)
				}
			}
		}
		start = end
	}
	slices.Sort(removed)
	result := strings.Join(out, "\n")
	if len(removed) > 0 && strings.HasSuffix(string(content), "\n") {
		// A paragraph removed at the end leaves the blank line that
		// separated it: the file ends as it did before module:add.
		result = strings.TrimRight(result, "\n") + "\n"
	}
	return []byte(result), slices.Compact(removed)
}

// envSet lists the names .env assigns (uncommented), never their values.
func envSet(root string, names []string) []string {
	content, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil {
		return nil
	}
	var set []string
	for _, line := range strings.Split(string(content), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if match := envAssignment.FindStringSubmatch(strings.TrimSpace(line)); match != nil && slices.Contains(names, match[1]) {
			set = append(set, match[1])
		}
	}
	slices.Sort(set)
	return slices.Compact(set)
}

// relSlash is a slash-separated path of target below root.
func relSlash(root, target string) string {
	relative, err := filepath.Rel(root, target)
	if err != nil {
		return target
	}
	return path.Clean(filepath.ToSlash(relative))
}
