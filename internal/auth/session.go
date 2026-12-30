package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	cookieName      = "sigap_session"
	sessionLifetime = 7 * 24 * time.Hour
	tokenBytes      = 32
)

// User is the signed-in account. It never carries the password hash.
type User struct {
	ID       int64  `json:"id"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Division string `json:"division"`
	IsDemo   bool   `json:"isDemo"`
}

type session struct {
	user      User
	tokenHash []byte
	csrfToken string
}

var errNoSession = errors.New("no valid session")

func randomToken() (string, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// hashToken is what the database stores, so a leaked table holds no usable token.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func insertSession(ctx context.Context, tx pgx.Tx, userID int64) (token, csrfToken string, err error) {
	if token, err = randomToken(); err != nil {
		return "", "", err
	}
	if csrfToken, err = randomToken(); err != nil {
		return "", "", err
	}
	_, err = tx.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, csrf_token, expires_at) VALUES ($1, $2, $3, $4)`,
		hashToken(token), userID, csrfToken, time.Now().Add(sessionLifetime))
	if err != nil {
		return "", "", fmt.Errorf("insert session: %w", err)
	}
	return token, csrfToken, nil
}

// findSession returns errNoSession for unknown and expired tokens.
func findSession(ctx context.Context, pool *pgxpool.Pool, token string) (session, error) {
	s := session{tokenHash: hashToken(token)}
	u := &s.user
	err := pool.QueryRow(ctx,
		`SELECT u.id, u.email, u.name, u.role, u.division, u.is_demo, s.csrf_token
		 FROM sessions s JOIN users u ON u.id = s.user_id
		 WHERE s.token_hash = $1 AND s.expires_at > now()`, s.tokenHash).
		Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.Division, &u.IsDemo, &s.csrfToken)
	if errors.Is(err, pgx.ErrNoRows) {
		return session{}, errNoSession
	}
	if err != nil {
		return session{}, fmt.Errorf("find session: %w", err)
	}
	return s, nil
}

// DeleteExpiredSessions removes the sessions nobody can use any more and
// returns how many there were.
func DeleteExpiredSessions(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	tag, err := pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= now()`)
	if err != nil {
		return 0, fmt.Errorf("delete expired sessions: %w", err)
	}
	return tag.RowsAffected(), nil
}

// sessionCookie builds the cookie; a negative maxAge deletes it.
func sessionCookie(token string, maxAge int, secure bool) *http.Cookie {
	return &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	}
}
