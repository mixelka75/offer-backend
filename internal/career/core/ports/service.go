package ports

import (
	"context"

	"offer-backend/internal/career/core/domain"
)

type Service interface {
	// GetState — состояние текущего пользователя (берётся из Principal в ctx).
	GetState(ctx context.Context) (domain.State, error)
	ExecuteCommand(ctx context.Context, kind domain.CommandKind, cmd domain.Command) (domain.State, error)
	// FindJob ищет вакансию сначала среди сохранённых пользователем, затем в учебном каталоге.
	FindJob(ctx context.Context, state domain.State, id string) (domain.Job, error)
}

// Mutation меняет состояние в памяти. Вернула ошибку — ничего не сохраняется.
type Mutation func(state *domain.State) error

type PGRepository interface {
	GetState(ctx context.Context, userID string) (domain.State, error)
	// UpdateState в одной транзакции: SELECT ... FOR UPDATE, сверка revision (иначе ErrRevisionConflict),
	// проверка, что нет pending-запроса ИИ (иначе ErrAIPending), вызов mutate, сохранение с revision+1.
	UpdateState(ctx context.Context, userID string, revision int, mutate Mutation) (domain.State, error)
}
