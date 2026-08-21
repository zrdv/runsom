package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/storage/postgres"
	httptransport "github.com/zrdv/runsom/internal/transport/http"
	"github.com/zrdv/runsom/internal/worker"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	pool, err := postgres.Open(ctx, databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	log.Println("connected to PostgreSQL")

	activityStore := postgres.NewActivityStore(pool)
	submitActivity := application.NewSubmitActivity(activityStore)
	getActivity := application.NewGetActivity(activityStore)

	processActivity := application.NewProcessActivity(activityStore)
	activityWorker := worker.NewActivityWorker(activityStore, processActivity)

	handler := httptransport.NewHandler(submitActivity, getActivity)
	server := &http.Server{
		Addr:              ":8080",
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	workerDone := make(chan struct{})

	go func() {
		defer close(workerDone)

		log.Println("activity worker started")

		if err := activityWorker.Run(ctx); err != nil {
			log.Printf("activity worker stopped with error: %v", err)
			stop()
		}

		log.Println("activity worker stopped")
	}()

	shutdownDone := make(chan struct{})

	go func() {
		defer close(shutdownDone)

		<-ctx.Done()

		log.Println("shutting down HTTP server")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown HTTP server: %v", err)
		}
	}()

	log.Println("HTTP server listening on :8080")
	serverErr := server.ListenAndServe()

	stop()
	<-workerDone
	<-shutdownDone

	if serverErr != nil && !errors.Is(serverErr, http.ErrServerClosed) {
		log.Printf("HTTP server stopped with error: %v", serverErr)
	}

	log.Println("Runsom stopped")
}
