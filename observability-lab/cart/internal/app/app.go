package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"buf.build/go/protovalidate"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	lomsgrpc "github.com/igoroutine-courses/microservices.ecommerce.cart/internal/adapter/loms/grpc"
	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/config"
	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/controller/cart"
	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/controller/interceptor"
	"github.com/igoroutine-courses/microservices.ecommerce.cart/internal/db"
	cartrepo "github.com/igoroutine-courses/microservices.ecommerce.cart/internal/repository/cart"
	checkoutrepo "github.com/igoroutine-courses/microservices.ecommerce.cart/internal/repository/checkout"
	cartusecase "github.com/igoroutine-courses/microservices.ecommerce.cart/internal/usecase/cart"
	"github.com/igoroutine-courses/microservices.ecommerce.cart/migrations"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/authn/grpcauth"
	cartpb "github.com/igoroutine-courses/microservices.ecommerce.pkg/generated/cart/api/cart/v1"
	"github.com/igoroutine-courses/microservices.ecommerce.pkg/obs"
)

func Run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.New()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	const obsFlushTimeout = 5 * time.Second

	// --- observability: логи, трейсы, метрики, внутренний HTTP ---
	replica := cfg.Obs.Replica
	if replica == "" {
		replica, _ = os.Hostname()
	}
	slog.SetDefault(obs.NewLogger(obs.LoggerConfig{Service: "cart", Replica: replica}))

	traceShutdown, err := obs.InitTrace(ctx, obs.TraceConfig{
		Service:      "cart",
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

	metrics := obs.NewMetrics("cart")
	obsSrv := obs.NewServer(":"+cfg.Obs.Port, metrics)
	if err := obsSrv.Start(); err != nil {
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

	if err = db.RunMigrations(ctx, pool, "cart", migrations.FS); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}

	transactor := db.NewTransactor(pool)
	slog.Info("cart database initialized", slog.Bool("transactor", transactor != nil))

	lomsConn, err := lomsgrpc.Dial(cfg.Clients.LOMSGrpcAddr)
	if err != nil {
		return fmt.Errorf("dial loms: %w", err)
	}
	defer func() { _ = lomsConn.Close() }()

	lomsClient := lomsgrpc.New(lomsConn)
	cartRepo := cartrepo.NewPostgres(pool, transactor)
	checkoutRepo := checkoutrepo.NewPostgres(pool)
	svc := cartusecase.New(cartRepo, checkoutRepo, lomsClient, lomsClient)

	validator, err := protovalidate.New()
	if err != nil {
		return fmt.Errorf("create validator: %w", err)
	}

	verifier, err := authn.FromEnv()
	if err != nil {
		return fmt.Errorf("create token verifier: %w", err)
	}

	server := grpc.NewServer(
		grpc.StatsHandler(obs.ServerStatsHandler()),
		grpc.ChainUnaryInterceptor(auth.Unary()),
		grpc.ChainStreamInterceptor(auth.Stream()),
	)

	auth, err := grpcauth.New(verifier, interceptor.Policy(), slog.Default())
	if err != nil {
		return fmt.Errorf("create auth interceptor: %w", err)
	}

	server := grpc.NewServer(
		grpc.ChainUnaryInterceptor(auth.Unary()),
		grpc.ChainStreamInterceptor(auth.Stream()),
	)
	cartpb.RegisterCartServer(server, cart.New(svc, validator))

	healthSrv := health.NewServer()
	healthpb.RegisterHealthServer(server, healthSrv)
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)

	listener, err := net.Listen("tcp", ":"+cfg.GRPC.Port)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}

	go func() {
		<-ctx.Done()
		server.GracefulStop()
	}()

	slog.Info("cart gRPC server started", "addr", listener.Addr().String())
	if err := server.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return err
	}
	return nil
}
