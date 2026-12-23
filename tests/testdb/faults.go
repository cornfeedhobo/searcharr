package testdb

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
)

// LostAck commits on PostgreSQL but withholds the successful reply from the caller.
type LostAck struct{ pgx.Tx }

func (tx LostAck) Commit(ctx context.Context) error {
	if err := tx.Tx.Commit(ctx); err != nil {
		return err
	}
	return errors.New("lost commit acknowledgement")
}
