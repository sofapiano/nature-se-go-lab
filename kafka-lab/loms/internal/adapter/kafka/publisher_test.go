package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/require"

	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/entity"
)

type fakeWriter struct {
	msgs   []kafka.Message
	err    error
	closed bool
}

func (f *fakeWriter) WriteMessages(_ context.Context, msgs ...kafka.Message) error {
	if f.err != nil {
		return f.err
	}
	f.msgs = append(f.msgs, msgs...)
	return nil
}

func (f *fakeWriter) Close() error {
	f.closed = true
	return nil
}

func TestPublisherSendEvent(t *testing.T) {
	w := &fakeWriter{}
	p := newPublisher(w)

	ev := entity.OutboxEvent{
		EventID: "e-1", UserID: "u-1", OrderID: "o-1", Status: "paid", Sequence: 2,
	}
	require.NoError(t, p.SendEvent(context.Background(), ev))
	require.Len(t, w.msgs, 1)
	require.Equal(t, []byte("o-1"), w.msgs[0].Key)

	var got orderEvent
	require.NoError(t, json.Unmarshal(w.msgs[0].Value, &got))
	require.Equal(t, orderEvent{EventID: "e-1", UserID: "u-1", OrderID: "o-1", Sequence: 2, Status: "paid"}, got)
}

func TestPublisherSendEvent_Error(t *testing.T) {
	w := &fakeWriter{err: errors.New("broker down")}
	p := newPublisher(w)

	err := p.SendEvent(context.Background(), entity.OutboxEvent{EventID: "e-1", OrderID: "o-1"})
	require.Error(t, err)
	require.Empty(t, w.msgs)
}

func TestPublisherClose(t *testing.T) {
	w := &fakeWriter{}
	require.NoError(t, newPublisher(w).Close())
	require.True(t, w.closed)
}
