package auth

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EnsureAdmin creates the owner's real admin account unless the email is
// already taken, and reports whether it did. An existing account is never
// changed.
func EnsureAdmin(ctx context.Context, pool *pgxpool.Pool, email, password string) (bool, error) {
	hash, err := HashPassword(password)
	if err != nil {
		return false, err
	}
	// Login looks emails up lowercased.
	tag, err := pool.Exec(ctx,
		`INSERT INTO users (email, name, role, password_hash) VALUES ($1, 'Admin', 'admin', $2)
		 ON CONFLICT (email) DO NOTHING`, strings.ToLower(strings.TrimSpace(email)), hash)
	if err != nil {
		return false, fmt.Errorf("create admin: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}
