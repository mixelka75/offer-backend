package service

import (
	"context"

	iamports "offer-backend/internal/iam/core/ports"
	"offer-backend/internal/resumeimport/core/domain"
	"offer-backend/internal/resumeimport/core/ports"
)

// Одновременно обрабатывается не больше двух документов: LibreOffice тяжёлый.
const maxConcurrentImports = 2

type Service struct {
	extractor ports.TextExtractor
	// iam даёт общий ограничитель частоты (Allow), как в legacy "import:"+uid, 30 за 15 минут.
	iam    iamports.Service
	limits domain.Limits
	slots  chan struct{}
}

func New(extractor ports.TextExtractor, iam iamports.Service, limits domain.Limits) ports.Service {
	return &Service{extractor: extractor, iam: iam, limits: limits, slots: make(chan struct{}, maxConcurrentImports)}
}

// Import
// TODO: RequirePrincipal → s.iam.Allow("import:"+userID, 30) → занять s.slots →
// s.extractor.Extract → DraftFromText (перенести из legacy/offer/import.go:228-274 в draft.go этого пакета).
func (s *Service) Import(_ context.Context, _ domain.ImportReq) (domain.ImportResult, error) {
	return domain.ImportResult{}, domain.ErrNotPortedYet
}
