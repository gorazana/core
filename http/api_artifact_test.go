package http

import "testing"

func TestOpenAPIArtifactHasNoPublicStaticAlias(t *testing.T) {
	for _, p := range []string{"/public/openapi.json", "/public//openapi.json", "/public/x/../openapi.json"} {
		if !IsOpenAPIArtifact(p) {
			t.Fatalf("unprotected artifact %s", p)
		}
	}
	for _, p := range []string{"/api/openapi.json", "/public/openapi.jsonx", "/public/asset.json"} {
		if IsOpenAPIArtifact(p) {
			t.Fatalf("blocked unrelated path %s", p)
		}
	}
}
