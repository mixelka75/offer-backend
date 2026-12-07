package service

import (
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

// legacyArgon2Hash создаёт хеш старого формата "salt.key", как его писали до перехода на bcrypt.
func legacyArgon2Hash(password string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	key := argon2.IDKey([]byte(password), salt, legacyArgonTime, legacyArgonMemory, legacyArgonThreads,
		legacyArgonKeyLen)

	return base64.RawStdEncoding.EncodeToString(salt) + "." + base64.RawStdEncoding.EncodeToString(key)
}

func mustHash(t *testing.T, password string) string {
	t.Helper()

	h, err := hashPassword(password)
	if err != nil {
		t.Fatal(err)
	}

	return h
}

func TestPasswords(t *testing.T) {
	t.Parallel()

	h := mustHash(t, "long-password-123")

	if !strings.HasPrefix(h, "$2a$11$") {
		t.Fatalf("unexpected hash format %q", h)
	}

	if ok, rehash := verifyPassword(h, "long-password-123"); !ok || rehash {
		t.Fatalf("correct password: ok %v, rehash %v", ok, rehash)
	}

	if ok, _ := verifyPassword(h, "other-password"); ok {
		t.Fatal("wrong password accepted")
	}

	if h == mustHash(t, "long-password-123") {
		t.Fatal("salt is not random")
	}

	for _, garbage := range []string{"garbage", "", "$2a$11$broken", "a.b"} {
		if ok, _ := verifyPassword(garbage, "long-password-123"); ok {
			t.Fatalf("malformed hash %q accepted", garbage)
		}
	}
}

// bcrypt учитывает только 72 байта; без prehash пароли, совпадающие в первых 72 байтах, были бы равны.
func TestLongPasswordsDiffer(t *testing.T) {
	t.Parallel()

	common := strings.Repeat("пароль", 10) // 120 байт
	h := mustHash(t, common+"А")

	if ok, _ := verifyPassword(h, common+"Б"); ok {
		t.Fatal("passwords differing after 72 bytes are treated as equal")
	}

	if ok, _ := verifyPassword(h, common+"А"); !ok {
		t.Fatal("long password rejected")
	}
}

func TestLegacyAndOutdatedHashesNeedRehash(t *testing.T) {
	t.Parallel()

	legacy := legacyArgon2Hash("old password 123")

	if ok, rehash := verifyPassword(legacy, "old password 123"); !ok || !rehash {
		t.Fatalf("legacy hash: ok %v, rehash %v", ok, rehash)
	}

	if ok, rehash := verifyPassword(legacy, "wrong password 1"); ok || rehash {
		t.Fatalf("legacy wrong password: ok %v, rehash %v", ok, rehash)
	}

	cheap, err := bcrypt.GenerateFromPassword(prehash("password-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}

	if ok, rehash := verifyPassword(string(cheap), "password-123"); !ok || !rehash {
		t.Fatalf("outdated cost: ok %v, rehash %v", ok, rehash)
	}
}

func BenchmarkHashPassword(b *testing.B) {
	for b.Loop() {
		_, _ = hashPassword("long-password-123")
	}
}

func BenchmarkLegacyArgon2(b *testing.B) {
	for b.Loop() {
		legacyArgon2Hash("long-password-123")
	}
}
