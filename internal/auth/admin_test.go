package auth_test

import (
	"context"
	"testing"

	"github.com/YuuArr/meja-bantu/internal/auth"
	"github.com/YuuArr/meja-bantu/internal/testutil"
)

func TestEnsureAdminCreatesRealAdminOnce(t *testing.T) {
	pool := testutil.NewDB(t)
	ctx := context.Background()

	created, err := auth.EnsureAdmin(ctx, pool, " Pemilik@Contoh.test ", "kata-sandi-panjang")
	if err != nil || !created {
		t.Fatalf("first EnsureAdmin = %v, %v; want true, nil", created, err)
	}
	// A restart with a changed variable must not overwrite the password.
	created, err = auth.EnsureAdmin(ctx, pool, "pemilik@contoh.test", "kata-sandi-lainnya")
	if err != nil || created {
		t.Fatalf("second EnsureAdmin = %v, %v; want false, nil", created, err)
	}

	var role, hash string
	var isDemo bool
	err = pool.QueryRow(ctx, `SELECT role, is_demo, password_hash FROM users WHERE email = 'pemilik@contoh.test'`).
		Scan(&role, &isDemo, &hash)
	if err != nil {
		t.Fatal(err)
	}
	if role != "admin" || isDemo || !auth.CheckPassword(hash, "kata-sandi-panjang") {
		t.Fatalf("role %q, isDemo %v, or password changed", role, isDemo)
	}
}
