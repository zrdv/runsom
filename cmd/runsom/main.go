package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/config"
	"github.com/zrdv/runsom/internal/observability"
	"github.com/zrdv/runsom/internal/provider/yoomoney"
	"github.com/zrdv/runsom/internal/storage/postgres"
	httptransport "github.com/zrdv/runsom/internal/transport/http"
	"github.com/zrdv/runsom/internal/worker"
)

func main() {
	logLevel, err := config.LoadLogLevel()
	if err != nil {
		logger := observability.NewJSONLogger(os.Stdout, slog.LevelInfo)
		logger.Error("load logging configuration", "error", err)
		os.Exit(1)
	}
	logger := observability.NewJSONLogger(os.Stdout, logLevel)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	databaseURL, err := config.LoadDatabaseURL()
	if err != nil {
		logger.Error("startup failed", "component", "database_config", "error", err)
		os.Exit(1)
	}

	apiBearerToken, err := config.LoadAPIBearerToken()
	if err != nil {
		logger.Error("startup failed", "component", "api_auth_config", "error", err)
		os.Exit(1)
	}

	yooMoneyConfig, err := config.LoadYooMoney()
	if err != nil {
		logger.Error("startup failed", "component", "yoomoney_config", "error", err)
		os.Exit(1)
	}

	yooMoneyClient, err := yoomoney.NewClient(
		&http.Client{Timeout: 35 * time.Second},
		yooMoneyConfig.AccessToken,
		yooMoneyConfig.TargetAccount,
	)
	if err != nil {
		logger.Error("startup failed", "component", "yoomoney_client", "error", err)
		os.Exit(1)
	}

	pool, err := postgres.Open(ctx, databaseURL)
	if err != nil {
		logger.Error("startup failed", "component", "postgres", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	logger.Info("postgres connected")

	activityStore := postgres.NewActivityStore(pool)
	submitActivity := application.NewSubmitActivity(activityStore)
	getActivity := application.NewGetActivity(activityStore)
	listActivities := application.NewListActivities(activityStore)
	getWalletBalance := application.NewGetWalletBalance(yooMoneyClient)

	processActivity := application.NewProcessActivity(activityStore, logger)
	activityWorker := worker.NewActivityWorker(activityStore, processActivity)
	processPayout := application.NewProcessPayout(activityStore, yooMoneyClient, logger)
	payoutWorker := worker.NewPayoutWorker(activityStore, processPayout)

	handler := httptransport.NewHandler(submitActivity, getActivity, logger, httptransport.WithAPIBearerToken(apiBearerToken), httptransport.WithReadinessChecker(pool), httptransport.WithActivityLister(listActivities), httptransport.WithWalletBalanceGetter(getWalletBalance))
	server := &http.Server{
		Addr:              ":8080",
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	workersDone := make(chan struct{}, 2)
	startWorker(ctx, stop, workersDone, logger, "activity", activityWorker.Run)
	startWorker(ctx, stop, workersDone, logger, "payout", payoutWorker.Run)

	shutdownDone := make(chan struct{})

	go func() {
		defer close(shutdownDone)

		<-ctx.Done()

		logger.Info("http server shutting down")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("http server shutdown failed", "error", err)
		}
	}()

	logger.Info("http server started", "address", server.Addr)
	serverErr := server.ListenAndServe()

	stop()
	<-workersDone
	<-workersDone
	<-shutdownDone

	if serverErr != nil && !errors.Is(serverErr, http.ErrServerClosed) {
		logger.Error("http server stopped with error", "error", serverErr)
	}

	logger.Info("runsom stopped")
}

func startWorker(ctx context.Context, stop context.CancelFunc, done chan<- struct{}, logger *slog.Logger, name string, run func(context.Context) error) {
	go func() {
		defer func() { done <- struct{}{} }()
		workerLogger := logger.With("worker", name)

		workerLogger.InfoContext(ctx, "worker started")

		if err := run(ctx); err != nil {
			workerLogger.ErrorContext(ctx, "worker stopped with error", "error", err)
			stop()
		}

		workerLogger.InfoContext(ctx, "worker stopped")
	}()
}
