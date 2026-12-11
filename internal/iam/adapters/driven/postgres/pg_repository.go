package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"

	"offer-backend/internal/iam/core/domain"
	"offer-backend/internal/iam/core/ports"
	shareddomain "offer-backend/internal/shared/core/domain"
	"offer-backend/internal/shared/logging"
	"offer-backend/pkg/postgres"
)

const pgUniqueViolation = "23505"

type pgRepo struct {
	db *sqlx.DB
}

func NewPGRepository(db *sqlx.DB) ports.PGRepository {
	return &pgRepo{db: db}
}

func (p *pgRepo) CreateUser(ctx context.Context, cmd domain.CreateUserCmd) (err error) {
	ctx, op := logging.Start(ctx, "iamRepo.CreateUser")
	defer op.End(&err)

	_, err = p.db.ExecContext(ctx, queryInsertUser, cmd.UserID, cmd.Login, cmd.PasswordHash)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
			return fmt.Errorf("pgRepo.CreateUser(login: %s): %w", cmd.Login, shareddomain.ErrConflict)
		}

		return fmt.Errorf("pgRepo.CreateUser(login: %s): %w", cmd.Login, err)
	}

	return nil
}

func (p *pgRepo) GetCredentialsByLogin(
	ctx context.Context,
	login string,
) (result domain.UserCredentials, err error) {
	ctx, op := logging.Start(ctx, "iamRepo.GetCredentialsByLogin")
	defer op.End(&err)

	err = p.db.GetContext(ctx, &result, querySelectCredentialsByLogin, login)
	if errors.Is(err, sql.ErrNoRows) {
		return result, fmt.Errorf("pgRepo.GetCredentialsByLogin(login: %s): %w", login, shareddomain.ErrNotFound)
	}

	if err != nil {
		return result, fmt.Errorf("pgRepo.GetCredentialsByLogin(login: %s): %w", login, err)
	}

	return result, nil
}

func (p *pgRepo) UpdatePasswordHash(ctx context.Context, userID, passwordHash string) (err error) {
	ctx, op := logging.Start(ctx, "iamRepo.UpdatePasswordHash")
	defer op.End(&err)

	if _, err := p.db.ExecContext(ctx, queryUpdatePasswordHash, userID, passwordHash); err != nil {
		return fmt.Errorf("pgRepo.UpdatePasswordHash(userID: %s): %w", userID, err)
	}

	return nil
}

func (p *pgRepo) CreateSession(ctx context.Context, cmd domain.CreateSessionCmd, ttl time.Duration) (err error) {
	ctx, op := logging.Start(ctx, "iamRepo.CreateSession")
	defer op.End(&err)

	if _, err := p.db.ExecContext(ctx, queryInsertSession, cmd.TokenHash, cmd.UserID, ttl.Seconds()); err != nil {
		return fmt.Errorf("pgRepo.CreateSession(userID: %s): %w", cmd.UserID, err)
	}

	return nil
}

func (p *pgRepo) GetSessionUserID(ctx context.Context, tokenHash string) (userID string, err error) {
	ctx, op := logging.Start(ctx, "iamRepo.GetSessionUserID")
	defer op.End(&err)

	err = p.db.GetContext(ctx, &userID, querySelectSessionUserID, tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("pgRepo.GetSessionUserID: %w", shareddomain.ErrNotFound)
	}

	if err != nil {
		return "", fmt.Errorf("pgRepo.GetSessionUserID: %w", err)
	}

	return userID, nil
}

func (p *pgRepo) DeleteSession(ctx context.Context, tokenHash string) (err error) {
	ctx, op := logging.Start(ctx, "iamRepo.DeleteSession")
	defer op.End(&err)

	if _, err := p.db.ExecContext(ctx, queryDeleteSession, tokenHash); err != nil {
		return fmt.Errorf("pgRepo.DeleteSession: %w", err)
	}

	return nil
}

func (p *pgRepo) DeleteUser(ctx context.Context, userID string) (err error) {
	ctx, op := logging.Start(ctx, "iamRepo.DeleteUser")
	defer op.End(&err)

	tx, err := p.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("pgRepo.DeleteUser.Begin(userID: %s): %w", userID, err)
	}
	defer postgres.Rollback(tx)

	if _, err = tx.ExecContext(ctx, queryAnonymizeAIRequests, userID); err != nil {
		return fmt.Errorf("pgRepo.DeleteUser.AnonymizeAIRequests(userID: %s): %w", userID, err)
	}

	if _, err = tx.ExecContext(ctx, queryDeleteUser, userID); err != nil {
		return fmt.Errorf("pgRepo.DeleteUser.Delete(userID: %s): %w", userID, err)
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("pgRepo.DeleteUser.Commit(userID: %s): %w", userID, err)
	}

	return nil
}

func (p *pgRepo) HitRateLimit(ctx context.Context, bucket string, window time.Duration) (hits int, err error) {
	ctx, op := logging.Start(ctx, "iamRepo.HitRateLimit")
	defer op.End(&err)

	if err = p.db.GetContext(ctx, &hits, queryHitRateLimit, bucket, window.Seconds()); err != nil {
		return 0, fmt.Errorf("pgRepo.HitRateLimit: %w", err)
	}

	return hits, nil
}
