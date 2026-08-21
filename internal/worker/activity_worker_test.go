package worker

import (
	"context"
	"errors"
	"testing"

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
