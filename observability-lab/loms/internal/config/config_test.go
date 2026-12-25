package config

import (
	"slices"
	"testing"
)

func TestLoadKafkaDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !slices.Equal(cfg.Kafka.Brokers, []string{"localhost:9092"}) {
		t.Errorf("Kafka.Brokers = %v, want [localhost:9092]", cfg.Kafka.Brokers)
	}
	if cfg.Kafka.NotificationsTopic != "order_status_notifications" {
		t.Errorf("Kafka.NotificationsTopic = %q, want order_status_notifications", cfg.Kafka.NotificationsTopic)
	}
}

func TestLoadKafkaFromEnv(t *testing.T) {
	t.Setenv("KAFKA_BROKERS", "kafka-single:9092,kafka-two:9092")
	t.Setenv("KAFKA_NOTIFICATIONS_TOPIC", "custom_topic")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	want := []string{"kafka-single:9092", "kafka-two:9092"}
	if !slices.Equal(cfg.Kafka.Brokers, want) {
		t.Errorf("Kafka.Brokers = %v, want %v", cfg.Kafka.Brokers, want)
	}
	if cfg.Kafka.NotificationsTopic != "custom_topic" {
		t.Errorf("Kafka.NotificationsTopic = %q, want custom_topic", cfg.Kafka.NotificationsTopic)
	}
}
