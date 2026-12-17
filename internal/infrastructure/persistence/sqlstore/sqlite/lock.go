package sqlite

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// LockOwner serializes an account's count-then-insert limit inside the
// current transaction. SQLite already runs one writer transaction at a time.
func (r *repo) LockOwner(context.Context, kernel.OwnerID) error { return nil }
