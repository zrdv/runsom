package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
)

const defaultPollInterval = time.Second

type ActivityQueue interface {
	FindNextProcessingActivityID(context.Context) (uuid.UUID, error)
}

type ActivityProcessor interface {
	Execute(context.Context, uuid.UUID) error
}

type ActivityWorker struct {
	queue        ActivityQueue
	processor    ActivityProcessor
	pollInterval time.Duration
}

func NewActivityWorker(queue ActivityQueue, processor ActivityProcessor) ActivityWorker {
	return ActivityWorker{
		queue:        queue,
		processor:    processor,
		pollInterval: defaultPollInterval,
	}
}

func (w *ActivityWorker) ProcessNext(ctx context.Context) (bool, error) {
	activityID, err := w.queue.FindNextProcessingActivityID(ctx)
	if errors.Is(err, application.ErrNoActivitiesToProcess) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("find next activity: %w", err)
	}

	if err := w.processor.Execute(ctx, activityID); err != nil {
		return false, fmt.Errorf("process activity %s: %w", activityID, err)
	}

	return true, nil
}

func (w *ActivityWorker) Run(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return nil
		}

		processed, err := w.ProcessNext(ctx)
		if err != nil {
			return fmt.Errorf("run activity worker: %w", err)
		}

		if processed {
			continue
		}

		if !waitForNextPoll(ctx, w.pollInterval) {
			return nil
		}
	}
}

func waitForNextPoll(ctx context.Context, interval time.Duration) bool {
	timer := time.NewTimer(interval)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
