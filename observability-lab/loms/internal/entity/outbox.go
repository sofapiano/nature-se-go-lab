package entity

import "time"

// OutboxEvent представляет событие для асинхронной отправки.
type OutboxEvent struct {
	EventID    string
	EventType  string
	OrderID    string
	UserID     string
	Status     string
	Payload    string // JSON-строка
	StatusSent string // "pending", "sent", "failed"
	LeaseUntil time.Time
	Attempts   int
	LastError  string
	// Sequence — непрерывный номер уведомления внутри заказа, начиная с 1.
	// Присваивается в БД при записи outbox и не меняется при повторной публикации.
	Sequence int64
	// Traceparent — W3C-контекст трассировки на момент записи в outbox.
	// Пустая строка = контекста не было (старые сообщения).
	// На бизнес-логику, payload и дедупликацию не влияет.
	Traceparent string
}
