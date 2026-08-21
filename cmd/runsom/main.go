package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/storage/postgres"
	httptransport "github.com/zrdv/runsom/internal/transport/http"
)

func main() {
	ctx := context.Background()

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

	handler := httptransport.NewHandler(submitActivity, getActivity)
	server := &http.Server{
		Addr:              ":8080",
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Println("HTTP server listening on :8080")
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
