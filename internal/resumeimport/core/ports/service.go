package ports

import (
	"context"

	"offer-backend/internal/resumeimport/core/domain"
)

type Service interface {
	Import(ctx context.Context, req domain.ImportReq) (domain.ImportResult, error)
}

type TextExtractor interface {
	Extract(ctx context.Context, fileName string, content []byte) (string, error)
}
