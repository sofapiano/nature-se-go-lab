// Package dbtest поднимает временный PostgreSQL для тестов репозиториев.
package dbtest

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/igoroutine-courses/microservices.ecommerce.notifier/internal/db"
)

func init() {
	// Ryuk (reaper) завершается, если между тестами не осталось открытых
	// соединений. Следующий тест затем находит уже удаляемый reaper и падает.
	// Контейнеры и так останавливаются через t.Cleanup, поэтому reaper не нужен.
	_ = os.Setenv("TESTCONTAINERS_RYUK_DISABLED", "true")
}

// NewPool запускает Postgres, применяет миграции сервиса и возвращает пул.
// Контейнер и пул закрываются автоматически после теста.
func NewPool(t *testing.T, serviceName, migrationsDir string) *pgxpool.Pool {
	t.Helper()

	ctx := context.Background()
	container, err := tcpostgres.Run(ctx, "postgres:17-alpine",
		tcpostgres.WithDatabase("ecommerce"),
		tcpostgres.WithUsername("ecommerce_user"),
		tcpostgres.WithPassword("12345"),
		// Ждём не только лог о готовности, но и фактический проброс порта:
		// Docker на WSL иногда отдаёт лог раньше, чем localhost начинает принимать соединения.
		tcpostgres.BasicWaitStrategies(),
	)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, container.Terminate(context.Background())) })

	connString, err := container.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := pgxpool.New(ctx, connString)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	// В тестах миграции лежат на диске: os.DirFS адаптирует папку под fs.FS.
	require.NoError(t, db.RunMigrations(ctx, pool, serviceName, os.DirFS(migrationsDir)))
	return pool
}
