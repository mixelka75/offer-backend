package postgres

import (
	"context"

	"github.com/jmoiron/sqlx"

	"offer-backend/internal/career/core/domain"
	"offer-backend/internal/career/core/ports"
)

type pgRepo struct {
	db *sqlx.DB
}

func NewPGRepository(db *sqlx.DB) ports.PGRepository {
	return &pgRepo{db: db}
}

// GetState
// TODO: querySelectState, json.Unmarshal в domain.State, Revision из колонки revision.
func (p *pgRepo) GetState(_ context.Context, _ string) (domain.State, error) {
	return domain.State{}, domain.ErrNotPortedYet
}

// UpdateState
// TODO: транзакция по образцу legacy/offer/db.go:116-150. Rollback — через postgres.Rollback(tx)
// из offer-backend/pkg/postgres, как в iam/adapters/driven/postgres.DeleteUser.
func (p *pgRepo) UpdateState(
	_ context.Context,
	_ string,
	_ int,
	_ ports.Mutation,
) (domain.State, error) {
	return domain.State{}, domain.ErrNotPortedYet
}
