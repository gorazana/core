package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	frameworkaccess "github.com/goravel/framework/auth/access"
	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	"github.com/goravel/framework/contracts/binding"

	"github.com/gorazana/core/database"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/ui"
)

func TestHelpPageListsAuthorizedItemsAndKeepsSemanticRouteKeys(t *testing.T) {
	f := newHelpFixture(t)
	f.addRoute("files", "files.document", "files.documents.show", "/files/{id}", &pipeline.RouteRule{AnyActor: true})
	f.addRoute("files", "files.secret", "files.secret.index", "/secret", &pipeline.RouteRule{Permission: "files.secret.view"})
	ui.Help.Add(module.For(f.app, "files"),
		ui.HelpItem{Key: "files.intro", Title: "files.intro_title", Body: fstest.MapFS{"en.md": {Data: []byte("Private article bytes are not list props")}, "fr.md": {Data: []byte("Le contenu privé ne figure pas dans la liste")}}},
		ui.HelpItem{Key: "files.document", Title: "files.document_title", Route: "files.document"},
		ui.HelpItem{Key: "files.secret", Title: "Hidden", Route: "files.secret"},
	)
	before := 0
	gate := frameworkaccess.NewGate(t.Context())
	gate.Before(func(_ context.Context, ability string, _ map[string]any) contractsaccess.Response {
		if ability == "files.secret.view" {
			before++
			return frameworkaccess.NewDenyResponse("Additional verification is required.")
		}
		return nil
	})
	gate.Define("files.secret.view", func(context.Context, map[string]any) contractsaccess.Response {
		return frameworkaccess.NewAllowResponse()
	})
	f.app.Instance(binding.Gate, gate)
	f.finalize(t)
	controller := helpPageController(t, f)
	ctx, response := helpPageRequestContext(t)
	controller.Help(ctx)
	if response.status != 200 || before != 1 {
		t.Fatalf("help status=%d Before=%d body=%s", response.status, before, response.body)
	}
	var props corehttp.WorkspaceHelpProps
	if err := json.Unmarshal(response.body, &props); err != nil {
		t.Fatal(err)
	}
	want := []corehttp.HelpItemView{
		{Key: "files.intro", Title: "files.intro_title"},
		{Key: "files.document", Title: "files.document_title", Route: "files.document"},
	}
	if !reflect.DeepEqual(props.Items, want) {
		t.Fatalf("authorized items=%+v, want %+v", props.Items, want)
	}
	var wire map[string][]map[string]any
	if err := json.Unmarshal(response.body, &wire); err != nil || len(wire) != 1 || len(wire["items"]) != 2 {
		t.Fatalf("unexpected list wire %s: %v", response.body, err)
	}
	for _, item := range wire["items"] {
		if len(item) != 3 {
			t.Fatalf("list exposed fields other than key/title/route: %+v", item)
		}
	}
	for _, forbidden := range []string{"Private article", "files.secret", "/files/{id}", "href", "progress", "checklist", "guides"} {
		if strings.Contains(string(response.body), forbidden) {
			t.Fatalf("list exposed %q: %s", forbidden, response.body)
		}
	}
}

func TestHelpPageEmptyListIsAnArray(t *testing.T) {
	f := newHelpFixture(t)
	f.app.Instance(binding.Gate, frameworkaccess.NewGate(t.Context()))
	f.finalize(t)
	controller := helpPageController(t, f)
	ctx, response := helpPageRequestContext(t)
	controller.Help(ctx)
	if response.status != 200 || string(response.body) != `{"items":[]}` {
		t.Fatalf("empty help list=%d %s", response.status, response.body)
	}
}

func TestHelpPageFailureNeverReturnsSuccessItems(t *testing.T) {
	for _, failure := range []string{"owner missing", "unfinished", "late write", "missing route", "Gate panic", "marked request"} {
		t.Run(failure, func(t *testing.T) {
			f := newHelpFixture(t)
			f.addRoute("files", "files.secret", "files.secret.index", "/secret", &pipeline.RouteRule{Permission: "files.secret.view"})
			ui.Help.Add(module.For(f.app, "files"), ui.HelpItem{Key: "files.open", Title: "Private partial content"}, ui.HelpItem{Key: "files.secret", Route: "files.secret"})
			cause := errors.New("private dependency detail")
			original := fmt.Errorf("private store wrapper: %w", errs.Wrap(cause, errs.Unavailable, "files.store.unavailable"))
			gate := frameworkaccess.NewGate(t.Context())
			gate.Define("files.secret.view", func(ctx context.Context, _ map[string]any) contractsaccess.Response {
				if failure == "Gate panic" {
					panic(original)
				}
				if failure == "marked request" {
					database.FailuresFrom(ctx).Mark(original)
				}
				return frameworkaccess.NewAllowResponse()
			})
			f.app.Instance(binding.Gate, gate)
			if failure == "missing route" {
				ui.Help.Add(module.For(f.app, "files"), ui.HelpItem{Key: "files.missing", Route: "files.missing"})
			}
			if failure != "unfinished" {
				f.finalize(t)
			}
			if failure == "late write" {
				ui.Help.Add(module.For(f.app, "files"), ui.HelpItem{Key: "files.late"})
			}
			controller := helpPageController(t, f)
			if failure == "owner missing" {
				controller.app = nil
			}
			ctx, response := helpPageRequestContext(t)
			controller.Help(ctx)
			if response.status != 503 || response.headers["Cache-Control"] != "no-store" || response.headers["Retry-After"] != "5" {
				t.Fatalf("failure was served as a success page: %d %+v %s", response.status, response.headers, response.body)
			}
			for _, forbidden := range []string{"items", "files.open", "files.secret", "private", "Private partial"} {
				if strings.Contains(string(response.body), forbidden) {
					t.Fatalf("failed page exposed %q: %s", forbidden, response.body)
				}
			}
			if err := database.FailuresFrom(ctx).Err(); errs.KindOf(err) != errs.Unavailable {
				t.Fatalf("page failure was not recorded as unavailable: %v", err)
			} else if (failure == "Gate panic" || failure == "marked request") && !errors.Is(err, original) {
				t.Fatalf("page lost the original private cause: %v", err)
			}
		})
	}
}
