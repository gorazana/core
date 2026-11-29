package http

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/facades"
)

func TestContentSecurityPolicy(t *testing.T) {
	const expectedProduction = "default-src 'self'; base-uri 'self'; object-src 'none'; frame-ancestors 'none'; form-action 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; font-src 'self'"

	config := facades.Config()

	// 1. Production (debug: false): CSP equals today's string exactly
	prevDebug := config.Get("app.debug")
	config.Add("app.debug", false)
	t.Cleanup(func() {
		config.Add("app.debug", prevDebug)
	})

	prodCSP := contentSecurityPolicy()
	if prodCSP != expectedProduction {
		t.Fatalf("production CSP = %q, want %q", prodCSP, expectedProduction)
	}

	// 2. Development (debug: true + hot file): CSP contains dev origin and ws origin
	tempDir := t.TempDir()
	hotFile := filepath.Join(tempDir, "hot")
	devOrigin := "http://localhost:5173"
	if err := os.WriteFile(hotFile, []byte(devOrigin+"\n"), 0o644); err != nil {
		t.Fatalf("write hot file: %v", err)
	}

	prevHot := config.Get("inertia.vite.hot_file")
	config.Add("inertia.vite.hot_file", hotFile)
	config.Add("app.debug", true)
	t.Cleanup(func() {
		config.Add("inertia.vite.hot_file", prevHot)
	})

	devCSP := contentSecurityPolicy()
	if !strings.Contains(devCSP, devOrigin) {
		t.Fatalf("dev CSP %q does not contain dev origin %q", devCSP, devOrigin)
	}
	if !strings.Contains(devCSP, "ws://localhost:5173") {
		t.Fatalf("dev CSP %q does not contain ws origin", devCSP)
	}

	// 3. With debug: false even if hot file exists: still production CSP exactly
	config.Add("app.debug", false)
	prodWithHot := contentSecurityPolicy()
	if prodWithHot != expectedProduction {
		t.Fatalf("CSP with debug false and hot file = %q, want %q", prodWithHot, expectedProduction)
	}
}

func TestSanitizeSessionHeader(t *testing.T) {
	good := strings.Repeat("A", 40)
	for _, value := range []string{"../" + strings.Repeat("x", 37), "short", good + "; sid=" + good} {
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("Cookie", "other=keep; sid="+value)
		sanitizeSessionHeader(req, "sid")
		if _, err := req.Cookie("sid"); err != http.ErrNoCookie {
			t.Fatalf("unsafe session retained: %v", err)
		}
		if c, err := req.Cookie("other"); err != nil || c.Value != "keep" {
			t.Fatal("unrelated cookie lost")
		}
	}
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(&http.Cookie{Name: "sid", Value: good})
	sanitizeSessionHeader(req, "sid")
	if c, err := req.Cookie("sid"); err != nil || c.Value != good {
		t.Fatal("valid cookie lost")
	}
}

func TestBoundedBody(t *testing.T) {
	for _, known := range []bool{true, false} {
		req := httptest.NewRequest("POST", "/", strings.NewReader(strings.Repeat("x", 65)))
		if !known {
			req.ContentLength = -1
		}
		if err := boundRequestBody(httptest.NewRecorder(), req, 64); err == nil {
			t.Fatalf("oversize body accepted (known=%v)", known)
		}
	}
	req := httptest.NewRequest("POST", "/", strings.NewReader("valid"))
	if err := boundRequestBody(httptest.NewRecorder(), req, 64); err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(req.Body)
	if err != nil || string(data) != "valid" {
		t.Fatal("body not preserved")
	}
}
