package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestStartWorkerStopsProcessAfterWorkerError(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	done := make(chan struct{}, 1)
	wantErr := errors.New("worker failed")

	startWorker(ctx, stop, done, "test", func(context.Context) error {
		return wantErr
	})

	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("worker error did not stop process context")
	}

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not report completion")
	}
}

func TestStartWorkerReportsCleanCompletionWithoutStoppingProcess(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	done := make(chan struct{}, 1)

	startWorker(ctx, stop, done, "test", func(context.Context) error {
		return nil
	})

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not report completion")
	}

	if ctx.Err() != nil {
		t.Errorf("process context error = %v, want active context", ctx.Err())
	}
}
