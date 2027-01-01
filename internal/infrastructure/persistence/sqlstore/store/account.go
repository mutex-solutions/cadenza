package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

type accountStore struct {
	account.Repo
	s *Store
}

func (a accountStore) InTx(ctx context.Context, fn func(account.Repo) error) error {
	return a.s.inTx(ctx, func(r *repo) error { return fn(r) })
}

// Account returns the store for package account.
func (s *Store) Account() account.Store { return accountStore{s.base(), s} }

// Archive returns the export and import of one account's rows.
func (s *Store) Archive() account.Archive { return archive{s} }

var _ account.Repo = (*repo)(nil)

func accountOf(a db.Account) *account.Account {
	return &account.Account{ID: kernel.OwnerID(a.ID), Email: a.Email, PendingEmail: a.PendingEmail, Name: a.Name, Role: a.Role,
		CreatedAt: tm(a.CreatedAt), SuspendedAt: nullTime(a.SuspendedAt)}
}

func (r *repo) CreateAccount(ctx context.Context, a *account.Account) error {
	return wrap(r.q.CreateAccount(ctx, db.CreateAccountParams{ID: string(a.ID), Email: a.Email, PendingEmail: a.PendingEmail,
		Name: a.Name, Role: a.Role, RoleFromSso: false, CreatedAt: ms(a.CreatedAt)}), "create account")
}

func (r *repo) GetAccount(ctx context.Context, id kernel.OwnerID) (*account.Account, error) {
	a, err := r.q.GetAccount(ctx, string(id))
	if err := notFound(err, "account"); err != nil {
		return nil, err
	}
	return accountOf(a), nil
}

func (r *repo) GetTwoAccounts(ctx context.Context, a, b kernel.OwnerID) (first, second *account.Account, err error) {
	rows, err := r.q.GetTwoAccounts(ctx, db.GetTwoAccountsParams{First: string(a), Second: string(b)})
	if err != nil {
		return nil, nil, wrap(err, "read two accounts")
	}
	for _, row := range rows {
		switch kernel.OwnerID(row.ID) {
		case a:
			first = accountOf(row)
		case b:
			second = accountOf(row)
		}
	}
	if first == nil || second == nil {
		return nil, nil, notFound(sql.ErrNoRows, "account")
	}
	return first, second, nil
}

func (r *repo) GetAccountByEmail(ctx context.Context, email string) (*account.Account, error) {
	a, err := r.q.GetAccountByEmail(ctx, email)
	if err := notFound(err, "account"); err != nil {
		return nil, err
	}
	return accountOf(a), nil
}

func (r *repo) ListAccounts(ctx context.Context) ([]account.Account, error) {
	rows, err := r.q.ListAccounts(ctx)
	out := make([]account.Account, 0, len(rows))
	for _, a := range rows {
		out = append(out, *accountOf(a))
	}
	return out, wrap(err, "list accounts")
}

func (r *repo) CountAccounts(ctx context.Context) (int64, error) {
	n, err := r.q.CountAccounts(ctx)
	return n, wrap(err, "count accounts")
}

func (r *repo) SuspendedAccounts(ctx context.Context) ([]kernel.OwnerID, error) {
	ids, err := r.q.ListSuspendedAccounts(ctx)
	out := make([]kernel.OwnerID, 0, len(ids))
	for _, id := range ids {
		out = append(out, kernel.OwnerID(id))
	}
	return out, wrap(err, "list suspended accounts")
}

func (r *repo) SetRole(ctx context.Context, id kernel.OwnerID, role string) (bool, error) {
	// An admin the server's own admin sets is theirs, not the provider's.
	n, err := r.q.SetAccountRole(ctx, db.SetAccountRoleParams{ID: string(id), Role: role, RoleFromSso: false})
	return n > 0, wrap(err, "set role")
}

func (r *repo) SetSuspended(ctx context.Context, id kernel.OwnerID, at *time.Time) (bool, error) {
	n, err := r.q.SetAccountSuspended(ctx, db.SetAccountSuspendedParams{ID: string(id), SuspendedAt: nullMS(at)})
	return n > 0, wrap(err, "suspend account")
}

func (r *repo) OwnersWithoutAccount(ctx context.Context) ([]account.Account, error) {
	rows, err := r.q.OwnersWithoutAccount(ctx)
	out := make([]account.Account, 0, len(rows))
	for _, o := range rows {
		out = append(out, account.Account{ID: kernel.OwnerID(o.ID), CreatedAt: tm(o.CreatedAt)})
	}
	return out, wrap(err, "list owners")
}

func (r *repo) Usage(ctx context.Context, id kernel.OwnerID) (account.Usage, error) {
	var u account.Usage
	var err error
	if u.Artifacts, err = r.q.CountArtifactsAndDrafts(ctx, string(id)); err != nil {
		return u, wrap(err, "count artifacts")
	}
	stored, err := r.q.SumStoredBytes(ctx, string(id))
	if err != nil {
		return u, wrap(err, "sum what is stored")
	}
	files, err := sqlstore.FileBytes(ctx, r.read, r.dialect, string(id))
	if err != nil {
		return u, err
	}
	u.Bytes, u.Definitions = files[string(id)].Needed+stored.Definitions+stored.Opened, stored.Definitions
	u.KeptBytes, u.Machines = files[string(id)].Kept, stored.Machines
	return u, nil
}

func (r *repo) Stored(ctx context.Context, id kernel.OwnerID) (map[account.StoredKey]bool, error) {
	rows, err := r.q.StoredKeys(ctx, string(id))
	out := make(map[account.StoredKey]bool, len(rows))
	for _, k := range rows {
		out[account.StoredKey{Kind: k.Kind, Name: k.Name, Version: int(k.Version)}] = true
	}
	return out, wrap(err, "list what is stored")
}

func (r *repo) AllUsage(ctx context.Context) (map[kernel.OwnerID]account.Usage, error) {
	out := map[kernel.OwnerID]account.Usage{}
	add := func(owner string, f func(*account.Usage)) {
		u := out[kernel.OwnerID(owner)]
		f(&u)
		out[kernel.OwnerID(owner)] = u
	}
	arts, err := r.q.CountArtifactsByAccount(ctx)
	if err != nil {
		return nil, wrap(err, "count artifacts")
	}
	for _, x := range arts {
		add(x.OwnerID, func(u *account.Usage) { u.Artifacts += x.N })
	}
	stored, err := sqlstore.FileBytes(ctx, r.read, r.dialect, "")
	if err != nil {
		return nil, err
	}
	for owner, x := range stored {
		add(owner, func(u *account.Usage) { u.Bytes, u.Definitions, u.KeptBytes = x.Needed+x.Texts, x.Definitions, x.Kept })
	}
	machines, err := r.q.CountMachinesByAccount(ctx)
	for _, x := range machines {
		add(x.OwnerID, func(u *account.Usage) { u.Machines = x.N })
	}
	return out, wrap(err, "count machines")
}

func (r *repo) AccountBytes(ctx context.Context, id kernel.OwnerID) (int64, error) {
	u, err := r.Usage(ctx, id)
	return u.Bytes, err
}

func (r *repo) MostBytes(ctx context.Context, id kernel.OwnerID) (int64, error) {
	stored, err := r.q.SumStoredBytes(ctx, string(id))
	return stored.Files + stored.Opened, wrap(err, "sum what is stored")
}

func (r *repo) StoredBytes(ctx context.Context) (int64, error) {
	n, err := r.q.SumAllStoredBytes(ctx)
	return n, wrap(err, "sum what all accounts store")
}

func (r *repo) LastActive(ctx context.Context) (map[kernel.OwnerID]time.Time, error) {
	rows, err := r.q.LastActiveByAccount(ctx)
	out := make(map[kernel.OwnerID]time.Time, len(rows))
	for _, x := range rows {
		out[kernel.OwnerID(x.OwnerID)] = kernel.FromMillis(x.N)
	}
	return out, wrap(err, "read last activity")
}

func (r *repo) QuotaFor(ctx context.Context, id kernel.OwnerID) (account.Quota, error) {
	q, err := r.q.QuotaFor(ctx, string(id))
	if errors.Is(err, sql.ErrNoRows) {
		return account.Quota{}, nil
	}
	return account.Quota{MaxArtifacts: q.MaxArtifacts, MaxBytes: q.MaxBytes}, wrap(err, "read account quota")
}

func (r *repo) AllQuotas(ctx context.Context) (map[kernel.OwnerID]account.Quota, error) {
	rows, err := r.q.ListQuotas(ctx)
	out := make(map[kernel.OwnerID]account.Quota, len(rows))
	for _, q := range rows {
		out[kernel.OwnerID(q.OwnerID)] = account.Quota{MaxArtifacts: q.MaxArtifacts, MaxBytes: q.MaxBytes}
	}
	return out, wrap(err, "list quotas")
}

func (r *repo) SetQuota(ctx context.Context, id kernel.OwnerID, q account.Quota, at time.Time) error {
	return wrap(r.q.UpsertQuota(ctx, db.UpsertQuotaParams{OwnerID: string(id), MaxArtifacts: q.MaxArtifacts, MaxBytes: q.MaxBytes,
		UpdatedAt: ms(at)}), "set quota")
}

func (r *repo) DeleteQuota(ctx context.Context, id kernel.OwnerID) error {
	return wrap(r.q.DeleteQuota(ctx, string(id)), "delete quota")
}

type archive struct{ s *Store }

func (a archive) Export(ctx context.Context, owner kernel.OwnerID, row func(string, account.Row) error, sharing func(account.Row) error) error {
	return a.s.p.ReadSnapshot(ctx, a.s.dialect, func(q sqlstore.Querier) error {
		if err := sqlstore.ExportRows(ctx, q, a.s.dialect, owner, row); err != nil {
			return err
		}
		return sqlstore.ExportSharing(ctx, q, a.s.dialect, owner, sharing)
	})
}

func (a archive) ImportRows(ctx context.Context, owner kernel.OwnerID, check func(account.Repo) error, tables []account.Table) error {
	err := a.s.runTx(ctx, func(r *repo) error {
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		if check != nil {
			if err := check(r); err != nil {
				return err
			}
		}
		return sqlstore.ImportRows(ctx, r.tx, r.dialect, owner, tables, kernel.Millis(time.Now()))
	})
	if err != nil {
		return err
	}
	a.s.fill.Wake()
	return nil
}

// deleteTries is how often an account deletion that the database ended for a
// deadlock runs: it changes nothing until it commits.
const deleteTries = 3

func (a archive) DeleteAccount(ctx context.Context, del account.Deletion) (files []string, err error) {
	for range deleteTries {
		if files, err = a.DeleteAccountOnce(ctx, del); !sqlstore.IsRetryable(err) {
			return files, err
		}
	}
	return nil, retryable(err)
}

func (a archive) DeleteAccountOnce(ctx context.Context, del account.Deletion) ([]string, error) {
	tx, done, err := a.s.p.Begin(ctx)
	if err != nil {
		return nil, sqlstore.Fault(err, "begin transaction")
	}
	defer done()
	if del.Bus == nil {
		del.Bus = eventlog.NewBus(0)
	}
	batch := del.Bus.Batch()
	defer batch.Abort()
	r := &repo{vault: a.s.vault, dialect: a.s.dialect, q: a.s.queries(tx), tx: tx, read: tx, write: tx}
	deps := sqlstore.DeletionDeps{Requests: r, Batch: batch, Vault: r.vault}
	files, err := sqlstore.DeleteAccountRows(ctx, tx, a.s.dialect, del, deps)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	err = a.s.commit(ctx, tx, "commit account deletion")
	if err == nil {
		a.s.p.Wrote()
	}
	if !sqlstore.IsRetryable(err) {
		batch.Commit()
	}
	return files, err
}
