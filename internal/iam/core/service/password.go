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

// bcryptCost — 2^11 раундов: ~90 мс на Apple M, ~200 мс на слабом VPS. Стоимость хранится в самом
// хеше, поэтому её можно поднять: старые хеши перезапишутся при следующем входе.
const bcryptCost = 11

// hashPassword возвращает bcrypt-хеш вида "$2a$11$...".
func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword(prehash(password), bcryptCost)
	if err != nil {
		return "", fmt.Errorf("hashPassword: %w", err)
	}

	return string(hash), nil
}

// verifyPassword проверяет пароль. needsRehash — пароль верный, но хеш устарел (старый Argon2id
// или bcrypt с другой стоимостью) и его стоит перезаписать.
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

// prehash сжимает пароль до 44 байт: bcrypt учитывает только первые 72 байта, а пароль может
// занимать до MaxPasswordBytes (кириллица — 2 байта на символ). Base64 убирает нулевые байты.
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

// burnPasswordCheck тратит столько же времени, сколько проверка настоящего пароля:
// по времени ответа нельзя понять, существует ли логин.
func burnPasswordCheck(password string) {
	_ = bcrypt.CompareHashAndPassword(dummy(), prehash(password))
}

// Старый формат "salt.key" (base64) — Argon2id 64 MiB, 3 прохода, 2 потока. Только проверка:
// новые хеши всегда bcrypt, а старые перезаписываются при успешном входе.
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
