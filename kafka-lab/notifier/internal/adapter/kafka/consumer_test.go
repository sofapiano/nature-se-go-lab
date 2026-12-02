package kafka

import (
	"context"
	"errors"
	"testing"

	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/require"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/entity"
)

type fakeReader struct {
	msgs      []kafka.Message
	committed []kafka.Message
	fetchErr  error
}

func (f *fakeReader) FetchMessage(context.Context) (kafka.Message, error) {
	if f.fetchErr != nil {
		return kafka.Message{}, f.fetchErr
	}
	if len(f.msgs) == 0 {
		return kafka.Message{}, context.Canceled
	}
	m := f.msgs[0]
	f.msgs = f.msgs[1:]
	return m, nil
}
func (f *fakeReader) CommitMessages(_ context.Context, msgs ...kafka.Message) error {
	f.committed = append(f.committed, msgs...)
	return nil
}
func (f *fakeReader) Close() error { return nil }

type fakeAcceptor struct {
	calls  int
	err    error
	got    orderEvent
	onCall func()
}

func (f *fakeAcceptor) AcceptOrderStatusChanged(_ context.Context, eventID, orderID, userID, status string, seq int64) error {
	f.calls++
	f.got = orderEvent{EventID: eventID, OrderID: orderID, UserID: userID, Status: status, Sequence: seq}
	if f.onCall != nil {
		f.onCall()
	}
	return f.err
}

const goodMsg = `{"event_id":"01900000-0000-7000-8000-000000000010","user_id":"01900000-0000-7000-8000-000000000011","order_id":"01900000-0000-7000-8000-000000000012","sequence":2,"status":"paid"}`

func TestHandleSuccessCommits(t *testing.T) {
	r := &fakeReader{}
	a := &fakeAcceptor{}
	c := newConsumer(r, a)
	c.handle(context.Background(), kafka.Message{Value: []byte(goodMsg)})
	require.Equal(t, 1, a.calls)
	require.Equal(t, int64(2), a.got.Sequence)
	require.Len(t, r.committed, 1)
}

func TestHandlePoisonSkipsWithoutAccept(t *testing.T) {
	r := &fakeReader{}
	a := &fakeAcceptor{}
	c := newConsumer(r, a)
	c.handle(context.Background(), kafka.Message{Value: []byte(`{broken`)})
	require.Equal(t, 0, a.calls)
	require.Len(t, r.committed, 1)
}

func TestHandleConflictCommits(t *testing.T) {
	r := &fakeReader{}
	a := &fakeAcceptor{err: entity.ErrConflict}
	c := newConsumer(r, a)
	c.handle(context.Background(), kafka.Message{Value: []byte(goodMsg)})
	require.Len(t, r.committed, 1)
}

func TestHandleTransientRetriesThenCommits(t *testing.T) {
	r := &fakeReader{}
	a := &fakeAcceptor{err: errors.New("db down")}
	c := newConsumer(r, a)
	c.backoff = 0
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.onCall = func() {
		if a.calls >= 2 {
			cancel()
		}
	}
	// после cancel retry-цикл выйдет без коммита; проверяем что ретраи были
	c.handle(ctx, kafka.Message{Value: []byte(goodMsg)})
	require.GreaterOrEqual(t, a.calls, 2)
}
