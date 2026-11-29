package inertiatest

import "testing"

func TestAuditPropsRejectsSecretsAndStorageCoordinates(t *testing.T) {
	for _, value := range []any{
		map[string]any{"password": "secret"},
		map[string]any{"owner_password": "secret"},
		map[string]any{"old": map[string]any{"owner_password_confirmation": "secret"}},
		map[string]any{"old": map[string]any{"password_confirmation": "secret"}},
		map[string]any{"access_token": "secret"},
		map[string]any{"clientSecret": "synthetic-secret"},
		map[string]any{"api_key": "synthetic-key"},
		map[string]any{"privateKey": "synthetic-key"},
		map[string]any{"passwordHash": "synthetic-hash"},
		map[string]any{"nested": map[string]any{"csrf_token": "unexpected-token"}},
		map[string]any{"messages_en": map[string]any{"password": map[string]any{"value": "hidden"}}},
		map[string]any{"value": "-----BEGIN PRIVATE KEY-----synthetic"},
		map[string]any{"value": "$argon2id$synthetic-hash"},
		map[string]any{"nested": []any{map[string]any{"value": "tdb_internal"}}},
		map[string]any{"connection": "tsrv_private"},
		map[string]any{"file": "storage/app/private.pdf"},
		map[string]any{"value": "$2a$10$synthetic-hash"},
	} {
		if len(AuditProps(value)) == 0 {
			t.Errorf("missed forbidden payload %#v", value)
		}
	}
}
func TestAuditPropsAllowsCSRFAndNonSecretPasswordLabels(t *testing.T) {
	value := map[string]any{"i18n": map[string]any{"messages": map[string]any{"documentation.issue_element_token": "Invalid template token"}}, "csrf_token": "synthetic", "errors": map[string]any{"password": "The password field is required."}, "label": "Change password", "permission": "users.password", "can_reset_password": true}
	// Error messages use a form-field key but are not a submitted credential.
	if issues := AuditProps(value); len(issues) != 0 {
		t.Fatal(issues)
	}
}
