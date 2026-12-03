package settings

import (
	"encoding/json"

	"github.com/gorazana/core/kernel/errs"
)

// Value holds a stored or default setting and the level that supplied it.
// An empty Level identifies the definition's default. Readers and transports
// must keep values marked Secret out of client payloads and logs.
type Value struct {
	JSON   json.RawMessage
	Level  string
	Secret bool
}

// Decode reads the setting's JSON into the caller's destination. A failure is a
// typed mismatch whose public message does not disclose the setting's content.
func (v Value) Decode(into any) error {
	if err := json.Unmarshal(v.JSON, into); err != nil {
		return errs.Wrap(err, errs.Invalid, "core.settings.type_mismatch")
	}
	return nil
}
