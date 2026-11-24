package auth

import (
	"net/http/httptest"
	"testing"

	"github.com/gorilla/sessions"
)

// After login, back where the user was going: a page of the app's own, never another
// site or the API.
func TestSafeNext(t *testing.T) {
	for next, want := range map[string]string{
		"/machines/7?tab=log":    "/machines/7?tab=log",
		"/?tenant=res&os=rhel-9": "/?tenant=res&os=rhel-9",
		"":                       "/",
		"//evil.example/x":       "/",
		"/\\evil.example":        "/",
		"https://evil.example":   "/",
		"machines/7":             "/",
		"/api/machines/7":        "/",
		"/api":                   "/",
		// Browsers drop tabs and newlines in URLs: these would be //evil.example.
		"/\t/evil.example":    "/",
		"/\n/evil.example":    "/",
		"/x\\y":               "/",
		"/ok\x7f":             "/",
		"/%2F%2Fevil.example": "/", // decodes to //evil.example
		// Dot segments normalise away: /.//host is //host.
		"/.//evil.example":    "/",
		"/x/..//evil.example": "/",
		"/x//y":               "/",
	} {
		if got := safeNext(next); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", next, got, want)
		}
	}
}

// Login remembers ?next= in the session; the callback takes it, once.
func TestNextSurvivesLogin(t *testing.T) {
	s := sessions.NewSession(sessions.NewCookieStore([]byte("k")), "session")
	rememberNext(httptest.NewRequest("GET", "/api/auth/login?next=%2Fmachines%2F7%3Fx%3D1", nil), s)
	if got := takeNext(s); got != "/machines/7?x=1" {
		t.Fatalf("next %q", got)
	}
	if got := takeNext(s); got != "/" {
		t.Fatalf("taken twice: %q", got)
	}
	rememberNext(httptest.NewRequest("GET", "/api/auth/login?next=%2F%2Fevil.example", nil), s)
	if got := takeNext(s); got != "/" {
		t.Fatalf("another site: %q", got)
	}
}
