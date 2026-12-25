package entity

import "time"

const (
	InboxPending    = "pending"
	InboxInProgress = "in_progress"
	InboxProcessed  = "processed"
)

type InboxEvent struct {
	EventID    string
	OrderID    string
	UserID     string
	Status     string
	State      string
	LeaseUntil time.Time
	Attempts   int
	LastError  string
	// Sequence — номер уведомления внутри заказа (из Kafka). 0 = legacy-вход,
	// номер назначит БД.
	Sequence int64
	// Traceparent — W3C-контекст трассировки на момент приёма события.
	// Пустая строка = контекста не было. В дедупликации не участвует.
	Traceparent string
}
