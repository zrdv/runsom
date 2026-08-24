package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
)

// PayoutQueue находит следующую выплату, для которой уже наступило время обработки.
type PayoutQueue interface {
	FindNextProcessablePayout(context.Context) (uuid.UUID, error)
}

// PayoutProcessor выполняет один допустимый внешний шаг выплаты.
type PayoutProcessor interface {
	Execute(context.Context, uuid.UUID) error
}

// PayoutWorker последовательно обрабатывает очередь выплат из PostgreSQL.
// Он не знает о протоколе ЮMoney и не принимает платёжных решений.
type PayoutWorker struct {
	queue        PayoutQueue
	processor    PayoutProcessor
	pollInterval time.Duration
}

func NewPayoutWorker(queue PayoutQueue, processor PayoutProcessor) PayoutWorker {
	return PayoutWorker{
		queue:        queue,
		processor:    processor,
		pollInterval: defaultPollInterval,
	}
}

// ProcessNext обрабатывает не более одной готовой выплаты.
// Возвращаемое значение processed сообщает, была ли найдена выплата.
func (w *PayoutWorker) ProcessNext(ctx context.Context) (bool, error) {
	activityID, err := w.queue.FindNextProcessablePayout(ctx)
	if errors.Is(err, application.ErrNoPayoutsToProcess) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("find next payout: %w", err)
	}

	err = w.processor.Execute(ctx, activityID)
	if errors.Is(err, application.ErrPayoutRetryScheduled) {
		// Временная ошибка провайдера уже сохранена как отложенная попытка.
		// Останавливать worker или немедленно повторять тот же запрос не нужно.
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("process payout for activity %s: %w", activityID, err)
	}

	return true, nil
}

func (w *PayoutWorker) Run(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return nil
		}

		processed, err := w.ProcessNext(ctx)
		if err != nil {
			return fmt.Errorf("run payout worker: %w", err)
		}

		if processed {
			continue
		}

		if !waitForNextPoll(ctx, w.pollInterval) {
			return nil
		}
	}
}
