package app

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"time"

	"google.golang.org/grpc"

	billingadapter "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/adapter/billing/grpc"
	kafkaadapter "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/adapter/kafka"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/config"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/interceptor"
	ordercontroller "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/order"
	productcontroller "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/product"
	stockscontroller "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/controller/stocks"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/db"
	orderrepo "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/order"
	outboxrepo "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/outbox"
	productrepo "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/product"
	stocksrepo "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/repository/stocks"
	orderusecase "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/usecase/order"
	productusecase "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/usecase/product"
	stocksusecase "github.com/igoroutine-courses/microservices.ecommerce.loms/internal/usecase/stocks"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/internal/worker"
	"github.com/igoroutine-courses/microservices.ecommerce.loms/migrations"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn/grpcauth"
	lomspb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/loms/v1"
	productpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/product/v1"
	stockspb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/loms/api/stocks/v1"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
)

const (
	serviceName      = "loms"
	shutdownTimeout  = 10 * time.Second
	obsFlushTimeout  = 5 * time.Second
	obsGaugeInterval = 5 * time.Second
)

func Run(ctx context.Context, cfg config.Config) error {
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
		DSN:             fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=disable", cfg.PG.User, cfg.PG.Password, net.JoinHostPort(cfg.PG.Host, cfg.PG.Port), cfg.PG.DB),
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
	slog.Info("loms database initialized", slog.Bool("transactor", transactor != nil))

	validation, err := interceptor.Validation()
	if err != nil {
		return fmt.Errorf("create validation interceptor: %w", err)
	}

	billingConn, err := billingadapter.Dial(cfg.Clients.BillingGrpcAddr)
	if err != nil {
		return fmt.Errorf("dial billing: %w", err)
	}
	defer func() { _ = billingConn.Close() }()
	billingClient := billingadapter.New(billingConn)

	publisher := kafkaadapter.NewPublisher(cfg.Kafka.Brokers, cfg.Kafka.NotificationsTopic)
	defer func() { _ = publisher.Close() }()

	productRepository := productrepo.NewPostgres(pool)
	productService := productusecase.New(productRepository)
	productController := productcontroller.New(productService)

	stocksRepository := stocksrepo.NewPostgres(pool, transactor)
	stocksService := stocksusecase.New(stocksRepository, productRepository)
	stocksController := stockscontroller.New(stocksService)

	// Инициализируем репозитории для заказов и outbox.
	outboxRepo := outboxrepo.NewPostgres(pool)
	orderRepository := orderrepo.NewPostgres(pool)

	orderService := orderusecase.New(
		orderRepository,
		productRepository,
		stocksRepository,
		billingClient,
		transactor,
		outboxRepo,
	)
	orderController := ordercontroller.New(orderService, metrics)

	verifier, err := authn.FromEnv()
	if err != nil {
		return fmt.Errorf("create token verifier: %w", err)
	}

	auth, err := grpcauth.New(verifier, interceptor.Policy(), slog.Default())
	if err != nil {
		return fmt.Errorf("create auth interceptor: %w", err)
	}

	server := grpc.NewServer(
		grpc.StatsHandler(obs.ServerStatsHandler()),
		grpc.ChainUnaryInterceptor(auth.Unary(), validation),
		grpc.ChainStreamInterceptor(auth.Stream()),
	)
	productpb.RegisterProductServiceServer(server, productController)
	stockspb.RegisterStocksServer(server, stocksController)
	lomspb.RegisterLomsServer(server, orderController)

	listener, err := net.Listen("tcp", ":"+cfg.GRPC.Port)
	if err != nil {
		return fmt.Errorf("listen on port %s: %w", cfg.GRPC.Port, err)
	}

	// Запускаем фоновые worker'ы для outbox. Параметры берутся из конфигурации:
	// один медленный worker превращался в очередь, и свежие уведомления о
	// заказах не успевали дойти до Telegram в окне ожидания тестов.
	workers := cfg.Outbox.Workers
	if workers < 1 {
		workers = 1
	}

	batchSize := cfg.Outbox.BatchSize
	if batchSize < 1 {
		batchSize = 1
	}

	fetchPeriod := cfg.Outbox.FetchPeriod
	if fetchPeriod <= 0 {
		fetchPeriod = 2 * time.Second
	}

	measuredPublisher := newMeasuredSender(publisher, metrics)
	for range workers {
		outboxWorker := worker.NewOutboxWorker(outboxRepo, measuredPublisher, fetchPeriod, batchSize)
		go outboxWorker.Start(ctx)
	}

	// Saturation: возраст самой старой неопубликованной записи outbox.
	go obs.SampleGauge(ctx, metrics.OutboxLag, obsGaugeInterval, outboxRepo.OldestPendingAge)

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()

	slog.Info("loms started", slog.String("port", cfg.GRPC.Port))

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	slog.Info("loms is shutting down")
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
