package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

type mockOutboxRepo struct {
	fetchAndLockFunc func(ctx context.Context, limit int) ([]entity.OutboxEvent, error)
	markSentFunc     func(ctx context.Context, eventID string) error
	markFailedFunc   func(ctx context.Context, eventID, errMsg string) error
}

func (m *mockOutboxRepo) FetchAndLock(ctx context.Context, limit int) ([]entity.OutboxEvent, error) {
	if m.fetchAndLockFunc != nil {
		return m.fetchAndLockFunc(ctx, limit)
	}
	return nil, nil
}

func (m *mockOutboxRepo) MarkSent(ctx context.Context, eventID string) error {
	if m.markSentFunc != nil {
		return m.markSentFunc(ctx, eventID)
	}
	return nil
}

func (m *mockOutboxRepo) MarkFailed(ctx context.Context, eventID, errMsg string) error {
	if m.markFailedFunc != nil {
		return m.markFailedFunc(ctx, eventID, errMsg)
	}
	return nil
}

type mockSender struct {
	sendEventFunc func(ctx context.Context, event entity.OutboxEvent) error
}

func (m *mockSender) SendEvent(ctx context.Context, event entity.OutboxEvent) error {
	if m.sendEventFunc != nil {
		return m.sendEventFunc(ctx, event)
	}
	return nil
}

func TestOutboxWorker_processBatch_Success(t *testing.T) {
	repo := &mockOutboxRepo{
		fetchAndLockFunc: func(ctx context.Context, limit int) ([]entity.OutboxEvent, error) {
			return []entity.OutboxEvent{
				{EventID: "e1", UserID: "u1", OrderID: "o1", Status: "new"},
			}, nil
		},
		markSentFunc: func(ctx context.Context, eventID string) error {
			if eventID != "e1" {
				t.Errorf("expected eventID e1, got %s", eventID)
			}
			return nil
		},
	}

	sender := &mockSender{
		sendEventFunc: func(ctx context.Context, ev entity.OutboxEvent) error  {
			if ev.EventID != "e1" {
				t.Errorf("expected eventID e1, got %s", ev.EventID)
			}
			return nil
		},
	}

	w := NewOutboxWorker(repo, sender, time.Second, 10)
	w.processBatch(context.Background())
}

func TestOutboxWorker_processBatch_Failure(t *testing.T) {
	repo := &mockOutboxRepo{
		fetchAndLockFunc: func(ctx context.Context, limit int) ([]entity.OutboxEvent, error) {
			return []entity.OutboxEvent{
				{EventID: "e1", UserID: "u1", OrderID: "o1", Status: "new"},
			}, nil
		},
		markFailedFunc: func(ctx context.Context, eventID, errMsg string) error {
			if eventID != "e1" {
				t.Errorf("expected eventID e1, got %s", eventID)
			}
			if errMsg != "network error" {
				t.Errorf("expected error 'network error', got %s", errMsg)
			}
			return nil
		},
	}

	sender := &mockSender{
		sendEventFunc: func(ctx context.Context, ev entity.OutboxEvent) error  {
			return errors.New("network error")
		},
	}

	w := NewOutboxWorker(repo, sender, time.Second, 10)
	w.processBatch(context.Background())
}

func TestOutboxWorker_processBatch_FetchError(t *testing.T) {
	repo := &mockOutboxRepo{
		fetchAndLockFunc: func(ctx context.Context, limit int) ([]entity.OutboxEvent, error) {
			return nil, errors.New("db error")
		},
	}

	sender := &mockSender{}

	w := NewOutboxWorker(repo, sender, time.Second, 10)
	w.processBatch(context.Background())
}
