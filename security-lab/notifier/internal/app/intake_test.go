package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
	notificationusecase "github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/usecase/notification"
)

type fakeBindings struct {
	chatID string
	ok     bool
}

func (f *fakeBindings) Get(_ context.Context, _ string) (string, bool) {
	return f.chatID, f.ok
}

func (f *fakeBindings) Set(_ context.Context, _, chatID string) error {
	f.chatID = chatID
	f.ok = true
	return nil
}

type fakeInbox struct {
	saved   []entity.InboxEvent
	skipped []entity.InboxEvent
	skipErr error
}

func (f *fakeInbox) Save(_ context.Context, event entity.InboxEvent) error {
	f.saved = append(f.saved, event)
	return nil
}

func (f *fakeInbox) SaveSkipped(_ context.Context, event entity.InboxEvent) error {
	if f.skipErr != nil {
		return f.skipErr
	}
	f.skipped = append(f.skipped, event)
	return nil
}

func newTestIntake(bindings *fakeBindings, inbox *fakeInbox) *notificationIntake {
	service := notificationusecase.New(nil, bindings, inbox)
	return newNotificationIntake(service, bindings, inbox)
}

func TestNotificationIntake_BindTelegramDelegatesToService(t *testing.T) {
	bindings := &fakeBindings{}
	intake := newTestIntake(bindings, &fakeInbox{})

	require.NoError(t, intake.BindTelegram(context.Background(), "01900000-0000-7000-8000-000000000003", "1001"))
	require.Equal(t, "1001", bindings.chatID)
	require.True(t, bindings.ok)
}

func TestNotificationIntake_AcceptWithBindingSavesRegularEvent(t *testing.T) {
	bindings := &fakeBindings{chatID: "1001", ok: true}
	inbox := &fakeInbox{}
	intake := newTestIntake(bindings, inbox)

	eventID := "01900000-0000-7000-8000-000000000001"
	orderID := "01900000-0000-7000-8000-000000000002"
	userID := "01900000-0000-7000-8000-000000000003"

	require.NoError(t, intake.AcceptOrderStatusChanged(context.Background(), strings.ToUpper(eventID), orderID, strings.ToUpper(userID), "paid", 7))
	require.Empty(t, inbox.skipped)
	require.Equal(t, []entity.InboxEvent{{
		EventID:  eventID,
		OrderID:  orderID,
		UserID:   userID,
		Status:   "paid",
		Sequence: 7,
	}}, inbox.saved)
}

func TestNotificationIntake_AcceptWithoutBindingSavesSkipped(t *testing.T) {
	inbox := &fakeInbox{}
	intake := newTestIntake(&fakeBindings{}, inbox)

	orderID := "01900000-0000-7000-8000-000000000002"
	userID := "01900000-0000-7000-8000-000000000003"

	require.NoError(t, intake.AcceptOrderStatusChanged(context.Background(), "", orderID, strings.ToUpper(userID), "failed", 3))
	require.Empty(t, inbox.saved)
	require.Len(t, inbox.skipped, 1)
	require.Len(t, inbox.skipped[0].EventID, 36)
	require.Equal(t, orderID, inbox.skipped[0].OrderID)
	require.Equal(t, userID, inbox.skipped[0].UserID)
	require.Equal(t, "failed", inbox.skipped[0].Status)
	require.Equal(t, int64(3), inbox.skipped[0].Sequence)
}

func TestNotificationIntake_AcceptWithoutBindingPropagatesSkipError(t *testing.T) {
	skipErr := errors.New("db down")
	inbox := &fakeInbox{skipErr: skipErr}
	intake := newTestIntake(&fakeBindings{}, inbox)

	err := intake.AcceptOrderStatusChanged(context.Background(),
		"01900000-0000-7000-8000-000000000001",
		"01900000-0000-7000-8000-000000000002",
		"01900000-0000-7000-8000-000000000003",
		"paid",
		1)
	require.ErrorIs(t, err, skipErr)
}
