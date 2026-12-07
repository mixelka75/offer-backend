package ports

import (
	"context"

	"offer-backend/internal/career/core/domain"
)

type Service interface {
	GetState(ctx context.Context) (domain.State, error)
	ExecuteCommand(ctx context.Context, kind domain.CommandKind, cmd domain.Command) (domain.State, error)
	FindJob(ctx context.Context, state domain.State, id string) (domain.Job, error)
}

type Mutation func(state *domain.State) error

type PGRepository interface {
	GetState(ctx context.Context, userID string) (domain.State, error)
	UpdateState(ctx context.Context, userID string, revision int, mutate Mutation) (domain.State, error)
}
