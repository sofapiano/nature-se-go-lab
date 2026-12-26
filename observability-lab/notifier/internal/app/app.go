package app

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	kafkaadapter "github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/adapter/kafka"
	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/adapter/telegram"
	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/config"
	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/controller/interceptor"
	notificationcontroller "github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/controller/notification"
	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/db"
	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/repository/binding"
	inboxrepo "github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/repository/inbox"
	notificationusecase "github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/usecase/notification"
	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/worker"
	"github.com/igoroutine-courses/microservices.ecommerce.notifier/migrations"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn/grpcauth"
	notifierpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/notifier/api/v1"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
)

const (
	serviceName       = "notifier"
	shutdownTimeout   = 10 * time.Second
	telegramTimeout   = 5 * time.Second
	inboxPollInterval = 500 * time.Millisecond
	obsFlushTimeout   = 5 * time.Second
	obsGaugeInterval  = 5 * time.Second
)

func Run(ctx context.Context, cfg *config.Config) error {
	// --- observability: логи, трейсы, метрики, внутренний HTTP ---
	replica := cfg.Obs.Replica
	if replica == "" {
		replica, _ = os.Hostname()
	}

	slog.SetDefault(obs.NewLogger(obs.LoggerConfig{Service: serviceName, Replica: replica}))

	traceShutdown, err := obs.InitTrace(ctx, obs.TraceConfig{
		Service:      serviceName,
		Replica:      replica,
		OTLPEndpoint: cfg.Obs.OTLPEndpoint,
		Insecure:     true,
		Ratio:        cfg.Obs.SampleRatio,
	})
	if err != nil {
		return fmt.Errorf("init trace: %w", err)
	}

	// Flush при остановке: без него последние спаны не улетят в Jaeger.
	defer func() {
		fctx, cancel := context.WithTimeout(context.Background(), obsFlushTimeout)
		defer cancel()
		_ = traceShutdown(fctx)
	}()

	metrics := obs.NewMetrics(serviceName)
	obsSrv := obs.NewServer(":"+cfg.Obs.Port, metrics)

	if err = obsSrv.Start(); err != nil {
		return fmt.Errorf("obs server: %w", err)
	}

	defer func() { _ = obsSrv.Shutdown(context.Background()) }()

	pool, err := db.NewPool(ctx, db.Config{
		DSN: fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=disable",
			cfg.PG.User, cfg.PG.Password, net.JoinHostPort(cfg.PG.Host, cfg.PG.Port), cfg.PG.DB),
		MaxConns:        10,
		MinConns:        2,
		MaxConnLifetime: 30 * time.Minute, //nolint:mnd // эти числа являются стандартными константами алгоритмов или конфигурации.
	})
	if err != nil {
		return fmt.Errorf("create pool: %w", err)
	}
	defer pool.Close()

	if err = db.RunMigrations(ctx, pool, serviceName, migrations.FS); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}

	transactor := db.NewTransactor(pool)
	slog.Info("notifier database initialized", slog.Bool("transactor", transactor != nil))

	validation, err := interceptor.Validation()
	if err != nil {
		return fmt.Errorf("create validation interceptor: %w", err)
	}

	notificationValidation := interceptor.NotificationValidation()

	telegramClient := telegram.New(cfg.Telegram.BaseURL, cfg.Telegram.Token, &http.Client{
		Timeout: telegramTimeout,
	})

	repo := binding.NewPostgres(pool)
	inboxRepo := inboxrepo.NewPostgres(pool)
	svc := notificationusecase.New(newMeasuredTelegram(telegramClient, metrics), repo, inboxRepo)
	intake := newNotificationIntake(svc, repo, inboxRepo)
	ctrl := notificationcontroller.New(intake)

	verifier, err := authn.New(authn.Config{
		Issuer:   cfg.Auth.Issuer,
		Audience: cfg.Auth.Audience,
		JWKSURL:  cfg.Auth.JWKSURL,
	})
	if err != nil {
		return fmt.Errorf("create verifier: %w", err)
	}

	authInt, err := grpcauth.New(verifier, interceptor.Policy(), slog.Default())
	if err != nil {
		return fmt.Errorf("create auth interceptor: %w", err)
	}

	server := grpc.NewServer(
		grpc.StatsHandler(obs.ServerStatsHandler()),
		grpc.ChainUnaryInterceptor(authInt.Unary(), validation, notificationValidation), // auth — первым
		grpc.ChainStreamInterceptor(authInt.Stream()),                                   // stream: Health/Watch и стрим-ручки
	)
	notifierpb.RegisterNotifierServer(server, ctrl)

	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(server, healthSrv)
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	listener, err := net.Listen("tcp", ":"+cfg.GRPC.Port)
	if err != nil {
		return fmt.Errorf("listen on port %s: %w", cfg.GRPC.Port, err)
	}

	// Kafka consumer
	consumer := kafkaadapter.NewConsumer(cfg.Kafka.Brokers, cfg.Kafka.NotificationsTopic, cfg.Kafka.ConsumerGroup, svc)
	defer func() { _ = consumer.Close() }()
	go consumer.Run(ctx)

	// Фоновый воркер доставки: забирает задачи из inbox и шлёт в Telegram.
	inboxWorker := worker.NewInboxWorker(inboxRepo, svc, inboxPollInterval, 10)
	go inboxWorker.Start(ctx)

	// Saturation: сколько сообщений ещё не доставлено.
	go obs.SampleGauge(ctx, metrics.InboxPending, obsGaugeInterval, inboxRepo.PendingCount)

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()

	slog.Info("notifier started", slog.String("port", cfg.GRPC.Port))

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	slog.Info("notifier is shutting down")
	stopGracefully(server)

	return nil
}

func stopGracefully(server *grpc.Server) {
	stopped := make(chan struct{})
	go func() {
		server.GracefulStop()
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-time.After(shutdownTimeout):
		server.Stop()
	}
}
