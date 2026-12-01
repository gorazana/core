package server

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"html/template"
	"log"
	"net"
	"net/http"
	"regexp"
	"strings"

	"github.com/gorazana/core/contracts"
)

// The framework's timeout and early middleware aborts may finish outside
// Inertia, before session, host or locale resolution. Do not query a failed
// dependency again just to render the error. Keep ordinary response writers
// streaming, and leave already-rendered Inertia, HTML and JSON responses alone.
var validReference = regexp.MustCompile("^[A-Za-z0-9._:-]{8,64}$")

const referenceHeader = "X-Request-ID"

var fallbackPage = template.Must(template.New("failure").Parse(`<!doctype html>
<html lang="{{.Language}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="robots" content="noindex,nofollow"><title>{{.Heading}} · {{.Product}}</title></head>
<body><header><a href="/"><img src="/brand/identity/mark.svg" alt=""> {{.Product}}</a></header>
<main><h1>{{.Heading}}</h1><p>{{.Message}}</p><p>{{.Reference}}: {{.ID}}</p>
<p><a href="{{.RetryURL}}">{{.Retry}}</a> · <a href="/">{{.Home}}</a></p></main></body></html>`))

type fallbackContent struct {
	Language, Heading, Message, Reference, ID, RetryURL, Retry, Home, Product string
}

func failureContent(status int, french bool) fallbackContent {
	c := fallbackContent{
		Language: "en", Heading: "Something went wrong",
		Message:   "Try again in a moment. If the problem persists, contact your administrator.",
		Reference: "Reference", Retry: "Try again", Home: "Go to home",
	}
	if french {
		c.Language, c.Heading = "fr", "Une erreur est survenue"
		c.Message = "Réessayez dans un instant. Si le problème persiste, contactez votre administrateur."
		c.Reference, c.Retry, c.Home = "Référence", "Réessayer", "Aller à l’accueil"
	}
	switch status {
	case 503:
		c.Heading = "Service temporarily unavailable"
		if french {
			c.Heading = "Service temporairement indisponible"
		}
	case 408, 504:
		c.Heading, c.Message = "Request timed out", "Check whether your changes were saved before trying again."
		if french {
			c.Heading, c.Message = "Délai dépassé", "Vérifiez si vos modifications ont été enregistrées avant de réessayer."
		}
	case 419:
		c.Heading, c.Message = "Your session expired", "Return to the page and sign in again if needed."
		if french {
			c.Heading, c.Message = "Votre session a expiré", "Revenez à la page et reconnectez-vous si nécessaire."
		}
	}
	return c
}

func friendlyFailures(next http.Handler, product string, report ...func(string, ...any)) http.Handler {
	reportFailure := log.Printf
	if len(report) > 0 && report[0] != nil {
		reportFailure = report[0]
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		id := req.Header.Get(referenceHeader)
		if !validReference.MatchString(id) {
			id = rand.Text()
		}
		// Propagate the same ID to the normal request correlation middleware.
		req = req.Clone(req.Context())
		req.Header.Set(referenceHeader, id)
		w.Header().Set(referenceHeader, id)
		next.ServeHTTP(&failureWriter{ResponseWriter: w, req: req, id: id, product: product, report: reportFailure}, req)
	})
}

type failureWriter struct {
	http.ResponseWriter
	req                 *http.Request
	id, product         string
	committed, replaced bool
	report              func(string, ...any)
}

func (w *failureWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *failureWriter) WriteHeader(status int) {
	if w.committed {
		return
	}
	if status >= 100 && status < 200 {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	w.committed = true
	header := w.Header()
	contentType := header.Get("Content-Type")
	switch status {
	case 408, 419, 500, 503, 504:
		// Record a safe lookup reference even when detailed outage logs are rate limited.
		w.report("HTTP failure %d (correlation %s)", status, w.id)
		// Normal application responses carry their own localized content.
		if header.Get("X-Inertia") == "" && (contentType == "" || strings.HasPrefix(contentType, "text/plain")) {
			w.replaced = true
			w.writeFailure(status)
			return
		}
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *failureWriter) Write(data []byte) (int, error) {
	if !w.committed {
		w.WriteHeader(http.StatusOK)
	}
	if w.replaced {
		return len(data), nil
	}
	return w.ResponseWriter.Write(data)
}

func (w *failureWriter) Flush() {
	if !w.committed {
		w.WriteHeader(http.StatusOK)
	}
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *failureWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return http.NewResponseController(w.ResponseWriter).Hijack()
}

func (w *failureWriter) CloseNotify() <-chan bool {
	if n, ok := w.ResponseWriter.(interface{ CloseNotify() <-chan bool }); ok {
		return n.CloseNotify()
	}
	return make(chan bool)
}

func (w *failureWriter) writeFailure(status int) {
	h := w.Header()
	h.Set(referenceHeader, w.id)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Del("Content-Length")
	h.Del("Content-Encoding")
	if status == 503 {
		h.Set("Retry-After", "5")
	}
	c := failureContent(status, strings.HasPrefix(strings.ToLower(w.req.Header.Get("Accept-Language")), "fr"))
	c.ID, c.Product = w.id, w.product
	c.RetryURL = "/"
	if w.req.Method == http.MethodGet && strings.HasPrefix(w.req.URL.RequestURI(), "/") && !strings.HasPrefix(w.req.URL.RequestURI(), "//") && !strings.ContainsAny(w.req.URL.RequestURI(), "\\\r\n") {
		c.RetryURL = w.req.URL.RequestURI()
	}
	api := w.req.URL.Path == "/api" || strings.HasPrefix(w.req.URL.Path, "/api/") || w.req.Header.Get("X-Inertia") != "" ||
		strings.Contains(w.req.Header.Get("Accept"), "application/json")
	if api {
		h.Set("Content-Type", "application/json; charset=utf-8")
		w.ResponseWriter.WriteHeader(status)
		if w.req.Method != http.MethodHead {
			_ = json.NewEncoder(w.ResponseWriter).Encode(contracts.APIErrorResponse{Message: c.Heading + ". " + c.Message, ReferenceID: c.ID})
		}
		return
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	w.ResponseWriter.WriteHeader(status)
	if w.req.Method != http.MethodHead {
		_ = fallbackPage.Execute(w.ResponseWriter, c)
	}
}
