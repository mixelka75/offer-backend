package service

import "testing"

func TestPasswords(t *testing.T) {
	t.Parallel()

	h := hashPassword("long-password-123")

	if !verifyPassword(h, "long-password-123") {
		t.Fatal("correct password rejected")
	}

	if verifyPassword(h, "other-password") {
		t.Fatal("wrong password accepted")
	}

	if h == hashPassword("long-password-123") {
		t.Fatal("salt is not random")
	}

	if verifyPassword("garbage", "long-password-123") {
		t.Fatal("malformed hash accepted")
	}
}
