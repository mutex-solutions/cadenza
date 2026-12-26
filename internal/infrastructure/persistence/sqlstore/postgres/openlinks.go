package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// ReadOpen reads which links and accounts are open in the database at url, of
// any schema version. It takes no writer claim and changes nothing.
func ReadOpen(ctx context.Context, url string, limits []sqlstore.OpenShare) (out sqlstore.OpenThings, err error) {
	st, err := connect(ctx, url)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, st.Close()) }()
	return sqlstore.ReadOpen(ctx, st.p.Write, dialect, limits)
}

// CloseOpen closes what pick chooses (sqlstore.CloseOpen) in the database at
// url, without migrating it. It fails with OtherWriterError while a server
// uses the database.
func CloseOpen(ctx context.Context, url string, at time.Time, limits []sqlstore.OpenShare, pick func(sqlstore.OpenThings) (sqlstore.OpenThings, error)) (err error) {
	st, err := connect(ctx, url)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, st.Close()) }()
	release, err := st.claim(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	return sqlstore.CloseOpen(ctx, st.p.Write, dialect, at, limits, pick)
}
