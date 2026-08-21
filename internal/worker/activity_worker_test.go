package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/zrdv/runsom/internal/application"
)

type fakeActivityQueue struct {
	activityID uuid.UUID
	err        error
	called     bool
}

func (f *fakeActivityQueue) FindNextProcessingActivityID(context.Context) (uuid.UUID, error) {
	f.called = true
	return f.activityID, f.err
}

type fakeActivityProcessor struct {
	err        error
	activityID uuid.UUID
	called     bool
}

type sequenceActivityQueue struct {
	activityIDs []uuid.UUID
	calls       int
}

func (f *sequenceActivityQueue) FindNextProcessingActivityID(context.Context) (uuid.UUID, error) {
	f.calls++
	if len(f.activityIDs) == 0 {
		return uuid.Nil, application.ErrNoActivitiesToProcess
	}

	activityID := f.activityIDs[0]
	f.activityIDs = f.activityIDs[1:]
	return activityID, nil
}

type recordingActivityProcessor struct {
	activityIDs []uuid.UUID
	after       func()
}

func (f *recordingActivityProcessor) Execute(_ context.Context, activityID uuid.UUID) error {
	f.activityIDs = append(f.activityIDs, activityID)
	if f.after != nil {
		f.after()
	}
	return nil
}

type notifyingEmptyQueue struct {
	called chan struct{}
	calls  int
}

func (f *notifyingEmptyQueue) FindNextProcessingActivityID(context.Context) (uuid.UUID, error) {
	f.calls++
	select {
	case f.called <- struct{}{}:
	default:
	}
	return uuid.Nil, application.ErrNoActivitiesToProcess
}

func (f *fakeActivityProcessor) Execute(_ context.Context, activityID uuid.UUID) error {
	f.called = true
	f.activityID = activityID
	return f.err
}

func TestActivityWorkerProcessNext(t *testing.T) {
	activityID := uuid.New()
	queue := &fakeActivityQueue{activityID: activityID}
	processor := &fakeActivityProcessor{}
	worker := NewActivityWorker(queue, processor)

	processed, err := worker.ProcessNext(context.Background())

	if err != nil {
		t.Fatalf("ProcessNext() error = %v, want nil", err)
	}
	if !processed {
		t.Error("ProcessNext() processed = false, want true")
	}
	if !queue.called {
		t.Error("FindNextProcessingActivityID() was not called")
	}
	if !processor.called {
		t.Fatal("Execute() was not called")
	}
	if processor.activityID != activityID {
		t.Errorf("Execute() activity ID = %s, want %s", processor.activityID, activityID)
	}
}

func TestActivityWorkerProcessNextEmptyQueue(t *testing.T) {
	queue := &fakeActivityQueue{err: application.ErrNoActivitiesToProcess}
	processor := &fakeActivityProcessor{}
	worker := NewActivityWorker(queue, processor)

	processed, err := worker.ProcessNext(context.Background())

	if err != nil {
		t.Fatalf("ProcessNext() error = %v, want nil", err)
	}
	if processed {
		t.Error("ProcessNext() processed = true, want false")
	}
	if !queue.called {
		t.Error("FindNextProcessingActivityID() was not called")
	}
	if processor.called {
		t.Error("Execute() was called for an empty queue")
	}
}

func TestActivityWorkerProcessNextQueueError(t *testing.T) {
	wantErr := errors.New("queue failed")
	queue := &fakeActivityQueue{err: wantErr}
	processor := &fakeActivityProcessor{}
	worker := NewActivityWorker(queue, processor)

	processed, err := worker.ProcessNext(context.Background())

	if !errors.Is(err, wantErr) {
		t.Errorf("ProcessNext() error = %v, want %v", err, wantErr)
	}
	if processed {
		t.Error("ProcessNext() processed = true, want false")
	}
	if processor.called {
		t.Error("Execute() was called after a queue error")
	}
}

func TestActivityWorkerProcessNextProcessorError(t *testing.T) {
	activityID := uuid.New()
	wantErr := errors.New("processor failed")
	queue := &fakeActivityQueue{activityID: activityID}
	processor := &fakeActivityProcessor{err: wantErr}
	worker := NewActivityWorker(queue, processor)

	processed, err := worker.ProcessNext(context.Background())

	if !errors.Is(err, wantErr) {
		t.Errorf("ProcessNext() error = %v, want %v", err, wantErr)
	}
	if processed {
		t.Error("ProcessNext() processed = true, want false")
	}
	if !processor.called {
		t.Error("Execute() was not called")
	}
	if processor.activityID != activityID {
		t.Errorf("Execute() activity ID = %s, want %s", processor.activityID, activityID)
	}
}

func TestActivityWorkerRunProcessesQueuedActivitiesWithoutWaiting(t *testing.T) {
	firstActivityID := uuid.New()
	secondActivityID := uuid.New()
	queue := &sequenceActivityQueue{activityIDs: []uuid.UUID{firstActivityID, secondActivityID}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	processor := &recordingActivityProcessor{}
	processor.after = func() {
		if len(processor.activityIDs) == 2 {
			cancel()
		}
	}
	worker := NewActivityWorker(queue, processor)
	worker.pollInterval = time.Hour

	if err := worker.Run(ctx); err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if queue.calls != 2 {
		t.Errorf("queue calls = %d, want 2", queue.calls)
	}
	if len(processor.activityIDs) != 2 {
		t.Fatalf("processed activities = %d, want 2", len(processor.activityIDs))
	}
	if processor.activityIDs[0] != firstActivityID {
		t.Errorf("first processed activity = %s, want %s", processor.activityIDs[0], firstActivityID)
	}
	if processor.activityIDs[1] != secondActivityID {
		t.Errorf("second processed activity = %s, want %s", processor.activityIDs[1], secondActivityID)
	}
}

func TestActivityWorkerRunPollsEmptyQueueAgain(t *testing.T) {
	queue := &notifyingEmptyQueue{called: make(chan struct{}, 2)}
	processor := &fakeActivityProcessor{}
	worker := NewActivityWorker(queue, processor)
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
	if processor.called {
		t.Error("Execute() was called for an empty queue")
	}
}

func TestActivityWorkerRunStopsWhileWaiting(t *testing.T) {
	queue := &notifyingEmptyQueue{called: make(chan struct{}, 1)}
	worker := NewActivityWorker(queue, &fakeActivityProcessor{})
	worker.pollInterval = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() {
		done <- worker.Run(ctx)
	}()

	select {
	case <-queue.called:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("worker did not check the queue")
	}
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run() error = %v, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run() did not interrupt its wait after context cancellation")
	}
}

func TestActivityWorkerRunReturnsProcessError(t *testing.T) {
	wantErr := errors.New("queue failed")
	worker := NewActivityWorker(&fakeActivityQueue{err: wantErr}, &fakeActivityProcessor{})

	err := worker.Run(context.Background())

	if !errors.Is(err, wantErr) {
		t.Errorf("Run() error = %v, want %v", err, wantErr)
	}
}
