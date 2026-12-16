package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/stretchr/testify/require"
)

func kafkaAddress(t *testing.T) ([]string, string) {
	t.Helper()

	brokers, topic := os.Getenv("KAFKA_BROKERS"), os.Getenv("KAFKA_NOTIFICATIONS_TOPIC")

	require.NotEmpty(t, brokers, "Kafka acceptance requires KAFKA_BROKERS")
	require.NotEmpty(t, topic, "Kafka acceptance requires KAFKA_NOTIFICATIONS_TOPIC")

	return strings.Split(brokers, ","), topic
}

func publishKafka(t *testing.T, events ...notificationEvent) {
	t.Helper()

	brokers, topic := kafkaAddress(t)
	w := &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll,
		BatchTimeout: 10 * time.Millisecond,
	}

	defer func() {
		require.NoError(t, w.Close())
	}()

	messages := make([]kafka.Message, 0, len(events))

	for _, event := range events {
		data, err := json.Marshal(event)

		require.NoError(t, err)

		messages = append(
			messages,
			kafka.Message{
				Key:   []byte(event.OrderID),
				Value: data,
			},
		)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)

	defer cancel()

	require.NoError(t, w.WriteMessages(ctx, messages...))
}

func observeKafka(t *testing.T, wanted map[string]string) map[string]notificationEvent {
	t.Helper()

	brokers, topic := kafkaAddress(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	conn, err := kafka.DialContext(ctx, "tcp", brokers[0])

	require.NoError(t, err)
	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))

	partitions, err := conn.ReadPartitions(topic)

	require.NoError(t, conn.Close())
	require.NoError(t, err)

	type observation struct {
		message kafka.Message
		err     error
	}

	results := make(chan observation, 32)

	var wg sync.WaitGroup

	defer func() {
		cancel()
		wg.Wait()
	}()

	for _, partition := range partitions {
		wg.Go(func() {
			reader := kafka.NewReader(kafka.ReaderConfig{
				Brokers:   brokers,
				Topic:     topic,
				Partition: partition.ID,
				MinBytes:  1,
				MaxBytes:  1 << 20,
				MaxWait:   100 * time.Millisecond,
			})

			defer reader.Close()

			for ctx.Err() == nil {
				message, err := reader.ReadMessage(ctx)

				select {
				case results <- observation{
					message,
					err,
				}:

				case <-ctx.Done():
					return
				}

				if err != nil {
					return
				}
			}
		})
	}

	seen := make(map[string]notificationEvent)

	for len(seen) < len(wanted) {
		select {
		case result := <-results:
			require.NoError(t, result.err)

			var event notificationEvent
			require.NoError(t, json.Unmarshal(result.message.Value, &event))

			key := event.OrderID + "/" + event.Status
			user, exists := wanted[key]
			if !exists {
				continue
			}

			require.Equal(t, event.OrderID, string(result.message.Key))
			require.Equal(t, user, event.UserID)
			requireID(t, event.EventID)
			requireID(t, event.OrderID)
			requireID(t, event.UserID)

			if event.Status == "awaiting_payment" {
				require.EqualValues(t, 1, event.Sequence)
			} else {
				require.EqualValues(
					t,
					2,
					event.Sequence,
					"pending and declined attempts must not leave notification gaps",
				)
			}

			if previous, exists := seen[key]; exists {
				require.Equal(t, previous.EventID, event.EventID, "retry must preserve event identity")
			}

			seen[key] = event

		case <-ctx.Done():
			t.Fatalf("Kafka events missing: wanted=%v observed=%v", wanted, seen)
		}
	}

	return seen
}

func TestKafkaPublishesAllOrderTransitions(t *testing.T) {
	c := setup(t)
	sku := newProduct(t, c, 100, 10)

	paidID := newOrder(
		t,
		c,
		approvedUser,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)

	c.ForOrder(paidID).request(t, http.MethodPost, orderPath(paidID)+"/payments", nil, http.StatusNoContent)

	cancelledID := newOrder(
		t,
		c,
		uniqueID(),
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)
	cancelledOrder := getOrder(t, c, cancelledID)

	c.ForOrder(cancelledID).request(
		t,
		http.MethodPost,
		orderPath(cancelledID)+"/cancellations",
		nil,
		http.StatusNoContent,
	)

	failedID := newOrder(
		t,
		c,
		declinedUser,
		orderItem{
			SKU:   sku,
			Count: 1,
		},
	)

	for range 3 {
		c.ForOrder(failedID).request(t, http.MethodPost, orderPath(failedID)+"/payments", nil, http.StatusConflict)
	}

	seen := observeKafka(
		t,
		map[string]string{
			paidID + "/awaiting_payment":      approvedUser,
			paidID + "/paid":                  approvedUser,
			cancelledID + "/awaiting_payment": cancelledOrder.UserID,
			cancelledID + "/cancelled":        cancelledOrder.UserID,
			failedID + "/awaiting_payment":    declinedUser,
			failedID + "/failed":              declinedUser,
		},
	)

	ids := make(map[string]bool)

	for _, event := range seen {
		require.False(t, ids[event.EventID], "distinct transitions require distinct event IDs")
		ids[event.EventID] = true
	}
}

func TestKafkaDuplicatesShareInboxWithHTTP(t *testing.T) {
	d := setupDatabase(t)
	event, chat := inboxFixture(t, d.first)

	events := make([]notificationEvent, 12)

	for i := range events {
		events[i] = event
	}

	publishKafka(t, events...)
	requireDeliveryCount(t, d.second, chat, 1)

	for range 5 {
		requireNotificationAccepted(t, d.second, event)
	}

	publishKafka(t, event)
	requireStableCount(t, d.first, "messages", chat, 1, time.Second)
}

func TestKafkaDeliveryRecoversWithoutRepublishing(t *testing.T) {
	d := setupDatabase(t)
	event, chat := inboxFixture(t, d.first)

	observerFault(t, d.first, chat, "fail")

	publishKafka(t, event)

	require.Eventually(
		t,
		func() bool {
			return len(observerRecords(t, d.second, "attempts", chat)) > 0
		},
		5*time.Second,
		20*time.Millisecond,
	)
	require.Empty(t, observerRecords(t, d.second, "messages", chat))

	observerRule(t, d.second, chat, "ok")
	requireDeliveryCount(t, d.first, chat, 1)
	requireStableCount(t, d.second, "messages", chat, 1, time.Second)
}

func TestKafkaConsumerContinuesWhileTelegramIsHeld(t *testing.T) {
	d := setupDatabase(t)
	first, firstChat := inboxFixture(t, d.first)
	second, secondChat := inboxFixture(t, d.second)

	observerFault(t, d.first, firstChat, "hold")
	publishKafka(t, first)

	require.Eventually(
		t,
		func() bool {
			rows := observerRecords(t, d.second, "attempts", firstChat)

			return len(rows) == 1 && rows[0].Phase == "waiting"
		},
		3*time.Second,
		20*time.Millisecond,
	)

	publishKafka(t, second)

	require.Eventually(
		t,
		func() bool {
			return len(observerRecords(t, d.first, "messages", secondChat)) == 1
		},
		2*time.Second,
		20*time.Millisecond,
	)
	require.Empty(t, observerRecords(t, d.first, "messages", firstChat))

	observerRule(t, d.second, firstChat, "ok")
	requireDeliveryCount(t, d.first, firstChat, 1)
}
