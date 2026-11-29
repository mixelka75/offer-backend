package service

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Параметры Argon2id: 64 MiB, 3 прохода, 2 потока, ключ 32 байта, соль 16 байт.
const (
	argonTime    = 3
	argonMemory  = 64 * 1024
	argonThreads = 2
	argonKeyLen  = 32
	saltLen      = 16
)

// hashPassword возвращает "salt.key" в base64 — формат совпадает со старой БД.
func hashPassword(password string) string {
	salt := make([]byte, saltLen)
	_, _ = rand.Read(salt)
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)

	return base64.RawStdEncoding.EncodeToString(salt) + "." + base64.RawStdEncoding.EncodeToString(key)
}

func verifyPassword(stored, password string) bool {
	salt, key, ok := strings.Cut(stored, ".")
	if !ok {
		return false
	}

	saltBytes, err := base64.RawStdEncoding.DecodeString(salt)
	if err != nil {
		return false
	}

	keyBytes, err := base64.RawStdEncoding.DecodeString(key)
	if err != nil {
		return false
	}

	actual := argon2.IDKey([]byte(password), saltBytes, argonTime, argonMemory, argonThreads, argonKeyLen)

	return subtle.ConstantTimeCompare(keyBytes, actual) == 1
}
