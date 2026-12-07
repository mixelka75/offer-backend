package service

import (
	"context"

	careerdomain "offer-backend/internal/career/core/domain"
	"offer-backend/internal/coach/core/domain"
	shareddomain "offer-backend/internal/shared/core/domain"
)

func (s *Service) applyResult(
	ctx context.Context,
	state *careerdomain.State,
	req domain.GenerateReq,
	r *careerdomain.Report,
) error {
	normalizeReport(r)

	r.ID = shareddomain.NewID()
	r.Kind = string(req.Kind)
	r.JobID = req.JobID
	r.ResumeID = req.ResumeID
	r.ResumeVersion = req.ResumeVersion

	switch req.Kind {
	case domain.KindStart:
		return s.startSimulation(ctx, state, req, r)
	case domain.KindMessage:
		return continueSimulation(state, req, r)
	case domain.KindDiscovery, domain.KindCompare, domain.KindResume, domain.KindHint, domain.KindRejection:
		state.Reports = append(state.Reports, *r)
	}

	return nil
}

func (s *Service) startSimulation(
	ctx context.Context,
	state *careerdomain.State,
	req domain.GenerateReq,
	r *careerdomain.Report,
) error {
	job, err := s.career.FindJob(ctx, *state, req.JobID)
	if err != nil {
		return err
	}

	resume, err := state.FindResume(req.ResumeID, req.ResumeVersion)
	if err != nil {
		return err
	}

	if req.PreviousID != "" && findFinishedAttempt(*state, req.PreviousID, job.ID) == nil {
		return domain.ErrPreviousNotFound
	}

	state.Simulations = append(state.Simulations, careerdomain.Simulation{
		ID:          r.ID,
		Job:         job,
		Resume:      resume,
		CoverLetter: req.Letter,
		Messages:    []careerdomain.Message{{Role: domain.RoleHR, Text: r.Message}},
		PreviousID:  req.PreviousID,
	})

	return nil
}

func continueSimulation(state *careerdomain.State, req domain.GenerateReq, r *careerdomain.Report) error {
	sim := findSimulation(*state, req.SessionID)
	if sim == nil {
		return domain.ErrSimulationNotFound
	}

	answer := userAnswers(*sim) + 1
	if (answer < domain.MinInterviewAnswers && r.Outcome != domain.OutcomeNone) ||
		(answer >= domain.MaxInterviewAnswers && r.Outcome == domain.OutcomeNone) {
		return domain.ErrInterviewLength
	}

	sim.Messages = append(sim.Messages,
		careerdomain.Message{Role: domain.RoleUser, Text: req.Text},
		careerdomain.Message{Role: domain.RoleHR, Text: r.Message},
	)
	sim.Finished = r.Outcome != domain.OutcomeNone

	if sim.Finished {
		r.JobID = sim.Job.ID
		r.ResumeID = sim.Resume.ID
		r.ResumeVersion = sim.Resume.Version
		report := *r
		sim.Report = &report
		state.Reports = append(state.Reports, *r)
	}

	return nil
}

func normalizeReport(r *careerdomain.Report) {
	if r.Findings == nil {
		r.Findings = []careerdomain.Finding{}
	}

	if r.Steps == nil {
		r.Steps = []string{}
	}

	if r.Questions == nil {
		r.Questions = []string{}
	}

	if r.Recommendations == nil {
		r.Recommendations = []careerdomain.Recommendation{}
	}
}
