package packagemanager

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type jsonField struct {
	name       string
	value      json.RawMessage
	start, end int
}

// objectFields records value offsets so callers can edit only the owned JSON
// fields without rewriting whitespace, key order, or unrelated number literals.
func objectFields(raw []byte) ([]jsonField, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	opening, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if opening != json.Delim('{') {
		return nil, fmt.Errorf("expected a JSON object")
	}
	var fields []jsonField
	seen := map[string]bool{}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		name, ok := key.(string)
		if !ok || seen[name] {
			return nil, fmt.Errorf("invalid or duplicate object key %q", name)
		}
		seen[name] = true
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		end := int(decoder.InputOffset())
		fields = append(fields, jsonField{name, value, end - len(value), end})
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("unexpected JSON after the object")
	}
	return fields, nil
}

// Record records an exact manager version, adapts literal npm run commands,
// preserves the template's overrides for pnpm, and declares Core's direct
// Inertia import at its already locked version. Original npm overrides,
// unrelated JSON fields, and existing formatting are retained.
func Record(root, declaration string) error {
	manager, err := declarationName(declaration)
	if err != nil {
		return err
	}
	path := filepath.Join(root, "package.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	fields, err := objectFields(raw)
	if err != nil {
		return fmt.Errorf("read package.json: %w", err)
	}
	type edit struct {
		start, end int
		value      []byte
	}
	var edits []edit
	for _, field := range fields {
		if field.name == "packageManager" {
			return fmt.Errorf("package.json already declares a package manager")
		}
		if field.name != "scripts" || manager != "pnpm" {
			continue
		}
		scripts, err := objectFields(field.value)
		if err != nil {
			return fmt.Errorf("package.json scripts: %w", err)
		}
		for _, script := range scripts {
			var command *string
			if err := json.Unmarshal(script.value, &command); err != nil || command == nil {
				return fmt.Errorf("package.json script %q must be a string", script.name)
			}
			updated := pnpmScript(*command)
			if updated == *command {
				continue
			}
			var value bytes.Buffer
			encoder := json.NewEncoder(&value)
			encoder.SetEscapeHTML(false)
			if err := encoder.Encode(updated); err != nil {
				return err
			}
			edits = append(edits, edit{field.start + script.start, field.start + script.end, bytes.TrimSuffix(value.Bytes(), []byte("\n"))})
		}
	}
	var addition string
	var workspace []byte
	if manager == "pnpm" {
		addition, workspace, err = planPNPMOverrides(root, declaration, fields)
		if err != nil {
			return err
		}
	}
	opening := bytes.IndexByte(raw, '{') + 1
	spaceEnd := opening
	for spaceEnd < len(raw) && strings.ContainsRune(" \r\n\t", rune(raw[spaceEnd])) {
		spaceEnd++
	}
	space := string(raw[opening:spaceEnd])
	separator := ","
	if len(fields) == 0 {
		separator = ""
		if strings.Contains(space, "\n") {
			space += "  "
		}
	}
	value, _ := json.Marshal(declaration)
	insert := space + `"packageManager": ` + string(value)
	if addition != "" {
		insert += "," + space + addition
	}
	insert += separator
	edits = append(edits, edit{opening, opening, []byte(insert)})
	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	for _, edit := range edits {
		next := make([]byte, 0, len(raw)+len(edit.value)-(edit.end-edit.start))
		next = append(next, raw[:edit.start]...)
		next = append(next, edit.value...)
		raw = append(next, raw[edit.end:]...)
	}
	raw, lockEdit, err := prepareCoreImportDependency(root, raw)
	if err != nil {
		return err
	}
	workspacePath := filepath.Join(root, "pnpm-workspace.yaml")
	if len(workspace) > 0 {
		if err := createPNPMWorkspace(workspacePath, workspace); err != nil {
			return err
		}
	}
	lockPath := filepath.Join(root, "package-lock.json")
	if lockEdit != nil {
		if err := os.WriteFile(lockPath, lockEdit.after, 0644); err != nil {
			if len(workspace) > 0 {
				return errors.Join(err, os.Remove(workspacePath))
			}
			return err
		}
	}
	if err := os.WriteFile(path, raw, 0644); err != nil {
		if lockEdit != nil {
			err = errors.Join(err, os.WriteFile(lockPath, lockEdit.before, 0644))
		}
		if len(workspace) > 0 {
			return errors.Join(err, os.Remove(workspacePath))
		}
		return err
	}
	return nil
}

// The template uses unquoted npm run commands at the start of a shell command
// or after a separator. Do not rewrite arguments, quoted text, or pnpm itself.
func pnpmScript(script string) string {
	var out strings.Builder
	var quote byte
	command, last := true, 0
	for i := 0; i < len(script); i++ {
		ch := script[i]
		if ch == '\\' && quote != '\'' {
			i++
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			quote, command = ch, false
			continue
		case ' ', '\t', '\r':
			continue
		case '\n', ';', '&', '|', '(', ')':
			command = true
			continue
		}
		if command && strings.HasPrefix(script[i:], "npm") {
			end := i + len("npm")
			next := end
			for next < len(script) && (script[next] == ' ' || script[next] == '\t') {
				next++
			}
			if next > end && strings.HasPrefix(script[next:], "run") {
				after := next + len("run")
				if after == len(script) || strings.ContainsRune(" \t\r\n;&|()", rune(script[after])) {
					out.WriteString(script[last:i])
					out.WriteString("pnpm")
					last = end
				}
			}
		}
		command = false
	}
	out.WriteString(script[last:])
	return out.String()
}
