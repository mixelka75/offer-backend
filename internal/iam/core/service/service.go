package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"offer-backend/internal/iam/core/domain"
	"offer-backend/internal/iam/core/ports"
	shareddomain "offer-backend/internal/shared/core/domain"
	"offer-backend/internal/shared/logging"
)

const (
	rateWindow          = 15 * time.Minute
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
	ctx, op := logging.Start(ctx, "iamService.SignUp")
	defer op.End(&err)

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
	ctx, op := logging.Start(ctx, "iamService.SignIn")
	defer op.End(&err)

	release, req, err := s.prepareAuth(ctx, req)
	if err != nil {
		return result, err
	}
	defer release()

	creds, err := s.pgRepo.GetCredentialsByLogin(ctx, req.Login)
	if errors.Is(err, shareddomain.ErrNotFound) {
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
		if rehashErr := s.rehash(ctx, creds.UserID, req.Password); rehashErr != nil {
			logging.Logger(ctx).WarnContext(ctx, "iamService.rehash failed", logging.Error(rehashErr))
		}
	}

	return s.startSession(ctx, creds.UserID, req.Login)
}

func (s *Service) rehash(ctx context.Context, userID, password string) (err error) {
	ctx, op := logging.Start(ctx, "iamService.rehash")
	defer op.End(&err)

	passwordHash, err := hashPassword(password)
	if err != nil {
		return err
	}

	return s.pgRepo.UpdatePasswordHash(ctx, userID, passwordHash)
}

func (s *Service) prepareAuth(
	ctx context.Context,
	req domain.Credentials,
) (release func(), normalized domain.Credentials, err error) {
	ctx, op := logging.Start(ctx, "iamService.prepareAuth")
	defer op.End(&err)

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
	ctx, op := logging.Start(ctx, "iamService.startSession")
	defer op.End(&err)

	token := shareddomain.NewID()

	cmd := domain.CreateSessionCmd{TokenHash: shareddomain.Hash(token), UserID: userID}

	err = s.pgRepo.CreateSession(ctx, cmd, s.sessionTTL)
	if err != nil {
		return result, fmt.Errorf("iamService.startSession.CreateSession(userID: %s): %w", userID, err)
	}

	return domain.AuthResult{Token: token, UserID: userID, Login: login}, nil
}

func (s *Service) Authorize(ctx context.Context, token string) (principal shareddomain.Principal, err error) {
	ctx, op := logging.Start(ctx, "iamService.Authorize")
	defer op.End(&err)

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

func (s *Service) SignOut(ctx context.Context, token string) (err error) {
	ctx, op := logging.Start(ctx, "iamService.SignOut")
	defer op.End(&err)

	if err := s.pgRepo.DeleteSession(ctx, shareddomain.Hash(token)); err != nil {
		return fmt.Errorf("iamService.SignOut.DeleteSession: %w", err)
	}

	return nil
}

func (s *Service) DeleteAccount(ctx context.Context, userID string) (err error) {
	ctx, op := logging.Start(ctx, "iamService.DeleteAccount")
	defer op.End(&err)

	if err := s.pgRepo.DeleteUser(ctx, userID); err != nil {
		return fmt.Errorf("iamService.DeleteAccount.DeleteUser(userID: %s): %w", userID, err)
	}

	return nil
}

func (s *Service) Allow(ctx context.Context, bucket string, limit int) (allowed bool, err error) {
	ctx, op := logging.Start(ctx, "iamService.Allow")
	defer op.End(&err)

	hits, err := s.pgRepo.HitRateLimit(ctx, shareddomain.Hash(bucket), rateWindow)
	if err != nil {
		return false, fmt.Errorf("iamService.Allow.HitRateLimit(limit: %d): %w", limit, err)
	}

	return hits <= limit, nil
}
