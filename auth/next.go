package auth

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gorilla/sessions"
)

// safeNext is where login may send someone afterwards: a page of the app's own, by
// path and query, rebuilt from what parsing it gives. Never another site and never the
// API: no scheme or host, no control character or backslash anywhere (browsers drop
// tabs and newlines, so /<tab>/host would become //host), a path with one leading
// slash. Anything else is the start page.
func safeNext(next string) string {
	for _, c := range next {
		if c < 0x20 || c == 0x7f || c == '\\' {
			return "/"
		}
	}
	u, err := url.Parse(next)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Opaque != "" {
		return "/"
	}
	// One leading slash, and nothing a browser normalises into two: no empty, . or ..
	// segment anywhere (/.//host and /x/..//host are //host).
	if !strings.HasPrefix(u.Path, "/") {
		return "/"
	}
	for _, seg := range strings.Split(u.Path[1:], "/") {
		if seg == "." || seg == ".." || (seg == "" && u.Path != "/") {
			return "/"
		}
	}
	if u.Path == "/api" || strings.HasPrefix(u.Path, "/api/") {
		return "/"
	}
	out := u.EscapedPath()
	if u.RawQuery != "" {
		out += "?" + u.RawQuery
	}
	return out
}

// rememberNext keeps login's ?next= in the session, for the callback.
func rememberNext(r *http.Request, s *sessions.Session) {
	if next := safeNext(r.URL.Query().Get("next")); next != "/" {
		s.Values["next"] = next
		return
	}
	delete(s.Values, "next")
}

// takeNext is where to go after login, once: what login remembered, or the start page.
func takeNext(s *sessions.Session) string {
	next, _ := s.Values["next"].(string)
	delete(s.Values, "next")
	return safeNext(next)
}
