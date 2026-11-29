package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
)

const idBytes = 24

// NewID — случайный идентификатор из 48 hex-символов (пользователи, сессии, резюме, отчёты).
func NewID() string {
	b := make([]byte, idBytes)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}

	return hex.EncodeToString(b)
}

// Hash — SHA-256 в hex. Им хешируются токены, ключи лимитов и Idempotency-Key.
func Hash(s string) string {
	sum := sha256.Sum256([]byte(s))

	return hex.EncodeToString(sum[:])
}
