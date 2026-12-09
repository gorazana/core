package appupgrade

import (
	"bytes"
	"maps"

	"github.com/gorazana/core/internal/corepublication"
)

const coreConfigPath = "config/core.go"

// coreSecurityEntry is the v0.9.0 entry of config/core.go (ADR-23 R59.5).
const coreSecurityEntry = `		"security": map[string]any{
			// Open mode in production (ADR-23 R41). Only "true" or "false".
			"open": config.Env("CORE_SECURITY_OPEN", "false"),
		},
`

// withCoreSecurity adds the security.open entry to an application's own
// config/core.go when it lacks one, leaving every other byte (capabilities
// included) unchanged. ok is false when the file has no recognisable
// config.Add("core", map[string]any{...}) call.
func withCoreSecurity(source []byte) (edited []byte, ok bool) {
	if bytes.Contains(source, []byte(`"security"`)) {
		return source, true
	}
	start := bytes.Index(source, []byte(`config.Add("core", map[string]any{`))
	if start < 0 {
		return nil, false
	}
	open := start + len(`config.Add("core", map[string]any`)
	depth, inString := 0, byte(0)
	for i := open; i < len(source); i++ {
		c := source[i]
		switch {
		case inString != 0:
			if c == '\\' && inString == '"' {
				i++
			} else if c == inString {
				inString = 0
			}
		case c == '"' || c == '`':
			inString = c
		case c == '/' && i+1 < len(source) && source[i+1] == '/':
			for i < len(source) && source[i] != '\n' {
				i++
			}
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				lineStart := bytes.LastIndexByte(source[:i], '\n') + 1
				out := append([]byte{}, source[:lineStart]...)
				out = append(out, coreSecurityEntry...)
				return append(out, source[lineStart:]...), true
			}
		}
	}
	return nil, false
}

// rebaseCoreConfig lets the publication of config/core.go keep an
// application's existing file, with the security entry added, instead of
// reporting a conflict.
func rebaseCoreConfig(root string, base *corepublication.Baseline, old, incoming map[string][]byte) (map[string][]byte, map[string][]byte, error) {
	if incoming[coreConfigPath] == nil {
		return old, incoming, nil
	}
	local, err := read(root, coreConfigPath)
	if err != nil || local.data == nil {
		return old, incoming, err
	}
	if base.Files != nil {
		if hash, tracked := base.Files[coreConfigPath]; tracked && hash == corepublication.Digest(local.data) {
			return old, incoming, nil
		}
	}
	edited, ok := withCoreSecurity(local.data)
	if !ok {
		return old, incoming, nil
	}
	old, incoming = maps.Clone(old), maps.Clone(incoming)
	old[coreConfigPath], incoming[coreConfigPath] = local.data, edited
	if base.Files != nil {
		base.Files = maps.Clone(base.Files)
		base.Files[coreConfigPath] = corepublication.Digest(local.data)
	}
	return old, incoming, nil
}
