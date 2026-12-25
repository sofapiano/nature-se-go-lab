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

func TestLoadObsDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Obs.Port != "9100" {
		t.Errorf("Obs.Port = %q, want 9100", cfg.Obs.Port)
	}
	if cfg.Obs.OTLPEndpoint != "jaeger:4317" {
		t.Errorf("Obs.OTLPEndpoint = %q, want jaeger:4317", cfg.Obs.OTLPEndpoint)
	}
	if cfg.Obs.SampleRatio != 1.0 {
		t.Errorf("Obs.SampleRatio = %v, want 1.0", cfg.Obs.SampleRatio)
	}
}

func TestLoadObsFromEnv(t *testing.T) {
	t.Setenv("OBS_PORT", "9102")
	t.Setenv("OTLP_GRPC_ENDPOINT", "tempo:4317")
	t.Setenv("REPLICA", "loms-9")
	t.Setenv("OTEL_SAMPLE_RATIO", "0.1")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Obs.Port != "9102" || cfg.Obs.OTLPEndpoint != "tempo:4317" ||
		cfg.Obs.Replica != "loms-9" || cfg.Obs.SampleRatio != 0.1 {
		t.Errorf("Obs from env = %+v", cfg.Obs)
	}
}
