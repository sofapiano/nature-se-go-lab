package db

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pashagolub/pgxmock/v6"
	"github.com/stretchr/testify/require"
)

func TestTransactor_WithTx_Success(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	transactor := NewTransactor(mock)

	mock.ExpectBegin()
	mock.ExpectCommit()

	called := false
	err = transactor.WithTx(context.Background(), func(ctx context.Context) error {
		called = true
		return nil
	})

	require.NoError(t, err)
	require.True(t, called)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestTransactor_WithTx_Error_RollsBack(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	transactor := NewTransactor(mock)

	mock.ExpectBegin()
	mock.ExpectRollback()

	expectedErr := errors.New("business error")
	err = transactor.WithTx(context.Background(), func(ctx context.Context) error {
		return expectedErr
	})

	require.ErrorIs(t, err, expectedErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestTransactor_WithTx_NestedCall_NoNewTransaction(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	transactor := NewTransactor(mock)

	mock.ExpectBegin()
	mock.ExpectCommit()

	outerCalled := false
	innerCalled := false

	err = transactor.WithTx(context.Background(), func(ctx context.Context) error {
		outerCalled = true
		// Вложенный вызов должен просто выполнить функцию без новой транзакции
		return transactor.WithTx(ctx, func(innerCtx context.Context) error {
			innerCalled = true
			return nil
		})
	})

	require.NoError(t, err)
	require.True(t, outerCalled)
	require.True(t, innerCalled)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestTransactor_WithTx_Panic_RollsBackAndRepanics(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	transactor := NewTransactor(mock)

	mock.ExpectBegin()
	mock.ExpectRollback()

	defer func() {
		r := recover()
		require.NotNil(t, r)
		require.Equal(t, "panic!", r)
		require.NoError(t, mock.ExpectationsWereMet())
	}()

	_ = transactor.WithTx(context.Background(), func(ctx context.Context) error {
		panic("panic!")
	})
}

func TestWithTx_Nested_RunsFnWithoutNewTx(t *testing.T) {
	mock, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mock.Close()

	ctx := ContextWithTx(context.Background(), mock)
	called := false
	err = NewTransactor(nil).WithTx(ctx, func(context.Context) error {
		called = true
		return nil
	})
	require.NoError(t, err)
	require.True(t, called)
	require.NoError(t, mock.ExpectationsWereMet()) // Begin не ожидался
}

func TestWithTx_BeginError(t *testing.T) {
	cfg, err := pgxpool.ParseConfig("postgres://u:p@127.0.0.1:1/db?sslmode=disable")
	require.NoError(t, err)
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	require.NoError(t, err)
	defer pool.Close()

	err = NewTransactor(pool).WithTx(context.Background(), func(context.Context) error {
		return errors.New("must not run")
	})
	require.ErrorContains(t, err, "begin transaction")
}
