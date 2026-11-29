package inertiatest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/goravel/inertia/facades"
)

type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

type DoerFunc func(req *http.Request) (*http.Response, error)

func (f DoerFunc) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}

type RouteTester interface {
	Test(req *http.Request) (*http.Response, error)
}

func Client(tester RouteTester) Doer {
	return DoerFunc(tester.Test)
}

type Page struct {
	Component string         `json:"component"`
	Props     map[string]any `json:"props"`
	URL       string         `json:"url"`
	Version   string         `json:"version"`
}

// Visit performs exactly one Inertia GET (plus one retry on a 409 version
// conflict) and decodes the page object. The asset version is fixed when the
// Inertia manager is built (from inertia.version or the Vite manifest), so a
// preliminary request could never change it; it would only consume one-time
// session flash before the visit under test. Without a manifest the version is
// "" and the middleware accepts a request that sends no version header.
func Visit(t *testing.T, client Doer, path, host string) Page {
	t.Helper()
	version := facades.Inertia().Version()

	req := httptest.NewRequest(http.MethodGet, path, nil)
	if host != "" {
		req.Host = host
	}
	req.Header.Set("X-Inertia", "true")
	if version != "" {
		req.Header.Set("X-Inertia-Version", version)
	}
	req.Header.Set("Accept", "text/html, application/xhtml+xml")

	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("Inertia visit %s: %v", path, err)
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusConflict {
		newVersion := res.Header.Get("X-Inertia-Version")
		if newVersion == "" {
			newVersion = facades.Inertia().Version()
		}
		req = httptest.NewRequest(http.MethodGet, path, nil)
		if host != "" {
			req.Host = host
		}
		req.Header.Set("X-Inertia", "true")
		if newVersion != "" {
			req.Header.Set("X-Inertia-Version", newVersion)
		}
		req.Header.Set("Accept", "text/html, application/xhtml+xml")
		res, err = client.Do(req)
		if err != nil {
			t.Fatalf("Inertia retry %s: %v", path, err)
		}
		defer res.Body.Close()
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("Read Inertia response body: %v", err)
	}

	var page Page
	if err := json.Unmarshal(body, &page); err != nil {
		t.Fatalf("Unmarshal Inertia page failed: %v\nBody: %s", err, string(body))
	}
	AssertSafeProps(t, page.Component, page.Props)
	return page
}
