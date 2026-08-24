package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
)

type fakePayoutQueue struct {
	activityID uuid.UUID
	err        error
	called     bool
}

func (f *fakePayoutQueue) FindNextProcessablePayout(context.Context) (uuid.UUID, error) {
	f.called = true
	return f.activityID, f.err
}

type fakePayoutProcessor struct {
	err        error
	activityID uuid.UUID
	called     bool
}

func (f *fakePayoutProcessor) Execute(_ context.Context, activityID uuid.UUID) error {
	f.called = true
	f.activityID = activityID
	return f.err
}

type sequencePayoutQueue struct {
	activityIDs []uuid.UUID
	calls       int
}

func (f *sequencePayoutQueue) FindNextProcessablePayout(context.Context) (uuid.UUID, error) {
	f.calls++
	if len(f.activityIDs) == 0 {
		return uuid.Nil, application.ErrNoPayoutsToProcess
	}

	activityID := f.activityIDs[0]
	f.activityIDs = f.activityIDs[1:]
	return activityID, nil
}

type recordingPayoutProcessor struct {
	activityIDs []uuid.UUID
	after       func()
}

func (f *recordingPayoutProcessor) Execute(_ context.Context, activityID uuid.UUID) error {
	f.activityIDs = append(f.activityIDs, activityID)
	if f.after != nil {
		f.after()
	}
	return nil
}

type notifyingEmptyPayoutQueue struct {
	called chan struct{}
	calls  int
}

func (f *notifyingEmptyPayoutQueue) FindNextProcessablePayout(context.Context) (uuid.UUID, error) {
	f.calls++
	select {
	case f.called <- struct{}{}:
	default:
	}
	return uuid.Nil, application.ErrNoPayoutsToProcess
}

func TestPayoutWorkerProcessNext(t *testing.T) {
	activityID := uuid.New()
	queue := &fakePayoutQueue{activityID: activityID}
	processor := &fakePayoutProcessor{}
	worker := NewPayoutWorker(queue, processor)

	processed, err := worker.ProcessNext(context.Background())

	if err != nil {
		t.Fatalf("ProcessNext() error = %v, want nil", err)
	}
	if !processed {
		t.Error("ProcessNext() processed = false, want true")
	}
	if !queue.called || !processor.called {
		t.Fatalf("calls: queue=%t processor=%t, want both", queue.called, processor.called)
	}
	if processor.activityID != activityID {
		t.Errorf("Execute() activity ID = %s, want %s", processor.activityID, activityID)
	}
}

func TestPayoutWorkerProcessNextEmptyQueue(t *testing.T) {
	queue := &fakePayoutQueue{err: application.ErrNoPayoutsToProcess}
	processor := &fakePayoutProcessor{}
	worker := NewPayoutWorker(queue, processor)

	processed, err := worker.ProcessNext(context.Background())

	if err != nil {
		t.Fatalf("ProcessNext() error = %v, want nil", err)
	}
	if processed {
		t.Error("ProcessNext() processed = true, want false")
	}
	if processor.called {
		t.Error("Execute() was called for an empty queue")
	}
}

func TestPayoutWorkerProcessNextQueueError(t *testing.T) {
	wantErr := errors.New("queue failed")
	processor := &fakePayoutProcessor{}
	worker := NewPayoutWorker(&fakePayoutQueue{err: wantErr}, processor)

	processed, err := worker.ProcessNext(context.Background())

	if !errors.Is(err, wantErr) {
		t.Errorf("ProcessNext() error = %v, want queue error", err)
	}
	if processed {
		t.Error("ProcessNext() processed = true, want false")
	}
	if processor.called {
		t.Error("Execute() was called after a queue error")
	}
}

func TestPayoutWorkerProcessNextProcessorError(t *testing.T) {
	wantErr := errors.New("processor failed")
	processor := &fakePayoutProcessor{err: wantErr}
	worker := NewPayoutWorker(&fakePayoutQueue{activityID: uuid.New()}, processor)

	processed, err := worker.ProcessNext(context.Background())

	if !errors.Is(err, wantErr) {
		t.Errorf("ProcessNext() error = %v, want processor error", err)
	}
	if processed {
		t.Error("ProcessNext() processed = true, want false")
	}
}

func TestPayoutWorkerAcceptsSafelyScheduledRetry(t *testing.T) {
	providerErr := errors.New("provider timeout")
	processorErr := errors.Join(application.ErrPayoutRetryScheduled, providerErr)
	worker := NewPayoutWorker(
		&fakePayoutQueue{activityID: uuid.New()},
		&fakePayoutProcessor{err: processorErr},
	)

	processed, err := worker.ProcessNext(context.Background())

	if err != nil {
		t.Fatalf("ProcessNext() error = %v, want nil after safely scheduled retry", err)
	}
	if !processed {
		t.Error("ProcessNext() processed = false, want true")
	}
}

func TestPayoutWorkerRunProcessesQueueWithoutWaiting(t *testing.T) {
	firstActivityID := uuid.New()
	secondActivityID := uuid.New()
	queue := &sequencePayoutQueue{activityIDs: []uuid.UUID{firstActivityID, secondActivityID}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	processor := &recordingPayoutProcessor{}
	processor.after = func() {
		if len(processor.activityIDs) == 2 {
			cancel()
		}
	}
	worker := NewPayoutWorker(queue, processor)
	worker.pollInterval = time.Hour

	if err := worker.Run(ctx); err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if queue.calls != 2 {
		t.Errorf("queue calls = %d, want 2", queue.calls)
	}
	if len(processor.activityIDs) != 2 || processor.activityIDs[0] != firstActivityID || processor.activityIDs[1] != secondActivityID {
		t.Errorf("processed activities = %v, want [%s %s]", processor.activityIDs, firstActivityID, secondActivityID)
	}
}

func TestPayoutWorkerRunPollsEmptyQueueAndStops(t *testing.T) {
	queue := &notifyingEmptyPayoutQueue{called: make(chan struct{}, 2)}
	worker := NewPayoutWorker(queue, &fakePayoutProcessor{})
	worker.pollInterval = time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- worker.Run(ctx)
	}()

	for range 2 {
		select {
		case <-queue.called:
		case <-time.After(time.Second):
			cancel()
			t.Fatal("worker did not poll the empty queue again")
		}
	}
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run() error = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run() did not stop after context cancellation")
	}
	if queue.calls < 2 {
		t.Errorf("queue calls = %d, want at least 2", queue.calls)
	}
}

func TestPayoutWorkerRunReturnsUnsafeError(t *testing.T) {
	wantErr := errors.New("database unavailable")
	worker := NewPayoutWorker(&fakePayoutQueue{activityID: uuid.New()}, &fakePayoutProcessor{err: wantErr})

	err := worker.Run(context.Background())

	if !errors.Is(err, wantErr) {
		t.Errorf("Run() error = %v, want processor error", err)
	}
}
