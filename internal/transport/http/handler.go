package httptransport

import (
	"context"
	"io"
	"log/slog"
	"time"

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

type ActivityLister interface {
	Execute(context.Context, int, int) (application.ActivityHistoryPage, error)
}

type WalletBalanceGetter interface {
	Execute(context.Context) (application.WalletBalance, error)
}

type ReadinessChecker interface {
	Ping(context.Context) error
}

type HandlerOption func(*Handler)

type Handler struct {
	submitActivity   ActivitySubmitter
	getActivity      ActivityGetter
	listActivities   ActivityLister
	getWalletBalance WalletBalanceGetter
	logger           *slog.Logger
	apiBearerToken   string
	readiness        ReadinessChecker
}

func NewHandler(submitActivity ActivitySubmitter, getActivity ActivityGetter, logger *slog.Logger, options ...HandlerOption) *Handler {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	handler := &Handler{
		submitActivity: submitActivity,
		getActivity:    getActivity,
		logger:         logger,
	}
	for _, option := range options {
		option(handler)
	}
	return handler
}

// WithAPIBearerToken закрывает все маршруты /api/v1 одним общим токеном.
func WithAPIBearerToken(token string) HandlerOption {
	return func(handler *Handler) {
		handler.apiBearerToken = token
	}
}

// WithReadinessChecker подключает проверку доступности PostgreSQL для /ready.
func WithReadinessChecker(readiness ReadinessChecker) HandlerOption {
	return func(handler *Handler) {
		handler.readiness = readiness
	}
}

// WithActivityLister подключает сценарий чтения постраничной истории.
func WithActivityLister(listActivities ActivityLister) HandlerOption {
	return func(handler *Handler) {
		handler.listActivities = listActivities
	}
}

// WithWalletBalanceGetter подключает сценарий чтения баланса StorageWallet.
func WithWalletBalanceGetter(getWalletBalance WalletBalanceGetter) HandlerOption {
	return func(handler *Handler) {
		handler.getWalletBalance = getWalletBalance
	}
}

const readinessTimeout = time.Second
