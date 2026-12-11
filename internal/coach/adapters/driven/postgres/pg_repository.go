package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	careerpg "offer-backend/internal/career/adapters/driven/postgres"
	careerdomain "offer-backend/internal/career/core/domain"
	"offer-backend/internal/coach/core/domain"
	"offer-backend/internal/coach/core/ports"
	"offer-backend/internal/shared/logging"
	"offer-backend/pkg/postgres"
)

type pgRepo struct {
	db *sqlx.DB
}

func NewPGRepository(db *sqlx.DB) ports.PGRepository {
	return &pgRepo{db: db}
}

func (p *pgRepo) Reserve(
	ctx context.Context,
	cmd domain.ReserveCmd,
	plan ports.PlanFunc,
) (result domain.ReserveResult, err error) {
	ctx, op := logging.Start(ctx, "coachRepo.Reserve")
	defer op.End(&err)

	tx, err := p.db.BeginTxx(ctx, nil)
	if err != nil {
		return result, fmt.Errorf("pgRepo.Reserve.Begin(userID: %s): %w", cmd.UserID, err)
	}
	defer postgres.Rollback(tx)

	if _, err = tx.ExecContext(ctx, querySelectReserveLock, reserveLockKey); err != nil {
		return result, fmt.Errorf("pgRepo.Reserve.Lock(userID: %s): %w", cmd.UserID, err)
	}

	var existing domain.StoredRequest

	err = tx.GetContext(ctx, &existing, querySelectRequest, cmd.Key, cmd.UserID)
	if err == nil {
		return domain.ReserveResult{Existing: &existing}, nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return result, fmt.Errorf("pgRepo.Reserve.SelectRequest(userID: %s): %w", cmd.UserID, err)
	}

	if result.State, err = lockState(ctx, tx, cmd); err != nil {
		return result, err
	}

	var spend domain.Spend
	if err = tx.GetContext(ctx, &spend, querySelectMonthlySpend, cmd.UserID); err != nil {
		return result, fmt.Errorf("pgRepo.Reserve.MonthlySpend(userID: %s): %w", cmd.UserID, err)
	}

	reserve, err := plan(result.State, spend)
	if err != nil {
		return result, err
	}

	_, err = tx.ExecContext(ctx, queryInsertPending, cmd.UserID, cmd.Key, cmd.Fingerprint, string(cmd.Kind), reserve)
	if err != nil {
		return result, fmt.Errorf("pgRepo.Reserve.InsertPending(userID: %s, kind: %s): %w", cmd.UserID, cmd.Kind, err)
	}

	if err = tx.Commit(); err != nil {
		return result, fmt.Errorf("pgRepo.Reserve.Commit(userID: %s): %w", cmd.UserID, err)
	}

	return result, nil
}

func lockState(ctx context.Context, tx *sqlx.Tx, cmd domain.ReserveCmd) (state careerdomain.State, err error) {
	ctx, op := logging.Start(ctx, "coachRepo.lockState")
	defer op.End(&err)

	var row struct {
		State    []byte `db:"state"`
		Revision int    `db:"revision"`
	}

	if err = tx.GetContext(ctx, &row, querySelectStateForUpdate, cmd.UserID); err != nil {
		return state, fmt.Errorf("pgRepo.lockState.Select(userID: %s): %w", cmd.UserID, err)
	}

	if row.Revision != cmd.Revision {
		return state, careerdomain.ErrRevisionConflict
	}

	if err = json.Unmarshal(row.State, &state); err != nil {
		return state, fmt.Errorf("pgRepo.lockState.Unmarshal(userID: %s): %w", cmd.UserID, err)
	}

	state.Revision = row.Revision
	state.Normalize()

	var pending int
	if err = tx.GetContext(ctx, &pending, queryCountPending, cmd.UserID); err != nil {
		return state, fmt.Errorf("pgRepo.lockState.CountPending(userID: %s): %w", cmd.UserID, err)
	}

	if pending > 0 {
		return state, careerdomain.ErrAIPending
	}

	return state, nil
}

func (p *pgRepo) Complete(ctx context.Context, cmd domain.CompleteCmd) (err error) {
	ctx, op := logging.Start(ctx, "coachRepo.Complete")
	defer op.End(&err)

	result, err := json.Marshal(cmd.Result)
	if err != nil {
		return fmt.Errorf("pgRepo.Complete.Marshal(userID: %s): %w", cmd.UserID, err)
	}

	tx, err := p.db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("pgRepo.Complete.Begin(userID: %s): %w", cmd.UserID, err)
	}
	defer postgres.Rollback(tx)

	state := cmd.State
	if err = careerpg.SaveStateTx(ctx, tx, cmd.UserID, &state); err != nil {
		return fmt.Errorf("pgRepo.Complete.SaveState: %w", err)
	}

	if _, err = tx.ExecContext(ctx, queryMarkDone, cmd.Key, result, cmd.Cost); err != nil {
		return fmt.Errorf("pgRepo.Complete.MarkDone(userID: %s): %w", cmd.UserID, err)
	}

	if err = tx.Commit(); err != nil {
		return fmt.Errorf("pgRepo.Complete.Commit(userID: %s): %w", cmd.UserID, err)
	}

	return nil
}

func (p *pgRepo) Fail(ctx context.Context, key string, cost float64) (err error) {
	ctx, op := logging.Start(ctx, "coachRepo.Fail")
	defer op.End(&err)

	if _, err := p.db.ExecContext(ctx, queryMarkFailed, key, cost); err != nil {
		return fmt.Errorf("pgRepo.Fail(cost: %f): %w", cost, err)
	}

	return nil
}

func (p *pgRepo) MonthlySpend(ctx context.Context, userID string) (result domain.Spend, err error) {
	ctx, op := logging.Start(ctx, "coachRepo.MonthlySpend")
	defer op.End(&err)

	if err = p.db.GetContext(ctx, &result, querySelectMonthlySpend, userID); err != nil {
		return result, fmt.Errorf("pgRepo.MonthlySpend(userID: %s): %w", userID, err)
	}

	return result, nil
}

func (p *pgRepo) MarkStaleFailed(ctx context.Context, olderThan time.Duration) (failed int64, err error) {
	ctx, op := logging.Start(ctx, "coachRepo.MarkStaleFailed")
	defer op.End(&err)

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
