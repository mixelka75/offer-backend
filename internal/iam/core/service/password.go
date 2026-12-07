package service

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 11

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword(prehash(password), bcryptCost)
	if err != nil {
		return "", fmt.Errorf("hashPassword: %w", err)
	}

	return string(hash), nil
}

func verifyPassword(stored, password string) (ok, needsRehash bool) {
	if !isBcrypt(stored) {
		ok = verifyLegacyArgon2(stored, password)

		return ok, ok
	}

	if err := bcrypt.CompareHashAndPassword([]byte(stored), prehash(password)); err != nil {
		return false, false
	}

	cost, err := bcrypt.Cost([]byte(stored))

	return true, err != nil || cost != bcryptCost
}

func prehash(password string) []byte {
	sum := sha256.Sum256([]byte(password))

	return []byte(base64.StdEncoding.EncodeToString(sum[:]))
}

func isBcrypt(stored string) bool {
	return strings.HasPrefix(stored, "$2a$") || strings.HasPrefix(stored, "$2b$") || strings.HasPrefix(stored, "$2y$")
}

var dummy = sync.OnceValue(func() []byte {
	hash, err := bcrypt.GenerateFromPassword(prehash("dummy-password"), bcryptCost)
	if err != nil {
		panic(errors.Join(errors.New("iam: dummy bcrypt hash"), err))
	}

	return hash
})

func burnPasswordCheck(password string) {
	_ = bcrypt.CompareHashAndPassword(dummy(), prehash(password))
}

const (
	legacyArgonTime    = 3
	legacyArgonMemory  = 64 * 1024
	legacyArgonThreads = 2
	legacyArgonKeyLen  = 32
)

func verifyLegacyArgon2(stored, password string) bool {
	salt, key, ok := strings.Cut(stored, ".")
	if !ok {
		return false
	}

	saltBytes, err := base64.RawStdEncoding.DecodeString(salt)
	if err != nil {
		return false
	}

	keyBytes, err := base64.RawStdEncoding.DecodeString(key)
	if err != nil || len(keyBytes) != legacyArgonKeyLen {
		return false
	}

	actual := argon2.IDKey([]byte(password), saltBytes, legacyArgonTime, legacyArgonMemory, legacyArgonThreads,
		legacyArgonKeyLen)

	return subtle.ConstantTimeCompare(keyBytes, actual) == 1
}
