package http

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"strings"
	"time"

	kernelscope "github.com/gorazana/core/kernel/scope"

	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/http/limit"

	"github.com/gorazana/core/blocks/fields"
	"github.com/gorazana/core/facades"
)

// PublicFormLink is what a signed public form link opens: a consumer's form
// (Form, "<module>.<form>[:<id>]", for example "pipelines.apply:admissions")
// in one organisation, optionally an existing record or draft to resume,
// until Expires. Links are bearer secrets: send them only to the person
// who should answer, and keep their lifetime short.
type PublicFormLink struct {
	Tenant  uint   `json:"t"`
	Form    string `json:"f"`
	Record  string `json:"r,omitempty"`
	Expires int64  `json:"e"` // unix seconds
	Nonce   string `json:"n"`
}

// PublicFormMaxLifetime bounds a link's lifetime. It is a variable so the
// TypeScript generator (tygo) leaves it out: it cannot express time.Hour.
var PublicFormMaxLifetime = 30 * 24 * time.Hour

// ErrPublicFormLink reports a link that is malformed, altered or expired.
var ErrPublicFormLink = errors.New("the form link is invalid or has expired")

const publicFormMAC = "core.public_form:"

func publicFormSignature(secret []byte, payload string) string {
	mac := hmac.New(sha256.New, append([]byte(publicFormMAC), secret...))
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// SignPublicFormLink makes a link token (an URL-safe string) valid until
// link.Expires, at most PublicFormMaxLifetime from now. A random nonce
// makes every token distinct; the per-link rate limit is keyed on it.
func SignPublicFormLink(secret []byte, link PublicFormLink, now time.Time) (string, error) {
	if len(secret) < 16 || link.Tenant == 0 || link.Form == "" || len(link.Form) > 120 || len(link.Record) > 64 {
		return "", ErrPublicFormLink
	}
	if expires := time.Unix(link.Expires, 0); !expires.After(now) || expires.Sub(now) > PublicFormMaxLifetime {
		return "", ErrPublicFormLink
	}
	nonce := make([]byte, 12)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	link.Nonce = hex.EncodeToString(nonce)
	raw, err := json.Marshal(link)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return payload + "." + publicFormSignature(secret, payload), nil
}

// OpenPublicFormLink verifies a token at now.
func OpenPublicFormLink(secret []byte, token string, now time.Time) (PublicFormLink, error) {
	payload, mac, ok := strings.Cut(token, ".")
	if !ok || len(token) > 600 || len(secret) < 16 || !hmac.Equal([]byte(mac), []byte(publicFormSignature(secret, payload))) {
		return PublicFormLink{}, ErrPublicFormLink
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return PublicFormLink{}, ErrPublicFormLink
	}
	var link PublicFormLink
	if json.Unmarshal(raw, &link) != nil || link.Tenant == 0 || link.Form == "" || link.Nonce == "" {
		return PublicFormLink{}, ErrPublicFormLink
	}
	if !now.Before(time.Unix(link.Expires, 0)) {
		return PublicFormLink{}, ErrPublicFormLink
	}
	return link, nil
}

// PublicFormLimits bound submissions over a window of Minutes: PerPeer for
// one visitor address and form, PerLink for one link whoever uses it.
// Forwarded headers are not trusted, so visitors behind one proxy share
// the PerPeer budget.
type PublicFormLimits struct {
	PerPeer int
	PerLink int
	Minutes int
}

// DefaultPublicFormLimits are the starter's budgets.
var DefaultPublicFormLimits = PublicFormLimits{PerPeer: 10, PerLink: 5, Minutes: 10}

func (l PublicFormLimits) orDefault() PublicFormLimits {
	if l.PerPeer <= 0 {
		l.PerPeer = DefaultPublicFormLimits.PerPeer
	}
	if l.PerLink <= 0 {
		l.PerLink = DefaultPublicFormLimits.PerLink
	}
	if l.Minutes <= 0 {
		l.Minutes = DefaultPublicFormLimits.Minutes
	}
	return l
}

// PublicForm accepts submissions of a consumer's form through signed links
// on the organisation's own host. The consumer registers an ordinary POST
// route (so the global session and CSRF middleware apply; never list it in
// SignedEndpoints) whose controller calls Handle, and renders the form
// page with @core/components FormRenderer from Load's form for
// fields.Respondent.
type PublicForm struct {
	// Secret signs links; nil uses the application key.
	Secret []byte
	Limits PublicFormLimits
	// Limiter takes one attempt from a bucket of max per window and reports
	// whether it was allowed; nil uses the application's rate-limit store
	// (fails closed when the store is unavailable).
	Limiter func(ctx context.Context, key string, max, minutes int) (bool, error)
	// Load returns the form the link opens, in the link's tenant scope.
	Load func(ctx context.Context, link PublicFormLink) (fields.Form, bool, error)
	// Accept stores cleaned answers (only respondent fields) and returns
	// the record they were stored under.
	Accept func(ctx context.Context, link PublicFormLink, values fields.Values) (string, error)
	Now    func() time.Time
}

// PublicSubmission is one POST to a public form.
type PublicSubmission struct {
	Token string
	Peer  string // the direct peer address
	CSRF  bool   // the request's CSRF token matched its session
	Input func(key string) string
}

// Public form result codes.
const (
	PublicFormAccepted    = "accepted"
	PublicFormCSRF        = "csrf"
	PublicFormNotFound    = "not_found"
	PublicFormThrottled   = "throttled"
	PublicFormInvalid     = "invalid"
	PublicFormUnavailable = "unavailable"
)

// PublicResult is the outcome of a submission.
type PublicResult struct {
	Status int
	Code   string
	Link   PublicFormLink
	Record string
	Errors fields.Errors
}

// Submit checks, in order: the CSRF token, the link (signature, expiry and
// the organisation of the request's host), the rate limits, then the
// answers against the form for fields.Respondent, and stores them with
// Accept. Every refusal before Accept stores nothing.
func (p PublicForm) Submit(ctx context.Context, in PublicSubmission) PublicResult {
	if !in.CSRF {
		return PublicResult{Status: contractshttp.StatusTokenMismatch, Code: PublicFormCSRF}
	}
	now := time.Now()
	if p.Now != nil {
		now = p.Now()
	}
	secret := p.Secret
	if secret == nil {
		secret = []byte(facades.Config().GetString("app.key"))
	}
	link, err := OpenPublicFormLink(secret, in.Token, now)
	scope := kernelscope.From(ctx)
	scoped := scope.Tenant != 0
	if err != nil || !scoped || uint(scope.Tenant) != link.Tenant {
		return PublicResult{Status: contractshttp.StatusNotFound, Code: PublicFormNotFound}
	}
	limits := p.Limits.orDefault()
	limiter := p.Limiter
	if limiter == nil {
		limiter = storeLimiter
	}
	peer := in.Peer
	if host, _, err := net.SplitHostPort(peer); err == nil {
		peer = host
	}
	peerKey := sha256.Sum256([]byte(strconv.FormatUint(uint64(link.Tenant), 10) + "\x00" + link.Form + "\x00" + peer))
	for _, check := range []struct {
		key string
		max int
	}{
		{"peer:" + hex.EncodeToString(peerKey[:16]), limits.PerPeer},
		{"link:" + link.Nonce, limits.PerLink},
	} {
		allowed, err := limiter(ctx, check.key, check.max, limits.Minutes)
		if err != nil {
			return PublicResult{Status: contractshttp.StatusServiceUnavailable, Code: PublicFormUnavailable}
		}
		if !allowed {
			return PublicResult{Status: contractshttp.StatusTooManyRequests, Code: PublicFormThrottled}
		}
	}
	if p.Load == nil || p.Accept == nil {
		return PublicResult{Status: contractshttp.StatusNotFound, Code: PublicFormNotFound}
	}
	form, found, err := p.Load(ctx, link)
	if err != nil {
		return PublicResult{Status: contractshttp.StatusServiceUnavailable, Code: PublicFormUnavailable}
	}
	if !found {
		return PublicResult{Status: contractshttp.StatusNotFound, Code: PublicFormNotFound}
	}
	input := map[string]string{}
	for _, field := range form.ForAudience(fields.Respondent).Fields {
		if in.Input != nil {
			input[field.Key] = in.Input(field.Key)
		}
	}
	values, errs := form.Clean(input, fields.Respondent)
	if errs != nil {
		return PublicResult{Status: contractshttp.StatusUnprocessableEntity, Code: PublicFormInvalid, Link: link, Errors: errs}
	}
	record, err := p.Accept(ctx, link, values)
	if err != nil {
		return PublicResult{Status: contractshttp.StatusServiceUnavailable, Code: PublicFormUnavailable, Link: link}
	}
	return PublicResult{Status: contractshttp.StatusOK, Code: PublicFormAccepted, Link: link, Record: record}
}

// Handle is the HTTP adapter of Submit: the token comes from the route
// parameter "token" (or the input "link"), the peer from the connection.
// It answers JSON {ok, code, errors?, record?} without caching.
func (p PublicForm) Handle(ctx contractshttp.Context) contractshttp.Response {
	request := ctx.Request()
	token := request.Route("token")
	if token == "" {
		token = request.Input("link")
	}
	result := p.Submit(ctx, PublicSubmission{Token: token, Peer: request.Origin().RemoteAddr, CSRF: csrfMatches(ctx), Input: func(key string) string { return request.Input(key) }})
	ctx.Response().Header("Cache-Control", "no-store")
	if result.Status == contractshttp.StatusTooManyRequests {
		ctx.Response().Header("Retry-After", strconv.Itoa(p.Limits.orDefault().Minutes*60))
	}
	body := map[string]any{"ok": result.Code == PublicFormAccepted, "code": result.Code}
	if len(result.Errors) > 0 {
		body["errors"] = result.Errors
	}
	if result.Record != "" {
		body["record"] = result.Record
	}
	return ctx.Response().Json(result.Status, body)
}

// storeLimiter takes from the application's rate-limit store, failing
// closed: a short write probe first, because the store waits on a lock for
// the whole interval before reporting an unreachable cache.
func storeLimiter(ctx context.Context, key string, max, minutes int) (bool, error) {
	if err := facades.Cache().WithContext(ctx).Put("core:public_form:probe", "1", 10*time.Second); err != nil {
		return false, err
	}
	_, _, _, ok, err := limit.PerMinutes(minutes, max).GetStore().Take(ctx, "throttle:core.public_form:"+key)
	return ok, err
}
