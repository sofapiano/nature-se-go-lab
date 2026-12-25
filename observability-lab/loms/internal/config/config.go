package config

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v10"
)

type (
	Config struct {
		Clients struct {
			BillingGrpcAddr string `env:"BILLING_GRPC_ADDR"  envDefault:"localhost:50054"`
		}

		GRPC struct {
			Port string `env:"GRPC_PORT" envDefault:"50052"`
		}

		PG struct {
			Host     string `env:"POSTGRES_HOST" envDefault:"localhost"`
			Port     string `env:"POSTGRES_PORT" envDefault:"5432"`
			DB       string `env:"POSTGRES_DB" envDefault:"ecommerce"`
			User     string `env:"POSTGRES_USER" envDefault:"ecommerce_user"`
			Password string `env:"POSTGRES_PASSWORD" envDefault:"12345"`
		}

		Outbox struct {
			Workers       int           `env:"OUTBOX_WORKERS" envDefault:"1"`
			BatchSize     int           `env:"OUTBOX_BATCH_SIZE" envDefault:"10"`
			FetchPeriod   time.Duration `env:"OUTBOX_FETCH_PERIOD" envDefault:"2s"`
			RetryPeriod   time.Duration `env:"OUTBOX_RETRY_PERIOD" envDefault:"2s"`
			SendTimeout   time.Duration `env:"OUTBOX_SEND_TIMEOUT" envDefault:"3s"`
			InProgressTTL time.Duration `env:"OUTBOX_IN_PROGRESS_TTL" envDefault:"30s"`
		}

		Kafka struct {
			Brokers            []string `env:"KAFKA_BROKERS" envDefault:"localhost:9092"`
			NotificationsTopic string   `env:"KAFKA_NOTIFICATIONS_TOPIC" envDefault:"order_status_notifications"`
		}

		Obs struct {
			Port         string  `env:"OBS_PORT" envDefault:"9100"`
			OTLPEndpoint string  `env:"OTLP_GRPC_ENDPOINT" envDefault:"jaeger:4317"`
			Replica      string  `env:"REPLICA" envDefault:""`
			SampleRatio  float64 `env:"OTEL_SAMPLE_RATIO" envDefault:"1.0"`
		}
	}
)

// Load читает конфигурацию из переменных окружения.
func Load() (Config, error) {
	var cfg Config

	if err := env.Parse(&cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}

	return cfg, nil
}
