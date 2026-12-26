package outbox

import (
	"errors"
	"testing"

	"github.com/pashagolub/pgxmock/v6"
	"github.com/stretchr/testify/require"
)

func TestOldestPendingAge(t *testing.T) {
	ctx, mock := newCtx(t)
	mock.ExpectQuery("SELECT COALESCE").
		WillReturnRows(pgxmock.NewRows([]string{"age"}).AddRow(12.5))

	age, err := NewPostgres(nil).OldestPendingAge(ctx)
	require.NoError(t, err)
	require.InDelta(t, 12.5, age, 1e-9)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOldestPendingAge_EmptyOutboxIsZero(t *testing.T) {
	ctx, mock := newCtx(t)
	mock.ExpectQuery("SELECT COALESCE").
		WillReturnRows(pgxmock.NewRows([]string{"age"}).AddRow(0.0))

	age, err := NewPostgres(nil).OldestPendingAge(ctx)
	require.NoError(t, err)
	require.Zero(t, age)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOldestPendingAge_QueryError(t *testing.T) {
	ctx, mock := newCtx(t)
	mock.ExpectQuery("SELECT COALESCE").WillReturnError(errors.New("db down"))

	_, err := NewPostgres(nil).OldestPendingAge(ctx)
	require.ErrorContains(t, err, "outbox oldest pending age")
	require.NoError(t, mock.ExpectationsWereMet())
}
