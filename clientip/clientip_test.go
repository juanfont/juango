package clientip

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	c, err := NewClientIP(nil)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, remote string
		headers      map[string]string
		want         string
	}{
		{"direct client", "203.0.113.7:5000", nil, "203.0.113.7"},
		{"direct client cannot forge", "203.0.113.7:5000", map[string]string{"X-Forwarded-For": "10.0.0.1"}, "203.0.113.7"},
		{"behind the proxy", "127.0.0.1:5000", map[string]string{"X-Forwarded-For": "203.0.113.7"}, "203.0.113.7"},
		{"prepended entry ignored", "127.0.0.1:5000", map[string]string{"X-Forwarded-For": "10.0.0.1, 203.0.113.7"}, "203.0.113.7"},
		{"x-real-ip ignored", "127.0.0.1:5000", map[string]string{"X-Real-IP": "203.0.113.7"}, "127.0.0.1"},
		{"no headers", "127.0.0.1:5000", nil, "127.0.0.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tt.remote
			for k, v := range tt.headers {
				r.Header.Set(k, v)
			}
			if got := c.Of(r); got != tt.want {
				t.Errorf("Of() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAllowedRefusesOverlapWithProxy(t *testing.T) {
	c, _ := NewClientIP(nil)
	if _, err := c.Allowed([]string{"127.0.0.0/8"}); err == nil {
		t.Error("loopback allowed while loopback is the trusted proxy")
	}
	if _, err := c.Allowed([]string{"0.0.0.0/0"}); err == nil {
		t.Error("0.0.0.0/0 accepted")
	}
	allowed, err := c.Allowed(nil)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:5000"
	if allowed(r) {
		t.Error("empty list allowed a request")
	}
}
