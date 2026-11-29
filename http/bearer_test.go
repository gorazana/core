package http

import (
	"net/http/httptest"
	"testing"
)

// Removing either the API-path boundary or the cookie check must fail this test.
func TestBearerEligibilityKeepsCookiesAndPagesOut(t *testing.T) {
	for _, tc := range []struct {
		path, header string
		cookie, want bool
	}{
		{"/api/me", "Bearer prefix_secret", false, true},
		{"/api/me", "bearer prefix_secret", false, true},
		{"/api/me", "Bearer prefix_secret", true, false},
		{"/account", "Bearer prefix_secret", false, false},
		{"/api", "Bearer prefix_secret", false, false},
		{"/api/../account", "Bearer prefix_secret", false, false},
		{"/api//me", "Bearer prefix_secret", false, false},
		{"/api/me", "Basic abc", false, false},
		{"/api/me", "Bearer", false, false},
		{"/api/me", "Bearer a b", false, false},
	} {
		if got := BearerEligible(tc.path, tc.header, tc.cookie); got != tc.want {
			t.Errorf("%q cookie=%v: got %v want %v", tc.path, tc.cookie, got, tc.want)
		}
	}
}

func TestRawSessionCookiePresenceSurvivesInvalidValuesAndDuplicates(t *testing.T) {
	for _, tc := range []struct {
		header string
		want   bool
	}{
		{"session=valid", true}, {"session=invalid; session=other", true}, {"session=bad value", true}, {"session", true}, {"session = bad", true}, {"other=value", false}, {"session_extra=bad", false}, {"", false},
	} {
		request := httptest.NewRequest("POST", "http://example.test/api/items", nil)
		request.Header.Set("Cookie", tc.header)
		if got := rawSessionCookiePresent(request, "session"); got != tc.want {
			t.Fatalf("raw presence %q=%v", tc.header, got)
		}
	}
}
