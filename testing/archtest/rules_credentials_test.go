package archtest

import (
	"slices"
	"strings"
	"testing"
)

func TestSecretFieldsRequireCredentialNameAndValueType(t *testing.T) {
	for _, name := range []string{
		"Password", "Passphrase", "Secret", "Token", "Credential", "Credentials",
		"APIKey", "AccessKey", "SecretKey", "PrivateKey", "ClientSecret", "RefreshToken",
		"AccountPassword", "ClientPassphrase", "ClientCredential", "ClientCredentials",
		"ClientAPIKey", "ClientAccessKey", "ClientSecretKey", "ClientPrivateKey",
	} {
		t.Run(name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{
				"contracts/security/value.go": "package security\ntype Value struct { " + name + " string }",
			}, true)
			a.checkSafety()
			assertRuleFinding(t, a, "H-5", true)
		})
	}
	for _, tc := range []struct {
		name, declarations, field string
		want                      bool
	}{
		{"string", "", "Secret string", true},
		{"bytes", "", "PrivateKey []byte", true},
		{"uint8 slice", "", "PrivateKey []uint8", true},
		{"named string", "type Text string", "ClientSecret Text", true},
		{"string alias", "type Text = string", "ClientSecret Text", true},
		{"named string alias", "type Text string; type Alias = Text", "ClientSecret Alias", true},
		{"byte slice alias", "type Bytes = []byte", "PrivateKey Bytes", true},
		{"byte element alias", "type Octet = byte", "PrivateKey []Octet", true},
		{"identifier", "", "Key string", false},
		{"byte identifier", "", "Key []byte", false},
		{"public key", "", "PublicKey string", false},
		{"flag", "", "Secret bool", false},
		{"named flag", "type Flag bool", "Secret Flag", false},
		{"integer", "", "Token int", false},
		{"pointer", "", "Secret *string", false},
		{"array", "", "PrivateKey [32]byte", false},
		{"named bytes", "type Bytes []byte", "PrivateKey Bytes", false},
		{"named byte element", "type Octet byte", "PrivateKey []Octet", false},
		{"map", "", "Credentials map[string]string", false},
		{"struct", "", "Secret struct{}", false},
		{"private suffix", "", "clientSecret string", false},
		{"wrong case", "", "Clientsecret string", false},
		{"middle word", "", "SecretLabel string", false},
		{"trailing identifier", "", "PrivateKeyID string", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{
				"contracts/security/value.go": "package security\n" + tc.declarations + "\ntype Value struct { " + tc.field + " }",
			}, true)
			a.checkSafety()
			assertRuleFinding(t, a, "H-5", tc.want)
		})
	}
}

func TestSecretFieldsCountGroupedAndEmbeddedValues(t *testing.T) {
	for _, tc := range []struct {
		name, declarations string
		want               []string
	}{
		{"grouped", "type Value struct { Secret, ClientSecret string; Key string }", []string{"ClientSecret", "Secret"}},
		{"embedded named string", "type RefreshToken string; type Value struct { RefreshToken }", []string{"RefreshToken"}},
		{"embedded alias", "type Secret = string; type Value struct { Secret }", []string{"Secret"}},
		{"embedded flag", "type Secret bool; type Value struct { Secret }", nil},
		{"embedded identifier", "type Key string; type Value struct { Key }", nil},
		{"named structure", "type private struct { ClientSecret string }; type Value private", []string{"ClientSecret"}},
		{"aliased structure", "type private struct { ClientSecret string }; type Value = private", []string{"ClientSecret"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{"contracts/security/value.go": "package security\n" + tc.declarations}, true)
			a.checkSafety()
			var got []string
			for _, finding := range a.findings {
				if finding.Rule != "H-5" {
					continue
				}
				if finding.Path != "contracts/security/value.go" || finding.Symbol != "Value" || finding.Line == 0 {
					t.Fatalf("credential finding lost its declaration/location: %+v", finding)
				}
				got = append(got, strings.TrimPrefix(finding.Detail, "exported port value contains a secret-shaped field: "))
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("credential fields = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSecretFieldsAreLimitedToExportedProductionL1Types(t *testing.T) {
	for _, tc := range []struct{ name, path, declaration string }{
		{"private type", "contracts/security/value.go", "type private struct { Secret string }"},
		{"L0", "kernel/value/value.go", "type Value struct { Secret string }"},
		{"L2", "module/value.go", "type Value struct { Secret string }"},
		{"test", "contracts/security/value_test.go", "type Value struct { Secret string }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{tc.path: "package value\n" + tc.declaration}, true)
			a.checkSafety()
			assertRuleFinding(t, a, "H-5", false)
		})
	}
}
