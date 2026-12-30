package auth_test

import (
	"strings"
	"testing"

	"github.com/YuuArr/meja-bantu/internal/auth"
)

func TestHashAndCheck(t *testing.T) {
	hash, err := auth.HashPassword("rahasia-sekali")
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.HashPassword("rahasia-sekali")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("not an argon2id hash: %s", hash)
	}
	if hash == other {
		t.Fatal("salt is not random")
	}
	if !auth.CheckPassword(hash, "rahasia-sekali") {
		t.Fatal("correct password rejected")
	}
	if auth.CheckPassword(hash, "rahasia-sekalI") {
		t.Fatal("wrong password accepted")
	}
}

func TestCheckPasswordRejectsMalformedHash(t *testing.T) {
	for _, hash := range []string{
		"", "x", "$argon2i$v=19$m=19456,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=19456,t=0,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=19456,t=2,p=0$c2FsdA$a2V5",
		"$argon2id$v=19$m=4294967295,t=2,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$",
		"$argon2id$v=19$m=19456,t=2,p=1$!!$a2V5",
	} {
		if auth.CheckPassword(hash, "") {
			t.Fatalf("accepted %q", hash)
		}
	}
}
