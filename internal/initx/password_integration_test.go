package initx

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
)

// Пользователь, зарегистрированный до перехода на bcrypt, входит со старым хешем Argon2id,
// и хеш в БД переписывается на bcrypt.
func TestLegacyPasswordMigratesOnLogin(t *testing.T) {
	f := setup(t)
	ctx := context.Background()

	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	key := argon2.IDKey([]byte("legacy-password-1"), salt, 3, 64*1024, 2, 32)
	legacy := base64.RawStdEncoding.EncodeToString(salt) + "." + base64.RawStdEncoding.EncodeToString(key)

	if _, err := f.db.ExecContext(ctx, `insert into users (id, login, password, state) values ($1, $2, $3, '{}')`,
		"legacy-user", "legacy_user", legacy); err != nil {
		t.Fatal(err)
	}

	stored := func() string {
		var hash string
		if err := f.db.GetContext(ctx, &hash, `select password from users where id = 'legacy-user'`); err != nil {
			t.Fatal(err)
		}

		return hash
	}

	login := func(password string) int {
		code, _ := f.do(call{method: http.MethodPost, path: "/v1/auth/login",
			body: map[string]string{"login": "legacy_user", "password": password}})

		return code
	}

	if code := login("wrong-password-1"); code != http.StatusUnauthorized || stored() != legacy {
		t.Fatalf("wrong password: code %d, hash changed %v", code, stored() != legacy)
	}

	if code := login("legacy-password-1"); code != http.StatusOK {
		t.Fatalf("legacy login: %d", code)
	}

	migrated := stored()
	if !strings.HasPrefix(migrated, "$2a$") {
		t.Fatalf("hash not migrated: %q", migrated)
	}

	if code := login("legacy-password-1"); code != http.StatusOK || stored() != migrated {
		t.Fatalf("login after migration: code %d, rehashed again %v", code, stored() != migrated)
	}
}
