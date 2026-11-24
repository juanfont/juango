package middleware

import "net/http"

// NoFrames keeps every page out of other sites' frames, so nothing can be clicked
// through an overlay. A handler that sets a policy of its own replaces the CSP;
// X-Frame-Options stays for older browsers.
func NoFrames() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
			w.Header().Set("X-Frame-Options", "DENY")
			next.ServeHTTP(w, r)
		})
	}
}
