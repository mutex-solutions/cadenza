package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// KeyHelper is the identity that uses keys on one computer.
func (r *repo) KeyHelper(ctx context.Context, owner kernel.OwnerID, machineID string) (*keydomain.Helper, error) {
	h, err := r.q.GetKeyHelper(ctx, db.GetKeyHelperParams{OwnerID: string(owner), MachineID: machineID})
	if err := notFound(err, "identity for keys"); err != nil {
		return nil, err
	}
	return toKeyHelper(h)
}

// KeyHelpers are those of all of an account's computers, the oldest first.
func (r *repo) KeyHelpers(ctx context.Context, owner kernel.OwnerID) ([]*keydomain.Helper, error) {
	rows, err := r.q.ListKeyHelpers(ctx, string(owner))
	if err != nil {
		return nil, wrap(err, "list identities for keys")
	}
	out := make([]*keydomain.Helper, len(rows))
	for i, h := range rows {
		if out[i], err = toKeyHelper(h); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SaveKeyHelper stores a computer's identity, in place of the one it had.
func (r *repo) SaveKeyHelper(ctx context.Context, h *keydomain.Helper) error {
	signIns := h.ApprovedBy
	if signIns == nil {
		signIns = []string{}
	}
	approved, err := json.Marshal(signIns)
	if err != nil {
		return wrap(err, "write who allowed an identity for keys")
	}
	return wrap(r.q.SaveKeyHelper(ctx, db.SaveKeyHelperParams{OwnerID: string(h.Owner), MachineID: h.MachineID, HelperID: h.ID, VerifyKey: h.Key,
		Statement: h.Statement, Signature: h.Sig, State: string(h.State), Round: int64(h.Round), ApprovedBy: string(approved), CreatedAt: ms(h.CreatedAt), ChangedAt: ms(h.ChangedAt)}), "save an identity for keys")
}

// BarKeyHelper remembers for good that the account removed this identity.
func (r *repo) BarKeyHelper(ctx context.Context, h *keydomain.Helper) error {
	return wrap(r.q.BarKeyHelper(ctx, db.BarKeyHelperParams{OwnerID: string(h.Owner), VerifyKey: h.Key, RemovedAt: ms(h.ChangedAt)}), "remember a removed identity for keys")
}

// KeyHelperBarred reports whether the account removed the identity with this
// key, from whichever computer.
func (r *repo) KeyHelperBarred(ctx context.Context, owner kernel.OwnerID, key string) (bool, error) {
	n, err := r.q.CountRemovedKeyHelpers(ctx, db.CountRemovedKeyHelpersParams{OwnerID: string(owner), VerifyKey: key})
	return n > 0, wrap(err, "look for a removed identity for keys")
}

// endMachineKeys takes the identity off a removed computer and ends its
// requests, with their sealed keys.
func (r *repo) endMachineKeys(ctx context.Context, owner kernel.OwnerID, machineID string, at time.Time) error {
	if err := r.q.EndMachineKeyRequests(ctx, db.EndMachineKeyRequestsParams{OwnerID: string(owner), MachineID: machineID, ClosedAt: nullMS(&at)}); err != nil {
		return wrap(err, "end the machine's requests for keys")
	}
	if err := r.q.BarMachineKeyHelper(ctx, db.BarMachineKeyHelperParams{OwnerID: string(owner), MachineID: machineID, RemovedAt: ms(at)}); err != nil {
		return wrap(err, "remember the machine's identity for keys")
	}
	return wrap(r.q.RemoveMachineKeyHelper(ctx, db.RemoveMachineKeyHelperParams{OwnerID: string(owner), MachineID: machineID, ChangedAt: ms(at)}),
		"remove the machine's identity for keys")
}

func toKeyHelper(h db.KeyHelper) (*keydomain.Helper, error) {
	out := &keydomain.Helper{Owner: kernel.OwnerID(h.OwnerID), MachineID: h.MachineID, ID: h.HelperID, Key: h.VerifyKey, Statement: h.Statement,
		Sig: h.Signature, State: keydomain.HelperState(h.State), Round: int(h.Round),
		CreatedAt: tm(h.CreatedAt), ChangedAt: tm(h.ChangedAt)}
	if err := json.Unmarshal([]byte(h.ApprovedBy), &out.ApprovedBy); err != nil {
		return nil, wrap(err, "read who allowed an identity for keys")
	}
	return out, nil
}
