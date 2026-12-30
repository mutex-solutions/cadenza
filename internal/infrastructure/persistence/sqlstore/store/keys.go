package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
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

// CheckSignIn asks the access context, which knows what a sign-in hangs on.
func (r *repo) CheckSignIn(ctx context.Context, signIn string, now time.Time) error {
	return access.CheckSignIn(ctx, r, signIn, now)
}

// aKeyRequest names a request for a key in errors.
const aKeyRequest = "request for a key"

// KeyRequest is one request of an account.
func (r *repo) KeyRequest(ctx context.Context, owner kernel.OwnerID, id string) (*keydomain.Request, error) {
	q, err := r.q.GetKeyRequest(ctx, db.GetKeyRequestParams{OwnerID: string(owner), ID: id})
	if err := notFound(err, aKeyRequest); err != nil {
		return nil, err
	}
	return toKeyRequest(q)
}

// KeyRequestOfHelper is a request of any account: helpers name none.
func (r *repo) KeyRequestOfHelper(ctx context.Context, id string) (*keydomain.Request, error) {
	q, err := r.q.GetKeyRequestOfHelper(ctx, id)
	if err := notFound(err, aKeyRequest); err != nil {
		return nil, err
	}
	return toKeyRequest(q)
}

// KeyRequests are all open ones of an account and the newest others, the
// newest first.
func (r *repo) KeyRequests(ctx context.Context, owner kernel.OwnerID, newest int) ([]*keydomain.Request, error) {
	rows, err := r.q.ListKeyRequests(ctx, db.ListKeyRequestsParams{OwnerID: string(owner), Newest: int64(newest)})
	if err != nil {
		return nil, wrap(err, "list requests for keys")
	}
	return toKeyRequests(rows)
}

// RunningKeyRequests are the ids of those with a command that was said to run
// after since.
func (r *repo) RunningKeyRequests(ctx context.Context, owner kernel.OwnerID, since time.Time) ([]string, error) {
	out, err := r.q.ListRunningKeyRequests(ctx, db.ListRunningKeyRequestsParams{OwnerID: string(owner), Since: ms(since)})
	return out, wrap(err, "list requests for keys whose command runs")
}

// SessionKeyRequests are all open ones of a session and its newest others, the newest first.
func (r *repo) SessionKeyRequests(ctx context.Context, owner kernel.OwnerID, sessionID string) ([]keydomain.Past, error) {
	rows, err := r.q.ListSessionKeyRequests(ctx, db.ListSessionKeyRequestsParams{OwnerID: string(owner), SessionID: sessionID})
	out := make([]keydomain.Past, len(rows))
	for i, q := range rows {
		out[i] = pastOf(q)
	}
	return out, wrap(err, "list a session's requests for keys")
}

// KeyRequestsSince are the newest of a computer that were asked after since or
// aren't over, the newest first.
func (r *repo) KeyRequestsSince(ctx context.Context, owner kernel.OwnerID, machineID string, since time.Time) ([]keydomain.Past, error) {
	rows, err := r.q.ListKeyRequestsSince(ctx, db.ListKeyRequestsSinceParams{OwnerID: string(owner), MachineID: machineID, Since: ms(since)})
	out := make([]keydomain.Past, len(rows))
	for i, q := range rows {
		out[i] = pastOf(db.ListSessionKeyRequestsRow(q))
	}
	return out, wrap(err, "list a computer's requests for keys")
}

func pastOf(q db.ListSessionKeyRequestsRow) keydomain.Past {
	return keydomain.Past{ID: q.ID, Name: q.Name, Method: q.Method, Site: q.Site, State: keydomain.RequestState(q.State), Result: q.Result,
		GivenAt: tmOrZero(q.GivenAt), ExpiresAt: tmOrZero(q.ExpiresAt), ClosedAt: tmOrZero(q.ClosedAt.Int64)}
}

// KeyComputers are the computers of an account with an open request.
func (r *repo) KeyComputers(ctx context.Context, owner kernel.OwnerID) ([]string, error) {
	out, err := r.q.ListOwnComputersWithOpenKeyRequests(ctx, string(owner))
	return out, wrap(err, "list an account's computers with open requests for keys")
}

// OpenKeyRequests are a computer's that aren't over, the oldest first.
func (r *repo) OpenKeyRequests(ctx context.Context, owner kernel.OwnerID, machineID string) ([]*keydomain.Request, error) {
	rows, err := r.q.ListOpenKeyRequests(ctx, db.ListOpenKeyRequestsParams{OwnerID: string(owner), MachineID: machineID})
	if err != nil {
		return nil, wrap(err, "list open requests for keys")
	}
	return toKeyRequests(rows)
}

// AddKeyRequest stores a new request.
func (r *repo) AddKeyRequest(ctx context.Context, q *keydomain.Request) error {
	fields, err := json.Marshal(q.Fields)
	if err != nil {
		return wrap(err, "encode key fields")
	}
	return wrap(r.q.AddKeyRequest(ctx, db.AddKeyRequestParams{ID: q.ID, OwnerID: string(q.Owner), MachineID: q.MachineID, SessionID: q.SessionID,
		HelperID: q.HelperID, VerifyKey: q.Key, Request: q.Body, Signature: q.Sig, AskedAt: ms(q.AskedAt), DeadlineAt: ms(q.Deadline),
		Name: q.Name, Method: q.Method, Site: q.Site, Fields: string(fields), Submit: q.Submit, PolledAt: msOrZero(q.PolledAt), State: string(q.State)}), "add a request for a key")
}

// SaveKeyRequest stores how a request stands. Nothing changes one that is
// stored as closed.
func (r *repo) SaveKeyRequest(ctx context.Context, q *keydomain.Request) error {
	closed := sql.NullInt64{}
	if !q.Open() {
		closed = nullMS(&q.ClosedAt)
	}
	n, err := r.q.SaveKeyRequest(ctx, db.SaveKeyRequestParams{OwnerID: string(q.Owner), ID: q.ID, State: string(q.State), Result: q.Result,
		AnsweredBy: q.AnsweredBy, Duration: int64(q.Duration), GivenAt: msOrZero(q.GivenAt), ExpiresAt: msOrZero(q.ExpiresAt),
		PickedAt: msOrZero(q.PickedAt), PolledAt: msOrZero(q.PolledAt),
		Sealed: sql.NullString{String: q.Sealed, Valid: q.Sealed != ""}, ClosedAt: closed})
	if err == nil && n != 1 {
		return kernel.Internal(nil, "a request for a key was over already")
	}
	return wrap(err, "save a request for a key")
}

func toKeyRequests(rows []db.KeyRequest) ([]*keydomain.Request, error) {
	out := make([]*keydomain.Request, len(rows))
	for i, q := range rows {
		var err error
		out[i], err = toKeyRequest(q)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func toKeyRequest(q db.KeyRequest) (*keydomain.Request, error) {
	out := &keydomain.Request{ID: q.ID, Owner: kernel.OwnerID(q.OwnerID), MachineID: q.MachineID, SessionID: q.SessionID, HelperID: q.HelperID,
		Key: q.VerifyKey, Body: q.Request, Sig: q.Signature, Name: q.Name, Method: q.Method, Site: q.Site, Submit: q.Submit,
		State: keydomain.RequestState(q.State), Result: q.Result, AskedAt: tm(q.AskedAt), Deadline: tm(q.DeadlineAt), PolledAt: tmOrZero(q.PolledAt),
		GivenAt: tmOrZero(q.GivenAt), PickedAt: tmOrZero(q.PickedAt), ClosedAt: tmOrZero(q.ClosedAt.Int64), Duration: keywire.Duration(q.Duration),
		ExpiresAt: tmOrZero(q.ExpiresAt), AnsweredBy: q.AnsweredBy, Sealed: q.Sealed.String}
	if err := json.Unmarshal([]byte(q.Fields), &out.Fields); err != nil {
		return nil, wrap(err, "decode key fields")
	}
	return out, nil
}
