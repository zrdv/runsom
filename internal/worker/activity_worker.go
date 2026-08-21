package worker

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
)

type ActivityQueue interface {
	FindNextProcessingActivityID(context.Context) (uuid.UUID, error)
}

type ActivityProcessor interface {
	Execute(context.Context, uuid.UUID) error
}

type ActivityWorker struct {
	queue     ActivityQueue
	processor ActivityProcessor
}

func NewActivityWorker(queue ActivityQueue, processor ActivityProcessor) ActivityWorker {
	return ActivityWorker{
		queue:     queue,
		processor: processor,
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
