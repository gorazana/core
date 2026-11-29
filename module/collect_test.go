package module

import (
	"reflect"
	"strings"
	"testing"

	contracthttp "github.com/goravel/framework/contracts/http"
)

type collectMiddleware string

func (m collectMiddleware) Signature() string               { return string(m) }
func (m collectMiddleware) Handle(ctx contracthttp.Context) { ctx.Request().Next() }

func middlewareOf(names ...string) func() []contracthttp.Middleware {
	return func() []contracthttp.Middleware {
		out := make([]contracthttp.Middleware, 0, len(names))
		for _, name := range names {
			out = append(out, collectMiddleware(name))
		}
		return out
	}
}

func TestCollectGathersSortedContributionsInOwnerOrder(t *testing.T) {
	mods := []Module{
		Definition{Key: "zeta", StaticAssets: []string{"/zeta"}, Probes: []string{"/live"}, SignedEndpoints: []string{"/z/hooks"}, BeforeSession: middlewareOf("zeta.first", "zeta.second")},
		Definition{Key: "alpha", StaticAssets: []string{"/alpha"}, Probes: []string{"/health"}, SignedEndpoints: []string{"/a/hooks"}, BodyLimits: map[string]int64{"POST /alpha": 10}, BeforeSession: middlewareOf("alpha.only"), AfterSession: middlewareOf("alpha.after")},
		Definition{Key: "plain"},
	}
	c, err := Collect(mods, []string{"/core-b", "/core-a"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"core", "zeta", "alpha", "plain"}; !reflect.DeepEqual(c.Owners, want) {
		t.Fatalf("owners = %v", c.Owners)
	}
	if want := []string{"/alpha", "/core-a", "/core-b", "/zeta"}; !reflect.DeepEqual(c.StaticAssets, want) {
		t.Fatalf("static = %v", c.StaticAssets)
	}
	if want := []string{"/a/hooks", "/z/hooks"}; !reflect.DeepEqual(c.SignedEndpoints, want) {
		t.Fatalf("signed = %v", c.SignedEndpoints)
	}
	if want := []string{"/health", "/live"}; !reflect.DeepEqual(c.Probes, want) {
		t.Fatalf("probes = %v", c.Probes)
	}
	if want := map[string]int64{"POST /alpha": 10}; !reflect.DeepEqual(c.BodyLimits, want) {
		t.Fatalf("body limits = %v", c.BodyLimits)
	}
	var order []string
	for _, m := range c.BeforeSession {
		order = append(order, m.Signature())
	}
	if want := []string{"zeta.first", "zeta.second", "alpha.only"}; !reflect.DeepEqual(order, want) {
		t.Fatalf("before-session order = %v", order)
	}
	if len(c.AfterSession) != 1 || c.AfterSession[0].Signature() != "alpha.after" {
		t.Fatalf("after-session = %v", c.AfterSession)
	}
}

func TestCollectRejectsDuplicatesOfEveryKind(t *testing.T) {
	for name, tc := range map[string]struct {
		mods []Module
		core []string
		kind string
	}{
		"body limit":    {mods: []Module{Definition{Key: "a", BodyLimits: map[string]int64{"POST /x": 1}}, Definition{Key: "b", BodyLimits: map[string]int64{"POST /x": 2}}}, kind: `duplicate body limit "POST /x"`},
		"static prefix": {mods: []Module{Definition{Key: "a", StaticAssets: []string{"/s"}}, Definition{Key: "b", StaticAssets: []string{"/s"}}}, kind: `duplicate static asset prefix "/s"`},
		"core static":   {mods: []Module{Definition{Key: "a", StaticAssets: []string{"/brand"}}}, core: []string{"/brand"}, kind: `duplicate static asset prefix "/brand"`},
		"signed prefix": {mods: []Module{Definition{Key: "a", SignedEndpoints: []string{"/h", "/h"}}}, kind: `duplicate signed endpoint prefix "/h"`},
		"probe path":    {mods: []Module{Definition{Key: "a", Probes: []string{"/live"}}, Definition{Key: "b", Probes: []string{"/live"}}}, kind: `duplicate probe path "/live"`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Collect(tc.mods, tc.core)
			if err == nil || !strings.Contains(err.Error(), tc.kind) {
				t.Fatalf("error = %v, want %s", err, tc.kind)
			}
		})
	}
}
