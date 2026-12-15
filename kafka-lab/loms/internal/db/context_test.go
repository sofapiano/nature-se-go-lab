package db

import (
	"context"
	"testing"

	"github.com/pashagolub/pgxmock/v6"
	"github.com/stretchr/testify/require"
)

func TestContextWithTx_And_TxFromContext(t *testing.T) {
	ctx := context.Background()

	// Без транзакции
	_, ok := TxFromContext(ctx)
	require.False(t, ok)

	// С транзакцией
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()
	mock.ExpectBegin()

	tx, err := mock.Begin(ctx)
	require.NoError(t, err)

	txCtx := ContextWithTx(ctx, tx)
	gotTx, ok := TxFromContext(txCtx)
	require.True(t, ok)
	require.NotNil(t, gotTx)
}

func TestGetExecutor_WithTx_ReturnsTx(t *testing.T) {
	ctx := context.Background()
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()
	mock.ExpectBegin()

	tx, err := mock.Begin(ctx)
	require.NoError(t, err)

	txCtx := ContextWithTx(ctx, tx)
	executor := GetExecutor(txCtx, mock)

	// Должен вернуть транзакцию, а не пул
	require.IsType(t, tx, executor)
}

func TestGetExecutor_WithoutTx_ReturnsPool(t *testing.T) {
	ctx := context.Background()
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	executor := GetExecutor(ctx, mock)

	require.Equal(t, mock, executor)
}

func TestTxFromContext_Empty(t *testing.T) {
	_, ok := TxFromContext(context.Background())
	require.False(t, ok)
}

func TestContextWithTx_RoundTrip_AndExecutor(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	ctx := ContextWithTx(context.Background(), mock)
	tx, ok := TxFromContext(ctx)
	require.True(t, ok)
	require.Equal(t, mock, tx)
	require.Equal(t, mock, GetExecutor(ctx, nil))
}
