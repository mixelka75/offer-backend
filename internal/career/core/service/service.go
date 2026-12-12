package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"offer-backend/internal/career/core/domain"
	"offer-backend/internal/career/core/ports"
	catalogdomain "offer-backend/internal/catalog/core/domain"
	catalogports "offer-backend/internal/catalog/core/ports"
	shareddomain "offer-backend/internal/shared/core/domain"
	"offer-backend/internal/shared/logging"
)

type Service struct {
	pgRepo  ports.PGRepository
	catalog catalogports.Service
}

func New(pgRepo ports.PGRepository, catalog catalogports.Service) ports.Service {
	return &Service{pgRepo: pgRepo, catalog: catalog}
}

func (s *Service) GetState(ctx context.Context) (state domain.State, err error) {
	ctx, op := logging.Start(ctx, "careerService.GetState")
	defer op.End(&err)

	principal, err := shareddomain.RequirePrincipal(ctx)
	if err != nil {
		return state, err
	}

	state, err = s.pgRepo.GetState(ctx, principal.UserID)
	if err != nil {
		return state, fmt.Errorf("careerService.GetState(userID: %s): %w", principal.UserID, err)
	}

	return state, nil
}

func (s *Service) ExecuteCommand(
	ctx context.Context,
	kind domain.CommandKind,
	cmd domain.Command,
) (state domain.State, err error) {
	ctx, op := logging.Start(ctx, "careerService.ExecuteCommand")
	defer op.End(&err)

	principal, err := shareddomain.RequirePrincipal(ctx)
	if err != nil {
		return state, err
	}

	apply, err := s.command(ctx, kind, cmd)
	if err != nil {
		return state, err
	}

	state, err = s.pgRepo.UpdateState(ctx, principal.UserID, cmd.Revision, func(st *domain.State) error {
		if err := apply(st); err != nil {
			return err
		}

		if sizeOf(st) > domain.MaxStateBytes {
			return domain.ErrStateTooLarge
		}

		return nil
	})
	if err != nil {
		return state, fmt.Errorf("careerService.ExecuteCommand(userID: %s, kind: %s): %w", principal.UserID, kind, err)
	}

	return state, nil
}

func (s *Service) FindJob(ctx context.Context, state domain.State, id string) (job domain.Job, err error) {
	ctx, op := logging.Start(ctx, "careerService.FindJob")
	defer op.End(&err)

	for _, j := range state.Jobs {
		if j.ID == id {
			return j, nil
		}
	}

	catalogJob, err := s.catalog.GetJob(ctx, id)
	if errors.Is(err, shareddomain.ErrNotFound) {
		return job, domain.ErrJobNotFound
	}

	if err != nil {
		return job, fmt.Errorf("careerService.FindJob(id: %s): %w", id, err)
	}

	return jobFromCatalog(catalogJob), nil
}

func jobFromCatalog(j catalogdomain.Job) domain.Job {
	return domain.Job{
		ID:           j.ID,
		Direction:    j.Direction,
		Title:        j.Title,
		Company:      j.Company,
		Description:  j.Description,
		Requirements: append([]string(nil), j.Requirements...),
		Experience:   j.Experience,
		Format:       j.Format,
		Salary:       j.Salary,
		URL:          j.URL,
		Educational:  j.Educational,
	}
}

func sizeOf(v any) int {
	b, _ := json.Marshal(v)

	return len(b)
}
