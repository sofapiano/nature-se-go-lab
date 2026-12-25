package config

import "github.com/caarlos0/env/v10"

type Config struct {
	GRPC struct {
		Port string `env:"GRPC_PORT" envDefault:"50053"`
	}
	Telegram struct {
		BaseURL string `env:"TELEGRAM_API_BASE_URL" envDefault:"https://api.telegram.org"`
		Token   string `env:"TELEGRAM_BOT_TOKEN" envDefault:"test-token"`
	}
	PG struct {
		Host     string `env:"POSTGRES_HOST" envDefault:"localhost"`
		Port     string `env:"POSTGRES_PORT" envDefault:"5432"`
		DB       string `env:"POSTGRES_DB" envDefault:"ecommerce"`
		User     string `env:"POSTGRES_USER" envDefault:"ecommerce_user"`
		Password string `env:"POSTGRES_PASSWORD" envDefault:"12345"`
	}
	Kafka struct {
		Brokers            []string `env:"KAFKA_BROKERS" envDefault:"localhost:9092"`
		NotificationsTopic string   `env:"KAFKA_NOTIFICATIONS_TOPIC" envDefault:"order_status_notifications"`
		ConsumerGroup      string   `env:"KAFKA_CONSUMER_GROUP" envDefault:"notifications"`
	}
	Auth struct {
		Issuer   string `env:"AUTH_ISSUER" envDefault:"http://keycloak:8080/realms/ecommerce"`
		Audience string `env:"AUTH_AUDIENCE" envDefault:"ecommerce-api"`
		JWKSURL  string `env:"AUTH_JWKS_URL" envDefault:"http://keycloak:8080/realms/ecommerce/protocol/openid-connect/certs"`
	}
	Obs struct {
		Port         string  `env:"OBS_PORT" envDefault:"9100"`
		OTLPEndpoint string  `env:"OTLP_GRPC_ENDPOINT" envDefault:"jaeger:4317"`
		Replica      string  `env:"REPLICA" envDefault:""`
		SampleRatio  float64 `env:"OTEL_SAMPLE_RATIO" envDefault:"1.0"`
	}
}

func New() (*Config, error) {
	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
