// api_response.go: core-owned shared JSON error envelope; used by core/http and core/module.
package contracts

// APIErrorResponse is the shared JSON failure envelope. The field order matches
// encoding/json's historical alphabetical map order, preserving existing bytes.
type APIErrorResponse struct {
	Errors      map[string]string `json:"errors,omitempty"`
	Message     string            `json:"message"`
	ReferenceID string            `json:"reference_id,omitempty"`
}
