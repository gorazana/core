// Package featuretest drives a booted application like a browser in feature
// tests: cookies, the rotating CSRF token, JSON calls and Inertia pages.
package featuretest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/goravel/framework/contracts/route"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/http/inertiatest"
)

// Client keeps cookies and the CSRF token for one host.
type Client struct {
	T       *testing.T
	Router  route.Route
	Host    string
	Cookies map[string]*http.Cookie
	Token   string
	// Headers are sent with every request (for example X-Request-ID).
	Headers map[string]string
	// Last is the most recent response's headers.
	Last http.Header
	// queries, while AssertMaxQueries runs, counts the statements of the
	// requests sent.
	queries *database.QueryCounter
}

// AssertMaxQueries runs fn, counting the SQL statements of every request it
// sends through this client, and fails the test when they exceed max. It
// returns the report (duplicates, repeated shapes) for further assertions.
func (c *Client) AssertMaxQueries(max int, fn func()) database.QueryReport {
	c.T.Helper()
	was := database.QueryAuditEnabled()
	database.EnableQueryAudit(true)
	c.queries = database.NewQueryCounter()
	defer func() {
		c.queries = nil
		database.EnableQueryAudit(was)
	}()
	fn()
	report := c.queries.Report()
	if report.Statements > max {
		c.T.Errorf("%d SQL statements, want at most %d (duplicates %d, repeated %d); most frequent: %v", report.Statements, max, report.Duplicates, report.Repeated, report.Top)
	}
	return report
}

func New(t *testing.T, router route.Route, host string) *Client {
	return &Client{T: t, Router: router, Host: host, Cookies: map[string]*http.Cookie{}, Headers: map[string]string{}}
}

// Send performs a request and fails the test unless the status is want.
func (c *Client) Send(method, path string, body io.Reader, contentType, accept string, want int) []byte {
	c.T.Helper()
	status, out := c.exchange(method, path, body, contentType, accept)
	if status != want {
		c.T.Fatalf("%s %s on %s: status %d want %d\n%.1500s", method, path, c.Host, status, want, out)
	}
	return out
}

// Status performs a request as this browser and returns its status without
// failing the test, for checks that collect every failure before reporting.
func (c *Client) Status(method, path, accept string) int {
	status, _ := c.exchange(method, path, nil, "", accept)
	return status
}

// exchange sends one request as this browser and keeps its cookies and CSRF
// token, whatever the status.
func (c *Client) exchange(method, path string, body io.Reader, contentType, accept string) (int, []byte) {
	request := httptest.NewRequest(method, "http://"+c.Host+path, body)
	if c.queries != nil {
		request = request.WithContext(context.WithValue(request.Context(), database.QueryCounterKey(), c.queries))
	}
	if accept != "" {
		request.Header.Set("Accept", accept)
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if c.Token != "" {
		request.Header.Set("X-CSRF-TOKEN", c.Token)
	}
	for name, value := range c.Headers {
		request.Header.Set(name, value)
	}
	for _, cookie := range c.Cookies {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	c.Router.ServeHTTP(recorder, request)
	response := recorder.Result()
	defer response.Body.Close()
	for _, cookie := range response.Cookies() {
		c.Cookies[cookie.Name] = cookie
	}
	if token := response.Header.Get("X-CSRF-TOKEN"); token != "" {
		c.Token = token
	}
	c.Last = response.Header
	out, _ := io.ReadAll(response.Body)
	return response.StatusCode, out
}

// JSON sends a JSON body (or none) and decodes a JSON object response.
func (c *Client) JSON(method, path string, input any, want int) map[string]any {
	c.T.Helper()
	var body io.Reader
	contentType := ""
	if input != nil {
		encoded, _ := json.Marshal(input)
		body, contentType = bytes.NewReader(encoded), "application/json"
	}
	result := map[string]any{}
	_ = json.Unmarshal(c.Send(method, path, body, contentType, "application/json", want), &result)
	c.adoptFixturePassword(method, path, input, result)
	return result
}

// adoptFixturePassword keeps fixtures that name a password for an account
// they create through user administration working. Administrators never
// choose another person's password (PWD-01): the response carries a generated
// temporary password. The new person then signs in with it in a separate
// browser and chooses the fixture's password through the real forced-change
// flow, exactly as they would at first sign-in.
func (c *Client) adoptFixturePassword(method, path string, input any, result map[string]any) {
	c.T.Helper()
	fields, _ := input.(map[string]any)
	temporary, _ := result["temporary_password"].(string)
	chosen, _ := fields["password"].(string)
	email, _ := fields["email"].(string)
	if method != http.MethodPost || path != "/admin/users" || temporary == "" || chosen == "" || email == "" || fields["status"] == "inactive" {
		return
	}
	ChooseOwnPassword(c.T, c.Router, c.Host, email, temporary, chosen)
}

// ChooseOwnPassword signs in on host with a temporary password and replaces
// it with chosen through the forced change (PWD-01). The browser used is
// discarded; sign in again with chosen.
func ChooseOwnPassword(t *testing.T, router route.Route, host, email, temporary, chosen string) {
	t.Helper()
	person := New(t, router, host)
	person.Send("GET", "/login", nil, "", "text/html", 200)
	person.JSON("POST", "/api/login", map[string]any{"email": email, "password": temporary}, 200)
	person.Send("GET", "/password/change", nil, "", "text/html", 200)
	person.JSON("POST", "/api/password/change", map[string]any{"password": chosen, "password_confirmation": chosen}, 200)
}

var pagePattern = regexp.MustCompile(`(?s)<script[^>]*data-page="app"[^>]*>(.*?)</script>`)

// Page loads a full page and returns its Inertia page object.
func (c *Client) Page(path string) inertiatest.Page {
	c.T.Helper()
	match := pagePattern.FindSubmatch(c.Send("GET", path, nil, "", "text/html", 200))
	var page inertiatest.Page
	if len(match) != 2 || json.Unmarshal(match[1], &page) != nil {
		c.T.Fatalf("no Inertia page on %s", path)
	}
	return page
}

// Login signs in over the JSON API, then fetches a page so the rotated
// session's CSRF token is known.
func (c *Client) Login(email, password string) {
	c.T.Helper()
	// The sign-in page starts the session; a browser that is already signed
	// in is sent to its home instead (302), which serves the same purpose.
	if status, out := c.exchange("GET", "/login", nil, "", "text/html"); status != 200 && status != 302 {
		c.T.Fatalf("GET /login on %s: status %d\n%.1500s", c.Host, status, out)
	}
	c.JSON("POST", "/api/login", map[string]any{"email": email, "password": password}, 200)
	c.JSON("GET", "/api/me", nil, 200)
}

// ID reads a numeric ID from a decoded JSON value or object.
func ID(value any) uint {
	switch v := value.(type) {
	case float64:
		return uint(v)
	case map[string]any:
		return ID(v["id"])
	}
	return 0
}
