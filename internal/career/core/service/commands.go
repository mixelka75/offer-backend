package service

import (
	"context"
	"strings"

	"offer-backend/internal/career/core/domain"
	"offer-backend/internal/career/core/ports"
	shareddomain "offer-backend/internal/shared/core/domain"
)

// command выбирает изменение под kind. Проверки, не зависящие от текущего состояния,
// выполняются сразу, до блокировки строки в БД.
func (s *Service) command(ctx context.Context, kind domain.CommandKind, cmd domain.Command) (ports.Mutation, error) {
	switch kind {
	case domain.CommandProfile:
		return applyProfile(cmd.Profile)
	case domain.CommandResume:
		return applyResume(cmd.Resume)
	case domain.CommandJob:
		return applyJob(cmd.Job)
	case domain.CommandApplication:
		return s.applyApplication(ctx, cmd.Application)
	case domain.CommandStep:
		return applyStep(cmd.Step)
	case domain.CommandLegacy:
		return applyLegacy(cmd.Legacy), nil
	default:
		return nil, domain.ErrUnknownCommand
	}
}

func applyProfile(profile *domain.Profile) (ports.Mutation, error) {
	if profile == nil {
		return nil, domain.ErrNoProfile
	}

	if sizeOf(profile) > domain.MaxProfileBytes {
		return nil, domain.ErrProfileTooLarge
	}

	return func(st *domain.State) error {
		st.Profile = *profile

		return nil
	}, nil
}

// applyResume всегда добавляет новую версию: старые версии неизменяемы, на них ссылаются отклики и отчёты.
// Клиент присылает версию, от которой редактировал; если она уже не последняя — конфликт.
func applyResume(resume *domain.Resume) (ports.Mutation, error) {
	if resume == nil || strings.TrimSpace(resume.Title) == "" {
		return nil, domain.ErrNoResumeTitle
	}

	if sizeOf(resume) > domain.MaxResumeBytes {
		return nil, domain.ErrResumeTooLarge
	}

	return func(st *domain.State) error {
		v := *resume

		latest := 0
		for _, old := range st.Resumes {
			if old.ID == v.ID && old.Version > latest {
				latest = old.Version
			}
		}

		if v.Version != latest {
			return domain.ErrRevisionConflict
		}

		if latest == 0 {
			v.ID = shareddomain.NewID()
		}

		v.Version = latest + 1
		st.Resumes = append(st.Resumes, v)

		return nil
	}, nil
}

func applyJob(job *domain.Job) (ports.Mutation, error) {
	if job == nil || strings.TrimSpace(job.Title) == "" || strings.TrimSpace(job.Description) == "" {
		return nil, domain.ErrJobIncomplete
	}

	if sizeOf(job) > domain.MaxJobBytes {
		return nil, domain.ErrJobTooLarge
	}

	if job.URL != "" && !strings.HasPrefix(job.URL, "https://") && !strings.HasPrefix(job.URL, "http://") {
		return nil, domain.ErrJobURL
	}

	return func(st *domain.State) error {
		j := *job
		// Пользовательская вакансия никогда не учебная, ID выдаёт сервер.
		j.Educational = false
		j.ID = shareddomain.NewID()
		st.Jobs = append(st.Jobs, j)

		return nil
	}, nil
}

func (s *Service) applyApplication(ctx context.Context, application *domain.Application) (ports.Mutation, error) {
	if application == nil {
		return nil, domain.ErrNoApplication
	}

	if err := application.ValidateStage(); err != nil {
		return nil, err
	}

	return func(st *domain.State) error {
		a := *application

		if _, err := s.FindJob(ctx, *st, a.JobID); err != nil {
			return err
		}

		if _, err := st.FindResume(a.ResumeID, a.ResumeVersion); err != nil {
			return err
		}

		for i, old := range st.Applications {
			if old.ID == a.ID {
				st.Applications[i] = a

				return nil
			}
		}

		a.ID = shareddomain.NewID()
		st.Applications = append(st.Applications, a)

		return nil
	}, nil
}

// applyStep переключает отметку шага: повторная команда снимает её.
func applyStep(step string) (ports.Mutation, error) {
	if step == "" {
		return nil, domain.ErrNoStep
	}

	return func(st *domain.State) error {
		for i, x := range st.CompletedSteps {
			if x == step {
				st.CompletedSteps = append(st.CompletedSteps[:i], st.CompletedSteps[i+1:]...)

				return nil
			}
		}

		st.CompletedSteps = append(st.CompletedSteps, step)

		return nil
	}, nil
}

// applyLegacy — однократный перенос данных, сохранённых приложением локально до появления сервера.
func applyLegacy(legacy *domain.State) ports.Mutation {
	return func(st *domain.State) error {
		if st.LegacyImported || legacy == nil {
			return domain.ErrLegacyImported
		}

		st.LegacyImported = true

		if st.Profile == (domain.Profile{}) {
			st.Profile = legacy.Profile
		}

		for _, v := range legacy.Resumes {
			v.ID = shareddomain.NewID()
			v.Version = 1
			st.Resumes = append(st.Resumes, v)
		}

		for _, j := range legacy.Jobs {
			if !j.Educational {
				j.ID = shareddomain.NewID()
				st.Jobs = append(st.Jobs, j)
			}
		}

		return nil
	}
}
