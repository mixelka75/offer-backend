package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"offer-backend/internal/iam/core/domain"
	shareddomain "offer-backend/internal/shared/core/domain"
)

// fakeRepo — хранилище в памяти. Так сервис тестируется без БД: в этом и смысл портов.
type fakeRepo struct {
	users    map[string]domain.UserCredentials // login -> credentials
	sessions map[string]string                 // tokenHash -> userID
	hits     map[string]int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{users: map[string]domain.UserCredentials{}, sessions: map[string]string{}, hits: map[string]int{}}
}

func (f *fakeRepo) CreateUser(_ context.Context, cmd domain.CreateUserCmd) error {
	if _, ok := f.users[cmd.Login]; ok {
		return shareddomain.ErrConflict
	}

	f.users[cmd.Login] = domain.UserCredentials{UserID: cmd.UserID, PasswordHash: cmd.PasswordHash}

	return nil
}

func (f *fakeRepo) GetCredentialsByLogin(_ context.Context, login string) (domain.UserCredentials, error) {
	creds, ok := f.users[login]
	if !ok {
		return creds, shareddomain.ErrNotFound
	}

	return creds, nil
}

func (f *fakeRepo) UpdatePasswordHash(_ context.Context, userID, passwordHash string) error {
	for login, creds := range f.users {
		if creds.UserID == userID {
			creds.PasswordHash = passwordHash
			f.users[login] = creds
		}
	}

	return nil
}

func (f *fakeRepo) CreateSession(_ context.Context, cmd domain.CreateSessionCmd, _ time.Duration) error {
	f.sessions[cmd.TokenHash] = cmd.UserID

	return nil
}

func (f *fakeRepo) GetSessionUserID(_ context.Context, tokenHash string) (string, error) {
	userID, ok := f.sessions[tokenHash]
	if !ok {
		return "", shareddomain.ErrNotFound
	}

	return userID, nil
}

func (f *fakeRepo) DeleteSession(_ context.Context, tokenHash string) error {
	delete(f.sessions, tokenHash)

	return nil
}

func (f *fakeRepo) DeleteUser(_ context.Context, _ string) error { return nil }

func (f *fakeRepo) HitRateLimit(_ context.Context, bucket string, _ time.Duration) (int, error) {
	f.hits[bucket]++

	return f.hits[bucket], nil
}

func TestSignUpSignInAndSignOut(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc := New(newFakeRepo(), time.Hour)
	creds := domain.Credentials{Login: " Anna_1 ", Password: "correct horse", ClientIP: "10.0.0.1"}

	registered, err := svc.SignUp(ctx, creds)
	if err != nil {
		t.Fatalf("SignUp: %v", err)
	}

	if registered.Login != "anna_1" {
		t.Fatalf("login is not normalized: %q", registered.Login)
	}

	if _, err = svc.SignUp(ctx, creds); !errors.Is(err, shareddomain.ErrConflict) {
		t.Fatalf("duplicate SignUp: want conflict, got %v", err)
	}

	wrong := creds
	wrong.Password = "wrong password"

	if _, err = svc.SignIn(ctx, wrong); !errors.Is(err, shareddomain.ErrUnauthorized) {
		t.Fatalf("wrong password: want unauthorized, got %v", err)
	}

	session, err := svc.SignIn(ctx, creds)
	if err != nil {
		t.Fatalf("SignIn: %v", err)
	}

	principal, err := svc.Authorize(ctx, session.Token)
	if err != nil || principal.UserID != registered.UserID {
		t.Fatalf("Authorize: principal %+v, err %v", principal, err)
	}

	if err = svc.SignOut(ctx, session.Token); err != nil {
		t.Fatalf("SignOut: %v", err)
	}

	if _, err = svc.Authorize(ctx, session.Token); !errors.Is(err, shareddomain.ErrUnauthorized) {
		t.Fatalf("revoked session: want unauthorized, got %v", err)
	}
}

func TestCredentialsValidation(t *testing.T) {
	t.Parallel()

	svc := New(newFakeRepo(), time.Hour)

	for _, creds := range []domain.Credentials{
		{Login: "ab", Password: "long enough password"},
		{Login: "кириллица", Password: "long enough password"},
		{Login: "valid_login", Password: "short"},
	} {
		if _, err := svc.SignUp(context.Background(), creds); !errors.Is(err, shareddomain.ErrValidation) {
			t.Errorf("SignUp(%q): want validation error, got %v", creds.Login, err)
		}
	}
}

func TestSignUpRateLimitPerIP(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	svc := New(newFakeRepo(), time.Hour)

	var err error
	for i := range limitSignUpPerIP + 1 {
		login := "user_" + string(rune('a'+i))
		creds := domain.Credentials{Login: login, Password: "long enough password", ClientIP: "1.2.3.4"}
		_, err = svc.SignUp(ctx, creds)
	}

	if !errors.Is(err, shareddomain.ErrTooManyRequests) {
		t.Fatalf("want too many requests after %d sign ups, got %v", limitSignUpPerIP, err)
	}
}

// Пользователь со старым хешем Argon2id входит как обычно, а хеш переписывается на bcrypt.
func TestSignInMigratesLegacyArgon2Hash(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := newFakeRepo()
	repo.users["old_user"] = domain.UserCredentials{UserID: "u1", PasswordHash: legacyArgon2Hash("old password 123")}
	svc := New(repo, time.Hour)
	creds := domain.Credentials{Login: "old_user", Password: "old password 123", ClientIP: "10.0.0.2"}

	wrong := creds
	wrong.Password = "wrong password 1"

	if _, err := svc.SignIn(ctx, wrong); !errors.Is(err, shareddomain.ErrUnauthorized) {
		t.Fatalf("wrong password: want unauthorized, got %v", err)
	}

	if isBcrypt(repo.users["old_user"].PasswordHash) {
		t.Fatal("hash migrated after a wrong password")
	}

	if _, err := svc.SignIn(ctx, creds); err != nil {
		t.Fatalf("legacy SignIn: %v", err)
	}

	migrated := repo.users["old_user"].PasswordHash
	if !isBcrypt(migrated) {
		t.Fatalf("hash not migrated: %q", migrated)
	}

	if _, err := svc.SignIn(ctx, creds); err != nil || repo.users["old_user"].PasswordHash != migrated {
		t.Fatalf("second SignIn: err %v, hash rewritten again: %v", err, repo.users["old_user"].PasswordHash != migrated)
	}
}
