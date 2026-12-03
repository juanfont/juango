package clientip

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMiddlewareStoresTheClientIP(t *testing.T) {
	c, err := NewClientIP(nil) // loopback is the trusted proxy
	if err != nil {
		t.Fatal(err)
	}
	var got string
	h := c.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = FromRequest(r) }))

	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:41000"
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.9")
	h.ServeHTTP(httptest.NewRecorder(), r)
	if got != "203.0.113.9" {
		t.Fatalf("behind the proxy: %q, want the hop the proxy appended", got)
	}

	r = httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "198.51.100.7:41000"
	r.Header.Set("X-Forwarded-For", "6.6.6.6")
	h.ServeHTTP(httptest.NewRecorder(), r)
	if got != "198.51.100.7" {
		t.Fatalf("direct client spoofing the header: %q, want its own address", got)
	}
}

func TestFromRequestWithoutMiddlewareIgnoresHeaders(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "198.51.100.7:41000"
	r.Header.Set("X-Forwarded-For", "6.6.6.6")
	r.Header.Set("X-Real-IP", "6.6.6.6")
	if got := FromRequest(r); got != "198.51.100.7" {
		t.Fatalf("FromRequest = %q, want the peer address", got)
	}
}
