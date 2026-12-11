package http

import (
	"fmt"
	"io"
	"net/http"

	"github.com/gofiber/fiber/v3"

	"offer-backend/internal/resumeimport/core/domain"
	"offer-backend/internal/resumeimport/core/ports"
	"offer-backend/internal/shared/adapters/driving/httpx"
	shareddomain "offer-backend/internal/shared/core/domain"
	"offer-backend/internal/shared/logging"
)

const bytesPerMiB = 1024 * 1024

type Handler struct {
	svc          ports.Service
	maxFileBytes int64
}

func NewHandler(svc ports.Service, maxFileBytes int64) *Handler {
	return &Handler{svc: svc, maxFileBytes: maxFileBytes}
}

func (h *Handler) Import(c fiber.Ctx) (err error) {
	ctx, op := logging.Start(c.Context(), "resumeimportHandler.Import")
	defer op.End(&err)

	header, err := c.FormFile("file")
	if err != nil {
		return domain.ErrNoFile
	}

	if header.Size > h.maxFileBytes {
		return shareddomain.NewError(
			shareddomain.ErrValidation,
			fmt.Sprintf("Файл должен быть не больше %d МБ", h.maxFileBytes/bytesPerMiB),
		)
	}

	file, err := header.Open()
	if err != nil {
		return fmt.Errorf("resumeImportHandler.Import.Open: %w", err)
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(io.LimitReader(file, h.maxFileBytes+1))
	if err != nil {
		return fmt.Errorf("resumeImportHandler.Import.ReadAll: %w", err)
	}

	result, err := h.svc.Import(ctx, domain.ImportReq{FileName: header.Filename, Content: content})
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}
