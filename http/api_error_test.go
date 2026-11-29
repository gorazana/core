package http

import (
	"bytes"
	"encoding/json"
	corecontracts "github.com/gorazana/core/contracts"
	"testing"
)

func TestAPIErrorEnvelopeKeepsLegacyBytes(t *testing.T) {
	for _, fields := range []map[string]string{nil, {}, {"email": "invalid", "name": "required"}} {
		legacy := map[string]any{"message": "Synthetic <error>"}
		if len(fields) > 0 {
			legacy["errors"] = fields
		}
		before, _ := json.Marshal(legacy)
		after, _ := json.Marshal(corecontracts.APIErrorResponse{Message: "Synthetic <error>", Errors: fields})
		if !bytes.Equal(before, after) {
			t.Fatalf("before %s after %s", before, after)
		}
	}
}
