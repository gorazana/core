package http

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/blocks/fields"
	"github.com/gorazana/core/contracts"
)

var formSecret = []byte("0123456789abcdef0123456789abcdef")

func publicFormFixture(now time.Time, stored *[]fields.Values, buckets map[string]int) PublicForm {
	form := fields.Form{Version: fields.Version,
		Fields: []fields.Field{
			{Key: "full_name", Type: fields.TypeText, Label: "Full name", Required: true, Public: true},
			{Key: "email", Type: fields.TypeEmail, Label: "Email", Public: true},
			{Key: "officer_note", Type: fields.TypeText, Label: "Officer note"},
		},
		Sections: []fields.Section{{Key: "main", Title: "Main", Fields: []string{"full_name", "email", "officer_note"}}},
	}
	return PublicForm{
		Secret: formSecret,
		Limits: PublicFormLimits{PerPeer: 3, PerLink: 2, Minutes: 10},
		Now:    func() time.Time { return now },
		Limiter: func(_ context.Context, key string, max, minutes int) (bool, error) {
			if minutes != 10 {
				return false, errors.New("window")
			}
			buckets[key]++
			return buckets[key] <= max, nil
		},
		Load: func(_ context.Context, link PublicFormLink) (fields.Form, bool, error) {
			return form, link.Form == "alpha.apply:main", nil
		},
		Accept: func(_ context.Context, link PublicFormLink, values fields.Values) (string, error) {
			*stored = append(*stored, values)
			return "draft-" + link.Record, nil
		},
	}
}

func TestPublicFormLinksAreSignedBoundAndExpire(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	link := PublicFormLink{Tenant: 4, Form: "alpha.apply:main", Record: "d1", Expires: now.Add(time.Hour).Unix()}
	token, err := SignPublicFormLink(formSecret, link, now)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := SignPublicFormLink(formSecret, link, now)
	if token == other {
		t.Fatal("tokens must differ (nonce)")
	}
	opened, err := OpenPublicFormLink(formSecret, token, now.Add(59*time.Minute))
	if err != nil || opened.Tenant != 4 || opened.Record != "d1" || opened.Nonce == "" {
		t.Fatal(opened, err)
	}
	payload, mac, _ := strings.Cut(token, ".")
	for name, bad := range map[string]string{
		"expired":      token,
		"altered":      payload + "x." + mac,
		"other secret": "",
		"no signature": payload,
		"oversized":    strings.Repeat("a", 601) + "." + mac,
	} {
		at := now
		secret := formSecret
		switch name {
		case "expired":
			at = now.Add(time.Hour)
		case "other secret":
			secret = []byte("fedcba9876543210fedcba9876543210")
			bad = token
		}
		if _, err := OpenPublicFormLink(secret, bad, at); !errors.Is(err, ErrPublicFormLink) {
			t.Errorf("%s accepted", name)
		}
	}
	for name, l := range map[string]PublicFormLink{
		"no tenant":      {Form: "alpha.apply", Expires: now.Add(time.Hour).Unix()},
		"no form":        {Tenant: 1, Expires: now.Add(time.Hour).Unix()},
		"past":           {Tenant: 1, Form: "alpha.apply", Expires: now.Add(-time.Second).Unix()},
		"too long-lived": {Tenant: 1, Form: "alpha.apply", Expires: now.Add(PublicFormMaxLifetime + time.Hour).Unix()},
	} {
		if _, err := SignPublicFormLink(formSecret, l, now); err == nil {
			t.Errorf("signed %s", name)
		}
	}
	if _, err := SignPublicFormLink([]byte("short"), link, now); err == nil {
		t.Fatal("signed with a short secret")
	}
}

func TestPublicFormSubmitChecksCSRFLinkLimitsAndAnswers(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	var stored []fields.Values
	buckets := map[string]int{}
	p := publicFormFixture(now, &stored, buckets)
	token, _ := SignPublicFormLink(formSecret, PublicFormLink{Tenant: 4, Form: "alpha.apply:main", Record: "d1", Expires: now.Add(time.Hour).Unix()}, now)
	scope := contracts.WithTenantScope(context.Background(), contracts.TenantScope{TenantID: 4, Connection: "fixture"})
	input := map[string]string{"full_name": " Ada Example ", "email": "ADA@example.test", "officer_note": "injected"}
	submit := func(ctx context.Context, csrf bool, token, peer string, in map[string]string) PublicResult {
		return p.Submit(ctx, PublicSubmission{Token: token, Peer: peer, CSRF: csrf, Input: func(k string) string { return in[k] }})
	}

	if r := submit(scope, false, token, "198.51.100.7:5000", input); r.Status != contractshttp.StatusTokenMismatch || r.Code != PublicFormCSRF {
		t.Fatalf("csrf: %+v", r)
	}
	if r := submit(scope, true, token+"x", "198.51.100.7:5000", input); r.Status != contractshttp.StatusNotFound {
		t.Fatalf("altered link: %+v", r)
	}
	// The link of another organisation is not found on this host.
	otherHost := contracts.WithTenantScope(context.Background(), contracts.TenantScope{TenantID: 5, Connection: "fixture"})
	if r := submit(otherHost, true, token, "198.51.100.7:5000", input); r.Status != contractshttp.StatusNotFound {
		t.Fatalf("other tenant: %+v", r)
	}
	if r := submit(context.Background(), true, token, "198.51.100.7:5000", input); r.Status != contractshttp.StatusNotFound {
		t.Fatalf("no tenant: %+v", r)
	}
	if len(buckets) != 0 || len(stored) != 0 {
		t.Fatal("refusals before the limits must not use them or store anything")
	}

	r := submit(scope, true, token, "198.51.100.7:5000", map[string]string{"email": "nope"})
	if r.Status != contractshttp.StatusUnprocessableEntity || r.Errors["full_name"] != fields.ErrRequired || r.Errors["email"] != fields.ErrEmail {
		t.Fatalf("invalid: %+v", r)
	}
	r = submit(scope, true, token, "198.51.100.7:6000", input)
	if r.Status != contractshttp.StatusOK || r.Record != "draft-d1" || len(stored) != 1 {
		t.Fatalf("accepted: %+v", r)
	}
	if v := stored[0]; v["full_name"] != "Ada Example" || v["email"] != "ada@example.test" {
		t.Fatalf("stored %v", v)
	}
	if _, ok := stored[0]["officer_note"]; ok {
		t.Fatal("a respondent wrote a staff field")
	}
	// The link's budget (2) is used up, from any address.
	if r := submit(scope, true, token, "203.0.113.9:1", input); r.Status != contractshttp.StatusTooManyRequests {
		t.Fatalf("per link: %+v", r)
	}
	// The peer's budget (3, two used) is shared across links of the form.
	for i, want := range []int{contractshttp.StatusOK, contractshttp.StatusTooManyRequests} {
		fresh, _ := SignPublicFormLink(formSecret, PublicFormLink{Tenant: 4, Form: "alpha.apply:main", Expires: now.Add(time.Hour).Unix()}, now)
		if r := submit(scope, true, fresh, "198.51.100.7:7000", input); r.Status != want {
			t.Fatalf("per peer %d: %+v", i, r)
		}
	}
	// A form the consumer does not know is not found.
	unknown, _ := SignPublicFormLink(formSecret, PublicFormLink{Tenant: 4, Form: "alpha.apply:gone", Expires: now.Add(time.Hour).Unix()}, now)
	if r := submit(scope, true, unknown, "192.0.2.1:1", input); r.Status != contractshttp.StatusNotFound {
		t.Fatalf("unknown form: %+v", r)
	}
	// The limiter's store is down: fail closed.
	p.Limiter = func(context.Context, string, int, int) (bool, error) { return false, errors.New("cache down") }
	if r := submit(scope, true, unknown, "192.0.2.2:1", input); r.Status != contractshttp.StatusServiceUnavailable {
		t.Fatalf("limiter down: %+v", r)
	}
}
