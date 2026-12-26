package inbox

import (
	"errors"
	"testing"

	"github.com/pashagolub/pgxmock/v6"
	"github.com/stretchr/testify/require"
)

func TestPendingCount(t *testing.T) {
	ctx, mock := newCtx(t)
	mock.ExpectQuery("SELECT count").
		WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(3.0))

	got, err := NewPostgres(nil).PendingCount(ctx)
	require.NoError(t, err)
	require.InDelta(t, 3.0, got, 1e-9)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPendingCount_QueryError(t *testing.T) {
	ctx, mock := newCtx(t)
	mock.ExpectQuery("SELECT count").WillReturnError(errors.New("db down"))

	_, err := NewPostgres(nil).PendingCount(ctx)
	require.ErrorContains(t, err, "inbox pending count")
	require.NoError(t, mock.ExpectationsWereMet())
}
