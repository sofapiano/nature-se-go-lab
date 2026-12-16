package config

import (
	"slices"
	"testing"
)

func TestNewKafkaDefaults(t *testing.T) {
	cfg, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if !slices.Equal(cfg.Kafka.Brokers, []string{"localhost:9092"}) {
		t.Errorf("Kafka.Brokers = %v, want [localhost:9092]", cfg.Kafka.Brokers)
	}
	if cfg.Kafka.NotificationsTopic != "order_status_notifications" {
		t.Errorf("Kafka.NotificationsTopic = %q, want order_status_notifications", cfg.Kafka.NotificationsTopic)
	}
	if cfg.Kafka.ConsumerGroup != "notifications" {
		t.Errorf("Kafka.ConsumerGroup = %q, want notifications", cfg.Kafka.ConsumerGroup)
	}
}

func TestNewKafkaFromEnv(t *testing.T) {
	t.Setenv("KAFKA_BROKERS", "kafka-single:9092")
	t.Setenv("KAFKA_NOTIFICATIONS_TOPIC", "custom_topic")
	t.Setenv("KAFKA_CONSUMER_GROUP", "custom-group")

	cfg, err := New()
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if !slices.Equal(cfg.Kafka.Brokers, []string{"kafka-single:9092"}) {
		t.Errorf("Kafka.Brokers = %v, want [kafka-single:9092]", cfg.Kafka.Brokers)
	}
	if cfg.Kafka.NotificationsTopic != "custom_topic" {
		t.Errorf("Kafka.NotificationsTopic = %q, want custom_topic", cfg.Kafka.NotificationsTopic)
	}
	if cfg.Kafka.ConsumerGroup != "custom-group" {
		t.Errorf("Kafka.ConsumerGroup = %q, want custom-group", cfg.Kafka.ConsumerGroup)
	}
}
