package auth

import (
	"context"
	"errors"
	"log"
	"net/http"
	"slices"
)

const (
	msgUnauthorized = "Silakan masuk terlebih dahulu."
	msgForbidden    = "Anda tidak memiliki akses."
	msgInternal     = "Terjadi kesalahan pada server."
)

type contextKey struct{}

// LoadSession puts the signed-in user, if any, into the request context. It
// refuses nothing itself; CSRF, RequireUser and RequireRole read what it loaded.
func (h *Handler) LoadSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(cookieName)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		s, err := findSession(r.Context(), h.pool, cookie.Value)
		switch {
		case errors.Is(err, errNoSession):
			next.ServeHTTP(w, r)
		case err != nil:
			log.Printf("auth: %v", err)
			writeError(w, http.StatusInternalServerError, msgInternal)
		default:
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), contextKey{}, s)))
		}
	})
}

func sessionFrom(ctx context.Context) (session, bool) {
	s, ok := ctx.Value(contextKey{}).(session)
	return s, ok
}

// UserFrom returns the signed-in user of the request.
func UserFrom(ctx context.Context) (User, bool) {
	s, ok := sessionFrom(ctx)
	return s.user, ok
}

// RequireUser answers 401 to anonymous requests.
func RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := UserFrom(r.Context()); !ok {
			writeError(w, http.StatusUnauthorized, msgUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireRole answers 401 to anonymous requests and 403 to other roles.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return RequireUser(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if u, _ := UserFrom(r.Context()); !slices.Contains(roles, u.Role) {
				writeError(w, http.StatusForbidden, msgForbidden)
				return
			}
			next.ServeHTTP(w, r)
		}))
	}
}
