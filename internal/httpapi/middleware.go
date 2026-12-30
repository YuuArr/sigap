package httpapi

import (
	"log"
	"mime"
	"net/http"
	"strings"
	"sync"
)

// hstsMaxAge is 180 days.
const hstsMaxAge = "max-age=15552000"

// securityHeaders sets the headers every response carries. HSTS is sent only
// when the server runs behind HTTPS, which COOKIE_SECURE says.
func securityHeaders(https bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			if https {
				w.Header().Set("Strict-Transport-Security", hstsMaxAge)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// requireJSON answers 415 to writes whose body is not declared JSON. A
// cross-site form may post text/plain without a CORS preflight; this closes
// that way to the login and every other JSON endpoint. Requests without a
// body (logout) carry nothing to declare. Mount it on the API and agent routes.
func requireJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		write := r.Method == http.MethodPost || r.Method == http.MethodPatch || r.Method == http.MethodPut
		if write && r.ContentLength != 0 {
			mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mediaType != "application/json" {
				writeJSONError(w, http.StatusUnsupportedMediaType, "Permintaan harus berformat JSON.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// logForwardedOnce logs, once, how many X-Forwarded-For entries the first
// proxied request carried, but not the addresses. With TRUST_PROXY the entry
// PROXY_HOPS places from the end is the client address for rate limits, so
// the owner can check after deploying that PROXY_HOPS matches.
func logForwardedOnce(trustProxy bool) func(http.Handler) http.Handler {
	var once sync.Once
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if trustProxy {
				if values := r.Header.Values("X-Forwarded-For"); len(values) > 0 {
					once.Do(func() {
						n := len(strings.Split(strings.Join(values, ","), ","))
						log.Printf("httpapi: first proxied request: X-Forwarded-For has %d entries; PROXY_HOPS should equal the number of proxies that add an entry (usually %d)", n, n)
					})
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}
