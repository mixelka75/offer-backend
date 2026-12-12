package service

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	iamports "offer-backend/internal/iam/core/ports"
	"offer-backend/internal/resumeimport/core/domain"
	"offer-backend/internal/resumeimport/core/ports"
	shareddomain "offer-backend/internal/shared/core/domain"
	"offer-backend/internal/shared/logging"
)

const maxConcurrentImports = 2

type Service struct {
	extractor ports.TextExtractor
	iam       iamports.Service
	limits    domain.Limits
	slots     chan struct{}
}

func New(extractor ports.TextExtractor, iam iamports.Service, limits domain.Limits) ports.Service {
	return &Service{extractor: extractor, iam: iam, limits: limits, slots: make(chan struct{}, maxConcurrentImports)}
}

func (s *Service) Import(ctx context.Context, req domain.ImportReq) (result domain.ImportResult, err error) {
	ctx, op := logging.Start(ctx, "resumeimportService.Import")
	defer op.End(&err)

	principal, err := shareddomain.RequirePrincipal(ctx)
	if err != nil {
		return result, err
	}

	allowed, err := s.iam.Allow(ctx, "import:"+principal.UserID, domain.ImportsPer15Min)
	if err != nil {
		return result, fmt.Errorf("importService.Import.Allow(userID: %s): %w", principal.UserID, err)
	}

	if !allowed {
		return result, domain.ErrTooManyImports
	}

	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return result, domain.ErrImportBusy
	}

	ctx, cancel := context.WithTimeout(ctx, s.limits.Timeout)
	defer cancel()

	text, err := s.extractor.Extract(ctx, req.FileName, req.Content)
	if err != nil {
		return result, fmt.Errorf("importService.Import.Extract(userID: %s): %w", principal.UserID, err)
	}

	text = strings.TrimSpace(text)
	if text == "" {
		return result, domain.ErrNoText
	}

	if len(text) > s.limits.MaxTextBytes {
		return result, domain.ErrTooMuchText
	}

	title := strings.TrimSuffix(filepath.Base(req.FileName), filepath.Ext(req.FileName))

	return domain.ImportResult{Text: text, Resume: DraftFromText(title, text), NeedsConfirmation: true}, nil
}
