package auth

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

const (
	csrfHeader    = "X-CSRF-Token"
	loginPath     = "/api/login"
	demoLoginPath = "/api/login/demo"
	agentPrefix   = "/agent/"
)

// CSRF requires the session's token in X-CSRF-Token on every state-changing
// request except the two logins and the agent endpoints (which do not use
// cookies). Without a session such a request is refused with 401, so a route
// that forgets RequireUser still cannot be written to anonymously.
// It must run after Handler.LoadSession.
func CSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isSafeMethod(r.Method) || isCSRFExempt(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		s, ok := sessionFrom(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, msgUnauthorized)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get(csrfHeader)), []byte(s.csrfToken)) != 1 {
			writeError(w, http.StatusForbidden, "Token CSRF tidak valid. Muat ulang halaman.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isSafeMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

func isCSRFExempt(path string) bool {
	return path == loginPath || path == demoLoginPath || strings.HasPrefix(path, agentPrefix)
}
