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

const validUUID = "01900000-0000-7000-8000-000000000001"

func TestHandle_Success_CommitsOffset(t *testing.T) {
	msg := kafka.Message{
		Value: []byte(`{"event_id":"` + validUUID + `","order_id":"` + validUUID + `","user_id":"` + validUUID + `","sequence":1,"status":"paid"}`),
	}
	r := &fakeReader{msgs: []kafka.Message{msg}}
	a := &fakeAcceptor{}
	c := &Consumer{reader: r, accept: a}

	c.handle(context.Background(), msg)

	require.Equal(t, 1, a.calls)
	require.Equal(t, int64(1), a.got.Sequence)
	require.Len(t, r.committed, 1)
}

func TestHandle_PoisonMessage_SkipsAndCommits(t *testing.T) {
	msg := kafka.Message{
		Value: []byte(`{broken json`),
	}
	r := &fakeReader{}
	a := &fakeAcceptor{}
	c := &Consumer{reader: r, accept: a}

	c.handle(context.Background(), msg)

	require.Equal(t, 0, a.calls)   // accept не вызвался
	require.Len(t, r.committed, 1) // но offset закоммитили
}

func TestHandle_InvalidPayload_SkipsAndCommits(t *testing.T) {
	msg := kafka.Message{
		Value: []byte(`{"event_id":"invalid","order_id":"` + validUUID + `","user_id":"` + validUUID + `","status":"paid"}`),
	}
	r := &fakeReader{}
	a := &fakeAcceptor{}
	c := &Consumer{reader: r, accept: a}

	c.handle(context.Background(), msg)

	require.Equal(t, 0, a.calls)
	require.Len(t, r.committed, 1)
}

func TestHandle_Conflict_TreatedAsSuccess(t *testing.T) {
	msg := kafka.Message{
		Value: []byte(`{"event_id":"` + validUUID + `","order_id":"` + validUUID + `","user_id":"` + validUUID + `","sequence":1,"status":"paid"}`),
	}
	r := &fakeReader{}
	a := &fakeAcceptor{err: entity.ErrConflict}
	c := &Consumer{reader: r, accept: a}

	c.handle(context.Background(), msg)

	require.Len(t, r.committed, 1)
}

func TestHandle_TransientErrorRetriesUntilCanceled(t *testing.T) {
	msg := kafka.Message{
		Value: []byte(`{"event_id":"` + validUUID + `","order_id":"` + validUUID + `","user_id":"` + validUUID + `","sequence":1,"status":"paid"}`),
	}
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

	c.handle(ctx, msg)

	require.GreaterOrEqual(t, a.calls, 2)
	require.Empty(t, r.committed)
	require.NoError(t, c.Close())
}

func TestRun_ContextCancellation_StopsGracefully(t *testing.T) {
	r := &fakeReader{fetchErr: context.Canceled}
	a := &fakeAcceptor{}
	c := &Consumer{reader: r, accept: a}

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // сразу отменяем

	c.Run(ctx) // должен выйти без ошибки
}
