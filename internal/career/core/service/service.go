package service

import (
	"context"

	"offer-backend/internal/career/core/domain"
	"offer-backend/internal/career/core/ports"
	catalogports "offer-backend/internal/catalog/core/ports"
)

type Service struct {
	pgRepo ports.PGRepository
	// catalog нужен, чтобы отклик мог ссылаться на учебную вакансию каталога (см. legacy findJob).
	catalog catalogports.Service
}

func New(pgRepo ports.PGRepository, catalog catalogports.Service) ports.Service {
	return &Service{pgRepo: pgRepo, catalog: catalog}
}

// GetState
// TODO: взять userID через shareddomain.RequirePrincipal(ctx), прочитать s.pgRepo.GetState,
// вызвать state.Normalize(). Старая версия: legacy/offer/http.go:72 и legacy/offer/db.go:95.
func (s *Service) GetState(_ context.Context) (domain.State, error) {
	return domain.State{}, domain.ErrNotPortedYet
}

// ExecuteCommand
// TODO: перенести switch из legacy/offer/http.go:230-354. Предлагаемое разбиение:
// каждой CommandKind своя функция apply<Kind>(state, cmd) error в этом пакете, а
// ExecuteCommand только выбирает её и передаёт в s.pgRepo.UpdateState как Mutation.
// Не забыть проверку размера состояния (domain.MaxStateBytes) и Application.ValidateStage.
func (s *Service) ExecuteCommand(_ context.Context, _ domain.CommandKind, _ domain.Command) (domain.State, error) {
	return domain.State{}, domain.ErrNotPortedYet
}
