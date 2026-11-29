package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"offer-backend/internal/coach/core/domain"
	"offer-backend/internal/coach/core/ports"
)

type pgRepo struct {
	db *sqlx.DB
}

func NewPGRepository(db *sqlx.DB) ports.PGRepository {
	return &pgRepo{db: db}
}

func (p *pgRepo) MonthlySpend(ctx context.Context, userID string) (result domain.Spend, err error) {
	if err = p.db.GetContext(ctx, &result, querySelectMonthlySpend, userID); err != nil {
		return result, fmt.Errorf("pgRepo.MonthlySpend(userID: %s): %w", userID, err)
	}

	return result, nil
}

func (p *pgRepo) MarkStaleFailed(ctx context.Context, olderThan time.Duration) (int64, error) {
	res, err := p.db.ExecContext(ctx, queryMarkStaleFailed, olderThan.Seconds())
	if err != nil {
		return 0, fmt.Errorf("pgRepo.MarkStaleFailed(olderThan: %s): %w", olderThan, err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("pgRepo.MarkStaleFailed.RowsAffected: %w", err)
	}

	return affected, nil
}
