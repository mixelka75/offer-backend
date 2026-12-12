package http

import (
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"

	"offer-backend/internal/iam/core/domain"
	"offer-backend/internal/iam/core/ports"
	"offer-backend/internal/shared/adapters/driving/httpx"
	shareddomain "offer-backend/internal/shared/core/domain"
	"offer-backend/internal/shared/logging"
)

type Handler struct {
	svc ports.Service
}

func NewHandler(svc ports.Service) *Handler {
	return &Handler{svc: svc}
}

type okResponse struct {
	OK bool `json:"ok"`
}

func (h *Handler) SignUp(c fiber.Ctx) (err error) {
	ctx, op := logging.Start(c.Context(), "iamHandler.SignUp")
	defer op.End(&err)

	var req domain.Credentials
	if err := httpx.ValidateBody(c, &req); err != nil {
		return err
	}

	req.ClientIP = c.IP()

	result, err := h.svc.SignUp(ctx, req)
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}

func (h *Handler) SignIn(c fiber.Ctx) (err error) {
	ctx, op := logging.Start(c.Context(), "iamHandler.SignIn")
	defer op.End(&err)

	var req domain.Credentials
	if err := httpx.ValidateBody(c, &req); err != nil {
		return err
	}

	req.ClientIP = c.IP()

	result, err := h.svc.SignIn(ctx, req)
	if err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, result)
}

func (h *Handler) SignOut(c fiber.Ctx) (err error) {
	ctx, op := logging.Start(c.Context(), "iamHandler.SignOut")
	defer op.End(&err)

	if err := h.svc.SignOut(ctx, bearerToken(c)); err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, okResponse{OK: true})
}

func (h *Handler) DeleteAccount(c fiber.Ctx) (err error) {
	ctx, op := logging.Start(c.Context(), "iamHandler.DeleteAccount")
	defer op.End(&err)

	principal, err := shareddomain.RequirePrincipal(ctx)
	if err != nil {
		return err
	}

	if err = h.svc.DeleteAccount(ctx, principal.UserID); err != nil {
		return err
	}

	return httpx.JSON(c, http.StatusOK, okResponse{OK: true})
}

func bearerToken(c fiber.Ctx) string {
	return strings.TrimPrefix(c.Get(fiber.HeaderAuthorization), "Bearer ")
}
