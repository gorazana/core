package inertiatest

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

// AuditProps checks serialized page props, not domain objects. Labels/permission
// names mentioning passwords are not credentials; values of credential fields
// and private storage coordinates must never be delivered. Findings omit values.
func AuditProps(props any) []string {
	var findings []string
	var walk func(any, string)
	walk = func(value any, path string) {
		switch v := value.(type) {
		case map[string]any:
			for key, item := range v {
				lower := strings.ToLower(key)
				normalized := strings.NewReplacer("_", "", "-", "").Replace(lower)
				secret := false
				for _, suffix := range []string{"password", "passwordconfirmation", "passwordhash", "token", "secret", "apikey", "privatekey", "sessionid", "recoverycode"} {
					secret = secret || strings.HasSuffix(normalized, suffix)
				}
				_, text := item.(string)
				allowedUI := text && (path == "$.errors" || path == "$.i18n.messages")
				allowedCSRF := text && lower == "csrf_token" && path == "$"
				if _, capability := item.(bool); capability && strings.HasPrefix(lower, "can_") {
					secret = false
				}
				if secret && !allowedCSRF && !allowedUI {
					findings = append(findings, path+"."+key+": credential field")
				}
				walk(item, path+"."+key)
			}
		case []any:
			for i, item := range v {
				walk(item, fmt.Sprintf("%s[%d]", path, i))
			}
		case string:
			for _, marker := range []string{"tdb_", "tsrv_", "storage/", "$2a$", "$2b$", "$2y$", "$argon2", "-----BEGIN PRIVATE KEY-----", "-----BEGIN RSA PRIVATE KEY-----", "-----BEGIN EC PRIVATE KEY-----"} {
				if strings.Contains(v, marker) {
					findings = append(findings, path+": private value marker "+marker)
					break
				}
			}
		}
	}
	walk(props, "$")
	sort.Strings(findings)
	return findings
}

// AssertSafeProps is used by native authenticated page-visit helpers so every
// tested dataset and drawer is checked before its behavior-specific assertions.
func AssertSafeProps(t *testing.T, component string, props map[string]any) {
	t.Helper()
	if findings := AuditProps(props); len(findings) > 0 {
		t.Fatalf("unsafe %s props: %v", component, findings)
	}
}
