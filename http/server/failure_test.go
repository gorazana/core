package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorazana/core/contracts"
)

func TestFriendlyEarlyFailures(t *testing.T) {
	for _, status := range []int{408, 419, 500, 503, 504} {
		for _, path := range []string{"/records", "/api/records"} {
			r := httptest.NewRequest(http.MethodGet, path, nil)
			r.Header.Set("Accept-Language", "fr-FR")
			w := httptest.NewRecorder()
			friendlyFailures(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get(referenceHeader) == "" {
					t.Fatal("request has no reference")
				}
				w.Header().Set("Content-Type", "text/plain")
				w.WriteHeader(status)
				_, _ = w.Write([]byte("private SQL and filesystem path"))
			}), "Product").ServeHTTP(w, r)
			id := w.Header().Get(referenceHeader)
			if w.Code != status || id == "" || strings.Contains(w.Body.String(), "private SQL") || !strings.Contains(w.Body.String(), id) {
				t.Fatalf("bad failure %d %s: %s", status, path, w.Body.String())
			}
			if strings.HasPrefix(path, "/api/") {
				var problem contracts.APIErrorResponse
				if err := json.Unmarshal(w.Body.Bytes(), &problem); err != nil || problem.ReferenceID != id || problem.Message == "" {
					t.Fatalf("problem: %+v %v", problem, err)
				}
			} else if !strings.Contains(w.Body.String(), "Réessayer") || !strings.Contains(w.Body.String(), "Aller à l’accueil") {
				t.Fatal(w.Body.String())
			}
		}
	}
}

func TestFriendlyFailurePreservesApplicationResponses(t *testing.T) {
	for _, kind := range []string{"application/json", "text/html"} {
		w := httptest.NewRecorder()
		friendlyFailures(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", kind)
			w.WriteHeader(503)
			_, _ = w.Write([]byte("existing response"))
		}), "Product").ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		if w.Code != 503 || w.Body.String() != "existing response" {
			t.Fatal(w.Body.String())
		}
	}
}

type closeNotifyRecorder struct {
	*httptest.ResponseRecorder
	notifications <-chan bool
}

func (w *closeNotifyRecorder) CloseNotify() <-chan bool { return w.notifications }

func TestFriendlyFailurePreservesCloseNotifyChannel(t *testing.T) {
	notifications := make(chan bool)
	writer := &closeNotifyRecorder{ResponseRecorder: httptest.NewRecorder(), notifications: notifications}
	friendlyFailures(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		notifier, ok := w.(interface{ CloseNotify() <-chan bool })
		if !ok {
			t.Fatal("failure wrapper removed the legacy close notification capability")
		}
		if notifier.CloseNotify() != notifications {
			t.Fatal("failure wrapper replaced the underlying close notification channel")
		}
	}), "Product").ServeHTTP(writer, httptest.NewRequest(http.MethodGet, "/", nil))
}
