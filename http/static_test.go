package http

import "testing"

func TestIsSignedEndpointRequestOnlyMatchesOneSegmentPosts(t *testing.T) {
	prefixes := []string{"/data/hooks"}
	for _, tc := range []struct {
		method, path string
		want         bool
	}{
		{"POST", "/data/hooks/0a1b2c", true},
		{"GET", "/data/hooks/0a1b2c", false},
		{"PUT", "/data/hooks/0a1b2c", false},
		{"POST", "/data/hooks", false},
		{"POST", "/data/hooks/", false},
		{"POST", "/data/hooks/a/b", false},
		{"POST", "/data/hooks/../imports", false},
		{"POST", "/data/hooks//a", false},
		{"POST", "/data/hooksx/a", false},
		{"POST", "/data/imports", false},
		{"POST", `/data/hooks/a\b`, false},
	} {
		if got := IsSignedEndpointRequest(tc.method, tc.path, prefixes); got != tc.want {
			t.Errorf("%s %s = %v, want %v", tc.method, tc.path, got, tc.want)
		}
	}
	defer func() {
		if recover() == nil {
			t.Fatal("a root prefix must be refused")
		}
	}()
	UnlessSignedEndpoint([]string{"/"}, nil)
}

func TestIsStaticAssetRequestOnlyMatchesCleanPublicReads(t *testing.T) {
	prefixes := []string{"/build", "/brand/icons"}
	for _, tc := range []struct {
		method, path string
		want         bool
	}{
		{"GET", "/build/assets/app.js", true},
		{"HEAD", "/brand/icons/favicon.svg", true},
		{"POST", "/build/assets/app.js", false},
		{"OPTIONS", "/build/assets/app.js", false},
		{"GET", "/build", false},
		{"GET", "/build/", false},
		{"GET", "/buildx/app.js", false},
		{"GET", "/build/../dashboard", false},
		{"GET", "/build/./app.js", false},
		{"GET", "/build//app.js", false},
		{"GET", `/build/..\dashboard`, false},
		{"GET", "/brand/styles/tokens.css", false},
		{"GET", "/dashboard", false},
		{"GET", "", false},
	} {
		if got := IsStaticAssetRequest(tc.method, tc.path, prefixes); got != tc.want {
			t.Errorf("%s %q = %t, want %t", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestRequestTimeoutSecondsIsBounded(t *testing.T) {
	for value, want := range map[any]int{"30": 30, " 45 ": 45, "1": 1, "300": 300, "0": 30, "301": 30, "-5": 30, "abc": 30, "": 30, 12: 12} {
		if got := RequestTimeoutSeconds(value); got != want {
			t.Errorf("RequestTimeoutSeconds(%#v) = %d, want %d", value, got, want)
		}
	}
}

func TestIsAnonymousFallbackReadOnlyMatchesUnroutedCookielessReads(t *testing.T) {
	cases := []struct {
		method, origin string
		cookie, want   bool
	}{
		{"GET", "", false, true},
		{"HEAD", "", false, true},
		{"GET", "/", false, true},
		{"HEAD", "/", false, true},
		{"GET", "/", true, false},
		{"POST", "/", false, false},
		{"GET", "//", false, false},
		{"GET", "", true, false},
		{"POST", "", false, false},
		{"GET", "/login", false, false},
	}
	for _, c := range cases {
		if got := IsAnonymousFallbackRead(c.method, c.origin, c.cookie); got != c.want {
			t.Fatalf("%s %q cookie=%v = %v", c.method, c.origin, c.cookie, got)
		}
	}
}

func TestIsProbeRequestOnlyMatchesExactGets(t *testing.T) {
	paths := []string{"/health/live", "/health/ready"}
	for _, tc := range []struct {
		method, path string
		want         bool
	}{
		{"GET", "/health/live", true},
		{"GET", "/health/ready", true},
		{"HEAD", "/health/live", false},
		{"POST", "/health/ready", false},
		{"GET", "/health", false},
		{"GET", "/health/", false},
		{"GET", "/health/live/", false},
		{"GET", "/health/livex", false},
		{"GET", "/health/incidents/1", false},
		{"GET", "/health/./live", false},
		{"GET", "", false},
	} {
		if got := IsProbeRequest(tc.method, tc.path, paths); got != tc.want {
			t.Errorf("%s %q = %t, want %t", tc.method, tc.path, got, tc.want)
		}
	}
	defer func() {
		if recover() == nil {
			t.Fatal("a root probe path must be refused")
		}
	}()
	UnlessProbe([]string{"/"}, nil)
}
