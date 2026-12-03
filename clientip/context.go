package clientip

import (
	"context"
	"net"
	"net/http"
)

type contextKey struct{}

// Middleware resolves the client address once per request, by the rules of Of, and
// stores it for FromRequest.
func (c *ClientIP) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), contextKey{}, c.Of(r))))
	})
}

// FromRequest is the client address Middleware resolved, or the peer address when it
// didn't run. It never reads a forwarding header itself.
func FromRequest(r *http.Request) string {
	if ip, ok := r.Context().Value(contextKey{}).(string); ok {
		return ip
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
