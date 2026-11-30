package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/log"
	"github.com/goravel/framework/contracts/route"
)

func TestHandlerMatchesWebDecorationWithoutListener(t *testing.T) {
	t.Setenv("APP_KEY", "0123456789abcdef0123456789abcdef")
	cfg := frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env"))
	cfg.Add("app.name", "Fixture")
	cfg.Add("http.default", "gin")
	app := &handlerApplication{cfg: cfg, router: &recordingRoute{handle: func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/failure" {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("private database detail"))
			return
		}
		if r.URL.Query().Get("a") != "1" || r.URL.Query().Get("b") != "2" {
			t.Errorf("semicolon query not normalized: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("in-process response"))
	}}}
	embedded, err := Handler(app)
	if err != nil {
		t.Fatal(err)
	}
	web := (&ServiceProvider{}).Runners(app)[0].(*ServerRunner).server().Handler
	for name, handler := range map[string]http.Handler{"embedded": embedded, "web": web} {
		t.Run(name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/?a=1;b=2", nil))
			if response.Code != http.StatusOK || response.Body.String() != "in-process response" || response.Header().Get(referenceHeader) == "" {
				t.Fatalf("normal response: %d %s", response.Code, response.Body.String())
			}
			failure := httptest.NewRecorder()
			handler.ServeHTTP(failure, httptest.NewRequest(http.MethodGet, "/failure", nil))
			if failure.Code != http.StatusInternalServerError || strings.Contains(failure.Body.String(), "private database detail") ||
				!strings.Contains(failure.Body.String(), failure.Header().Get(referenceHeader)) {
				t.Fatalf("undecorated failure: %d %s", failure.Code, failure.Body.String())
			}
		})
	}
}

func TestHandlerRequiresCreatedRouter(t *testing.T) {
	for _, app := range []foundation.Application{nil, &handlerApplication{}, &handlerApplication{router: &recordingRoute{}}} {
		if handler, err := Handler(app); err == nil || handler != nil {
			t.Fatalf("handler without application/router/config = %v, %v", handler, err)
		}
	}
}

// Only ServeHTTP is implemented. Calling the router's listener API would panic,
// so this fixture also verifies that obtaining/serving Handler does not Listen.
type recordingRoute struct {
	route.Route
	handle http.HandlerFunc
}

func (r *recordingRoute) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	r.handle(w, request)
}

type handlerApplication struct {
	foundation.Application
	cfg    config.Config
	router route.Route
}

func (a *handlerApplication) MakeConfig() config.Config { return a.cfg }
func (a *handlerApplication) MakeRoute() route.Route    { return a.router }
func (a *handlerApplication) MakeLog() log.Log          { return nil }
