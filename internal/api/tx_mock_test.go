package api

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// mockTx satisfies pgx.Tx via embedding (only Commit/Rollback are called by
// the handlers; Begin/Exec/Query etc on this nil-embedded Tx are unreachable
// because tests route querier calls via WithQueriesFactory).
type mockTx struct {
	pgx.Tx
}

func (m *mockTx) Commit(ctx context.Context) error   { return nil }
func (m *mockTx) Rollback(ctx context.Context) error { return nil }

// mockTxBeginner returns a mockTx so handlers under test can run their
// transactional code paths without a real database. Pair this with
// WithQueriesFactory(... return mockQuerier ...) so transactional calls land
// on the same mock the test already set up.
type mockTxBeginner struct{}

func (m *mockTxBeginner) Begin(ctx context.Context) (pgx.Tx, error) {
	return &mockTx{}, nil
}
