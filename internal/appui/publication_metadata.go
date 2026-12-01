package appui

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// pnpm writes installation locations into its own metadata and bin shims.
// Relocate those fields only; package payloads and lockfiles remain untouched.
func (plan *publicationReplacements) planPnpmFiles(stage string, dirs []string) error {
	if !publicationIncludes(dirs, "node_modules") {
		return nil
	}
	const manifestName = "node_modules/.modules.yaml"
	raw, _, err := readSource(stage, manifestName)
	if err != nil || raw == nil {
		return err
	}
	var document yaml.Node
	if err := yaml.Unmarshal(raw, &document); err != nil {
		return fmt.Errorf("read prepared pnpm metadata: %w", err)
	}
	var manifest struct {
		PackageManager  string `yaml:"packageManager"`
		VirtualStoreDir string `yaml:"virtualStoreDir"`
	}
	if err := document.Decode(&manifest); err != nil {
		return fmt.Errorf("read prepared pnpm metadata: %w", err)
	}
	if !strings.HasPrefix(manifest.PackageManager, "pnpm@") {
		return nil
	}
	absolute, err := filepath.Abs(stage)
	if err != nil {
		return err
	}
	canonical, err := canonicalArtifactPath(absolute)
	if err != nil {
		return err
	}
	stageInfo, err := os.Stat(canonical)
	if err != nil {
		return err
	}
	if filepath.IsAbs(manifest.VirtualStoreDir) {
		rel, inside, err := publicationStageTarget(canonical, stageInfo, manifest.VirtualStoreDir)
		if err != nil {
			return err
		}
		if inside {
			if !publicationIncludes(dirs, rel) {
				return fmt.Errorf("prepared pnpm virtual store refers to unpublished staging directory %s", rel)
			}
			portable, err := filepath.Rel("node_modules", rel)
			if err != nil {
				return err
			}
			store := filepath.ToSlash(portable)
			if runtime.GOOS == "windows" {
				// pnpm deliberately stores absolute Windows paths. Its layout
				// check compares the caller's spelling, while expanding a
				// relative value can canonicalize a DOS 8.3/junction ancestor
				// and spuriously request a complete dependency reinstall.
				store = filepath.Join(plan.destination, rel)
			}
			next, err := replacePnpmVirtualStore(raw, &document, store)
			if err != nil {
				return err
			}
			if err := plan.addPnpmFile(stage, manifestName, raw, next); err != nil {
				return err
			}
		}
	}
	return filepath.WalkDir(filepath.Join(canonical, "node_modules"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() || filepath.Base(filepath.Dir(path)) != ".bin" {
			return err
		}
		name, err := filepath.Rel(canonical, path)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)
		data, _, err := readSource(canonical, name)
		if err != nil {
			return err
		}
		next, err := relocatePnpmShim(data, name, canonical, stageInfo, dirs, []string{absolute, canonical})
		if err != nil {
			return fmt.Errorf("relocate prepared pnpm shim %s: %w", name, err)
		}
		return plan.addPnpmFile(canonical, name, data, next)
	})
}

func publicationIncludes(dirs []string, name string) bool {
	return slices.ContainsFunc(dirs, func(dir string) bool {
		rel, err := filepath.Rel(filepath.FromSlash(dir), filepath.FromSlash(name))
		return err == nil && filepath.IsLocal(rel)
	})
}

func (plan *publicationReplacements) addPnpmFile(stage, name string, old, next []byte) error {
	if bytes.Equal(old, next) {
		return nil
	}
	info, err := os.Lstat(filepath.Join(stage, filepath.FromSlash(name)))
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || !os.SameFile(info, info) {
		return fmt.Errorf("cannot identify prepared pnpm file %s", name)
	}
	plan.entries = append(plan.entries, publicationReplacement{name: filepath.FromSlash(name), original: info, originalData: old, data: next})
	return nil
}

// Parse the field, then replace its scalar line so unrelated metadata retains
// its exact bytes, including pnpm's external store directory and unknown keys.
func replacePnpmVirtualStore(raw []byte, document *yaml.Node, value string) ([]byte, error) {
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode || document.Content[0].Style&yaml.FlowStyle != 0 {
		return nil, unsupportedPnpmMetadata("flow/JSON mapping")
	}
	fields := document.Content[0].Content
	for i := 0; i+1 < len(fields); i += 2 {
		key, scalar := fields[i], fields[i+1]
		if key.Value != "virtualStoreDir" {
			continue
		}
		if scalar.Kind != yaml.ScalarNode || scalar.Tag != "!!str" || scalar.Anchor != "" || scalar.Line != key.Line || scalar.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
			return nil, unsupportedPnpmMetadata("anchored or multiline virtualStoreDir")
		}
		lines := strings.SplitAfter(string(raw), "\n")
		line := lines[scalar.Line-1]
		var field struct {
			Value string `yaml:"virtualStoreDir"`
		}
		if err := yaml.Unmarshal([]byte(line), &field); err != nil || field.Value != scalar.Value {
			return nil, unsupportedPnpmMetadata("multiline virtualStoreDir")
		}
		ending := ""
		if strings.HasSuffix(line, "\n") {
			ending = "\n"
			if strings.HasSuffix(line, "\r\n") {
				ending = "\r\n"
			}
		}
		encoded, err := yaml.Marshal(value)
		if err != nil {
			return nil, err
		}
		replacement := string([]rune(line)[:scalar.Column-1]) + strings.TrimSuffix(string(encoded), "\n")
		if scalar.LineComment != "" {
			replacement += " " + scalar.LineComment
		}
		lines[scalar.Line-1] = replacement + ending
		return []byte(strings.Join(lines, "")), nil
	}
	return nil, fmt.Errorf("prepared pnpm metadata has no virtualStoreDir field")
}

func unsupportedPnpmMetadata(syntax string) error {
	return fmt.Errorf("cannot relocate prepared pnpm metadata with unsupported %s syntax; activate verified pnpm 10.11.0, make the existing application's packageManager match that version, and retry", syntax)
}

func relocatePnpmShim(raw []byte, name, stage string, stageInfo fs.FileInfo, dirs, aliases []string) ([]byte, error) {
	text := string(raw)
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	kind := ""
	switch {
	case strings.HasPrefix(normalized, "#!/bin/sh\nbasedir=$(dirname "):
		kind = "sh"
	case strings.HasPrefix(normalized, "@SETLOCAL\n"):
		kind = "cmd"
	case strings.HasPrefix(normalized, "#!/usr/bin/env pwsh\n$basedir=Split-Path $MyInvocation.MyCommand.Definition -Parent\n"):
		kind = "ps1"
	}
	lines := strings.SplitAfter(text, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		prefix, separator := "", ":"
		switch kind {
		case "sh":
			prefix = "export NODE_PATH=\""
		case "cmd":
			prefix, separator = "@SET \"NODE_PATH=", ";"
		case "ps1":
			prefix = "$new_node_path=\""
		}
		if prefix == "" || !strings.HasPrefix(trimmed, prefix) || !strings.HasSuffix(trimmed, "\"") {
			continue
		}
		value := strings.TrimSuffix(strings.TrimPrefix(trimmed, prefix), "\"")
		if kind == "ps1" && (strings.Contains(value, ";") || len(value) >= 3 && value[1] == ':' && (value[2] == '\\' || value[2] == '/')) {
			separator = ";"
		}
		paths := strings.Split(value, separator)
		for j, path := range paths {
			native := pnpmNativePath(path)
			if !filepath.IsAbs(native) {
				continue // Existing variables and relative entries stay intact.
			}
			rel, inside, err := publicationStageTarget(stage, stageInfo, native)
			if errors.Is(err, os.ErrNotExist) {
				continue // An external NODE_PATH entry need not exist.
			}
			if err != nil {
				return nil, err
			}
			if !inside {
				continue
			}
			if !publicationIncludes(dirs, rel) {
				return nil, fmt.Errorf("NODE_PATH refers to unpublished staging directory %s", rel)
			}
			relative, err := filepath.Rel(filepath.Dir(filepath.FromSlash(name)), rel)
			if err != nil {
				return nil, err
			}
			switch kind {
			case "cmd":
				paths[j] = "%~dp0" + strings.ReplaceAll(strings.ReplaceAll(filepath.ToSlash(relative), "/", "\\"), "%", "%%")
			case "sh":
				escape := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "$", "\\$", "`", "\\`")
				paths[j] = "${basedir}/" + escape.Replace(filepath.ToSlash(relative))
			case "ps1":
				escape := strings.NewReplacer("`", "``", "\"", "`\"", "$", "`$")
				paths[j] = "${basedir}/" + escape.Replace(filepath.ToSlash(relative))
			}
		}
		start := strings.Index(line, prefix) + len(prefix)
		lines[i] = line[:start] + strings.Join(paths, separator) + line[start+len(value):]
	}
	result := strings.Join(lines, "")
	for _, alias := range aliases {
		for _, spelling := range []string{alias, filepath.ToSlash(alias), pnpmWSLPath(alias)} {
			remaining, prefix := result, spelling
			if runtime.GOOS == "windows" {
				remaining, prefix = strings.ToLower(remaining), strings.ToLower(prefix)
			}
			for _, suffix := range []string{"/", "\\", "\"", "'", ";", ":", "\n"} {
				if strings.Contains(remaining, prefix+suffix) {
					return nil, fmt.Errorf("unrecognized staging-dependent pnpm shim syntax")
				}
			}
		}
	}
	return []byte(result), nil
}

func pnpmNativePath(path string) string {
	if runtime.GOOS == "windows" && len(path) > 7 && strings.HasPrefix(path, "/mnt/") && path[6] == '/' && path[5] >= 'a' && path[5] <= 'z' {
		return strings.ToUpper(path[5:6]) + ":" + filepath.FromSlash(path[6:])
	}
	return filepath.FromSlash(path)
}

func pnpmWSLPath(path string) string {
	path = filepath.ToSlash(path)
	if runtime.GOOS == "windows" && len(path) >= 3 && path[1:3] == ":/" {
		return "/mnt/" + strings.ToLower(path[:1]) + path[2:]
	}
	return path
}
