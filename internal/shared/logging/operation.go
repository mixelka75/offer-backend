package logging

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"offer-backend/internal/shared/core/domain"
)

type loggerKey struct{}
type operationKey struct{}

func WithLogger(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, loggerKey{}, logger)
}

func Logger(ctx context.Context) *slog.Logger {
	if logger, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok {
		return logger
	}

	return slog.Default()
}

type Operation struct {
	ctx     context.Context
	logger  *slog.Logger
	started time.Time
}

func Start(ctx context.Context, name string) (context.Context, Operation) {
	logger := Logger(ctx)
	if !logger.Enabled(ctx, slog.LevelDebug) {
		return ctx, Operation{}
	}

	logger = logger.With(slog.String("operation", name))
	if parent, ok := ctx.Value(operationKey{}).(string); ok {
		logger = logger.With(slog.String("parent_operation", parent))
	}

	ctx = context.WithValue(ctx, operationKey{}, name)
	op := Operation{ctx: ctx, logger: logger, started: time.Now()}
	logger.DebugContext(ctx, "operation started")

	return ctx, op
}

func (op Operation) End(err *error) {
	if op.logger == nil {
		return
	}

	duration := slog.Duration("duration", time.Since(op.started))
	if *err != nil {
		op.logger.DebugContext(op.ctx, "operation failed", duration, Error(*err))

		return
	}

	op.logger.DebugContext(op.ctx, "operation completed", duration)
}

func Error(err error) slog.Attr {
	var domainErr *domain.Error
	if errors.As(err, &domainErr) {
		return slog.String("error_kind", domainErr.Kind.Error())
	}

	var sqlErr interface{ SQLState() string }
	if errors.As(err, &sqlErr) {
		return slog.String("sqlstate", sqlErr.SQLState())
	}

	switch {
	case errors.Is(err, context.Canceled):
		return slog.String("error_kind", "context canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return slog.String("error_kind", "deadline exceeded")
	}

	for cause := errors.Unwrap(err); cause != nil; cause = errors.Unwrap(err) {
		err = cause
	}

	return slog.String("error_type", fmt.Sprintf("%T", err))
}
