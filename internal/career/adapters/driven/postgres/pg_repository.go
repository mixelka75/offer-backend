package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jmoiron/sqlx"

	"offer-backend/internal/career/core/domain"
	"offer-backend/internal/career/core/ports"
	shareddomain "offer-backend/internal/shared/core/domain"
	"offer-backend/pkg/postgres"
)

type pgRepo struct {
	db *sqlx.DB
}

func NewPGRepository(db *sqlx.DB) ports.PGRepository {
	return &pgRepo{db: db}
}

type stateRow struct {
	State    []byte `db:"state"`
	Revision int    `db:"revision"`
}

func (r stateRow) decode() (state domain.State, err error) {
	if err = json.Unmarshal(r.State, &state); err != nil {
		return state, fmt.Errorf("stateRow.decode: %w", err)
	}

	// Revision в JSON может отставать: источник истины — колонка revision.
	state.Revision = r.Revision
	state.Normalize()

	return state, nil
}

func (p *pgRepo) GetState(ctx context.Context, userID string) (state domain.State, err error) {
	var row stateRow

	err = p.db.GetContext(ctx, &row, querySelectState, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return state, fmt.Errorf("pgRepo.GetState(userID: %s): %w", userID, shareddomain.ErrNotFound)
	}

	if err != nil {
		return state, fmt.Errorf("pgRepo.GetState(userID: %s): %w", userID, err)
	}

	return row.decode()
}

func (p *pgRepo) UpdateState(
	ctx context.Context,
	userID string,
	revision int,
	mutate ports.Mutation,
) (state domain.State, err error) {
	tx, err := p.db.BeginTxx(ctx, nil)
	if err != nil {
		return state, fmt.Errorf("pgRepo.UpdateState.Begin(userID: %s): %w", userID, err)
	}
	defer postgres.Rollback(tx)

	var row stateRow
	if err = tx.GetContext(ctx, &row, querySelectStateForUpdate, userID); err != nil {
		return state, fmt.Errorf("pgRepo.UpdateState.Select(userID: %s): %w", userID, err)
	}

	if row.Revision != revision {
		return state, domain.ErrRevisionConflict
	}

	if state, err = row.decode(); err != nil {
		return state, err
	}

	var pending int
	if err = tx.GetContext(ctx, &pending, queryCountPendingAIRequests, userID); err != nil {
		return state, fmt.Errorf("pgRepo.UpdateState.CountPending(userID: %s): %w", userID, err)
	}

	if pending > 0 {
		return state, domain.ErrAIPending
	}

	if err = mutate(&state); err != nil {
		return state, err
	}

	if err = SaveStateTx(ctx, tx, userID, &state); err != nil {
		return state, err
	}

	if err = tx.Commit(); err != nil {
		return state, fmt.Errorf("pgRepo.UpdateState.Commit(userID: %s): %w", userID, err)
	}

	return state, nil
}

// SaveStateTx сохраняет состояние с revision+1 при условии, что в БД всё ещё state.Revision,
// и увеличивает state.Revision. Экспортирован для coach: он сохраняет результат ИИ
// в одной транзакции со своим журналом запросов.
func SaveStateTx(ctx context.Context, tx *sqlx.Tx, userID string, state *domain.State) error {
	current := state.Revision
	state.Revision++

	raw, err := json.Marshal(state)
	if err != nil {
		state.Revision = current

		return fmt.Errorf("SaveStateTx.Marshal(userID: %s): %w", userID, err)
	}

	res, err := tx.ExecContext(ctx, queryUpdateState, raw, userID, current)
	if err == nil {
		var affected int64
		if affected, err = res.RowsAffected(); err == nil && affected != 1 {
			err = domain.ErrRevisionConflict
		}
	}

	if err != nil {
		state.Revision = current

		return fmt.Errorf("SaveStateTx(userID: %s, revision: %d): %w", userID, current, err)
	}

	return nil
}
