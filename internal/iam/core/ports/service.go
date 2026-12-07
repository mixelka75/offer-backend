package ports

import (
	"context"
	"time"

	"offer-backend/internal/iam/core/domain"
	shareddomain "offer-backend/internal/shared/core/domain"
)

// Service — входной порт модуля: им пользуются HTTP-адаптер и другие модули.
type Service interface {
	SignUp(ctx context.Context, req domain.Credentials) (domain.AuthResult, error)
	SignIn(ctx context.Context, req domain.Credentials) (domain.AuthResult, error)
	Authorize(ctx context.Context, token string) (shareddomain.Principal, error)
	SignOut(ctx context.Context, token string) error
	DeleteAccount(ctx context.Context, userID string) error
	// Allow — общий ограничитель частоты по ключу (окно 15 минут). Им пользуются и другие модули.
	Allow(ctx context.Context, bucket string, limit int) (bool, error)
}

// PGRepository — выходной порт хранения пользователей и сессий.
type PGRepository interface {
	CreateUser(ctx context.Context, cmd domain.CreateUserCmd) error
	GetCredentialsByLogin(ctx context.Context, login string) (domain.UserCredentials, error)
	// UpdatePasswordHash перезаписывает хеш пароля (перевод на актуальный алгоритм при входе).
	UpdatePasswordHash(ctx context.Context, userID, passwordHash string) error
	CreateSession(ctx context.Context, cmd domain.CreateSessionCmd, ttl time.Duration) error
	GetSessionUserID(ctx context.Context, tokenHash string) (string, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	// DeleteUser удаляет пользователя и обезличивает его записи расходов ИИ в одной транзакции.
	DeleteUser(ctx context.Context, userID string) error
	// HitRateLimit увеличивает счётчик и возвращает число попаданий в текущем окне.
	HitRateLimit(ctx context.Context, bucket string, window time.Duration) (int, error)
}
