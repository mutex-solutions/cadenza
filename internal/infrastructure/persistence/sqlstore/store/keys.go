package store

import (
	"context"
	"database/sql"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

type keyStore struct {
	keyuse.Repo
	s *Store
}

func (a keyStore) InTx(ctx context.Context, fn func(keyuse.Repo) error) error {
	return a.s.inTx(ctx, func(r *repo) error { return fn(r) })
}

// Keys returns the store for package keyuse.
func (s *Store) Keys() keyuse.Store { return keyStore{s.base(), s} }

// aKeyRequest names a request for a key in errors.
const aKeyRequest = "request for a key"

// KeyRequest is one request of an account.
func (r *repo) KeyRequest(ctx context.Context, owner kernel.OwnerID, id string) (*keydomain.Request, error) {
	q, err := r.q.GetKeyRequest(ctx, db.GetKeyRequestParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, aKeyRequest); err != nil {
		return nil, err
	}
	return toKeyRequest(q), nil
}

// KeyRequestOfHelper is a request of any account: helpers name none.
func (r *repo) KeyRequestOfHelper(ctx context.Context, id string) (*keydomain.Request, error) {
	q, err := r.q.GetKeyRequestOfHelper(ctx, id)
	if err := notFound(err, aKeyRequest); err != nil {
		return nil, err
	}
	return toKeyRequest(q), nil
}

// KeyRequests are all of an account's, the newest first.
func (r *repo) KeyRequests(ctx context.Context, owner kernel.OwnerID) ([]*keydomain.Request, error) {
	rows, err := r.q.ListKeyRequests(ctx, string(owner))
	return toKeyRequests(rows), wrap(err, "list requests for keys")
}

// OpenKeyRequests are a computer's that aren't over, the oldest first.
func (r *repo) OpenKeyRequests(ctx context.Context, owner kernel.OwnerID, machineID string) ([]*keydomain.Request, error) {
	rows, err := r.q.ListOpenKeyRequests(ctx, db.ListOpenKeyRequestsParams{OwnerID: string(owner), MachineID: machineID})
	return toKeyRequests(rows), wrap(err, "list open requests for keys")
}

// AddKeyRequest stores a new request.
func (r *repo) AddKeyRequest(ctx context.Context, q *keydomain.Request) error {
	return wrap(r.q.AddKeyRequest(ctx, db.AddKeyRequestParams{ID: q.ID, OwnerID: string(q.Owner), MachineID: q.MachineID, SessionID: q.SessionID,
		HelperID: q.HelperID, VerifyKey: q.Key, Request: q.Body, Signature: q.Sig, AskedAt: ms(q.AskedAt), DeadlineAt: ms(q.Deadline),
		State: string(q.State), Warned: string(q.Warned)}), "add a request for a key")
}

// SaveKeyRequest stores how a request stands. Nothing changes one that is
// stored as closed.
func (r *repo) SaveKeyRequest(ctx context.Context, q *keydomain.Request) error {
	closed := sql.NullInt64{}
	if !q.Open() {
		closed = nullMS(&q.ClosedAt)
	}
	n, err := r.q.SaveKeyRequest(ctx, db.SaveKeyRequestParams{OwnerID: string(q.Owner), ID: q.ID, State: string(q.State), Result: q.Result,
		Warned: string(q.Warned), AnsweredBy: q.AnsweredBy, Uses: int64(q.Uses), Status: int64(q.Status), LastReportMissing: q.LastReportMissing,
		Sealed: sql.NullString{String: q.Sealed, Valid: q.Sealed != ""}, ClosedAt: closed})
	if err == nil && n != 1 {
		return kernel.Internal(nil, "a request for a key was over already")
	}
	return wrap(err, "save a request for a key")
}

func toKeyRequests(rows []db.KeyRequest) []*keydomain.Request {
	out := make([]*keydomain.Request, len(rows))
	for i, q := range rows {
		out[i] = toKeyRequest(q)
	}
	return out
}

func toKeyRequest(q db.KeyRequest) *keydomain.Request {
	out := &keydomain.Request{ID: q.ID, Owner: kernel.OwnerID(q.OwnerID), MachineID: q.MachineID, SessionID: q.SessionID, HelperID: q.HelperID,
		Key: q.VerifyKey, Body: q.Request, Sig: q.Signature, AskedAt: tm(q.AskedAt), Deadline: tm(q.DeadlineAt), State: keydomain.RequestState(q.State),
		Result: q.Result, Warned: keywire.Admin(q.Warned), AnsweredBy: q.AnsweredBy, Uses: int(q.Uses), Status: int(q.Status),
		LastReportMissing: q.LastReportMissing, Sealed: q.Sealed.String}
	if at := nullTime(q.ClosedAt); at != nil {
		out.ClosedAt = *at
	}
	return out
}
