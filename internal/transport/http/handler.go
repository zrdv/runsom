package httptransport

import (
	"context"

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
}

func NewHandler(submitActivity ActivitySubmitter, getActivity ActivityGetter) *Handler {
	return &Handler{
		submitActivity: submitActivity,
		getActivity:    getActivity,
	}
}
