package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"offer-backend/internal/iam/core/domain"
	"offer-backend/internal/iam/core/ports"
	shareddomain "offer-backend/internal/shared/core/domain"
)

const (
	rateWindow = 15 * time.Minute
	// Одновременных проверок пароля не больше этого числа: bcrypt нагружает CPU, а старый
	// Argon2id (до перехеширования) занимает 64 MiB на проверку.
	maxConcurrentHashes = 4
	minTokenLen         = 32

	limitAuthPerIP    = 30
	limitAuthPerLogin = 15
	limitSignUpPerIP  = 5
)

type Service struct {
	pgRepo     ports.PGRepository
	sessionTTL time.Duration
	hashSlots  chan struct{}
}

func New(pgRepo ports.PGRepository, sessionTTL time.Duration) ports.Service {
	return &Service{
		pgRepo:     pgRepo,
		sessionTTL: sessionTTL,
		hashSlots:  make(chan struct{}, maxConcurrentHashes),
	}
}

func (s *Service) SignUp(ctx context.Context, req domain.Credentials) (result domain.AuthResult, err error) {
	release, req, err := s.prepareAuth(ctx, req)
	if err != nil {
		return result, err
	}
	defer release()

	allowed, err := s.Allow(ctx, "register:"+req.ClientIP, limitSignUpPerIP)
	if err != nil {
		return result, err
	}

	if !allowed {
		return result, domain.ErrTooManySignUps
	}

	passwordHash, err := hashPassword(req.Password)
	if err != nil {
		return result, fmt.Errorf("iamService.SignUp: %w", err)
	}

	userID := shareddomain.NewID()

	err = s.pgRepo.CreateUser(ctx, domain.CreateUserCmd{
		UserID:       userID,
		Login:        req.Login,
		PasswordHash: passwordHash,
	})
	if err != nil {
		if errors.Is(err, shareddomain.ErrConflict) {
			return result, domain.ErrLoginTaken
		}

		return result, fmt.Errorf("iamService.SignUp.CreateUser(login: %s): %w", req.Login, err)
	}

	return s.startSession(ctx, userID, req.Login)
}

func (s *Service) SignIn(ctx context.Context, req domain.Credentials) (result domain.AuthResult, err error) {
	release, req, err := s.prepareAuth(ctx, req)
	if err != nil {
		return result, err
	}
	defer release()

	creds, err := s.pgRepo.GetCredentialsByLogin(ctx, req.Login)
	if errors.Is(err, shareddomain.ErrNotFound) {
		// Тратим то же время, что и на проверку пароля, чтобы не раскрывать существование логина.
		burnPasswordCheck(req.Password)

		return result, domain.ErrWrongPassword
	}

	if err != nil {
		return result, fmt.Errorf("iamService.SignIn.GetCredentialsByLogin(login: %s): %w", req.Login, err)
	}

	ok, needsRehash := verifyPassword(creds.PasswordHash, req.Password)
	if !ok {
		return result, domain.ErrWrongPassword
	}

	if needsRehash {
		s.rehash(ctx, creds.UserID, req.Password)
	}

	return s.startSession(ctx, creds.UserID, req.Login)
}

// rehash переводит пароль на актуальный bcrypt. Это возможно только при входе, пока пароль
// известен в открытом виде. Ошибка не мешает входу: старый хеш остаётся рабочим, и попытка
// повторится при следующем входе.
func (s *Service) rehash(ctx context.Context, userID, password string) {
	passwordHash, err := hashPassword(password)
	if err != nil {
		return
	}

	_ = s.pgRepo.UpdatePasswordHash(ctx, userID, passwordHash)
}

// prepareAuth проверяет лимиты по IP и логину и занимает слот для проверки пароля.
// Вызывающий обязан вызвать release.
func (s *Service) prepareAuth(
	ctx context.Context,
	req domain.Credentials,
) (release func(), normalized domain.Credentials, err error) {
	allowed, err := s.Allow(ctx, "auth-ip:"+req.ClientIP, limitAuthPerIP)
	if err != nil {
		return nil, req, err
	}

	if !allowed {
		return nil, req, domain.ErrTooManyAuth
	}

	select {
	case s.hashSlots <- struct{}{}:
	default:
		return nil, req, domain.ErrBusy
	}

	release = func() { <-s.hashSlots }

	normalized, err = req.Normalize()
	if err == nil {
		allowed, err = s.Allow(ctx, "auth-login:"+normalized.Login, limitAuthPerLogin)
		if err == nil && !allowed {
			err = domain.ErrTooManyLogin
		}
	}

	if err != nil {
		release()

		return nil, normalized, err
	}

	return release, normalized, nil
}

func (s *Service) startSession(ctx context.Context, userID, login string) (result domain.AuthResult, err error) {
	token := shareddomain.NewID()

	cmd := domain.CreateSessionCmd{TokenHash: shareddomain.Hash(token), UserID: userID}

	err = s.pgRepo.CreateSession(ctx, cmd, s.sessionTTL)
	if err != nil {
		return result, fmt.Errorf("iamService.startSession.CreateSession(userID: %s): %w", userID, err)
	}

	return domain.AuthResult{Token: token, UserID: userID, Login: login}, nil
}

func (s *Service) Authorize(ctx context.Context, token string) (principal shareddomain.Principal, err error) {
	if len(token) < minTokenLen {
		return principal, domain.ErrUnauthorized
	}

	userID, err := s.pgRepo.GetSessionUserID(ctx, shareddomain.Hash(token))
	if errors.Is(err, shareddomain.ErrNotFound) {
		return principal, domain.ErrUnauthorized
	}

	if err != nil {
		return principal, fmt.Errorf("iamService.Authorize.GetSessionUserID: %w", err)
	}

	return shareddomain.Principal{UserID: userID}, nil
}

func (s *Service) SignOut(ctx context.Context, token string) error {
	if err := s.pgRepo.DeleteSession(ctx, shareddomain.Hash(token)); err != nil {
		return fmt.Errorf("iamService.SignOut.DeleteSession: %w", err)
	}

	return nil
}

func (s *Service) DeleteAccount(ctx context.Context, userID string) error {
	if err := s.pgRepo.DeleteUser(ctx, userID); err != nil {
		return fmt.Errorf("iamService.DeleteAccount.DeleteUser(userID: %s): %w", userID, err)
	}

	return nil
}

func (s *Service) Allow(ctx context.Context, bucket string, limit int) (bool, error) {
	// В БД ключ хранится хешем, чтобы в таблице не лежали IP и логины.
	hits, err := s.pgRepo.HitRateLimit(ctx, shareddomain.Hash(bucket), rateWindow)
	if err != nil {
		return false, fmt.Errorf("iamService.Allow.HitRateLimit(limit: %d): %w", limit, err)
	}

	return hits <= limit, nil
}
