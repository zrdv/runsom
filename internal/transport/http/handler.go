package httptransport

import (
	"context"
	"io"
	"log/slog"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

type ActivitySubmitter interface {
	Execute(context.Context, domain.Activity) (application.ActivityReceipt, error)
}

type ActivityGetter interface {
	Execute(context.Context, uuid.UUID) (application.ActivityDetails, error)
}

type Handler struct {
	submitActivity ActivitySubmitter
	getActivity    ActivityGetter
	logger         *slog.Logger
}

func NewHandler(submitActivity ActivitySubmitter, getActivity ActivityGetter, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Handler{
		submitActivity: submitActivity,
		getActivity:    getActivity,
		logger:         logger,
	}
}
