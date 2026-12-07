package ports

import (
	"context"
	"time"

	"offer-backend/internal/iam/core/domain"
	shareddomain "offer-backend/internal/shared/core/domain"
)

type Service interface {
	SignUp(ctx context.Context, req domain.Credentials) (domain.AuthResult, error)
	SignIn(ctx context.Context, req domain.Credentials) (domain.AuthResult, error)
	Authorize(ctx context.Context, token string) (shareddomain.Principal, error)
	SignOut(ctx context.Context, token string) error
	DeleteAccount(ctx context.Context, userID string) error
	Allow(ctx context.Context, bucket string, limit int) (bool, error)
}

type PGRepository interface {
	CreateUser(ctx context.Context, cmd domain.CreateUserCmd) error
	GetCredentialsByLogin(ctx context.Context, login string) (domain.UserCredentials, error)
	UpdatePasswordHash(ctx context.Context, userID, passwordHash string) error
	CreateSession(ctx context.Context, cmd domain.CreateSessionCmd, ttl time.Duration) error
	GetSessionUserID(ctx context.Context, tokenHash string) (string, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	DeleteUser(ctx context.Context, userID string) error
	HitRateLimit(ctx context.Context, bucket string, window time.Duration) (int, error)
}
