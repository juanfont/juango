package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNoFrames(t *testing.T) {
	plain := NoFrames()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("page")) }))
	w := httptest.NewRecorder()
	plain.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Header().Get("Content-Security-Policy") != "frame-ancestors 'none'" || w.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("headers %v", w.Header())
	}
	// A handler with a policy of its own keeps it.
	own := NoFrames()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		w.Write([]byte("image"))
	}))
	w = httptest.NewRecorder()
	own.ServeHTTP(w, httptest.NewRequest("GET", "/media/x.png", nil))
	if got := w.Header().Get("Content-Security-Policy"); got != "default-src 'none'; sandbox" || w.Header().Get("X-Frame-Options") != "DENY" {
		t.Errorf("own policy: %q %v", got, w.Header())
	}
}
